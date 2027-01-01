package http

import (
	"bytes"
	"errors"
	gohttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/protocol/http"
)

// changingFile serves one file whose content can be replaced between requests.
type changingFile struct {
	mu   sync.Mutex
	data []byte
	etag string
	date time.Time
	slow atomic.Bool
	// answer, when set, picks the status and ETag of the n-th request after it
	// was set, counted from 1. Status 0 serves the file.
	answer   func(n int) (status int, etag string)
	answered int
	// full counts the requests for the whole file.
	full atomic.Int32
}

func (c *changingFile) set(data []byte, etag string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data, c.etag = data, etag
}

func (c *changingFile) setAnswer(answer func(n int) (int, string)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.answer, c.answered = answer, 0
}

func (c *changingFile) ServeHTTP(w gohttp.ResponseWriter, r *gohttp.Request) {
	c.mu.Lock()
	data, etag := c.data, c.etag
	date, status := c.date, 0
	if c.answer != nil {
		c.answered++
		status, etag = c.answer(c.answered)
	}
	c.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if rng := r.Header.Get(base.HttpHeaderRange); rng == "" || rng == "bytes=0-" {
		c.full.Add(1)
	}
	if etag != "" {
		w.Header().Set(base.HttpHeaderETag, etag)
	}
	gohttp.ServeContent(&slowWriter{ResponseWriter: w, slow: &c.slow}, r, "", date, bytes.NewReader(data))
}

type slowWriter struct {
	gohttp.ResponseWriter
	slow *atomic.Bool
}

func (w *slowWriter) Write(p []byte) (int, error) {
	if w.slow.Load() {
		time.Sleep(5 * time.Millisecond)
	}
	return w.ResponseWriter.Write(p)
}

func changedPayload(size int, seed byte) []byte {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i%251) ^ seed
	}
	return data
}

// startPausedDownload downloads part of file with several connections and
// pauses.
func startPausedDownload(t *testing.T, file *changingFile) (*Fetcher, string) {
	t.Helper()
	return startPausedDownloadFrom(t, file, file)
}

func startPausedDownloadFrom(t *testing.T, file *changingFile, handler gohttp.Handler) (*Fetcher, string) {
	t.Helper()
	file.slow.Store(true)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	dir := t.TempDir()
	f := buildFetcher()
	f.retryUnit = time.Millisecond
	f.config.UseServerCtime = true
	t.Cleanup(func() { _ = f.Close() })
	if err := f.Resolve(&base.Request{URL: server.URL + "/file.bin"}); err != nil {
		t.Fatal(err)
	}
	f.Meta().Opts = &base.Options{Path: dir, Name: "file.bin", Extra: &http.OptsExtra{Connections: 4}}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitForConnections(t, f, 4)
	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	file.slow.Store(false)
	return f, filepath.Join(dir, "file.bin")
}

func waitForConnections(t *testing.T, f *Fetcher, want int) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		f.connMu.Lock()
		downloading := 0
		for _, conn := range f.connections {
			if conn.State == connDownloading && conn.Chunk.Downloaded > 0 {
				downloading++
			}
		}
		f.connMu.Unlock()
		if downloading >= want {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("download never reached %d connections", want)
}

func startAndWait(t *testing.T, f *Fetcher) error {
	t.Helper()
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	return f.Wait()
}

func assertReplaced(t *testing.T, f *Fetcher, name string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("downloaded %d bytes that differ from the %d bytes on the server", len(got), len(want))
	}
	if size := f.Meta().Res.Size; size != int64(len(want)) {
		t.Fatalf("resource size = %d, want %d", size, len(want))
	}
	if total := f.Progress().TotalDownloaded(); total != int64(len(want)) {
		t.Fatalf("progress = %d, want %d", total, len(want))
	}
}

func TestFetcher_RetryAfterFileChangedOnServer(t *testing.T) {
	const size = 16 * 1024 * 1024
	for _, tc := range []struct {
		name             string
		oldETag, newETag string
		newSize          int
	}{
		{"same size with a new ETag", `"a"`, `"b"`, size},
		{"larger file with a new ETag", `"a"`, `"b"`, size + 12345},
		{"smaller file with a new ETag", `"a"`, `"b"`, size / 3},
		{"larger file without a validator", "", "", size + 12345},
		{"smaller file without a validator", "", "", size / 3},
		{"tiny file without a validator", "", "", 1000},
		{"larger file with a weak ETag", `W/"a"`, `W/"b"`, size + 12345},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := &changingFile{}
			file.set(changedPayload(size, 0), tc.oldETag)
			f, name := startPausedDownload(t, file)

			replacement := changedPayload(tc.newSize, 0x5a)
			file.set(replacement, tc.newETag)

			if err := startAndWait(t, f); !errors.Is(err, errResourceChanged) {
				t.Fatalf("resume error = %v, want %v", err, errResourceChanged)
			}
			if err := startAndWait(t, f); err != nil {
				t.Fatalf("retry failed: %v", err)
			}
			assertReplaced(t, f, name, replacement)
			if tc.newETag == `"b"` && f.ifRange != tc.newETag {
				t.Fatalf("validator = %q, want the one of the new file", f.ifRange)
			}
		})
	}
}

