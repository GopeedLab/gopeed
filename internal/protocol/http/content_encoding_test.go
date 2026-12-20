package http

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

func encodedFixture(t *testing.T, codec string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.WriteCloser
	switch codec {
	case "gzip":
		w = gzip.NewWriter(&buf)
	case "deflate":
		w = zlib.NewWriter(&buf)
	case "raw":
		w, _ = flate.NewWriter(&buf, flate.DefaultCompression)
	case "br":
		w = brotli.NewWriter(&buf)
	case "zstd":
		w, _ = zstd.NewWriter(&buf)
	default:
		t.Fatal(codec)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFetcherContentEncoding(t *testing.T) {
	data := bytes.Repeat([]byte("<d>弹幕</d>"), 10000)
	gz := encodedFixture(t, "gzip", data)
	for _, tc := range []struct {
		encoding   string
		wire, want []byte
	}{
		{"gzip", gz, data}, {"deflate", encodedFixture(t, "deflate", data), data}, {"deflate", encodedFixture(t, "raw", data), data}, {"br", encodedFixture(t, "br", data), data}, {"zstd", encodedFixture(t, "zstd", data), data}, {"GZip, br", encodedFixture(t, "br", gz), data}, {"", gz, gz},
	} {
		t.Run(tc.encoding, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Accept-Encoding"); got != "identity" {
					t.Errorf("Accept-Encoding=%q", got)
				}
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
					w.Header().Set("Accept-Ranges", "bytes")
				} else {
					w.Header().Set("Content-Type", "application/gzip")
				}
				w.Write(tc.wire)
			}))
			defer server.Close()
			f := buildFetcher()
			defer f.Close()
			dir := t.TempDir()
			f.Meta().Opts = &base.Options{Size: 7, Path: dir, Name: "output.bin"}
			if err := f.Resolve(&base.Request{URL: server.URL}); err != nil {
				t.Fatal(err)
			}
			if tc.encoding != "" && (f.meta.Res.Range || f.hasKnownSize()) {
				t.Fatal("encoded wire offsets exposed")
			}
			if err := f.Start(); err != nil {
				t.Fatal(err)
			}
			if err := f.Wait(); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, "output.bin"))
			if err != nil || !bytes.Equal(got, tc.want) || f.meta.Res.Size != int64(len(tc.want)) {
				t.Fatalf("saved %d size %d want %d err %v", len(got), f.meta.Res.Size, len(tc.want), err)
			}
		})
	}
}

func TestContentEncodingErrors(t *testing.T) {
	for _, tc := range []struct {
		status   int
		encoding string
		data     []byte
	}{
		{206, "br", nil}, {200, "unknown", nil}, {200, "gzip", []byte("broken")}, {200, "deflate", []byte{1}},
	} {
		resp := &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Encoding": {tc.encoding}}, Body: io.NopCloser(bytes.NewReader(tc.data))}
		err := decodeResponse(resp)
		if err == nil {
			_, err = io.ReadAll(resp.Body)
		}
		resp.Body.Close()
		if err == nil {
			t.Errorf("accepted %d %s", tc.status, tc.encoding)
		}
	}
}

func TestFetcherContentEncodingRetry(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789"), 65536)
	wire := encodedFixture(t, "gzip", data)
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "" {
			t.Errorf("unexpected Range %q", got)
		}
		w.Header().Set("Content-Encoding", "gzip")
		if attempts.Add(1) == 1 {
			w.Write(wire[:len(wire)-8])
			return
		}
		w.Write(wire)
	}))
	defer server.Close()
	f := buildFetcher()
	defer f.Close()
	dir := t.TempDir()
	f.Meta().Opts = &base.Options{Path: dir, Name: "output.bin"}
	if err := f.Resolve(&base.Request{URL: server.URL}); err != nil {
		t.Fatal(err)
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	if err := f.Wait(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "output.bin"))
	if err != nil || !bytes.Equal(got, data) || attempts.Load() < 2 {
		t.Fatalf("saved %d attempts %d err %v", len(got), attempts.Load(), err)
	}
}

func TestContentEncodingOuterGzipTrailer(t *testing.T) {
	data := bytes.Repeat([]byte("hello"), 500)
	for _, inner := range []string{"deflate", "zstd"} {
		wire := encodedFixture(t, "gzip", encodedFixture(t, inner, data))
		corrupt := bytes.Clone(wire)
		corrupt[len(corrupt)-8] ^= 1 // Flip one bit of the outer CRC32.
		for _, tc := range []struct {
			name    string
			body    []byte
			wantErr error
		}{
			{"complete", wire, nil},
			{"truncated", wire[:len(wire)-8], io.ErrUnexpectedEOF},
			{"corrupt", corrupt, gzip.ErrChecksum},
		} {
			t.Run(inner+"/"+tc.name, func(t *testing.T) {
				resp := &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Encoding": {inner + ", gzip"}},
					Body:       io.NopCloser(bytes.NewReader(tc.body)),
				}
				if err := decodeResponse(resp); err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				got, err := io.ReadAll(resp.Body)
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if err == nil && !bytes.Equal(got, data) {
					t.Fatal("decoded content differs from original")
				}
			})
		}
	}
}

func TestFetcherContentEncodingPauseResume(t *testing.T) {
	data := []byte("fresh response")
	wire := encodedFixture(t, "gzip", data)
	prefix := encodedFixture(t, "gzip", bytes.Repeat([]byte("old"), 65536))
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "" {
			t.Errorf("unexpected Range %q for encoded response", got)
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", `"test"`)
		if requests.Add(1) == 1 {
			w.Write(prefix[:len(prefix)-8])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		w.Write(wire)
	}))
	defer server.Close()
	defer server.CloseClientConnections()
	f := buildFetcher()
	defer f.Close()
	dir := t.TempDir()
	f.Meta().Opts = &base.Options{Path: dir, Name: "output.bin"}
	if err := f.Resolve(&base.Request{URL: server.URL}); err != nil {
		t.Fatal(err)
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "decoded bytes before pause", func() bool {
		return f.Progress()[0] > int64(len(data))
	})
	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	waitDownload(t, f, filepath.Join(dir, "output.bin"), data)
	if requests.Load() != 2 || f.meta.Res.Size != int64(len(data)) {
		t.Fatalf("requests=%d size=%d", requests.Load(), f.meta.Res.Size)
	}
}
