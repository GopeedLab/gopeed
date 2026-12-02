package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/gruf/go-ffmpreg/wasm"
)

func TestMediaArguments(t *testing.T) {
	cases := []struct {
		opts   MediaOptions
		want   string
		reject bool
	}{
		{MediaOptions{Format: "mp4", WithSubtitle: true}, "-f srt -i /inputs/subtitle", false},
		{MediaOptions{Format: "mkv", WithSubtitle: true}, "-c:s copy -fflags +bitexact -live 1 -f matroska", false},
		{MediaOptions{Format: "webm", WithSubtitle: true}, "", true},
		{MediaOptions{Format: "mp3"}, "", true},
		{MediaOptions{Args: []string{"-i", "/etc/passwd"}}, "", true},
		{MediaOptions{WithSubtitle: true, Args: []string{"-c:a", "aac"}}, "", true},
		{MediaOptions{Format: "mp4", Args: []string{"-movflags", "faststart"}}, "", true},
		{MediaOptions{Format: "mp4", Args: []string{"-movflags", "global_sidx"}}, "", true},
		{MediaOptions{Format: "mp4", Args: []string{"-movflags", "frag_keyframe"}}, "-movflags frag_keyframe+frag_keyframe+empty_moov+default_base_moof", false},
	}
	for _, tc := range cases {
		args, err := ArgumentsFor(tc.opts)
		if tc.reject {
			if err == nil {
				t.Fatalf("accepted %+v", tc.opts)
			}
			continue
		}
		if err != nil || !strings.Contains(strings.Join(args, " "), tc.want) {
			t.Fatalf("%+v: %v %v", tc.opts, args, err)
		}
	}
}

