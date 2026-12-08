package http

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

// A server that answers a plain GET without Accept-Ranges. The full body is
// sent in two halves so that a test controls when it completes.
type pendingRangeServer struct {
	payload []byte
	// onRange answers every request that has a Range header.
	onRange func(w http.ResponseWriter, r *http.Request)
	finish  chan struct{} // Releases the second half of the full body
	full    atomic.Int32
	ranges  atomic.Int32
}

func (s *pendingRangeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Range") != "" {
		s.ranges.Add(1)
		s.onRange(w, r)
		return
	}
	s.full.Add(1)
	w.Header().Set("Content-Length", fmt.Sprint(len(s.payload)))
	half := len(s.payload) / 2
	w.Write(s.payload[:half])
	w.(http.Flusher).Flush()
	select {
	case <-s.finish:
		w.Write(s.payload[half:])
	case <-r.Context().Done():
	}
}

func waitForCondition(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestPendingRange(t *testing.T) {
	payload := make([]byte, 8*1024*1024)
	for i := range payload {
		payload[i] = byte(i*31 + i/251)
	}
	serve := func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "file.bin", time.Time{}, bytes.NewReader(payload))
	}
	full := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write(payload)
	}

	for _, tc := range []struct {
		name    string
		onRange func(w http.ResponseWriter, r *http.Request)
		// finishFirst completes the full body while the Range request waits.
		finishFirst bool
		wantRange   bool
	}{
		{name: "takeover", onRange: serve, wantRange: true},
		{name: "ignored", onRange: full},
		{name: "refused", onRange: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }},
		{name: "wrong_total", onRange: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Range", "bytes 0-9/10")
			w.WriteHeader(http.StatusPartialContent)
			w.Write(payload[:10])
		}},
		{name: "full_body_finishes_first", finishFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			answer := make(chan struct{})
			var answerOnce sync.Once
			release := func() { answerOnce.Do(func() { close(answer) }) }
			handler := &pendingRangeServer{payload: payload, finish: make(chan struct{})}
			handler.onRange = func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-answer:
				case <-r.Context().Done():
					return
				}
				if tc.onRange != nil {
					tc.onRange(w, r)
				}
			}
			server := httptest.NewServer(handler)
			defer server.Close()
			defer release()

			f := buildFetcher()
			defer f.Close()
			f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file.bin", Extra: &fhttp.OptsExtra{Connections: 4}}
			if err := f.Resolve(&base.Request{URL: server.URL + "/file"}); err != nil {
				t.Fatal(err)
			}
			// Resolve asks nothing more, and reads the response it already has.
			if f.meta.Res.Range || handler.ranges.Load() != 0 {
				t.Fatalf("after Resolve: Res.Range = %v, range requests = %d", f.meta.Res.Range, handler.ranges.Load())
			}
			waitForCondition(t, "the first half", func() bool { return f.prefetchSize.Load() == int64(len(payload)/2) })

			if err := f.Start(); err != nil {
				t.Fatal(err)
			}
			waitForCondition(t, "the range request", func() bool { return handler.ranges.Load() == 1 })
			if tc.finishFirst {
				close(handler.finish)
			} else {
				release()
				if !tc.wantRange {
					close(handler.finish)
				}
			}
			if err := f.Wait(); err != nil {
				t.Fatal(err)
			}

			if f.meta.Res.Range != tc.wantRange {
				t.Fatalf("Res.Range = %v, want %v", f.meta.Res.Range, tc.wantRange)
			}
			if got := handler.full.Load(); got != 1 {
				t.Fatalf("full requests = %d, want 1", got)
			}
			if !tc.wantRange && handler.ranges.Load() != 1 {
				t.Fatalf("range requests = %d, want 1", handler.ranges.Load())
			}
			got, err := os.ReadFile(f.meta.SingleFilepath())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, payload) {
				t.Fatalf("download content mismatch: got %d bytes, want %d", len(got), len(payload))
			}
		})
	}
}

func TestMayConfirmRange(t *testing.T) {
	f := buildFetcher()
	for _, tc := range []struct {
		name, method, acceptRanges, requestRange string
		status                                   int
		length                                   int64
		localSource, want                        bool
	}{
		{name: "undeclared", want: true},
		{name: "local_source", localSource: true},
		{name: "declared_none", acceptRanges: "none"},
		{name: "unknown_length", length: -1},
		{name: "post", method: http.MethodPost},
		{name: "own_range", requestRange: "bytes=0-9"},
		{name: "partial", status: http.StatusPartialContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.method == "" {
				tc.method = http.MethodGet
			}
			if tc.status == 0 {
				tc.status = http.StatusOK
			}
			if tc.length == 0 {
				tc.length = 100
			}
			req := httptest.NewRequest(tc.method, "http://example.com/file", nil)
			if tc.requestRange != "" {
				req.Header.Set("Range", tc.requestRange)
			}
			resp := &http.Response{StatusCode: tc.status, ContentLength: tc.length, Header: http.Header{}, Request: req}
			if tc.acceptRanges != "" {
				resp.Header.Set("Accept-Ranges", tc.acceptRanges)
			}
			f.ctl.LocalSource = func(string) bool { return tc.localSource }
			if got := f.mayConfirmRange(resp); got != tc.want {
				t.Fatalf("mayConfirmRange = %v, want %v", got, tc.want)
			}
		})
	}
}

