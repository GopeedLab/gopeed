package http

import (
	"bytes"
	"context"
	"fmt"
	"io"
	gohttp "net/http"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// gatedTargetFile holds the first WriteAt until release is closed, so a test
// can split the writing connection's chunk while its write is in flight.
type gatedTargetFile struct {
	mu      sync.Mutex
	data    []byte
	started chan struct{}
	release chan struct{}
	gate    sync.Once
}

func newGatedTargetFile(size int) *gatedTargetFile {
	return &gatedTargetFile{
		data:    make([]byte, size),
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (w *gatedTargetFile) WriteAt(p []byte, off int64) (int, error) {
	w.gate.Do(func() {
		close(w.started)
		<-w.release
	})
	if off < 0 || off+int64(len(p)) > int64(len(w.data)) {
		return 0, fmt.Errorf("write out of range: offset=%d length=%d size=%d", off, len(p), len(w.data))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	copy(w.data[off:], p)
	return len(p), nil
}

func (w *gatedTargetFile) Truncate(int64) error { return nil }

func (w *gatedTargetFile) Close() error { return nil }

// staticResponseTransport answers the range request of downloadChunkOnce with
// one in-memory response, so a single Read can return the whole test buffer.
type staticResponseTransport struct {
	payload []byte
}

func (t staticResponseTransport) RoundTrip(req *gohttp.Request) (*gohttp.Response, error) {
	total := int64(len(t.payload))
	header := make(gohttp.Header)
	header.Set(base.HttpHeaderAcceptRanges, base.HttpHeaderBytes)
	header.Set(base.HttpHeaderContentRange, fmt.Sprintf("bytes 0-%d/%d", total-1, total))
	header.Set(base.HttpHeaderContentLength, fmt.Sprintf("%d", total))
	return &gohttp.Response{
		StatusCode:    gohttp.StatusPartialContent,
		Status:        "206 Partial Content",
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(t.payload)),
		ContentLength: total,
		Request:       req,
	}, nil
}

// startBlockedRangeWrite starts one downloadChunkOnce that reads the whole
// payload in a single write and blocks inside its first WriteAt.
func startBlockedRangeWrite(t *testing.T, total int, payload []byte) (*Fetcher, *gatedTargetFile, *connection, <-chan error) {
	t.Helper()
	writer := newGatedTargetFile(total)
	f := buildFetcher()
	f.meta.Req = &base.Request{URL: "http://split.test/file"}
	f.meta.Res = &base.Resource{Size: int64(total), Range: true}
	f.file = writer

	conn := &connection{
		ID:    0,
		Role:  rolePrimary,
		State: connNotStarted,
		Chunk: newChunk(0, int64(total)-1),
	}
	conn.ctx, conn.cancel = context.WithCancel(context.Background())
	t.Cleanup(conn.cancel)
	f.connections = []*connection{conn}

	client := &gohttp.Client{Transport: staticResponseTransport{payload: payload}}
	buf := make([]byte, 6<<20)
	retry := f.newRetryPolicy(nil)
	errCh := make(chan error, 1)
	go func() {
		errCh <- f.downloadChunkOnce(conn, client, buf, retry)
	}()
	select {
	case <-writer.started:
	case <-time.After(5 * time.Second):
		t.Fatal("downloadChunkOnce never reached WriteAt")
	}
	return f, writer, conn, errCh
}

func waitSplit(t *testing.T, splitDone <-chan struct{}) {
	t.Helper()
	select {
	case <-splitDone:
	case <-time.After(5 * time.Second):
		t.Fatal("chunk split did not complete while the write was in flight")
	}
}

// TestFetcher_ChunkSplitDuringInFlightWrite covers both chunk splitters: a
// split while a range write is in flight must never hand bytes of that write
// to the receiving connection.
func TestFetcher_ChunkSplitDuringInFlightWrite(t *testing.T) {
	const total = 8 << 20

	tests := []struct {
		name  string
		split func(f *Fetcher, helper *connection, splitDone chan struct{})
	}{
		{
			name: "work stealing",
			split: func(f *Fetcher, helper *connection, splitDone chan struct{}) {
				f.helpOtherConnection(helper)
				close(splitDone)
			},
		},
		{
			name: "slow start expansion",
			split: func(f *Fetcher, _ *connection, splitDone chan struct{}) {
				f.expandConnections()
				close(splitDone)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload := testPayload(total)
			f, writer, conn, errCh := startBlockedRangeWrite(t, total, payload)

			var helper *connection
			if tc.name == "work stealing" {
				helper = &connection{ID: 1, Chunk: newChunk(0, 0)}
				f.connections = append(f.connections, helper)
			} else {
				// Expansion workers must not leave goroutines behind; their
				// context is cancelled and they exit before downloading.
				f.ctx, f.cancel = context.WithCancel(context.Background())
				f.cancel()
				f.slowStart = newSlowStartController(4)
			}

			splitDone := make(chan struct{})
			go tc.split(f, helper, splitDone)
			waitSplit(t, splitDone)

			// Release the write only after the split has been applied.
			close(writer.release)
			if err := <-errCh; err != nil {
				t.Fatalf("downloadChunkOnce: %v", err)
			}
			if f.cancel != nil {
				f.wg.Wait()
			}

			f.connMu.Lock()
			end := *conn.Chunk.End
			downloaded := conn.Chunk.Downloaded
			var helperBegin int64
			if helper != nil {
				helperBegin = helper.Chunk.Begin
			} else if len(f.connections) > 1 {
				helperBegin = f.connections[1].Chunk.Begin
			} else {
				f.connMu.Unlock()
				t.Fatal("slow start expansion did not create a helper connection")
			}
			f.connMu.Unlock()

			if helperBegin < conn.Chunk.Begin+downloaded {
				t.Fatalf("chunk split overlaps the in-flight write: slowest ended at %d with %d bytes downloaded, helper begins at %d",
					end, downloaded, helperBegin)
			}
			if size := end - conn.Chunk.Begin + 1; downloaded > size {
				t.Fatalf("connection downloaded %d bytes for a chunk of %d bytes", downloaded, size)
			}
			if !bytes.Equal(writer.data[:downloaded], payload[:downloaded]) {
				t.Fatalf("bytes written by the slow connection do not match the payload")
			}
		})
	}
}
