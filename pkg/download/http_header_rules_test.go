package download

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func startHTTPHeaderRuleServer(t *testing.T) (*httptest.Server, func() capturedRequest) {
	t.Helper()
	payload := bytes.Repeat([]byte("http-header-rule-payload-"), 256)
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

func newHTTPHeaderRuleDownloader(t *testing.T) *Downloader {
	t.Helper()
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func putHTTPHeaderRuleConfig(t *testing.T, d *Downloader, userAgent string, rules []*base.HTTPHeaderRule) {
	t.Helper()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if userAgent != "" {
		cfg.ProtocolConfig["http"] = map[string]any{"userAgent": userAgent}
	}
	cfg.HTTPHeaderRules = rules
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDownloaderHTTPHeaderRulesApply(t *testing.T) {
	tests := []struct {
		name        string
		rules       []*base.HTTPHeaderRule
		userAgent   string
		reqHeaders  map[string]string
		resolved    bool
		wantUA      string
		wantHost    string
		wantHeaders map[string]string
		wantAbsent  []string
	}{
		{
			name: "shorthand host applies arbitrary headers and beats global user agent",
			rules: []*base.HTTPHeaderRule{{
				Pattern: "127.0.0.1",
				Headers: map[string]string{
					"User-Agent":    "Rule-UA/1.0",
					"Referer":       "https://ref.example/page",
					"Cookie":        "session=abc",
					"Authorization": "Bearer token",
					"Host":          "media.example.test",
					"X-Exact":       "1",
				},
			}},
			userAgent: "Global-UA",
			wantUA:    "Rule-UA/1.0",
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
			rules: []*base.HTTPHeaderRule{
				{Pattern: "*.0.0.2", Headers: map[string]string{"X-Wrong": "1"}},
				{Pattern: "*.0.0.1", Headers: map[string]string{"X-Wildcard": "yes"}},
			},
			userAgent:   "Global-UA",
			wantUA:      "Global-UA",
			wantHeaders: map[string]string{"X-Wildcard": "yes"},
			wantAbsent:  []string{"X-Wrong"},
		},
		{
			name: "later rules override earlier ones and keep unrelated headers",
			rules: []*base.HTTPHeaderRule{
				{Pattern: "127.0.0.1", Headers: map[string]string{"X-Shared": "first", "X-First": "1"}},
				{Pattern: "*://127.0.0.1/*", Headers: map[string]string{"x-shared": "second", "X-Second": "2"}},
			},
			userAgent: "Global-UA",
			wantUA:    "Global-UA",
			wantHeaders: map[string]string{
				"X-Shared": "second",
				"X-First":  "1",
				"X-Second": "2",
			},
		},
		{
			name: "task headers override rule headers",
			rules: []*base.HTTPHeaderRule{{
				Pattern: "*.0.0.1",
				Headers: map[string]string{
					"X-Shared":    "rule",
					"X-Rule-Only": "rule",
					"User-Agent":  "Rule-UA",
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
			name:      "unmatched host falls back to global user agent",
			rules:     []*base.HTTPHeaderRule{{Pattern: "example.com", Headers: map[string]string{"X-Exact": "1"}}},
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
			name: "resolved task creation applies header rules",
			rules: []*base.HTTPHeaderRule{{
				Pattern: "*.0.0.1",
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
			server, received := startHTTPHeaderRuleServer(t)
			d := newHTTPHeaderRuleDownloader(t)
			putHTTPHeaderRuleConfig(t, d, tt.userAgent, tt.rules)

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

func TestDownloaderHTTPHeaderRulesFullPatternFiltersPathAndScheme(t *testing.T) {
	server, received := startHTTPHeaderRuleServer(t)
	serverURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	hostPort := serverURL.Host
	d := newHTTPHeaderRuleDownloader(t)
	putHTTPHeaderRuleConfig(t, d, "Global-UA", []*base.HTTPHeaderRule{
		{Pattern: "http://" + hostPort + "/files/*.zip", Headers: map[string]string{"X-Zip": "1"}},
		{Pattern: "https://" + hostPort + "/*", Headers: map[string]string{"X-Https": "1"}},
	})

	dir := t.TempDir()
	id, err := d.CreateDirect(&base.Request{URL: server.URL + "/files/a.zip"}, &base.Options{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 10*time.Second)
	got := received()
	if value := got.headers.Get("X-Zip"); value != "1" {
		t.Fatalf("X-Zip = %q, want 1", value)
	}
	if value := got.headers.Get("X-Https"); value != "" {
		t.Fatalf("https pattern applied to http request: X-Https = %q", value)
	}

	other, otherReceived := startHTTPHeaderRuleServer(t)
	d2 := newHTTPHeaderRuleDownloader(t)
	otherURL, err := url.Parse(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	putHTTPHeaderRuleConfig(t, d2, "Global-UA", []*base.HTTPHeaderRule{
		{Pattern: "http://" + otherURL.Host + "/files/*.zip", Headers: map[string]string{"X-Zip": "1"}},
	})
	id, err = d2.CreateDirect(&base.Request{URL: other.URL + "/other/a.zip"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, d2, id, base.DownloadStatusDone, 10*time.Second)
	if value := otherReceived().headers.Get("X-Zip"); value != "" {
		t.Fatalf("path filter applied to mismatched path: X-Zip = %q", value)
	}
}

func TestDownloaderHTTPHeaderRulesKeepMergedHeadersOnTask(t *testing.T) {
	server, received := startHTTPHeaderRuleServer(t)
	storageDir := t.TempDir()
	d := NewDownloader(&DownloaderConfig{
		Storage:    NewBoltStorage(storageDir),
		StorageDir: storageDir,
		TempDir:    t.TempDir(),
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	putHTTPHeaderRuleConfig(t, d, "Global-UA", []*base.HTTPHeaderRule{{
		Pattern: "127.0.0.1",
		Headers: map[string]string{"X-Merged": "original", "X-Keep": "yes"},
	}})
	id, err := d.CreateDirect(&base.Request{URL: server.URL + "/file.bin"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 10*time.Second)
	if value := received().headers.Get("X-Merged"); value != "original" {
		t.Fatalf("X-Merged = %q, want original", value)
	}
	task := d.GetTask(id)
	if task == nil || task.Meta == nil || task.Meta.Req == nil {
		t.Fatal("task request was not persisted")
	}
	extra, ok := task.Meta.Req.Extra.(*httpProtocol.ReqExtra)
	if !ok || extra.Header["X-Merged"] != "original" || extra.Header["X-Keep"] != "yes" {
		t.Fatalf("task request headers = %#v, want merged headers", task.Meta.Req.Extra)
	}

	// Editing the rule later must not rewrite headers already stored on the task.
	putHTTPHeaderRuleConfig(t, d, "Global-UA", []*base.HTTPHeaderRule{{
		Pattern: "127.0.0.1",
		Headers: map[string]string{"X-Merged": "updated"},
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
	restored := restarted.GetTask(id)
	if restored == nil || restored.Meta == nil || restored.Meta.Req == nil {
		t.Fatal("task request was not restored")
	}
	restoredExtra, ok := restored.Meta.Req.Extra.(*httpProtocol.ReqExtra)
	if !ok {
		if err := base.ParseReqExtra[httpProtocol.ReqExtra](restored.Meta.Req); err != nil {
			t.Fatal(err)
		}
		restoredExtra, ok = restored.Meta.Req.Extra.(*httpProtocol.ReqExtra)
	}
	if !ok || restoredExtra.Header["X-Merged"] != "original" || restoredExtra.Header["X-Keep"] != "yes" {
		t.Fatalf("restored task request headers = %#v, want original merged headers", restored.Meta.Req.Extra)
	}

	// New tasks pick up the edited rule.
	server2, received2 := startHTTPHeaderRuleServer(t)
	id2, err := restarted.CreateDirect(&base.Request{URL: server2.URL + "/file.bin"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, restarted, id2, base.DownloadStatusDone, 10*time.Second)
	if value := received2().headers.Get("X-Merged"); value != "updated" {
		t.Fatalf("new task X-Merged = %q, want updated", value)
	}
	if value := received2().headers.Get("X-Keep"); value != "" {
		t.Fatalf("new task kept removed header: X-Keep = %q", value)
	}
}

func TestDownloaderHTTPHeaderRulesPersistAcrossRestart(t *testing.T) {
	server, received := startHTTPHeaderRuleServer(t)
	storageDir := t.TempDir()

	d := NewDownloader(&DownloaderConfig{
		Storage:    NewBoltStorage(storageDir),
		StorageDir: storageDir,
		TempDir:    t.TempDir(),
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	putHTTPHeaderRuleConfig(t, d, "Global-UA", []*base.HTTPHeaderRule{{
		Pattern: "127.0.0.1",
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
	if len(cfg.HTTPHeaderRules) != 1 || cfg.HTTPHeaderRules[0].Pattern != "127.0.0.1" {
		t.Fatalf("persisted rules = %#v", cfg.HTTPHeaderRules)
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

func TestDownloaderHTTPHeaderRulesRejectInvalidConfig(t *testing.T) {
	d := newHTTPHeaderRuleDownloader(t)
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTPHeaderRules = []*base.HTTPHeaderRule{{
		Pattern: "127.0.0.1",
		Headers: map[string]string{"X-Bad": "value\r\nX-Injected: 1"},
	}}
	if err := d.PutConfig(cfg); err == nil {
		t.Fatal("PutConfig accepted a header injection rule")
	}
	after, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.HTTPHeaderRules) != 0 {
		t.Fatalf("invalid config was persisted: %#v", after.HTTPHeaderRules)
	}

	// A damaged config loaded from storage must not partially apply its
	// malformed rule while other valid rules still work.
	server, received := startHTTPHeaderRuleServer(t)
	d.configLock.Lock()
	d.cfg.DownloaderStoreConfig.HTTPHeaderRules = []*base.HTTPHeaderRule{
		{Pattern: "127.0.0.1", Headers: map[string]string{"Bad Header": "x", "X-Broken": "1"}},
		{Pattern: "*.0.0.1", Headers: map[string]string{"X-Valid": "1"}},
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

func TestDownloaderHTTPHeaderRulesLeaveNonHTTPRequestsUntouched(t *testing.T) {
	d := newHTTPHeaderRuleDownloader(t)
	putHTTPHeaderRuleConfig(t, d, "", []*base.HTTPHeaderRule{{
		Pattern: "example.com",
		Headers: map[string]string{"X-Match": "1"},
	}})

	extra := map[string]any{"tlsMode": "implicit"}
	req := &base.Request{URL: "ftp://example.com/file.bin", Extra: extra}
	d.applyHTTPHeaderRules(req)
	if !reflect.DeepEqual(req.Extra, extra) {
		t.Fatalf("non-HTTP request extra changed: %#v", req.Extra)
	}

	magnet := &base.Request{URL: "magnet:?xt=urn:btih:0123456789abcdef"}
	d.applyHTTPHeaderRules(magnet)
	if magnet.Extra != nil {
		t.Fatalf("magnet request gained extra: %#v", magnet.Extra)
	}

	httpReq := &base.Request{URL: "http://example.com/file.bin"}
	d.applyHTTPHeaderRules(httpReq)
	parsed, ok := httpReq.Extra.(*httpProtocol.ReqExtra)
	if !ok || parsed.Header["X-Match"] != "1" {
		t.Fatalf("HTTP request did not receive rule headers: %#v", httpReq.Extra)
	}
}

func TestDownloaderHTTPHeaderRulesDownloadedFile(t *testing.T) {
	payload := []byte("http header rule file body")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != "abc" {
			http.Error(w, "missing token", http.StatusForbidden)
			return
		}
		http.ServeContent(w, r, "secret.txt", time.Time{}, bytes.NewReader(payload))
	}))
	t.Cleanup(server.Close)
	d := newHTTPHeaderRuleDownloader(t)
	putHTTPHeaderRuleConfig(t, d, "Global-UA", []*base.HTTPHeaderRule{{
		Pattern: "127.0.0.1",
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
