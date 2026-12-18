package http

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

type offsetWriter struct {
	data []byte
}

func (w *offsetWriter) WriteAt(p []byte, off int64) (int, error) {
	end := int(off) + len(p)
	if end > len(w.data) {
		grown := make([]byte, end)
		copy(grown, w.data)
		w.data = grown
	}
	copy(w.data[int(off):], p)
	return len(p), nil
}

type failingWriteAt struct {
	limit int
	err   error
}

func (w *failingWriteAt) WriteAt(p []byte, off int64) (int, error) {
	if off >= int64(w.limit) {
		return 0, w.err
	}
	if remaining := int64(w.limit) - off; remaining < int64(len(p)) {
		return int(remaining), w.err
	}
	return len(p), nil
}

type shortWriteAt struct{}

func (shortWriteAt) WriteAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) - 1, nil
}

type errorAfterReader struct {
	data []byte
	err  error
}

func (r *errorAfterReader) Read(p []byte) (int, error) {
	if len(r.data) > 0 {
		n := copy(p, r.data)
		r.data = r.data[n:]
		return n, nil
	}
	return 0, r.err
}

func TestCopyPrefetchDataWriteError(t *testing.T) {
	writeErr := errors.New("disk write failed")
	writer := &failingWriteAt{limit: 4, err: writeErr}
	copied, err := copyPrefetchData(bytes.NewReader([]byte("0123456789")), writer, 10)
	if copied != 4 {
		t.Fatalf("copied = %d, want 4", copied)
	}
	if !errors.Is(err, writeErr) {
		t.Fatalf("err = %v, want %v", err, writeErr)
	}
}

func TestCopyPrefetchDataShortWrite(t *testing.T) {
	copied, err := copyPrefetchData(bytes.NewReader([]byte("0123456789")), shortWriteAt{}, 10)
	if copied != 9 {
		t.Fatalf("copied = %d, want 9", copied)
	}
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("err = %v, want io.ErrShortWrite", err)
	}
}

func TestCopyPrefetchDataReadError(t *testing.T) {
	readErr := errors.New("prefetch read failed")
	reader := &errorAfterReader{data: []byte("0123"), err: readErr}
	writer := &offsetWriter{data: make([]byte, 8)}
	copied, err := copyPrefetchData(reader, writer, 8)
	if copied != 4 {
		t.Fatalf("copied = %d, want 4", copied)
	}
	if !errors.Is(err, readErr) {
		t.Fatalf("err = %v, want %v", err, readErr)
	}
	if got := writer.data[:4]; !bytes.Equal(got, []byte("0123")) {
		t.Fatalf("written = %q, want %q", got, "0123")
	}
}

func TestCopyPrefetchDataShortRead(t *testing.T) {
	writer := &offsetWriter{data: make([]byte, 8)}
	copied, err := copyPrefetchData(bytes.NewReader([]byte("0123")), writer, 8)
	if copied != 4 {
		t.Fatalf("copied = %d, want 4", copied)
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
}

func newPrefetchCopyFetcher(t *testing.T, data []byte) (*Fetcher, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gopeed-prefetch-test")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	f := &Fetcher{
		meta:             &fetcher.FetcherMeta{Res: &base.Resource{Size: int64(len(data)), Range: true}},
		prefetchFile:     file,
		prefetchFilePath: path,
	}
	f.prefetchSize.Store(int64(len(data)))
	t.Cleanup(f.cleanupPrefetchFile)
	return f, path
}

func openTargetFile(t *testing.T, size int) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func TestStopPrefetchAndCopyDataSuccess(t *testing.T) {
	payload := []byte("prefetched payload")
	f, path := newPrefetchCopyFetcher(t, payload)
	f.resolveFallback.Store(true)
	target := openTargetFile(t, len(payload))
	f.file = target

	copied, err := f.stopPrefetchAndCopyData()
	if err != nil {
		t.Fatalf("stopPrefetchAndCopyData returned %v", err)
	}
	if copied != int64(len(payload)) {
		t.Fatalf("copied = %d, want %d", copied, len(payload))
	}
	got, err := os.ReadFile(target.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("target = %q, want %q", got, payload)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("prefetch file still exists: %v", err)
	}
	if f.prefetchFile != nil || f.prefetchFilePath != "" || f.prefetchSize.Load() != 0 {
		t.Fatal("successful copy did not release prefetch state")
	}
	if f.resolveFallback.Load() || f.rangePending.Load() {
		t.Fatal("successful copy did not clear resolve fallback flags")
	}
}