func TestFetcher_RetryAfterFileChangedOnServer_Restored(t *testing.T) {
	const size = 16 * 1024 * 1024
	file := &changingFile{}
	file.set(changedPayload(size, 0), `"a"`)
	paused, name := startPausedDownload(t, file)

	fm := &FetcherManager{}
	stored, err := fm.Store(paused)
	if err != nil {
		t.Fatal(err)
	}
	_, restore := fm.Restore()
	f := restore(paused.Meta(), stored).(*Fetcher)
	f.Setup(paused.ctl)
	defer f.Close()

	replacement := changedPayload(size/2, 0x5a)
	file.set(replacement, `"b"`)
	if err := startAndWait(t, f); !errors.Is(err, errResourceChanged) {
		t.Fatalf("resume error = %v, want %v", err, errResourceChanged)
	}

	// The new file is resumed like any other once the retry has started on it.
	file.slow.Store(true)
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitForConnections(t, f, 2)
	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	file.slow.Store(false)
	full := file.full.Load()
	if err := startAndWait(t, f); err != nil {
		t.Fatal(err)
	}
	assertReplaced(t, f, name, replacement)
	if got := file.full.Load(); got != full {
		t.Fatal("the resume downloaded the new file from the beginning again")
	}
}

func TestFetcher_RetryAfterFileChangedDuringDownload(t *testing.T) {
	const size = 16 * 1024 * 1024
	file := &changingFile{}
	file.set(changedPayload(size, 0), `"a"`)
	f, name := startPausedDownload(t, file)

	// One request still gets the old file before it is replaced.
	replacement := changedPayload(size, 0x5a)
	file.setAnswer(func(n int) (int, string) {
		if n == 1 {
			return 0, `"a"`
		}
		return 0, `"b"`
	})
	if err := startAndWait(t, f); !errors.Is(err, errResourceChanged) {
		t.Fatalf("resume error = %v, want %v", err, errResourceChanged)
	}

	file.setAnswer(nil)
	file.set(replacement, `"b"`)
	modified := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	file.mu.Lock()
	file.date = modified
	file.mu.Unlock()
	if err := startAndWait(t, f); err != nil {
		t.Fatal(err)
	}
	assertReplaced(t, f, name, replacement)
	if ctime := f.Meta().Res.Files[0].Ctime; ctime == nil || !ctime.Equal(modified) {
		t.Fatalf("file date = %v, want the one of the new file, %v", ctime, modified)
	}
}

// Mirrors behind one address can send different ETags for the same file, so a
// retry must not drop the downloaded data before it has found the change again.
func TestFetcher_RetryKeepsDataWhileOldFileIsServed(t *testing.T) {
	const size = 16 * 1024 * 1024
	old := func(int) (int, string) { return 0, `"a"` }
	other := func(int) (int, string) { return 0, `"b"` }
	oneOld := func(n int) (int, string) {
		if n == 1 {
			return old(n)
		}
		return other(n)
	}
	oneOther := func(n int) (int, string) {
		if n == 1 {
			return other(n)
		}
		return gohttp.StatusServiceUnavailable, ""
	}
	for _, tc := range []struct {
		name     string
		attempts []func(int) (int, string)
	}{
		{"every request of an attempt gets the other mirror", []func(int) (int, string){other}},
		{"one request still gets the old file", []func(int) (int, string){oneOld, oneOld}},
		{"the other requests fail", []func(int) (int, string){oneOther, oneOther}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := changedPayload(size, 0)
			file := &changingFile{}
			file.set(payload, `"a"`)
			f, name := startPausedDownload(t, file)
			full := file.full.Load()

			for _, answer := range tc.attempts {
				file.setAnswer(answer)
				if err := startAndWait(t, f); !errors.Is(err, errResourceChanged) {
					t.Fatalf("attempt error = %v, want %v", err, errResourceChanged)
				}
			}
			file.setAnswer(old)
			if err := startAndWait(t, f); err != nil {
				t.Fatal(err)
			}
			assertReplaced(t, f, name, payload)
			if got := file.full.Load(); got != full {
				t.Fatal("the retry threw the downloaded data away")
			}
		})
	}
}

// The redirect target has expired and the original URL leads to a file that ends
// before the remaining chunks.
func TestFetcher_RetryAfterFileChangedBehindRedirect(t *testing.T) {
	const size = 16 * 1024 * 1024
	file := &changingFile{}
	file.set(changedPayload(size, 0), "")
	var expired atomic.Bool
	mux := gohttp.NewServeMux()
	mux.HandleFunc("/file.bin", func(w gohttp.ResponseWriter, r *gohttp.Request) {
		target := "/old"
		if expired.Load() {
			target = "/new"
		}
		gohttp.Redirect(w, r, target, gohttp.StatusFound)
	})
	mux.HandleFunc("/old", func(w gohttp.ResponseWriter, r *gohttp.Request) {
		if expired.Load() {
			w.WriteHeader(gohttp.StatusForbidden)
			return
		}
		file.ServeHTTP(w, r)
	})
	mux.Handle("/new", file)
	f, name := startPausedDownloadFrom(t, file, mux)

	expired.Store(true)
	replacement := changedPayload(1000, 0x5a)
	file.set(replacement, "")
	if err := startAndWait(t, f); !errors.Is(err, errResourceChanged) {
		t.Fatalf("resume error = %v, want %v", err, errResourceChanged)
	}
	if err := startAndWait(t, f); err != nil {
		t.Fatal(err)
	}
	assertReplaced(t, f, name, replacement)
}