func TestMediaProcessing(t *testing.T) {
	initialize()
	if shared.err != nil {
		t.Fatal(shared.err)
	}
	for _, tc := range []struct {
		name   string
		opts   MediaOptions
		codecs []string
		webm   bool
	}{
		{"mp4-subtitle", MediaOptions{WithSubtitle: true, Format: "mp4"}, []string{"h264", "aac", "mov_text"}, false},
		{"mkv-subtitle", MediaOptions{WithSubtitle: true, Format: "mkv"}, []string{"h264", "aac", "subrip"}, false},
		{"mkv", MediaOptions{Format: "mkv"}, []string{"h264", "aac"}, false},
		{"webm", MediaOptions{Format: "webm"}, []string{"vp9", "opus"}, true},
		{"mkv-chapters", MediaOptions{Format: "mkv", Chapters: []Chapter{{StartMS: 0, EndMS: 200, Title: "First #;= chapter"}}}, []string{"h264", "aac"}, false},
		{"mp4-chapters", MediaOptions{Format: "mp4", Chapters: []Chapter{{StartMS: 0, EndMS: 100, Title: "First #;= chapter"}, {StartMS: 100, EndMS: 342, Title: "Second"}}}, []string{"h264", "aac", "mov_text"}, false},
		{"mkv-chapters-and-subtitle", MediaOptions{Format: "mkv", WithSubtitle: true, Chapters: []Chapter{{StartMS: 0, EndMS: 200, Title: "Opening"}}}, []string{"h264", "aac", "subrip"}, false},
		{"mp4-chapters-and-subtitle", MediaOptions{Format: "mp4", WithSubtitle: true, Chapters: []Chapter{{StartMS: 0, EndMS: 200, Title: "Opening"}}}, []string{"h264", "aac", "mov_text", "mov_text"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			var inputs [3]Input
			for i, name := range []string{"video.mp4", "audio.mp4", "subtitle.srt"} {
				if i == 2 && !tc.opts.WithSubtitle {
					continue
				}
				data := []byte("1\n00:00:00,000 --> 00:00:00,200\nhello\n\n")
				if i != 2 {
					var err error
					if tc.webm {
						name = strings.Replace(name, ".mp4", ".webm", 1)
					}
					data, err = os.ReadFile(filepath.Join("..", "testdata", "ffmpeg", name))
					if err != nil {
						t.Fatal(err)
					}
				}
				s, err := NewDiskInput(ctx, t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				if _, err = s.Write(data); err != nil {
					t.Fatal(err)
				}
				s.End(nil)
				inputs[i] = s
			}
			release, err := Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			var out, probe, logs bytes.Buffer
			if err = RunMediaAcquired(ctx, inputs, &out, tc.opts); err != nil {
				t.Fatal(err)
			}
			rc, err := wasm.Run(ctx, shared.runtime, shared.module, wasm.Args{Name: "ffprobe",
				Args:  []string{"-v", "error", "-show_entries", "stream=codec_name,codec_type:chapter=start_time,end_time:chapter_tags=title", "-show_chapters", "-of", "json", "pipe:0"},
				Stdin: bytes.NewReader(out.Bytes()), Stdout: &probe, Stderr: &logs})
			if err != nil || rc != 0 {
				t.Fatalf("probe: %d %v %s", rc, err, logs.String())
			}
			var result struct {
				Streams []struct {
					CodecName string `json:"codec_name"`
					CodecType string `json:"codec_type"`
				} `json:"streams"`
				Chapters []struct {
					Start string            `json:"start_time"`
					End   string            `json:"end_time"`
					Tags  map[string]string `json:"tags"`
				} `json:"chapters"`
			}
			if err := json.Unmarshal(probe.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			var codecs []string
			for _, stream := range result.Streams {
				if stream.CodecType != "data" {
					codecs = append(codecs, stream.CodecName)
				}
			}
			if len(result.Chapters) != len(tc.opts.Chapters) {
				t.Fatalf("unexpected chapters: %s", probe.String())
			}
			for i, chapter := range tc.opts.Chapters {
				got := result.Chapters[i]
				if got.Tags["title"] != chapter.Title || got.Start != fmt.Sprintf("%.6f", float64(chapter.StartMS)/1000) {
					t.Fatalf("unexpected chapter metadata: %s", probe.String())
				}
				// Fragmented MP4 derives the final chapter end from the actual media
				// duration; interior boundaries and Matroska end times are exact.
				if (tc.opts.Format != "mp4" || i < len(tc.opts.Chapters)-1) && got.End != fmt.Sprintf("%.6f", float64(chapter.EndMS)/1000) {
					t.Fatalf("unexpected chapter end: %s", probe.String())
				}
			}
			if len(codecs) != len(tc.codecs) {
				t.Fatalf("unexpected streams: %s", probe.String())
			}
			for i, want := range tc.codecs {
				if codecs[i] != want {
					t.Fatalf("unexpected streams: %s", probe.String())
				}
			}
		})
	}
}

func TestChapterValidation(t *testing.T) {
	if data, err := chapterMetadata(nil); err != nil || data != nil {
		t.Fatalf("empty chapters should produce no metadata: %q %v", data, err)
	}
	if err := (&chapterInput{}).Close(); err != nil {
		t.Fatalf("chapter input close should be a no-op: %v", err)
	}
	if _, err := chapterMetadata(make([]Chapter, 513)); err == nil {
		t.Fatal("accepted more than 512 chapters")
	}
	large := make([]Chapter, 100)
	for i := range large {
		large[i] = Chapter{StartMS: int64(i * 2), EndMS: int64(i*2 + 1), Title: strings.Repeat("x", 4096)}
	}
	if _, err := chapterMetadata(large); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("expected metadata size limit, got %v", err)
	}
	if _, err := chapterMetadata([]Chapter{{StartMS: 0, EndMS: 100, Title: "line\n=;#\\"}}); err != nil {
		t.Fatalf("valid escaped chapter title: %v", err)
	}
	for _, chapters := range [][]Chapter{
		{{StartMS: -1, EndMS: 100}},
		{{StartMS: 10, EndMS: 10}},
		{{StartMS: 0, EndMS: 100}, {StartMS: 90, EndMS: 200}},
		{{StartMS: 0, EndMS: 100, Title: strings.Repeat("x", 4097)}},
	} {
		if _, err := ArgumentsFor(MediaOptions{Chapters: chapters}); err == nil {
			t.Fatal("accepted invalid chapters")
		}
	}
	if _, err := ArgumentsFor(MediaOptions{Format: "webm", Chapters: []Chapter{{StartMS: 0, EndMS: 100}}}); err == nil {
		t.Fatal("accepted unsupported chapter container")
	}
}

func TestConvertArguments(t *testing.T) {
	cases := []struct {
		name   string
		opts   ConvertOptions
		want   string
		reject bool
	}{
		{"mp3", ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}, "-map 0:a:0 -c:a libmp3lame -q:a 2 -write_xing 0 -f mp3", false},
		{"m4a-copy", ConvertOptions{Format: "m4a", Audio: &ConvertTrack{Codec: "copy"}}, "-map 0:a:0 -c:a copy -movflags +frag_keyframe+empty_moov+default_base_moof -f mp4", false},
		{"m4a-aac", ConvertOptions{Format: "m4a", Audio: &ConvertTrack{Codec: "aac"}}, "-c:a aac", false},
		{"webm-audio", ConvertOptions{Format: "webm", Audio: &ConvertTrack{Codec: "opus"}}, "-c:a libopus", false},
		{"mp4-video-transcode", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "aac"}}, "-c:v libx264", false},
		{"mp4-video-only", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "copy"}}, "-map 0:v:0 -c:v copy", false},
		{"mkv", ConvertOptions{Format: "mkv", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "opus"}}, "-f matroska", false},
		{"matroska", ConvertOptions{Format: "matroska", Video: &ConvertTrack{Codec: "copy"}, Audio: &ConvertTrack{Codec: "copy"}}, "-f matroska", false},
		{"no-tracks", ConvertOptions{Format: "mp4"}, "", true},
		{"missing-codec", ConvertOptions{Format: "mp4", Audio: &ConvertTrack{}}, "", true},
		{"unsupported-video-codec", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "mpeg4"}}, "", true},
		{"mp3-with-video", ConvertOptions{Format: "mp3", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "mp3"}}, "", true},
		{"m4a-with-video", ConvertOptions{Format: "m4a", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "aac"}}, "", true},
		{"mp4-vp9", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "vp9"}}, "", true},
		{"mp4-audio-opus", ConvertOptions{Format: "mp4", Audio: &ConvertTrack{Codec: "opus"}}, "", true},
		{"webm-h264", ConvertOptions{Format: "webm", Video: &ConvertTrack{Codec: "h264"}}, "", true},
		{"webm-audio-aac", ConvertOptions{Format: "webm", Audio: &ConvertTrack{Codec: "aac"}}, "", true},
		{"empty-format", ConvertOptions{Format: "", Audio: &ConvertTrack{Codec: "copy"}}, "", true},
		{"unknown-format", ConvertOptions{Format: "avi", Audio: &ConvertTrack{Codec: "copy"}}, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, err := ConvertArguments(tc.opts)
			if tc.reject {
				if err == nil {
					t.Fatalf("accepted invalid conversion: %+v (%v)", tc.opts, args)
				}
				return
			}
			if err != nil || !strings.Contains(strings.Join(args, " "), tc.want) {
				t.Fatalf("args=%v err=%v want=%q", args, err, tc.want)
			}
			for _, arg := range args {
				if strings.HasPrefix(arg, "/") && arg != "/inputs/input" && arg != "pipe:1" {
					t.Fatalf("caller-controlled path escaped the host-owned I/O contract: %q", arg)
				}
			}
		})
	}
}