func TestStopPrefetchAndCopyDataMissingTarget(t *testing.T) {
	payload := []byte("prefetched payload")
	f, path := newPrefetchCopyFetcher(t, payload)
	f.file = nil

	copied, err := f.stopPrefetchAndCopyData()
	if copied != 0 {
		t.Fatalf("copied = %d, want 0 when the target file is missing", copied)
	}
	if !errors.Is(err, errTargetFileNotOpen) {
		t.Fatalf("err = %v, want errTargetFileNotOpen", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("prefetch file was deleted on failure: %v", statErr)
	}
	if f.prefetchFile == nil || f.prefetchSize.Load() != int64(len(payload)) {
		t.Fatal("failed copy did not keep the prefetch file and size")
	}
}

func TestStopPrefetchAndCopyDataWriteFailureRetainsPrefetch(t *testing.T) {
	payload := []byte("prefetched payload")
	f, path := newPrefetchCopyFetcher(t, payload)
	target := openTargetFile(t, len(payload))
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	f.file = target

	copied, err := f.stopPrefetchAndCopyData()
	if copied != 0 {
		t.Fatalf("copied = %d, want 0 for a closed target file", copied)
	}
	if err == nil {
		t.Fatal("expected closed target file to fail the copy")
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("prefetch file was deleted on failure: %v", statErr)
	}
	if f.prefetchFile == nil || f.prefetchSize.Load() != int64(len(payload)) {
		t.Fatal("failed copy did not keep the prefetch file and size")
	}
}

func TestStopPrefetchAndCopyDataShortReadRetainsPrefetch(t *testing.T) {
	payload := []byte("0123456789")
	f, path := newPrefetchCopyFetcher(t, payload)
	if err := os.Truncate(path, 4); err != nil {
		t.Fatal(err)
	}
	target := openTargetFile(t, len(payload))
	f.file = target

	copied, err := f.stopPrefetchAndCopyData()
	if copied != 4 {
		t.Fatalf("copied = %d, want 4", copied)
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
	}
	got, err := os.ReadFile(target.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got[:4], payload[:4]) {
		t.Fatalf("target prefix = %q, want %q", got[:4], payload[:4])
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("prefetch file was deleted on failure: %v", statErr)
	}
	if f.prefetchFile == nil || f.prefetchSize.Load() != int64(len(payload)) {
		t.Fatal("failed copy did not keep the prefetch file and size")
	}
}

func TestCommitResolveTakeoverPropagatesCopyError(t *testing.T) {
	payload := []byte("0123456789")
	f, path := newPrefetchCopyFetcher(t, payload)
	f.file = nil
	f.resolveFallback.Store(true)
	conn := &connection{ID: 0, Chunk: newChunk(0, int64(len(payload))-1)}

	overlap, err := f.commitResolveTakeover(conn, 0)
	if err == nil {
		t.Fatal("expected the copy failure to fail the takeover")
	}
	if overlap != 0 {
		t.Fatalf("overlap = %d, want 0", overlap)
	}
	if f.resolveDataPos.Load() != 0 {
		t.Fatalf("resolveDataPos = %d, want 0", f.resolveDataPos.Load())
	}
	if conn.Downloaded != 0 || conn.Chunk.Downloaded != 0 {
		t.Fatal("failed takeover advanced connection progress")
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("prefetch file was deleted on failure: %v", statErr)
	}
}

func TestCompleteFromResolveFallbackPropagatesCopyError(t *testing.T) {
	payload := []byte("0123456789")
	f, path := newPrefetchCopyFetcher(t, payload)
	f.file = nil
	f.resolveFallback.Store(true)
	f.prefetchExitCh = make(chan struct{})
	close(f.prefetchExitCh)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn := &connection{ID: 0, ctx: ctx, Chunk: newChunk(0, int64(len(payload))-1)}

	completed, err := f.completeFromResolveFallback(conn)
	if completed {
		t.Fatal("completeFromResolveFallback reported completion after a copy failure")
	}
	if err == nil {
		t.Fatal("expected the copy failure to be returned")
	}
	if f.resolveDataPos.Load() != 0 {
		t.Fatalf("resolveDataPos = %d, want 0", f.resolveDataPos.Load())
	}
	if conn.Downloaded != 0 || conn.Completed {
		t.Fatal("failed fallback advanced connection state")
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("prefetch file was deleted on failure: %v", statErr)
	}
	if f.prefetchFile == nil {
		t.Fatal("failed fallback did not keep the prefetch file")
	}
}
