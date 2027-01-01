package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/printer"
	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
	"github.com/GopeedLab/gopeed/pkg/download"
)

type testJSONLLine struct {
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

func decodeTestJSONLines(t *testing.T, out string) []testJSONLLine {
	t.Helper()
	if out == "" || !strings.HasSuffix(out, "\n") {
		t.Fatalf("output is not newline terminated: %q", out)
	}
	var lines []testJSONLLine
	for _, raw := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		var line testJSONLLine
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("invalid JSON line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

func TestJSONLDownloadStreamsProgress(t *testing.T) {
	const half = 64 * 1024
	resume := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, half)
		w.Header().Set("Content-Length", fmt.Sprint(2*half))
		_, _ = w.Write(chunk)
		w.(http.Flusher).Flush()
		select {
		case <-resume:
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Second):
			t.Error("jsonl printer did not stream the halfway event during transfer")
		}
		_, _ = w.Write(chunk)
	}))
	defer server.Close()

	printers := printer.Builtins()
	open := printers["jsonl"]
	var out bytes.Buffer
	printers["jsonl"] = func(opts printer.Options) printer.Printer {
		p := open(opts)
		printEvents := p.Print
		p.Print = func(events iter.Seq[result.Event]) error {
			return printEvents(func(yield func(result.Event) bool) {
				for event := range events {
					if !yield(event) {
						return
					}
					update, ok := event.(result.Progress)
					if !ok || update.State != result.Running || update.Downloaded != half {
						continue
					}
					lines := decodeTestJSONLines(t, out.String())
					last := lines[len(lines)-1]
					if last.Event != "progress" || last.Downloaded != half || last.Total != 2*half {
						t.Errorf("halfway line = %+v", last)
					}
					once.Do(func() { close(resume) })
				}
			})
		}
		return p
	}

	dir := t.TempDir()
	code := runCLI([]string{"-D", dir, "--format", "jsonl", server.URL + "/slow.bin"}, &out, io.Discard, printers)
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q", code, out.String())
	}

	lines := decodeTestJSONLines(t, out.String())
	if len(lines) < 4 {
		t.Fatalf("got %d lines, want at least 4", len(lines))
	}
	if lines[0].Event != "started" || lines[0].TaskID == "" || lines[0].Name != server.URL+"/slow.bin" ||
		lines[0].TaskCount != 1 || lines[0].State != "running" {
		t.Fatalf("started line = %+v", lines[0])
	}
	var sawProgress, sawCompleted bool
	for _, line := range lines[:len(lines)-1] {
		if line.Event == "progress" && line.Downloaded == half && line.Total == 2*half {
			sawProgress = true
		}
		if line.Event == "completed" && line.State == "completed" && line.Downloaded == 2*half && line.Total == 2*half {
			sawCompleted = true
		}
	}
	if !sawProgress || !sawCompleted {
		t.Fatalf("missing lifecycle events: progress=%t completed=%t lines=%+v", sawProgress, sawCompleted, lines)
	}

	last := lines[len(lines)-1]
	if last.Event != "result" {
		t.Fatalf("last event = %q, want result", last.Event)
	}
	var receipt result.Download
	if err := json.Unmarshal(last.Value, &receipt); err != nil {
		t.Fatalf("result value: %v", err)
	}
	if receipt.Status != "completed" || len(receipt.Files) != 1 || receipt.Files[0].Size != 2*half {
		t.Fatalf("receipt = %+v", receipt)
	}
}

func TestJSONLResolve(t *testing.T) {
	payload := []byte("jsonl resolve payload")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "demo.txt", time.Time{}, bytes.NewReader(payload))
	}))
	defer server.Close()

	var out bytes.Buffer
	code := runCLI([]string{"resolve", "--format", "jsonl", server.URL + "/demo.txt"}, &out, io.Discard, printer.Builtins())
	if code != 0 {
		t.Fatalf("exit=%d stdout=%q", code, out.String())
	}
	lines := decodeTestJSONLines(t, out.String())
	if len(lines) != 1 || lines[0].Event != "result" {
		t.Fatalf("lines = %+v", lines)
	}
	var rr download.ResolveResult
	if err := json.Unmarshal(lines[0].Value, &rr); err != nil {
		t.Fatalf("result value: %v", err)
	}
	if rr.Res == nil || rr.Res.Size != int64(len(payload)) || len(rr.Res.Files) != 1 || rr.Res.Files[0].Name != "demo.txt" {
		t.Fatalf("resolve result = %+v", rr.Res)
	}
}

func TestJSONLFailedDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "demo.txt", time.Time{}, strings.NewReader("contents"))
	}))
	defer server.Close()

	var out bytes.Buffer
	code := runCLI([]string{"-D", t.TempDir(), "--format", "jsonl", "--checksum", strings.Repeat("0", 32), server.URL + "/demo.txt"}, &out, io.Discard, printer.Builtins())
	if code != 1 {
		t.Fatalf("exit=%d stdout=%q", code, out.String())
	}
	lines := decodeTestJSONLines(t, out.String())
	if len(lines) < 2 || lines[0].Event != "started" || lines[0].State != "running" {
		t.Fatalf("lines = %+v", lines)
	}
	var sawFailed bool
	for _, line := range lines[:len(lines)-1] {
		if line.Event == "failed" && line.State == "failed" {
			sawFailed = true
		}
	}
	if !sawFailed {
		t.Fatalf("missing failed event: %+v", lines)
	}
	last := lines[len(lines)-1]
	if last.Event != "result" {
		t.Fatalf("last event = %q, want result", last.Event)
	}
	var failure result.Failure
	if err := json.Unmarshal(last.Value, &failure); err != nil || failure.Status != "failed" || !strings.Contains(strings.ToLower(failure.Error), "checksum") {
		t.Fatalf("failure result = %+v, %v", failure, err)
	}
}
