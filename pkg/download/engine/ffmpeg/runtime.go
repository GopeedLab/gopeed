package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"sync"

	ffembed "codeberg.org/gruf/go-ffmpreg/embed"
	"codeberg.org/gruf/go-ffmpreg/wasm"
	"github.com/tetratelabs/wazero"
	expsys "github.com/tetratelabs/wazero/experimental/sys"
	"github.com/tetratelabs/wazero/experimental/sysfs"
	"github.com/tetratelabs/wazero/sys"
)

var shared struct {
	once    sync.Once
	runtime wazero.Runtime
	module  wazero.CompiledModule
	err     error
}

// Limit active instances independently of the number of extension engines.
var slots = make(chan struct{}, 2)

func initialize() {
	shared.once.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				shared.err = fmt.Errorf("ffmpeg initialization: %v", r)
			}
		}()
		cfg := wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(8192)
		shared.runtime, shared.err = wasm.NewRuntime(context.Background(), cfg)
		if shared.err != nil {
			return
		}
		shared.module, shared.err = shared.runtime.CompileModule(context.Background(), ffembed.B())
		if shared.err != nil {
			shared.runtime.Close(context.Background())
			return
		}
		ffembed.Free()
	})
}

// Output arguments deliberately do not accept extra inputs, output paths or
// global filesystem/logging options. The host owns all I/O and cancellation.
var outputOptions = map[string]int{
	"-c": 1, "-codec": 1, "-c:v": 1, "-c:a": 1, "-codec:v": 1, "-codec:a": 1,
	"-map": 1, "-map_metadata": 1, "-map_chapters": 1, "-metadata": 1, "-metadata:s:a:0": 1, "-metadata:s:v:0": 1,
	"-movflags": 1, "-frag_duration": 1, "-frag_size": 1, "-min_frag_duration": 1,
	"-bsf:v": 1, "-bsf:a": 1, "-strict": 1, "-shortest": 0, "-t": 1, "-to": 1,
	"-avoid_negative_ts": 1, "-max_interleave_delta": 1, "-flush_packets": 1,
	"-disposition:a:0": 1, "-disposition:v:0": 1,
}

// MediaOptions selects a fixed host-owned pipeline, not arbitrary FFmpeg inputs.
type MediaOptions struct {
	Format       string
	Args         []string
	WithSubtitle bool
	Chapters     []Chapter
}

// ConvertTrack selects one input stream type and its output encoder. Omitting
// Video or Audio drops that stream; "copy" preserves its source codec.
type ConvertTrack struct {
	Codec string `json:"codec"`
}

// ConvertOptions describes a single-input media conversion. The API is
// intentionally typed so extensions cannot inject arbitrary FFmpeg arguments.
type ConvertOptions struct {
	Format string        `json:"format"`
	Video  *ConvertTrack `json:"video,omitempty"`
	Audio  *ConvertTrack `json:"audio,omitempty"`
}

var videoEncoders = map[string]string{
	"copy": "copy",
	"h264": "libx264",
	"vp8":  "libvpx",
	"vp9":  "libvpx-vp9",
}

var audioEncoders = map[string]string{
	"copy": "copy",
	"aac":  "aac",
	"mp3":  "libmp3lame",
	"opus": "libopus",
	"alac": "alac",
}

