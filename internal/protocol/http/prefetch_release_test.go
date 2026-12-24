package http

import (
	"bytes"
	gohttp "net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/protocol/http"
)

// A resolved task can be discarded without ever being started, e.g. when the
// create dialog is cancelled. There is no target file then, so the prefetched
// data has to be removed, and Windows can only remove it once it is closed.
func TestFetcher_ReleaseBeforeStartRemovesPrefetchFile(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 64*1024)
	server := httptest.NewServer(gohttp.HandlerFunc(func(w gohttp.ResponseWriter, r *gohttp.Request) {
		gohttp.ServeContent(w, r, "release.data", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()

	for _, tc := range []struct {
		name    string
		release func(*Fetcher) error
	}{
		{"close", (*Fetcher).Close},
		{"pause", (*Fetcher).Pause},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tempDir := t.TempDir()
			f := buildFetcher()
			defer f.Close()
			f.ctl.TempDir = tempDir
			f.Meta().Opts = &base.Options{
				Path:  t.TempDir(),
				Name:  "release.data",
				Extra: &http.OptsExtra{Connections: 1},
			}
			if err := f.Resolve(&base.Request{URL: server.URL + "/release.data"}); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for !f.prefetchDone.Load() {
				if time.Now().After(deadline) {
					t.Fatal("prefetch did not finish")
				}
				time.Sleep(time.Millisecond)
			}

			if err := tc.release(f); err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(tempDir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 || f.prefetchFile != nil {
				t.Fatalf("prefetch file was not released: %v", entries)
			}

			if tc.name != "pause" {
				return
			}
			// The discarded prefix must be downloaded again.
			if err := f.Start(); err != nil {
				t.Fatal(err)
			}
			if err := f.Wait(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(f.Meta().SingleFilepath())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, data) {
				t.Fatal("download after pause differs from the served content")
			}
		})
	}
}

// Pause keeps a prefetch that could not be copied for a later Start to retry.
// Close rules that Start out, so the file has to be released.
func TestFetcher_CloseReleasesPrefetchKeptAfterFailedCopy(t *testing.T) {
	payload := []byte("prefetched payload")
	f, path := newPrefetchCopyFetcher(t, payload)
	f.connections = []*connection{{ID: 0, Chunk: newChunk(0, int64(len(payload))-1)}}

	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("pause did not keep the prefetch file for a retry: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("prefetch file still exists after close: %v", err)
	}
}
