package base

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestHTTPHeaderRulesJSON(t *testing.T) {
	cfg := &DownloaderStoreConfig{
		HTTPHeaderRules: []*HTTPHeaderRule{
			{
				Pattern: "https://example.com/files/*",
				Headers: map[string]string{"User-Agent": "Example/1.0"},
			},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"httpHeaderRules":[{"pattern":"https://example.com/files/*","headers":{"User-Agent":"Example/1.0"}}]`) {
		t.Fatalf("unexpected json: %s", data)
	}
	var decoded DownloaderStoreConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.HTTPHeaderRules, cfg.HTTPHeaderRules) {
		t.Fatalf("decoded rules = %#v, want %#v", decoded.HTTPHeaderRules, cfg.HTTPHeaderRules)
	}
}

func TestDownloaderStoreConfig_ValidateHTTPHeaderRules(t *testing.T) {
	tests := []struct {
		name    string
		rules   []*HTTPHeaderRule
		wantErr string
	}{
		{
			name: "empty config stays valid",
		},
		{
			name: "supported patterns and arbitrary headers",
			rules: []*HTTPHeaderRule{
				{
					Pattern: "Example.com",
					Headers: map[string]string{
						"User-Agent":    "Example/1.0",
						"Referer":       "https://example.com/page",
						"Cookie":        "a=b",
						"Authorization": "Bearer token",
						"Host":          "cdn.example.com",
						"X-Empty":       "",
					},
				},
				{Pattern: "*.example.org", Headers: map[string]string{"X-A": "1"}},
				{Pattern: "https://example.com", Headers: map[string]string{"X-B": "2"}},
				{Pattern: "https://example.com:8443/files/*.zip", Headers: map[string]string{"X-C": "3"}},
				{Pattern: "http://127.0.0.1:8080/*", Headers: map[string]string{"X-D": "4"}},
				{Pattern: "http://[::1]/*", Headers: map[string]string{"X-E": "5"}},
			},
		},
		{
			name:    "nil rule",
			rules:   []*HTTPHeaderRule{nil},
			wantErr: "rule is empty",
		},
		{
			name:    "empty pattern",
			rules:   []*HTTPHeaderRule{{Pattern: " ", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "pattern is required",
		},
		{
			name:    "scheme-less path is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "example.com/path", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "unsupported scheme is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "ftp://example.com/*", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "bare wildcard is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "*", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "wildcard in the middle is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "a.*.example.com", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "wildcard IP is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "*.127.0.0.1", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "invalid port is rejected",
			rules:   []*HTTPHeaderRule{{Pattern: "https://example.com:99999/*", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "invalid header name",
			rules:   []*HTTPHeaderRule{{Pattern: "example.com", Headers: map[string]string{"Bad Header": "1"}}},
			wantErr: "invalid header name",
		},
		{
			name:    "header injection in value",
			rules:   []*HTTPHeaderRule{{Pattern: "example.com", Headers: map[string]string{"X-A": "1\r\nX-B: 2"}}},
			wantErr: "invalid header value",
		},
		{
			name: "duplicate case-insensitive header names",
			rules: []*HTTPHeaderRule{{
				Pattern: "example.com",
				Headers: map[string]string{"User-Agent": "a", "user-agent": "b"},
			}},
			wantErr: "duplicate header name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &DownloaderStoreConfig{HTTPHeaderRules: tt.rules}
			err := cfg.ValidateHTTPHeaderRules()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateHTTPHeaderRules() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateHTTPHeaderRules() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestDownloaderStoreConfig_HTTPHeaderRulesForURL(t *testing.T) {
	cfg := &DownloaderStoreConfig{
		HTTPHeaderRules: []*HTTPHeaderRule{
			{Pattern: "example.com", Headers: map[string]string{"X-Shorthand": "1", "X-Order": "shorthand"}},
			{Pattern: "*.example.com", Headers: map[string]string{"X-Wildcard": "1", "X-Order": "wildcard"}},
			{Pattern: "https://example.com", Headers: map[string]string{"X-Origin": "https"}},
			{Pattern: "https://example.com:8443/files/*.zip", Headers: map[string]string{"X-Full": "1"}},
			{Pattern: "*://*.example.org/*", Headers: map[string]string{"X-Org": "1"}},
			{Pattern: "http://127.0.0.1:9000/*", Headers: map[string]string{"X-Local": "1"}},
			// Invalid rules are ignored, not partially applied.
			{Pattern: "bad host/file", Headers: map[string]string{"X-Bad": "1"}},
			{Pattern: "example.com", Headers: map[string]string{"Bad Header": "1", "X-Order": "broken"}},
		},
	}

	tests := []struct {
		name string
		url  string
		want map[string]string
	}{
		{
			name: "shorthand matches http while later wildcard overrides shared header",
			url:  "http://example.com/download/file.zip",
			want: map[string]string{"X-Shorthand": "1", "X-Wildcard": "1", "X-Order": "wildcard"},
		},
		{
			name: "origin shorthand narrows to https",
			url:  "https://example.com/files/a.zip",
			want: map[string]string{
				"X-Shorthand": "1",
				"X-Wildcard":  "1",
				"X-Origin":    "https",
				"X-Order":     "wildcard",
			},
		},
		{
			name: "subdomain only matches wildcard and later rules win",
			url:  "https://cdn.example.com/files/a.zip",
			want: map[string]string{
				"X-Wildcard": "1",
				"X-Order":    "wildcard",
			},
		},
		{
			name: "full pattern filters port and path",
			url:  "https://example.com:8443/files/a.zip",
			want: map[string]string{
				"X-Shorthand": "1",
				"X-Wildcard":  "1",
				"X-Origin":    "https",
				"X-Full":      "1",
				"X-Order":     "wildcard",
			},
		},
		{
			name: "full pattern rejects other port",
			url:  "https://example.com:9443/files/a.zip",
			want: map[string]string{
				"X-Shorthand": "1",
				"X-Wildcard":  "1",
				"X-Origin":    "https",
				"X-Order":     "wildcard",
			},
		},
		{
			name: "full pattern rejects other path",
			url:  "https://example.com:8443/other/a.zip",
			want: map[string]string{
				"X-Shorthand": "1",
				"X-Wildcard":  "1",
				"X-Origin":    "https",
				"X-Order":     "wildcard",
			},
		},
		{
			name: "wildcard matches apex and nested subdomains",
			url:  "http://a.b.example.org/file",
			want: map[string]string{"X-Org": "1"},
		},
		{
			name: "wildcard matches apex itself",
			url:  "http://example.org/file",
			want: map[string]string{"X-Org": "1"},
		},
		{
			name: "unrelated host is not matched",
			url:  "https://example.net/file",
			want: nil,
		},
		{
			name: "lookalike suffix is not matched",
			url:  "https://notexample.com/file",
			want: nil,
		},
		{
			name: "port filtering",
			url:  "http://127.0.0.1:9000/file",
			want: map[string]string{"X-Local": "1"},
		},
		{
			name: "port mismatch is not matched",
			url:  "http://127.0.0.1:9001/file",
			want: nil,
		},
		{
			name: "non-http schemes are not matched",
			url:  "ftp://example.com/file",
			want: nil,
		},
		{
			name: "magnet link is not matched",
			url:  "magnet:?xt=urn:btih:abc",
			want: nil,
		},
		{
			name: "missing host is not matched",
			url:  "http:///file",
			want: nil,
		},
		{
			name: "invalid url is not matched",
			url:  "http://exa mple.com/file",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cfg.HTTPHeaderRulesForURL(tt.url)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("HTTPHeaderRulesForURL(%q) = %#v, want %#v", tt.url, got, tt.want)
			}
		})
	}
}

func TestDownloaderStoreConfig_HTTPHeaderRuleOrder(t *testing.T) {
	first := &HTTPHeaderRule{Pattern: "*://*.example.com/*", Headers: map[string]string{"X-Shared": "first", "X-Keep": "keep"}}
	second := &HTTPHeaderRule{Pattern: "https://example.com/private/*", Headers: map[string]string{"x-shared": "second", "X-Later": "later"}}
	reordered := &DownloaderStoreConfig{HTTPHeaderRules: []*HTTPHeaderRule{second, first}}
	want := map[string]string{"X-Shared": "first", "X-Keep": "keep", "X-Later": "later"}
	if got := reordered.HTTPHeaderRulesForURL("https://example.com/private/file.zip"); !reflect.DeepEqual(got, want) {
		t.Fatalf("HTTPHeaderRulesForURL() = %#v, want %#v", got, want)
	}
}

func TestDownloaderStoreConfig_MergeHTTPHeaderRules(t *testing.T) {
	rules := []*HTTPHeaderRule{{Pattern: "example.com", Headers: map[string]string{"X-A": "1"}}}
	cfg := (&DownloaderStoreConfig{}).Merge(&DownloaderStoreConfig{HTTPHeaderRules: rules})
	if !reflect.DeepEqual(cfg.HTTPHeaderRules, rules) {
		t.Fatalf("Merge did not keep existing rules: %#v", cfg.HTTPHeaderRules)
	}
	empty := []*HTTPHeaderRule{}
	cfg = (&DownloaderStoreConfig{HTTPHeaderRules: empty}).Merge(&DownloaderStoreConfig{HTTPHeaderRules: rules})
	if len(cfg.HTTPHeaderRules) != 0 {
		t.Fatalf("explicit empty rules must win, got %#v", cfg.HTTPHeaderRules)
	}
}
