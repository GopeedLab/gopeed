package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
		{MediaOptions{Format: "mp3", AudioOnly: true}, "-map 0:a:0 -vn -c copy -c:a libmp3lame", false},
		{MediaOptions{Format: "mp4", AudioOnly: true}, "-i /inputs/audio -map 0:a:0", false},
		{MediaOptions{Format: "mp4", WithSubtitle: true}, "-f srt -i /inputs/subtitle", false},
		{MediaOptions{Format: "mkv", WithSubtitle: true}, "-c:s copy -fflags +bitexact -live 1 -f matroska", false},
		{MediaOptions{Format: "webm", WithSubtitle: true}, "", true},
		{MediaOptions{Format: "mp3"}, "", true},
		{MediaOptions{AudioOnly: true, WithSubtitle: true}, "", true},
		{MediaOptions{AudioOnly: true, Args: []string{"-i", "/etc/passwd"}}, "", true},
		{MediaOptions{WithSubtitle: true, Args: []string{"-c:a", "aac"}}, "", true},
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
		if tc.opts.AudioOnly && strings.Contains(strings.Join(args, " "), "/inputs/video") {
			t.Fatal("audio conversion requires a video input")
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
		{"audio-mp3", MediaOptions{AudioOnly: true, Format: "mp3"}, []string{"mp3"}, false},
		{"audio-copy", MediaOptions{AudioOnly: true, Format: "mp4"}, []string{"aac"}, false},
		{"mp4-subtitle", MediaOptions{WithSubtitle: true, Format: "mp4"}, []string{"h264", "aac", "mov_text"}, false},
		{"mkv-subtitle", MediaOptions{WithSubtitle: true, Format: "mkv"}, []string{"h264", "aac", "subrip"}, false},
		{"mkv", MediaOptions{Format: "mkv"}, []string{"h264", "aac"}, false},
		{"webm", MediaOptions{Format: "webm"}, []string{"vp9", "opus"}, true},
		{"webm-audio", MediaOptions{AudioOnly: true, Format: "webm"}, []string{"opus"}, true},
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
				if (i == 0 && tc.opts.AudioOnly) || (i == 2 && !tc.opts.WithSubtitle) {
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