func TestConvertProcessing(t *testing.T) {
	initialize()
	if shared.err != nil {
		t.Fatal(shared.err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	video, err := os.ReadFile(filepath.Join("..", "testdata", "ffmpeg", "video.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	audio, err := os.ReadFile(filepath.Join("..", "testdata", "ffmpeg", "audio.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	videoInput, err := NewDiskInput(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer videoInput.Close()
	_, _ = videoInput.Write(video)
	videoInput.End(nil)
	audioInput, err := NewDiskInput(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer audioInput.Close()
	_, _ = audioInput.Write(audio)
	audioInput.End(nil)
	var combined bytes.Buffer
	if err := RunMediaAcquired(ctx, [3]Input{videoInput, audioInput}, &combined, MediaOptions{Format: "mp4"}); err != nil {
		t.Fatalf("prepare source: %v", err)
	}

	for _, tc := range []struct {
		name string
		opts ConvertOptions
		want []string
	}{
		{"mp3", ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}, []string{"mp3"}},
		{"m4a-copy", ConvertOptions{Format: "m4a", Audio: &ConvertTrack{Codec: "copy"}}, []string{"aac"}},
		{"m4a-encode", ConvertOptions{Format: "m4a", Audio: &ConvertTrack{Codec: "aac"}}, []string{"aac"}},
		{"webm-audio", ConvertOptions{Format: "webm", Audio: &ConvertTrack{Codec: "opus"}}, []string{"opus"}},
		{"webm-vp9-opus", ConvertOptions{Format: "webm", Video: &ConvertTrack{Codec: "vp9"}, Audio: &ConvertTrack{Codec: "opus"}}, []string{"vp9", "opus"}},
		{"mp4-h264-aac", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "aac"}}, []string{"h264", "aac"}},
		{"mp4-copy-video", ConvertOptions{Format: "mp4", Video: &ConvertTrack{Codec: "copy"}}, []string{"h264"}},
		{"matroska", ConvertOptions{Format: "mkv", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "opus"}}, []string{"h264", "opus"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, err := NewDiskInput(ctx, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer input.Close()
			if _, err = input.Write(combined.Bytes()); err != nil {
				t.Fatal(err)
			}
			input.End(nil)
			var out, probe, logs bytes.Buffer
			if err = RunConvertAcquired(ctx, input, &out, tc.opts); err != nil {
				t.Fatal(err)
			}
			rc, err := wasm.Run(ctx, shared.runtime, shared.module, wasm.Args{
				Name: "ffprobe", Args: []string{"-v", "error", "-show_entries", "stream=codec_name,codec_type", "-of", "json", "pipe:0"},
				Stdin: bytes.NewReader(out.Bytes()), Stdout: &probe, Stderr: &logs,
			})
			if err != nil || rc != 0 {
				t.Fatalf("probe: rc=%d err=%v logs=%s", rc, err, logs.String())
			}
			var result struct {
				Streams []struct {
					CodecName string `json:"codec_name"`
					CodecType string `json:"codec_type"`
				} `json:"streams"`
			}
			if err := json.Unmarshal(probe.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Streams) != len(tc.want) {
				t.Fatalf("unexpected stream count: %s", probe.String())
			}
			for i, want := range tc.want {
				if result.Streams[i].CodecName != want {
					t.Fatalf("unexpected codecs: %s", probe.String())
				}
			}
		})
	}

	t.Run("webm-to-mp4", func(t *testing.T) {
		webmInput, err := NewDiskInput(ctx, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer webmInput.Close()
		if _, err = webmInput.Write(combined.Bytes()); err != nil {
			t.Fatal(err)
		}
		webmInput.End(nil)
		var webm bytes.Buffer
		if err = RunConvertAcquired(ctx, webmInput, &webm, ConvertOptions{
			Format: "webm", Video: &ConvertTrack{Codec: "vp9"}, Audio: &ConvertTrack{Codec: "opus"},
		}); err != nil {
			t.Fatal(err)
		}

		mp4Input, err := NewDiskInput(ctx, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer mp4Input.Close()
		if _, err = mp4Input.Write(webm.Bytes()); err != nil {
			t.Fatal(err)
		}
		mp4Input.End(nil)
		var mp4, probe, logs bytes.Buffer
		if err = RunConvertAcquired(ctx, mp4Input, &mp4, ConvertOptions{
			Format: "mp4", Video: &ConvertTrack{Codec: "h264"}, Audio: &ConvertTrack{Codec: "aac"},
		}); err != nil {
			t.Fatal(err)
		}
		rc, err := wasm.Run(ctx, shared.runtime, shared.module, wasm.Args{
			Name: "ffprobe", Args: []string{"-v", "error", "-show_entries", "stream=codec_name", "-of", "json", "pipe:0"},
			Stdin: bytes.NewReader(mp4.Bytes()), Stdout: &probe, Stderr: &logs,
		})
		if err != nil || rc != 0 {
			t.Fatalf("probe: rc=%d err=%v logs=%s", rc, err, logs.String())
		}
		var result struct {
			Streams []struct {
				CodecName string `json:"codec_name"`
			} `json:"streams"`
		}
		if err := json.Unmarshal(probe.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Streams) != 2 || result.Streams[0].CodecName != "h264" || result.Streams[1].CodecName != "aac" {
			t.Fatalf("WebM-to-MP4 transcode produced unexpected streams: %s", probe.String())
		}
	})
}

func TestRunConvertSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "ffmpeg", "audio.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	input, err := NewDiskInput(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if _, err := input.Write(data); err != nil {
		t.Fatal(err)
	}
	input.End(nil)
	var output bytes.Buffer
	if err := RunConvert(ctx, input, &output, ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}); err != nil {
		t.Fatal(err)
	}
	if output.Len() == 0 {
		t.Fatal("RunConvert returned an empty output")
	}
}

func TestRunConvertAcquiredValidation(t *testing.T) {
	if err := RunConvertAcquired(context.Background(), nil, io.Discard, ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}); err == nil || !strings.Contains(err.Error(), "missing conversion input") {
		t.Fatalf("expected missing conversion input error, got %v", err)
	}
	input, err := NewDiskInput(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	if err := RunConvertAcquired(context.Background(), input, io.Discard, ConvertOptions{Format: "avi", Audio: &ConvertTrack{Codec: "copy"}}); err == nil || !strings.Contains(err.Error(), "unsupported conversion output format") {
		t.Fatalf("expected unsupported format error, got %v", err)
	}
}

func TestConvertValidationAndCancellation(t *testing.T) {
	input, err := NewDiskInput(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RunConvert(ctx, input, io.Discard, ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation while acquiring slot, got %v", err)
	}
	if err := RunConvert(context.Background(), nil, io.Discard, ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}}); err == nil || !strings.Contains(err.Error(), "missing conversion input") {
		t.Fatalf("expected missing input error, got %v", err)
	}
	if err := RunConvert(context.Background(), input, io.Discard, ConvertOptions{Format: "avi", Audio: &ConvertTrack{Codec: "copy"}}); err == nil || !strings.Contains(err.Error(), "unsupported conversion output format") {
		t.Fatalf("expected invalid conversion error, got %v", err)
	}
}

func TestRunConvertCancellationWhileWaitingForWASMSlot(t *testing.T) {
	first, err := Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	input, err := NewDiskInput(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() {
		finished <- RunConvert(ctx, input, io.Discard, ConvertOptions{Format: "mp3", Audio: &ConvertTrack{Codec: "mp3"}})
	}()
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("conversion did not stop while waiting for a WASM slot")
	}
}

func TestRunMediaAcquiredRejectsMissingInputs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := RunMediaAcquired(ctx, [3]Input{}, io.Discard, MediaOptions{Format: "mp4"}); err == nil || !strings.Contains(err.Error(), "missing video input") {
		t.Fatalf("expected missing video input error, got %v", err)
	}
	if err := RunMediaAcquired(ctx, [3]Input{}, io.Discard, MediaOptions{Format: "mp4", Args: []string{"-i", "/etc/passwd"}}); err == nil || !strings.Contains(err.Error(), "unsupported output option") {
		t.Fatalf("expected invalid media options error, got %v", err)
	}
	if err := Run(ctx, nil, nil, io.Discard, "mp4", []string{"-i", "/etc/passwd"}); err == nil || !strings.Contains(err.Error(), "unsupported output option") {
		t.Fatalf("expected invalid Run arguments error, got %v", err)
	}
}
