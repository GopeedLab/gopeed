package download

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	httpProtocol "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

type capturedRequest struct {
	headers http.Header
	host    string
}

func startDomainHeaderServer(t *testing.T) (*httptest.Server, func() capturedRequest) {
	t.Helper()
	payload := bytes.Repeat([]byte("domain-header-payload-"), 256)
	var (
		mu       sync.Mutex
		captured *capturedRequest
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if captured == nil {
			captured = &capturedRequest{headers: r.Header.Clone(), host: r.Host}
		}
		mu.Unlock()
		http.ServeContent(w, r, "file.bin", time.Time{}, bytes.NewReader(payload))
	}))
	t.Cleanup(server.Close)
	return server, func() capturedRequest {
		mu.Lock()
		defer mu.Unlock()
		if captured == nil {
			return capturedRequest{}
		}
		return *captured
	}
}

func newDomainHeaderDownloader(t *testing.T) *Downloader {
	t.Helper()
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func putDomainHeaderConfig(t *testing.T, d *Downloader, userAgent string, rules []*base.DomainHeaderRule) {
	t.Helper()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if userAgent != "" {
		cfg.ProtocolConfig["http"] = map[string]any{"userAgent": userAgent}
	}
	cfg.DomainHeaderRules = rules
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDownloaderDomainHeaderRulesApply(t *testing.T) {
	tests := []struct {
		name        string
		rules       []*base.DomainHeaderRule
		userAgent   string
		reqHeaders  map[string]string
		resolved    bool
		wantUA      string
		wantHost    string
		wantHeaders map[string]string
		wantAbsent  []string
	}{
		{
			name: "exact domain applies arbitrary headers and beats global user agent",
			rules: []*base.DomainHeaderRule{{
				Domain: "127.0.0.1",
				Headers: map[string]string{
					"User-Agent":    "Domain-UA/1.0",
					"Referer":       "https://ref.example/page",
					"Cookie":        "session=abc",
					"Authorization": "Bearer token",
					"Host":          "media.example.test",
					"X-Exact":       "1",
				},
			}},
			userAgent: "Global-UA",
			wantUA:    "Domain-UA/1.0",
			wantHost:  "media.example.test",
			wantHeaders: map[string]string{
				"Referer":       "https://ref.example/page",
				"Cookie":        "session=abc",
				"Authorization": "Bearer token",
				"X-Exact":       "1",
			},
		},
		{
			name: "wildcard rule applies to matching subdomain and not to lookalikes",
			rules: []*base.DomainHeaderRule{
				{Domain: "*.0.0.2", Headers: map[string]string{"X-Wrong": "1"}},
				{Domain: "*.0.0.1", Headers: map[string]string{"X-Wildcard": "yes"}},
			},
			userAgent:   "Global-UA",
			wantUA:      "Global-UA",
			wantHeaders: map[string]string{"X-Wildcard": "yes"},
			wantAbsent:  []string{"X-Wrong"},
		},
		{
			name: "task headers override domain rule headers",
			rules: []*base.DomainHeaderRule{{
				Domain: "*.0.0.1",
				Headers: map[string]string{
					"X-Shared":    "domain",
					"X-Rule-Only": "rule",
					"User-Agent":  "Domain-UA",
				},
			}},
			userAgent:  "Global-UA",
			reqHeaders: map[string]string{"X-Shared": "task", "user-agent": "Task-UA"},
			wantUA:     "Task-UA",
			wantHeaders: map[string]string{
				"X-Shared":    "task",
				"X-Rule-Only": "rule",
			},
		},
		{
			name:      "unmatched domain falls back to global user agent",
			rules:     []*base.DomainHeaderRule{{Domain: "example.com", Headers: map[string]string{"X-Exact": "1"}}},
			userAgent: "Global-UA",
			wantUA:    "Global-UA",
			wantAbsent: []string{
				"X-Exact",
			},
		},
		{
			name:      "empty rules keep existing behavior",
			rules:     nil,
			userAgent: "Global-UA",
			wantUA:    "Global-UA",
		},
		{
			name: "resolved task creation applies domain headers",
			rules: []*base.DomainHeaderRule{{
				Domain:  "*.0.0.1",
				Headers: map[string]string{"X-Resolved": "yes"},
			}},
			userAgent:   "Global-UA",
			resolved:    true,
			wantUA:      "Global-UA",
			wantHeaders: map[string]string{"X-Resolved": "yes"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, received := startDomainHeaderServer(t)
			d := newDomainHeaderDownloader(t)
			putDomainHeaderConfig(t, d, tt.userAgent, tt.rules)

			req := &base.Request{URL: server.URL + "/file.bin"}
			if tt.reqHeaders != nil {
				req.Extra = &httpProtocol.ReqExtra{Header: tt.reqHeaders}
			}
			dir := t.TempDir()
			var (
				id  string
				err error
			)
			if tt.resolved {
				rr, resolveErr := d.Resolve(req)
				if resolveErr != nil {
					t.Fatal(resolveErr)
				}
				id, err = d.CreateWithOptions(rr.ID, &base.Options{Path: dir})
			} else {
				id, err = d.CreateDirect(req, &base.Options{Path: dir})
			}
			if err != nil {
				t.Fatal(err)
			}
			waitForTaskStatus(t, d, id, base.DownloadStatusDone, 10*time.Second)

			got := received()
			if got.headers == nil {
				t.Fatal("server did not receive a request")
			}
			if ua := got.headers.Get("User-Agent"); ua != tt.wantUA {
				t.Fatalf("User-Agent = %q, want %q", ua, tt.wantUA)
			}
			if tt.wantHost != "" && got.host != tt.wantHost {
				t.Fatalf("Host = %q, want %q", got.host, tt.wantHost)
			}
			for key, want := range tt.wantHeaders {
				if value := got.headers.Get(key); value != want {
					t.Fatalf("header %s = %q, want %q", key, value, want)
				}
			}
			for _, key := range tt.wantAbsent {
				if value := got.headers.Get(key); value != "" {
					t.Fatalf("header %s = %q, want it absent", key, value)
				}
			}
		})
	}
}

func TestDownloaderDomainHeaderRulesPersistAcrossRestart(t *testing.T) {
	server, received := startDomainHeaderServer(t)
	storageDir := t.TempDir()

	d := NewDownloader(&DownloaderConfig{
		Storage:    NewBoltStorage(storageDir),
		StorageDir: storageDir,
		TempDir:    t.TempDir(),
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	putDomainHeaderConfig(t, d, "Global-UA", []*base.DomainHeaderRule{{
		Domain:  "127.0.0.1",
		Headers: map[string]string{"X-Persisted": "yes"},
	}})
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := NewDownloader(&DownloaderConfig{
		Storage:    NewBoltStorage(storageDir),
		StorageDir: storageDir,
		TempDir:    t.TempDir(),
	})
	if err := restarted.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	cfg, err := restarted.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.DomainHeaderRules) != 1 || cfg.DomainHeaderRules[0].Domain != "127.0.0.1" {
		t.Fatalf("persisted rules = %#v", cfg.DomainHeaderRules)
	}

	id, err := restarted.CreateDirect(&base.Request{URL: server.URL + "/file.bin"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, restarted, id, base.DownloadStatusDone, 10*time.Second)
	got := received()
	if value := got.headers.Get("X-Persisted"); value != "yes" {
		t.Fatalf("X-Persisted = %q, want yes", value)
	}
}

func TestDownloaderDomainHeaderRulesRejectInvalidConfig(t *testing.T) {
	d := newDomainHeaderDownloader(t)
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DomainHeaderRules = []*base.DomainHeaderRule{{
		Domain:  "127.0.0.1",
		Headers: map[string]string{"X-Bad": "value\r\nX-Injected: 1"},
	}}
	if err := d.PutConfig(cfg); err == nil {
		t.Fatal("PutConfig accepted a header injection rule")
	}
	after, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.DomainHeaderRules) != 0 {
		t.Fatalf("invalid config was persisted: %#v", after.DomainHeaderRules)
	}

	// A damaged config loaded from storage must not partially apply its
	// malformed rule while other valid rules still work.
	server, received := startDomainHeaderServer(t)
	d.configLock.Lock()
	d.cfg.DownloaderStoreConfig.DomainHeaderRules = []*base.DomainHeaderRule{
		{Domain: "127.0.0.1", Headers: map[string]string{"Bad Header": "x", "X-Broken": "1"}},
		{Domain: "*.0.0.1", Headers: map[string]string{"X-Valid": "1"}},
	}
	d.configLock.Unlock()
	id, err := d.CreateDirect(&base.Request{URL: server.URL + "/file.bin"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 10*time.Second)
	got := received()
	if value := got.headers.Get("X-Valid"); value != "1" {
		t.Fatalf("X-Valid = %q, want 1", value)
	}
	if value := got.headers.Get("X-Broken"); value != "" {
		t.Fatalf("invalid rule partially applied: X-Broken = %q", value)
	}
}

func TestDownloaderDomainHeaderRulesLeaveNonHTTPRequestsUntouched(t *testing.T) {
	d := newDomainHeaderDownloader(t)
	putDomainHeaderConfig(t, d, "", []*base.DomainHeaderRule{{
		Domain:  "example.com",
		Headers: map[string]string{"X-Domain": "1"},
	}})

	extra := map[string]any{"tlsMode": "implicit"}
	req := &base.Request{URL: "ftp://example.com/file.bin", Extra: extra}
	d.applyDomainHeaders(req)
	if !reflect.DeepEqual(req.Extra, extra) {
		t.Fatalf("non-HTTP request extra changed: %#v", req.Extra)
	}

	magnet := &base.Request{URL: "magnet:?xt=urn:btih:0123456789abcdef"}
	d.applyDomainHeaders(magnet)
	if magnet.Extra != nil {
		t.Fatalf("magnet request gained extra: %#v", magnet.Extra)
	}

	httpReq := &base.Request{URL: "http://example.com/file.bin"}
	d.applyDomainHeaders(httpReq)
	parsed, ok := httpReq.Extra.(*httpProtocol.ReqExtra)
	if !ok || parsed.Header["X-Domain"] != "1" {
		t.Fatalf("HTTP request did not receive domain headers: %#v", httpReq.Extra)
	}
}

func TestDownloaderDomainHeaderRulesDownloadedFile(t *testing.T) {
	payload := []byte("domain header file body")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != "abc" {
			http.Error(w, "missing token", http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "secret.txt", time.Time{}, bytes.NewReader(payload))
	}))
	t.Cleanup(server.Close)
	d := newDomainHeaderDownloader(t)
	putDomainHeaderConfig(t, d, "Global-UA", []*base.DomainHeaderRule{{
		Domain:  "127.0.0.1",
		Headers: map[string]string{"X-Token": "abc"},
	}})
	dir := t.TempDir()
	id, err := d.CreateDirect(&base.Request{URL: server.URL + "/secret.txt"}, &base.Options{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 10*time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "secret.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(payload) {
		t.Fatalf("downloaded file = %q, want %q", data, payload)
	}
}