// ConvertArguments validates a typed conversion request and builds a
// host-owned FFmpeg pipeline. Input paths, output paths and extra flags are
// never supplied by an extension.
func ConvertArguments(opts ConvertOptions) ([]string, error) {
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if opts.Video == nil && opts.Audio == nil {
		return nil, errors.New("ffmpeg: conversion must retain at least one video or audio track")
	}
	if opts.Video != nil {
		if _, ok := videoEncoders[opts.Video.Codec]; !ok || opts.Video.Codec == "" {
			return nil, fmt.Errorf("ffmpeg: unsupported video codec %q", opts.Video.Codec)
		}
	}
	if opts.Audio != nil {
		if _, ok := audioEncoders[opts.Audio.Codec]; !ok || opts.Audio.Codec == "" {
			return nil, fmt.Errorf("ffmpeg: unsupported audio codec %q", opts.Audio.Codec)
		}
	}

	muxer := format
	switch format {
	case "mkv":
		muxer = "matroska"
	case "m4a":
		muxer = "mp4"
		if opts.Video != nil || opts.Audio == nil || (opts.Audio.Codec != "copy" && opts.Audio.Codec != "aac" && opts.Audio.Codec != "alac") {
			return nil, errors.New("ffmpeg: m4a requires an audio-only copy, AAC or ALAC output")
		}
	case "mp3":
		if opts.Video != nil || opts.Audio == nil || opts.Audio.Codec != "mp3" {
			return nil, errors.New("ffmpeg: mp3 requires audio-only output with codec mp3")
		}
	case "mp4":
		if opts.Video != nil && opts.Video.Codec != "copy" && opts.Video.Codec != "h264" {
			return nil, errors.New("ffmpeg: mp4 video codec must be copy or h264")
		}
		if opts.Audio != nil && opts.Audio.Codec != "copy" && opts.Audio.Codec != "aac" && opts.Audio.Codec != "mp3" && opts.Audio.Codec != "alac" {
			return nil, errors.New("ffmpeg: mp4 audio codec must be copy, aac, mp3 or alac")
		}
	case "webm":
		if opts.Video != nil && opts.Video.Codec != "copy" && opts.Video.Codec != "vp8" && opts.Video.Codec != "vp9" {
			return nil, errors.New("ffmpeg: webm video codec must be copy, vp8 or vp9")
		}
		if opts.Audio != nil && opts.Audio.Codec != "copy" && opts.Audio.Codec != "opus" {
			return nil, errors.New("ffmpeg: webm audio codec must be copy or opus")
		}
	case "matroska":
		muxer = "matroska"
	case "":
		return nil, errors.New("ffmpeg: conversion output format is required")
	default:
		return nil, fmt.Errorf("ffmpeg: unsupported conversion output format %q", format)
	}

	args := []string{"-hide_banner", "-nostdin", "-xerror", "-loglevel", "error", "-protocol_whitelist", "file,pipe", "-i", "/inputs/input"}
	if opts.Video != nil {
		args = append(args, "-map", "0:v:0", "-c:v", videoEncoders[opts.Video.Codec])
	}
	if opts.Audio != nil {
		args = append(args, "-map", "0:a:0", "-c:a", audioEncoders[opts.Audio.Codec])
	}
	if format == "mp3" {
		args = append(args, "-q:a", "2", "-write_xing", "0")
	}
	if muxer == "mp4" {
		args = append(args, "-movflags", "+frag_keyframe+empty_moov+default_base_moof")
	}
	if muxer == "matroska" || muxer == "webm" {
		args = append(args, "-fflags", "+bitexact", "-live", "1")
	}
	args = append(args, "-f", muxer, "pipe:1")
	return args, nil
}

// Chapter is a bounded, typed metadata input, expressed in milliseconds.
type Chapter struct {
	StartMS int64  `json:"startMs"`
	EndMS   int64  `json:"endMs"`
	Title   string `json:"title"`
}

func validateChapters(chapters []Chapter) error {
	if len(chapters) > 512 {
		return errors.New("ffmpeg: too many chapters")
	}
	var previousEnd int64
	for _, chapter := range chapters {
		if chapter.StartMS < previousEnd || chapter.EndMS <= chapter.StartMS || chapter.EndMS > 365*24*60*60*1000 || len(chapter.Title) > 4096 {
			return errors.New("ffmpeg: invalid chapter range or title")
		}
		previousEnd = chapter.EndMS
	}
	return nil
}

func encodeChapterMetadata(chapters []Chapter) []byte {
	if len(chapters) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString(";FFMETADATA1\n")
	for _, chapter := range chapters {
		title := strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return ' '
			}
			return r
		}, chapter.Title)
		title = strings.NewReplacer("\\", "\\\\", "=", "\\=", ";", "\\;", "#", "\\#").Replace(title)
		fmt.Fprintf(&b, "[CHAPTER]\nTIMEBASE=1/1000\nSTART=%d\nEND=%d\ntitle=%s\n", chapter.StartMS, chapter.EndMS, title)
	}
	return []byte(b.String())
}

func chapterMetadata(chapters []Chapter) ([]byte, error) {
	if err := validateChapters(chapters); err != nil {
		return nil, err
	}
	data := encodeChapterMetadata(chapters)
	if len(data) > 256*1024 {
		return nil, errors.New("ffmpeg: chapter metadata exceeds size limit")
	}
	return data, nil
}

type chapterInput struct{ *bytes.Reader }

func (*chapterInput) Close() error   { return nil }
func (*chapterInput) Seekable() bool { return true }

func Arguments(format string, extra []string) ([]string, error) {
	return ArgumentsFor(MediaOptions{Format: format, Args: extra})
}

