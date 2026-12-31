package http

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

func TestDownloadRedirectReferer(t *testing.T) {
	const source = "https://example.org/source"
	for _, tc := range []struct {
		name, policy, referer string
		suppress              bool
	}{
		{"automatic", "no-referrer", "", true},
		{"explicit", "No-Referrer", source, true},
		{"fallback list", "origin, no-referrer", source, true},
		{"last recognized policy", "no-referrer, unsafe-url, unknown", source, false},
		{"default", "", "", false},
		{"preserve explicit", "", source, false},
		{"different policy", "no-referrer-when-downgrade", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/short":
					if r.Referer() != tc.referer {
						t.Errorf("initial Referer = %q", r.Referer())
					}
					if tc.policy != "" {
						w.Header().Set("Referrer-Policy", tc.policy)
					}
					http.Redirect(w, r, "/next", http.StatusFound)
				case "/next", "/file":
					want := tc.referer
					if tc.suppress {
						want = ""
					} else if want == "" && r.Header.Get("Range") == "" {
						prev := "/short"
						if r.URL.Path == "/file" {
							prev = "/next"
						}
						want = "http://" + r.Host + prev
					}
					if r.Referer() != want {
						t.Errorf("%s Referer = %q, want %q", r.URL.Path, r.Referer(), want)
					}
					if r.URL.Path == "/next" {
						http.Redirect(w, r, "/file", http.StatusFound)
						return
					}
					http.ServeContent(w, r, "file", time.Time{}, strings.NewReader("abcdef"))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			f := buildFetcher()
			f.config.MaxRetries = 0
			f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file", Extra: &fhttp.OptsExtra{Connections: 2}}
			req := &base.Request{URL: server.URL + "/short"}
			if tc.referer != "" {
				req.Extra = &fhttp.ReqExtra{Header: map[string]string{"Referer": tc.referer}}
			}
			if err := f.Resolve(req); err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			manager := new(FetcherManager)
			data, err := manager.Store(f)
			if err != nil {
				t.Fatal(err)
			}
			_, restore := manager.Restore()
			resumed := restore(f.Meta(), data).(*Fetcher)
			resumed.Setup(f.ctl)
			for _, fetcher := range []*Fetcher{f, resumed} {
				worker, err := fetcher.buildRequest(t.Context(), req)
				if err != nil {
					t.Fatal(err)
				}
				if worker.URL.Path != "/file" {
					t.Fatalf("worker path = %s", worker.URL.Path)
				}
				worker.Header.Set("Range", "bytes=2-3")
				resp, err := server.Client().Do(worker)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusPartialContent {
					t.Fatalf("range status = %d", resp.StatusCode)
				}
			}
		})
	}
}

func TestDownloadRedirectLimit(t *testing.T) {
	var hops atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hops.Add(1) > 10 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer server.Close()
	f := buildFetcher()
	f.Meta().Req = &base.Request{URL: server.URL}
	client := f.buildClientWithTimeout(time.Second)
	resp, err := client.Get(server.URL)
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
		t.Fatalf("redirect error = %v", err)
	}
}

// A file host can reject the short link as Referer even though it supports
// byte ranges. Exercise the full download against two distinct origins.
func TestDownloadRedirectNoReferrerRejectingHost(t *testing.T) {
	payload := make([]byte, 4*stealMinChunkSize)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	secondRange := make(chan struct{})
	var ranges atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Referer() != "" {
			http.Error(w, "unexpected Referer", http.StatusForbidden)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		if r.Header.Get("Range") == "" {
			// Keep Resolve from prefetching the whole file before Start.
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
				t.Error("resolve response was never taken over")
			}
			return
		}
		switch ranges.Add(1) {
		case 1:
			if got, want := r.Header.Get("Range"), fmt.Sprintf("bytes=0-%d", len(payload)-1); got != want {
				t.Errorf("first Range = %q, want %q", got, want)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			// Send headers so slow start can expand, but hold the body until
			// another connection requests its own range.
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(payload)-1, len(payload)))
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.WriteHeader(http.StatusPartialContent)
			w.(http.Flusher).Flush()
			select {
			case <-secondRange:
			case <-time.After(5 * time.Second):
				t.Error("no concurrent range request")
			}
			w.Write(payload)
			return
		case 2:
			close(secondRange)
		}
		http.ServeContent(w, r, "file", time.Time{}, bytes.NewReader(payload))
	}))
	defer host.Close()
	short := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, host.URL+"/file", http.StatusFound)
	}))
	defer short.Close()
	f := buildFetcher()
	f.config.MaxRetries = 0
	f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "file", Extra: &fhttp.OptsExtra{Connections: 2}}
	if err := f.Resolve(&base.Request{URL: short.URL + "/short"}); err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	if err := f.Wait(); err != nil {
		t.Fatal(err)
	}
	if ranges.Load() < 2 {
		t.Fatal("expected multiple range requests")
	}
	got, err := os.ReadFile(f.meta.SingleFilepath())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("downloaded file differs from the original")
	}
}
