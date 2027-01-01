package printer

import (
	"bytes"
	"encoding/json"
	"errors"
	"iter"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
)

type decodedLine struct {
	Event      string          `json:"event"`
	TaskID     string          `json:"taskId"`
	Name       string          `json:"name"`
	TaskCount  int             `json:"taskCount"`
	State      string          `json:"state"`
	Downloaded int64           `json:"downloaded"`
	Total      int64           `json:"total"`
	Speed      int64           `json:"speed"`
	EtaSeconds *int64          `json:"etaSeconds"`
	Value      json.RawMessage `json:"value"`
}

func eventSeq(events ...result.Event) iter.Seq[result.Event] {
	return func(yield func(result.Event) bool) {
		for _, event := range events {
			if !yield(event) {
				return
			}
		}
	}
}

func decodeLines(t *testing.T, out string) []decodedLine {
	t.Helper()
	if out == "" {
		t.Fatal("empty output")
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("output is not newline terminated: %q", out)
	}
	var lines []decodedLine
	for _, raw := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		var line decodedLine
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("invalid JSON line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

func TestJSONLStreamsLifecycleAndFinalResult(t *testing.T) {
	var stdout, stderr bytes.Buffer
	p := jsonlPrinter(Options{Stdout: &stdout, Stderr: &stderr})
	err := p.Print(eventSeq(
		result.Progress{TaskID: "task-1", Name: "file.bin", TaskCount: 1, State: result.Running, Total: 100},
		result.Progress{TaskID: "task-1", Name: "file.bin", TaskCount: 1, State: result.Running, Downloaded: 25, Total: 100, Speed: 25},
		result.Progress{TaskID: "task-1", Name: "file.bin", TaskCount: 1, State: result.Completed, Downloaded: 100, Total: 100},
		result.Final{Value: result.Download{Status: "completed", Files: []result.File{{RelativePath: "file.bin", Path: "/tmp/file.bin", Size: 100}}}},
	))
	if err != nil {
		t.Fatal(err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}

	lines := decodeLines(t, stdout.String())
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(lines))
	}
	wantEvents := []string{"started", "progress", "completed", "result"}
	for i, want := range wantEvents {
		if lines[i].Event != want {
			t.Fatalf("line %d event = %q, want %q", i, lines[i].Event, want)
		}
	}

	if lines[0].TaskID != "task-1" || lines[0].Name != "file.bin" || lines[0].TaskCount != 1 || lines[0].State != "running" ||
		lines[0].Downloaded != 0 || lines[0].Total != 100 || lines[0].Speed != 0 || lines[0].EtaSeconds != nil {
		t.Fatalf("started line = %+v", lines[0])
	}
	if lines[1].Downloaded != 25 || lines[1].Total != 100 || lines[1].Speed != 25 ||
		lines[1].EtaSeconds == nil || *lines[1].EtaSeconds != 3 {
		t.Fatalf("progress line = %+v", lines[1])
	}
	if lines[2].State != "completed" || lines[2].Downloaded != 100 || lines[2].Total != 100 || lines[2].EtaSeconds != nil {
		t.Fatalf("completed line = %+v", lines[2])
	}

	var receipt result.Download
	if err := json.Unmarshal(lines[3].Value, &receipt); err != nil {
		t.Fatalf("result value: %v", err)
	}
	if receipt.Status != "completed" || len(receipt.Files) != 1 ||
		receipt.Files[0].Path != "/tmp/file.bin" || receipt.Files[0].RelativePath != "file.bin" || receipt.Files[0].Size != 100 {
		t.Fatalf("receipt = %+v", receipt)
	}
}

func TestJSONLTracksTasksAndRoundsETA(t *testing.T) {
	var stdout bytes.Buffer
	p := jsonlPrinter(Options{Stdout: &stdout})
	err := p.Print(eventSeq(
		result.Progress{TaskID: "a", Name: "a.bin", TaskCount: 2, State: result.Running, Total: 10, Speed: 3},
		result.Progress{TaskID: "b", Name: "b.bin", TaskCount: 2, State: result.Running},
		result.Progress{TaskID: "a", Name: "a.bin", TaskCount: 2, State: result.Running, Downloaded: 9, Total: 10, Speed: 3},
		result.Progress{TaskID: "b", Name: "b.bin", TaskCount: 2, State: result.Running, Downloaded: 5, Total: 10, Speed: 5},
		result.Progress{TaskID: "a", Name: "a.bin", TaskCount: 2, State: result.Completed, Downloaded: 10, Total: 10, Speed: 0},
		result.Progress{TaskID: "b", Name: "b.bin", TaskCount: 2, State: result.Failed, Downloaded: 5, Total: 10, Speed: 0},
		result.Final{Value: result.Failure{Status: "failed", Error: "boom"}},
	))
	if err != nil {
		t.Fatal(err)
	}

	lines := decodeLines(t, stdout.String())
	wantEvents := []string{"started", "started", "progress", "progress", "completed", "failed", "result"}
	if len(lines) != len(wantEvents) {
		t.Fatalf("got %d lines, want %d", len(lines), len(wantEvents))
	}
	for i, want := range wantEvents {
		if lines[i].Event != want {
			t.Fatalf("line %d event = %q, want %q", i, lines[i].Event, want)
		}
	}
	if lines[0].EtaSeconds == nil || *lines[0].EtaSeconds != 4 {
		t.Fatalf("started ETA = %v, want 4", lines[0].EtaSeconds)
	}
	if lines[1].EtaSeconds != nil {
		t.Fatalf("unknown total ETA = %v, want omitted", *lines[1].EtaSeconds)
	}
	if lines[2].EtaSeconds == nil || *lines[2].EtaSeconds != 1 {
		t.Fatalf("progress ETA = %v, want 1", lines[2].EtaSeconds)
	}
	if lines[3].EtaSeconds == nil || *lines[3].EtaSeconds != 1 || lines[3].TaskID != "b" {
		t.Fatalf("second task progress = %+v", lines[3])
	}
	if lines[4].TaskID != "a" || lines[5].TaskID != "b" {
		t.Fatalf("task ids = %q, %q", lines[4].TaskID, lines[5].TaskID)
	}
	var failure result.Failure
	if err := json.Unmarshal(lines[6].Value, &failure); err != nil || failure.Status != "failed" || failure.Error != "boom" {
		t.Fatalf("failure result = %+v, %v", failure, err)
	}
}

func TestJSONLUnmarshalableResultFallsBackToFailure(t *testing.T) {
	var stdout bytes.Buffer
	p := jsonlPrinter(Options{Stdout: &stdout})
	err := p.Print(eventSeq(result.Final{Value: make(chan int)}))
	if err == nil {
		t.Fatal("expected a marshal error")
	}
	lines := decodeLines(t, stdout.String())
	if len(lines) != 1 || lines[0].Event != "result" {
		t.Fatalf("lines = %+v", lines)
	}
	var failure result.Failure
	if err := json.Unmarshal(lines[0].Value, &failure); err != nil {
		t.Fatalf("fallback value: %v", err)
	}
	if failure.Status != "failed" || failure.Error == "" {
		t.Fatalf("fallback failure = %+v", failure)
	}
}

func TestJSONLVerboseKeepsStdoutMachineReadable(t *testing.T) {
	var stdout, stderr bytes.Buffer
	p := jsonlPrinter(Options{Stdout: &stdout, Stderr: &stderr, Verbose: true})
	err := p.Print(eventSeq(
		result.Progress{TaskID: "t", Name: "t.bin", TaskCount: 1, State: result.Running, Downloaded: 50, Total: 100, Speed: 10},
		result.Progress{TaskID: "t", Name: "t.bin", TaskCount: 1, State: result.Completed, Downloaded: 100, Total: 100},
		result.Final{Value: result.Download{Status: "completed"}},
	))
	if err != nil {
		t.Fatal(err)
	}
	if lines := decodeLines(t, stdout.String()); len(lines) != 3 {
		t.Fatalf("stdout lines = %d, want 3", len(lines))
	}
	if !strings.Contains(stderr.String(), "downloading... [■■■■■■■■■■□□□□□□□□□□] 50.0%") {
		t.Fatalf("stderr progress = %q", stderr.String())
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestJSONLPropagatesWriteErrors(t *testing.T) {
	want := errors.New("closed pipe")
	p := jsonlPrinter(Options{Stdout: failingWriter{err: want}})
	err := p.Print(eventSeq(
		result.Progress{TaskID: "t", Name: "t.bin", TaskCount: 1, State: result.Running},
		result.Final{Value: result.Download{Status: "completed"}},
	))
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}