func ArgumentsFor(opts MediaOptions) ([]string, error) {
	format, extra := opts.Format, opts.Args

	if format == "" {
		format = "mp4"
	}
	if format == "mkv" {
		format = "matroska"
	}
	switch format {
	case "mp4", "matroska", "webm", "mpegts":
	default:
		return nil, fmt.Errorf("ffmpeg: unsupported output format %q", format)
	}
	if len(opts.Chapters) > 0 {
		if format != "mp4" && format != "matroska" {
			return nil, errors.New("ffmpeg: chapters require mp4 or matroska video")
		}
		if _, err := chapterMetadata(opts.Chapters); err != nil {
			return nil, err
		}
	}
	if opts.WithSubtitle && format != "mp4" && format != "matroska" {
		return nil, errors.New("ffmpeg: subtitle embedding requires mp4 or matroska")
	}
	for i := 0; i < len(extra); {
		count, ok := outputOptions[extra[i]]
		if !ok {
			return nil, fmt.Errorf("ffmpeg: unsupported output option %q", extra[i])
		}
		if i+count >= len(extra) {
			return nil, fmt.Errorf("ffmpeg: missing value for %s", extra[i])
		}
		if strings.HasPrefix(extra[i], "-c") && extra[i+1] != "copy" {
			return nil, errors.New("ffmpeg: merge only supports stream copy")
		}
		i += count + 1
	}
	args := []string{"-hide_banner", "-nostdin", "-xerror", "-loglevel", "error"}
	addInput := func(name string, inputFormat ...string) {
		args = append(args, "-protocol_whitelist", "file,pipe")
		if len(inputFormat) != 0 {
			args = append(args, "-f", inputFormat[0])
		}
		args = append(args, "-i", "/inputs/"+name)
	}
	addInput("video")
	addInput("audio")
	if opts.WithSubtitle {
		addInput("subtitle", "srt")
	}
	if len(opts.Chapters) > 0 {
		addInput("chapters", "ffmetadata")
	}
	args = append(args, "-map", "0:v:0", "-map", "1:a:0", "-c", "copy")
	if opts.WithSubtitle {
		args = append(args, "-map", "2:s:0")
	}
	fragmentFlags := ""
	for i := 0; i < len(extra); {
		count := outputOptions[extra[i]]
		if format == "mp4" && extra[i] == "-movflags" {
			if strings.Contains(extra[i+1], "faststart") || strings.Contains(extra[i+1], "global_sidx") {
				return nil, errors.New("ffmpeg: these movflags require seekable output")
			}
			fragmentFlags = extra[i+1]
		} else {
			args = append(args, extra[i:i+count+1]...)
		}
		i += count + 1
	}
	if format == "mp4" {
		args = append(args, "-movflags", fragmentFlags+"+frag_keyframe+empty_moov+default_base_moof")
	}
	if opts.WithSubtitle {
		// Matroska can copy the native SubRip packets; MP4 requires mov_text.
		codec := "copy"
		if format == "mp4" {
			codec = "mov_text"
		}
		args = append(args, "-c:s", codec)
	}
	if format == "matroska" || format == "webm" {
		// Avoid generated segment identifiers in the WASM muxer and seek-only output.
		args = append(args, "-fflags", "+bitexact", "-live", "1")
	}
	if len(opts.Chapters) > 0 {
		index := "2"
		if opts.WithSubtitle {
			index = "3"
		}
		args = append(args, "-map_chapters", index)
	}
	args = append(args, "-f", format, "pipe:1")
	return args, nil
}

// Run shares compilation, but gives every merge its own memory and filesystem.
// A clean stdout EOF is only delivered by the caller after this succeeds.
func Run(ctx context.Context, video, audio Input, out io.Writer, format string, extra []string) error {
	_, err := Arguments(format, extra)
	if err != nil {
		return err
	}
	release, err := Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return RunAcquired(ctx, video, audio, out, format, extra)
}

// Acquire reserves WASM execution capacity. Disk-backed input downloads may
// already be running while this call waits.
func Acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	var once sync.Once
	return func() { once.Do(func() { <-slots }) }, nil
}

// RunAcquired requires a reservation held until this call returns.
func RunAcquired(ctx context.Context, video, audio Input, out io.Writer, format string, extra []string) error {
	return RunMediaAcquired(ctx, [3]Input{video, audio, nil}, out, MediaOptions{Format: format, Args: extra})
}

// RunMediaAcquired uses the same execution slots and isolated filesystem as merge.
func RunMediaAcquired(ctx context.Context, inputs [3]Input, out io.Writer, opts MediaOptions) error {
	args, err := ArgumentsFor(opts)
	if err != nil {
		return err
	}
	sources := map[string]Input{}
	for i, name := range []string{"video", "audio", "subtitle"} {
		required := i < 2 || (i == 2 && opts.WithSubtitle)
		if required {
			if inputs[i] == nil {
				return fmt.Errorf("ffmpeg: missing %s input", name)
			}
			sources[name] = inputs[i]
		}
	}
	if len(opts.Chapters) > 0 {
		// ArgumentsFor has already validated and size-checked the same chapters.
		sources["chapters"] = &chapterInput{bytes.NewReader(encodeChapterMetadata(opts.Chapters))}
	}
	return runMedia(ctx, sources, args, out)
}

