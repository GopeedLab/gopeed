package ffmpeg

import (
	"bytes"
	"context"
	"encoding/json"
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
	}{
		{"audio-mp3", MediaOptions{AudioOnly: true, Format: "mp3"}, []string{"mp3"}},
		{"audio-copy", MediaOptions{AudioOnly: true, Format: "mp4"}, []string{"aac"}},
		{"mp4-subtitle", MediaOptions{WithSubtitle: true, Format: "mp4"}, []string{"h264", "aac", "mov_text"}},
		{"mkv-subtitle", MediaOptions{WithSubtitle: true, Format: "mkv"}, []string{"h264", "aac", "subrip"}},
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
				Args:  []string{"-v", "error", "-show_entries", "stream=codec_name", "-of", "json", "pipe:0"},
				Stdin: bytes.NewReader(out.Bytes()), Stdout: &probe, Stderr: &logs})
			if err != nil || rc != 0 {
				t.Fatalf("probe: %d %v %s", rc, err, logs.String())
			}
			var result struct {
				Streams []struct {
					CodecName string `json:"codec_name"`
				} `json:"streams"`
			}
			if err := json.Unmarshal(probe.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Streams) != len(tc.codecs) {
				t.Fatalf("unexpected streams: %s", probe.String())
			}
			for i, want := range tc.codecs {
				if result.Streams[i].CodecName != want {
					t.Fatalf("unexpected streams: %s", probe.String())
				}
			}
		})
	}
}