// Pausing before Range support is known restarts the download from the start.
func TestPendingRangePause(t *testing.T) {
	payload := make([]byte, 1024*1024)
	for i := range payload {
		payload[i] = byte(i*31 + i/251)
	}
	handler := &pendingRangeServer{payload: payload, finish: make(chan struct{})}
	handler.onRange = func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	server := httptest.NewServer(handler)
	defer server.Close()

	f := buildFetcher()
	defer f.Close()
	f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file.bin", Extra: &fhttp.OptsExtra{Connections: 4}}
	if err := f.Resolve(&base.Request{URL: server.URL + "/file"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, "the range request", func() bool { return handler.ranges.Load() == 1 })
	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	close(handler.finish)
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	if err := f.Wait(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(f.meta.SingleFilepath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("download content mismatch: got %d bytes, want %d", len(got), len(payload))
	}
}

// The full response breaks and the Range request is refused: the download asks
// for the whole resource again.
func TestPendingRangeBodyCut(t *testing.T) {
	payload := testPayload(256 * 1024)
	var full atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if full.Add(1) == 1 {
			cutResponse(t, w, fmt.Sprintf("Content-Length: %d\r\n", len(payload)), payload[:100*1024])
			return
		}
		w.Write(payload)
	}))
	defer server.Close()

	dir := t.TempDir()
	f := newRetryFetcher(t, fastRetryUnit, 2)
	f.Meta().Opts = &base.Options{Path: dir, Name: "cut.data", Extra: &fhttp.OptsExtra{Connections: 4}}
	if err := f.Resolve(&base.Request{URL: server.URL + "/cut.data"}); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitDownload(t, f, filepath.Join(dir, "cut.data"), payload)
}

// startPendingRange starts a download whose full body and Range answer are both
// released by the test.
func startPendingRange(t *testing.T, payload []byte) (f *Fetcher, first, rest, refuse chan struct{}) {
	t.Helper()
	first, rest, refuse = make(chan struct{}), make(chan struct{}), make(chan struct{})
	var ranges atomic.Int32
	wait := func(r *http.Request, ch chan struct{}) bool {
		select {
		case <-ch:
			return true
		case <-r.Context().Done():
			return false
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			ranges.Add(1)
			if wait(r, refuse) {
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.(http.Flusher).Flush()
		if !wait(r, first) {
			return
		}
		w.Write(payload[:len(payload)/2])
		w.(http.Flusher).Flush()
		if wait(r, rest) {
			w.Write(payload[len(payload)/2:])
		}
	}))
	t.Cleanup(server.Close)

	f = buildFetcher()
	t.Cleanup(func() { f.Close() })
	f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file.bin"}
	if err := f.Resolve(&base.Request{URL: server.URL + "/file"}); err != nil {
		t.Fatal(err)
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, "the range request", func() bool { return ranges.Load() == 1 })
	return f, first, rest, refuse
}

func assertDownloaded(t *testing.T, f *Fetcher, payload []byte) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the download did not finish")
	}
	got, err := os.ReadFile(filepath.Join(f.Meta().Opts.Path, "file.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded %d bytes that differ from the payload", len(got))
	}
}

func TestPendingRangeProgress(t *testing.T) {
	payload := bytes.Repeat([]byte("gopeed"), 32*1024)
	half := int64(len(payload) / 2)
	for _, refused := range []bool{false, true} {
		t.Run(fmt.Sprintf("refused=%t", refused), func(t *testing.T) {
			f, first, rest, refuse := startPendingRange(t, payload)
			if refused {
				// The handover now waits for the next bytes of the full body.
				close(refuse)
				waitForCondition(t, "the handover", f.prefetchHandover.Load)
			}
			close(first)
			waitForCondition(t, "progress on the full body", func() bool { return f.Progress()[0] == half })
			close(rest)
			assertDownloaded(t, f, payload)
		})
	}
}

// The full body ends just as the refused Range request hands it over.
func TestPendingRangeHandoverAtEOF(t *testing.T) {
	payload := bytes.Repeat([]byte("gopeed"), 32*1024)
	f, first, rest, refuse := startPendingRange(t, payload)

	// Holding the lock keeps the prefetch between its EOF and its exit.
	f.resolveRespLock.Lock()
	unlock := sync.OnceFunc(f.resolveRespLock.Unlock)
	defer unlock()
	close(first)
	close(rest)
	waitForCondition(t, "the whole body", func() bool { return f.prefetchSize.Load() == int64(len(payload)) })
	// Let the prefetch read the EOF and block on the lock.
	time.Sleep(100 * time.Millisecond)
	close(refuse)
	waitForCondition(t, "the handover", f.prefetchHandover.Load)
	unlock()
	assertDownloaded(t, f, payload)
}