// RunConvert acquires the shared WASM execution slot for a single-input conversion.
func RunConvert(ctx context.Context, input Input, out io.Writer, opts ConvertOptions) error {
	if input == nil {
		return errors.New("ffmpeg: missing conversion input")
	}
	args, err := ConvertArguments(opts)
	if err != nil {
		return err
	}
	release, err := Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return runMedia(ctx, map[string]Input{"input": input}, args, out)
}

// RunConvertAcquired runs a typed conversion while the caller holds a WASM slot.
func RunConvertAcquired(ctx context.Context, input Input, out io.Writer, opts ConvertOptions) error {
	args, err := ConvertArguments(opts)
	if err != nil {
		return err
	}
	if input == nil {
		return errors.New("ffmpeg: missing conversion input")
	}
	return runMedia(ctx, map[string]Input{"input": input}, args, out)
}

func runMedia(ctx context.Context, sources map[string]Input, args []string, out io.Writer) error {
	ready := make(chan struct{})
	go func() { initialize(); close(ready) }()
	select {
	case <-ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	if shared.err != nil {
		return shared.err
	}
	files := &inputFS{files: sources}
	fsconfig := wazero.NewFSConfig().(sysfs.FSConfig).WithSysFSMount(files, "/inputs")
	logs := &tailLog{}
	runCtx, freeMemory := withLinearMemory(ctx)
	defer freeMemory()
	rc, err := wasm.Run(runCtx, shared.runtime, shared.module, wasm.Args{
		Name: "ffmpeg", Args: args, Stdout: out, Stderr: logs,
		Config: func(c wazero.ModuleConfig) wazero.ModuleConfig { return c.WithFSConfig(fsconfig) },
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if files.err != nil {
		return fmt.Errorf("ffmpeg input: %w (%s)", files.err, logs.String())
	}
	if err != nil {
		return fmt.Errorf("ffmpeg runtime: %w (%s)", err, logs.String())
	}
	if rc != 0 {
		return fmt.Errorf("ffmpeg exited with code %d: %s", rc, logs.String())
	}
	return nil
}

type tailLog struct{ data []byte }

func (l *tailLog) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > 8192 {
		p = p[len(p)-8192:]
	}
	l.data = append(l.data, p...)
	if len(l.data) > 8192 {
		l.data = l.data[len(l.data)-8192:]
	}
	return n, nil
}
func (l *tailLog) String() string { return strings.TrimSpace(string(l.data)) }

type inputFS struct {
	expsys.UnimplementedFS
	files map[string]Input
	err   error
}

func (f *inputFS) OpenFile(path string, flag expsys.Oflag, perm fs.FileMode) (expsys.File, expsys.Errno) {
	if flag&(expsys.O_WRONLY|expsys.O_RDWR|expsys.O_CREAT|expsys.O_TRUNC) != 0 {
		return nil, expsys.EROFS
	}
	path = strings.TrimPrefix(path, "/")
	if path == "." || path == "" {
		return &inputFile{owner: f}, 0
	}
	in := f.files[path]
	if in == nil {
		return nil, expsys.ENOENT
	}
	return &inputFile{owner: f, in: in}, 0
}
func (f *inputFS) Stat(path string) (sys.Stat_t, expsys.Errno) {
	file, err := f.OpenFile(path, 0, 0)
	if err != 0 {
		return sys.Stat_t{}, err
	}
	return file.Stat()
}

type inputFile struct {
	expsys.UnimplementedFile
	owner *inputFS
	in    Input
}

func (f *inputFile) IsDir() (bool, expsys.Errno) { return f.in == nil, 0 }
func (f *inputFile) Stat() (sys.Stat_t, expsys.Errno) {
	if f.in == nil {
		return sys.Stat_t{Mode: fs.ModeDir | 0555}, 0
	}
	mode := fs.FileMode(0444)
	if !f.in.Seekable() {
		mode |= fs.ModeNamedPipe
	}
	return sys.Stat_t{Mode: mode, Size: max(0, f.in.Size()), Nlink: 1}, 0
}
func (f *inputFile) Read(p []byte) (int, expsys.Errno) {
	if f.in == nil {
		return 0, expsys.EISDIR
	}
	n, err := f.in.Read(p)
	if err != nil && err != io.EOF {
		f.owner.err = err
		return n, expsys.EIO
	}
	return n, 0
}
func (f *inputFile) Seek(off int64, whence int) (int64, expsys.Errno) {
	if f.in == nil {
		return 0, expsys.EISDIR
	}
	n, err := f.in.Seek(off, whence)
	// Capability probes may legitimately fail; a failed seek alone is not a
	// media error. FFmpeg decides whether it can continue sequentially.
	if err != nil {
		return 0, expsys.ENOSYS
	}
	return n, 0
}
