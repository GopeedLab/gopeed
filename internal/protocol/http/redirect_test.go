package http

import (
	"net/http"
	"net/http/httptest"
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
