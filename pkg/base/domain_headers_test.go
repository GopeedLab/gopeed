package base

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDomainHeaderRulesJSON(t *testing.T) {
	cfg := &DownloaderStoreConfig{
		DomainHeaderRules: []*DomainHeaderRule{
			{
				Domain:  "example.com",
				Headers: map[string]string{"User-Agent": "Example/1.0"},
			},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"domainHeaderRules":[{"domain":"example.com","headers":{"User-Agent":"Example/1.0"}}]`) {
		t.Fatalf("unexpected json: %s", data)
	}
	var decoded DownloaderStoreConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.DomainHeaderRules, cfg.DomainHeaderRules) {
		t.Fatalf("decoded rules = %#v, want %#v", decoded.DomainHeaderRules, cfg.DomainHeaderRules)
	}
}

func TestDownloaderStoreConfig_ValidateDomainHeaderRules(t *testing.T) {
	tests := []struct {
		name    string
		rules   []*DomainHeaderRule
		wantErr string
	}{
		{
			name: "empty config stays valid",
		},
		{
			name: "exact domain and arbitrary headers",
			rules: []*DomainHeaderRule{
				{
					Domain: "Example.com",
					Headers: map[string]string{
						"User-Agent":    "Example/1.0",
						"Referer":       "https://example.com/page",
						"Cookie":        "a=b",
						"Authorization": "Bearer token",
						"Host":          "cdn.example.com",
						"X-Empty":       "",
					},
				},
			},
		},
		{
			name: "wildcard and IPv4 domain",
			rules: []*DomainHeaderRule{
				{Domain: "*.example.org", Headers: map[string]string{"X-A": "1"}},
				{Domain: "127.0.0.1", Headers: map[string]string{"X-B": "2"}},
				{Domain: "*.0.0.1", Headers: map[string]string{"X-C": "3"}},
				{Domain: "::1", Headers: map[string]string{"X-D": "4"}},
			},
		},
		{
			name:    "nil rule",
			rules:   []*DomainHeaderRule{nil},
			wantErr: "rule is empty",
		},
		{
			name:    "empty domain",
			rules:   []*DomainHeaderRule{{Domain: " ", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "domain is required",
		},
		{
			name:    "scheme is not a domain",
			rules:   []*DomainHeaderRule{{Domain: "https://example.com", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "path is not a domain",
			rules:   []*DomainHeaderRule{{Domain: "example.com/path", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "port is rejected",
			rules:   []*DomainHeaderRule{{Domain: "example.com:8080", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "must not include a port",
		},
		{
			name:    "bare wildcard is rejected",
			rules:   []*DomainHeaderRule{{Domain: "*", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "wildcard in the middle is rejected",
			rules:   []*DomainHeaderRule{{Domain: "a.*.example.com", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "is invalid",
		},
		{
			name:    "wildcard IP is rejected",
			rules:   []*DomainHeaderRule{{Domain: "*.127.0.0.1", Headers: map[string]string{"X-A": "1"}}},
			wantErr: "wildcard cannot be used",
		},
		{
			name:    "invalid header name",
			rules:   []*DomainHeaderRule{{Domain: "example.com", Headers: map[string]string{"Bad Header": "1"}}},
			wantErr: "invalid header name",
		},
		{
			name:    "header injection in value",
			rules:   []*DomainHeaderRule{{Domain: "example.com", Headers: map[string]string{"X-A": "1\r\nX-B: 2"}}},
			wantErr: "invalid header value",
		},
		{
			name: "duplicate case-insensitive header names",
			rules: []*DomainHeaderRule{{
				Domain:  "example.com",
				Headers: map[string]string{"User-Agent": "a", "user-agent": "b"},
			}},
			wantErr: "duplicate header name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &DownloaderStoreConfig{DomainHeaderRules: tt.rules}
			err := cfg.ValidateDomainHeaderRules()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateDomainHeaderRules() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateDomainHeaderRules() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestDownloaderStoreConfig_DomainHeadersForURL(t *testing.T) {
	cfg := &DownloaderStoreConfig{
		DomainHeaderRules: []*DomainHeaderRule{
			{Domain: "example.com", Headers: map[string]string{"X-Scope": "exact-root", "X-Exact": "1"}},
			{Domain: "*.example.org", Headers: map[string]string{"X-Scope": "wildcard", "X-Wild": "1", "X-Order": "wildcard"}},
			{Domain: "*.sub.example.org", Headers: map[string]string{"X-Scope": "deep", "X-Deep": "1"}},
			{Domain: "media.example.org", Headers: map[string]string{"X-Order": "exact", "X-Media": "1"}},
			{Domain: "*.0.0.1", Headers: map[string]string{"X-Local": "wildcard"}},
			{Domain: "127.0.0.1", Headers: map[string]string{"X-Local": "exact"}},
			{Domain: "example.net", Headers: map[string]string{"X-Net": "1"}},
			{Domain: "example.net", Headers: map[string]string{"X-Net": "2", "X-Net-Later": "1"}},
			// Invalid rules and headers are ignored, not partially applied.
			{Domain: "bad host", Headers: map[string]string{"X-Bad": "1"}},
			{Domain: "example.net", Headers: map[string]string{"Bad Header": "1", "X-Net": "broken"}},
		},
	}

	tests := []struct {
		name string
		url  string
		want map[string]string
	}{
		{
			name: "exact domain ignores case port path and trailing dot",
			url:  "HTTPS://Example.COM:8443/download/file.zip?q=1",
			want: map[string]string{"X-Scope": "exact-root", "X-Exact": "1"},
		},
		{
			name: "exact rule does not match subdomains",
			url:  "http://sub.example.com/file",
			want: nil,
		},
		{
			name: "exact rule does not match lookalike suffix",
			url:  "http://notexample.com/file",
			want: nil,
		},
		{
			name: "wildcard matches subdomains",
			url:  "http://cdn.example.org/file",
			want: map[string]string{"X-Scope": "wildcard", "X-Wild": "1", "X-Order": "wildcard"},
		},
		{
			name: "wildcard matches multiple labels",
			url:  "http://a.b.example.org/file",
			want: map[string]string{"X-Scope": "wildcard", "X-Wild": "1", "X-Order": "wildcard"},
		},
		{
			name: "wildcard does not match the apex domain",
			url:  "http://example.org/file",
			want: nil,
		},
		{
			name: "wildcard does not match lookalike suffix",
			url:  "http://evil-example.org/file",
			want: nil,
		},
		{
			name: "nested wildcard merges and overrides broader wildcard",
			url:  "http://x.sub.example.org/file",
			want: map[string]string{
				"X-Scope": "deep",
				"X-Wild":  "1",
				"X-Order": "wildcard",
				"X-Deep":  "1",
			},
		},
		{
			name: "exact rule beats wildcard rule",
			url:  "http://media.example.org/file",
			want: map[string]string{
				"X-Scope": "wildcard",
				"X-Wild":  "1",
				"X-Order": "exact",
				"X-Media": "1",
			},
		},
		{
			name: "exact IP beats wildcard IP suffix",
			url:  "http://127.0.0.1:9000/file",
			want: map[string]string{"X-Local": "exact"},
		},
		{
			name: "later rule wins same-domain ties",
			url:  "http://example.net/file",
			want: map[string]string{"X-Net": "2", "X-Net-Later": "1"},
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
			got := cfg.DomainHeadersForURL(tt.url)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("DomainHeadersForURL(%q) = %#v, want %#v", tt.url, got, tt.want)
			}
		})
	}
}

func TestDownloaderStoreConfig_MergeDomainHeaderRules(t *testing.T) {
	rules := []*DomainHeaderRule{{Domain: "example.com", Headers: map[string]string{"X-A": "1"}}}
	cfg := (&DownloaderStoreConfig{}).Merge(&DownloaderStoreConfig{DomainHeaderRules: rules})
	if !reflect.DeepEqual(cfg.DomainHeaderRules, rules) {
		t.Fatalf("Merge did not keep existing rules: %#v", cfg.DomainHeaderRules)
	}
	empty := []*DomainHeaderRule{}
	cfg = (&DownloaderStoreConfig{DomainHeaderRules: empty}).Merge(&DownloaderStoreConfig{DomainHeaderRules: rules})
	if len(cfg.DomainHeaderRules) != 0 {
		t.Fatalf("explicit empty rules must win, got %#v", cfg.DomainHeaderRules)
	}
}
