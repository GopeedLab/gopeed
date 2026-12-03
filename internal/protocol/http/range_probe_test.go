package http

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

func TestResolveRangeProbe(t *testing.T) {
	payload := make([]byte, 4*rangeProbeMinSize)
	for i := range payload {
		payload[i] = byte(i*31 + i/251)
	}
	full := func(w http.ResponseWriter, size int) {
		w.Header().Set("Content-Length", fmt.Sprint(size))
		w.Write(payload[:size])
	}
	ranged := func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "file.bin", time.Time{}, bytes.NewReader(payload))
	}
	partial := func(w http.ResponseWriter, contentRange string) {
		w.Header().Set("Content-Range", contentRange)
		w.Header().Set("Content-Length", "1")
		w.WriteHeader(http.StatusPartialContent)
		w.Write(payload[:1])
	}

	for _, tc := range []struct {
		name         string
		method       string
		size         int
		acceptRanges string
		onRange      func(w http.ResponseWriter, r *http.Request)
		wantRange    bool
		wantProbes   int32
	}{
		{name: "undeclared_support", onRange: ranged, wantRange: true, wantProbes: 1},
		{name: "range_ignored", onRange: func(w http.ResponseWriter, r *http.Request) { full(w, len(payload)) }, wantProbes: 1},
		{name: "second_request_rejected", onRange: func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, wantProbes: 1},
		{name: "wrong_range", onRange: func(w http.ResponseWriter, r *http.Request) {
			partial(w, fmt.Sprintf("bytes 1-1/%d", len(payload)))
		}, wantProbes: 1},
		{name: "wrong_total", onRange: func(w http.ResponseWriter, r *http.Request) { partial(w, "bytes 0-0/10") }, wantProbes: 1},
		{name: "declared_none", acceptRanges: "none", onRange: ranged},
		{name: "small_file", size: rangeProbeMinSize - 1, onRange: ranged},
		{name: "post", method: http.MethodPost, onRange: ranged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size := tc.size
			if size == 0 {
				size = len(payload)
			}
			var probes atomic.Int32
			var fullServed atomic.Bool
			mux := http.NewServeMux()
			mux.HandleFunc("/start", func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "/file", http.StatusTemporaryRedirect)
			})
			mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") != "" {
					if !fullServed.Load() {
						t.Error("range request sent before the full request")
					}
					if r.Header.Get("Range") == "bytes=0-0" {
						probes.Add(1)
					}
					tc.onRange(w, r)
					return
				}
				fullServed.Store(true)
				if tc.acceptRanges != "" {
					w.Header().Set("Accept-Ranges", tc.acceptRanges)
				}
				full(w, size)
			})
			server := httptest.NewServer(mux)
			defer server.Close()

			f := buildFetcher()
			defer f.Close()
			f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file.bin", Extra: &fhttp.OptsExtra{Connections: 4}}
			req := &base.Request{URL: server.URL + "/start"}
			if tc.method != "" {
				req.Extra = &fhttp.ReqExtra{Method: tc.method}
			}
			if err := f.Resolve(req); err != nil {
				t.Fatal(err)
			}
			if f.meta.Res.Range != tc.wantRange {
				t.Fatalf("Res.Range = %v, want %v", f.meta.Res.Range, tc.wantRange)
			}
			if got := probes.Load(); got != tc.wantProbes {
				t.Fatalf("probes = %d, want %d", got, tc.wantProbes)
			}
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
			if !bytes.Equal(got, payload[:size]) {
				t.Fatalf("download content mismatch: got %d bytes, want %d", len(got), size)
			}
		})
	}
}
