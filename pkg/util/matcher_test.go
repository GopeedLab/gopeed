package util

import "testing"

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern string
		urls    []string
		want    bool
	}{
		{"*://*/*", []string{"https://www.google.com/", "http://example.org/foo/bar.html"}, true},
		{"https://*/*", []string{"https://www.google.com", "https://example.org/foo/bar.html"}, true},
		{"*://www.google.com", []string{"https://www.google.com/", "https://www.google.com"}, true},
		{"*://*.google.com/", []string{"https://a.www.google.com/", "https://c.www.google.com/", "https://www.google.com/"}, true},
		{"https://*.google.com/*", []string{"https://google.com/", "https://google.com/foo"}, true},
		{"https://*.google.com/*", []string{"https://notgoogle.com/", "https://google.com.evil.org/"}, false},
		{"https://*/foo*", []string{"https://www.google.com/foo", "https://example.com/foo/bar.html"}, true},
		{"https://www.google.com/*/b/*", []string{"https://www.google.com/a/b", "https://www.google.com/a/b/c"}, true},
		{"https://*.google.com/foo*bar", []string{"https://www.google.com/foo/baz/bar", "https://docs.google.com/foobar"}, true},
		{"https://www.google.com/*abc*", []string{"https://www.google.com/abc", "https://www.google.com/123abc", "https://www.google.com/abc456", "https://www.google.com/123abc456"}, true},
		{"https://example.org/foo/bar.html", []string{"https://example.org/foo/bar.html"}, true},
		{"https://example.org/files/*.zip", []string{"https://example.org/files/manual.zip"}, true},
		{"https://example.org/files/*.zip", []string{"https://example.org/files/manualXzip"}, false},
		{"http://127.0.0.1/*", []string{"http://127.0.0.1/", "http://127.0.0.1/foo/bar.html"}, true},
		{"*://mail.google.com/*", []string{"http://mail.google.com/foo/baz/bar", "https://mail.google.com/foobar"}, true},
		{"https://www.google.com/", []string{"http://www.google.com/"}, false},
		{"www.google.com/", []string{"http://www.google.com/", "https://www.google.com/"}, false},
		{"www.google.com/*c", []string{"https://www.google.com/a", "https://www.google.com/b"}, false},
		{"https://*.example.org/*", []string{"https://www.google.com", "https://docs.google.com"}, false},
		{"https://example.org/*.zip", []string{"https://example.org/file.zip", "https://example.org/a/b.zip"}, true},
		{"https://example.org/*.zip", []string{"https://example.org/archivezip", "https://example.org/fileXzip"}, false},
		{"*://example.org/*", []string{"https://EXAMPLE.org/file.zip", "https://Example.Org/"}, true},
		{"*://*.Example.org/*", []string{"https://cdn.example.org/file.zip", "https://CDN.EXAMPLE.ORG/file.zip"}, true},
		{"*://example.org/*", []string{"https://example.org:8443/file.zip"}, true},
		{"http://localhost:8080/*", []string{"http://localhost:8080/file.zip", "http://LOCALHOST:8080/"}, true},
		{"http://localhost:8080/*", []string{"http://localhost/file.zip", "http://localhost:8081/file.zip"}, false},
		{"http://localhost:*/*", []string{"http://localhost/file.zip", "http://localhost:8081/file.zip"}, true},
		{"https://example.org:443/*", []string{"https://example.org/file.zip", "https://example.org:443/file.zip"}, true},
		{"http://[::1]/*", []string{"http://[::1]/file.zip", "http://[::1]:8080/file.zip"}, true},
		{"http://[::1]:8080/*", []string{"http://[::1]:8080/file.zip"}, true},
		{"http://[::1]:8080/*", []string{"http://[::1]/file.zip", "http://[::2]:8080/file.zip"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			for _, url := range tt.urls {
				if got := Match(tt.pattern, url); got != tt.want {
					t.Errorf("Match() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestMatchMagnet(t *testing.T) {
	const magnetURL = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=example.zip"
	tests := []struct {
		name    string
		pattern string
		url     string
		want    bool
	}{
		{"scheme wildcard", "magnet:*", magnetURL, true},
		{"query wildcard", "magnet:?*", magnetURL, true},
		{"info hash wildcard", "magnet:?xt=urn:btih:*", magnetURL, true},
		{"exact URI", magnetURL, magnetURL, true},
		{"encoded name", "magnet:?*&dn=example%20file.zip", "magnet:?xt=urn:btih:abc&dn=example%20file.zip", true},
		{"literal query punctuation", "magnet:?*&dn=a+b[1].zip", "magnet:?xt=urn:btih:abc&dn=a+b[1].zip", true},
		{"literal question mark", "magnet:?*", "magnet:xt=urn:btih:abc", false},
		{"literal dot", "magnet:?*&dn=example.zip", "magnet:?xt=urn:btih:abc&dn=exampleXzip", false},
		{"different hash type", "magnet:?xt=urn:btmh:*", magnetURL, false},
		{"different hash", "magnet:?xt=urn:btih:other*", magnetURL, false},
		{"different scheme", "magnet:*", "https://example.org/file.zip", false},
		{"invalid URI", "magnet:*", "magnet:\x00", false},
		{"existing catch-all", "*://*/*", magnetURL, true},
		{"existing magnet pattern", "magnet://*", magnetURL, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(tt.pattern, tt.url); got != tt.want {
				t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.url, got, tt.want)
			}
		})
	}
}

func TestMatchHTTPURL(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		url     string
		want    bool
	}{
		{"shorthand host matches http and https", "example.com", "http://example.com/file.zip", true},
		{"shorthand host matches any path and port", "example.com", "https://example.com:8443/a/b.zip", true},
		{"shorthand host does not match subdomain", "example.com", "https://cdn.example.com/file.zip", false},
		{"shorthand wildcard matches apex", "*.example.com", "https://example.com/file.zip", true},
		{"shorthand wildcard matches nested subdomain", "*.example.com", "https://a.b.example.com/file.zip", true},
		{"shorthand wildcard does not match lookalike", "*.example.com", "https://notexample.com/file.zip", false},
		{"origin shorthand matches https", "https://example.com", "https://example.com/file.zip", true},
		{"origin shorthand does not match http", "https://example.com", "http://example.com/file.zip", false},
		{"origin shorthand does not match other host", "https://example.com", "https://other.com/file.zip", false},
		{"full pattern filters scheme", "https://example.com/*", "http://example.com/file.zip", false},
		{"full pattern filters port", "https://example.com:8443/*", "https://example.com:9443/file.zip", false},
		{"full pattern matches port", "https://example.com:8443/*", "https://example.com:8443/file.zip", true},
		{"full pattern without port matches any port", "https://example.com/*", "https://example.com:8443/file.zip", true},
		{"full pattern filters path", "https://example.com:8443/files/*.zip", "https://example.com:8443/files/a.zip", true},
		{"full pattern rejects other path", "https://example.com:8443/files/*.zip", "https://example.com:8443/other/a.zip", false},
		{"full pattern rejects non zip", "https://example.com:8443/files/*.zip", "https://example.com:8443/files/a.txt", false},
		{"full pattern matches subdomain wildcard", "*://*.example.com/files/*", "https://cdn.example.com/files/a.zip", true},
		{"non-http ftp url is not matched", "*://example.com/*", "ftp://example.com/file.zip", false},
		{"magnet url is not matched", "*://*/*", "magnet:?xt=urn:btih:abc", false},
		{"missing host is not matched", "*://*/*", "http:///file.zip", false},
		{"invalid pattern is not matched", "https://", "https://example.com/file.zip", false},
		{"unsupported scheme pattern is not matched", "ftp://example.com/*", "ftp://example.com/file.zip", false},
		{"unsupported scheme pattern does not match http", "ftp://example.com/*", "http://example.com/file.zip", false},
		{"scheme-less path is not matched", "example.com/file", "https://example.com/file", false},
		{"bare wildcard pattern is not matched", "*", "https://example.com/file", false},
		{"wildcard IP pattern is not matched", "*.127.0.0.1", "http://127.0.0.1/file", false},
		{"invalid port is not matched", "http://example.com:99999/*", "http://example.com/file", false},
		{"ipv6 bracket pattern matches", "http://[::1]:8080/*", "http://[::1]:8080/file.zip", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MatchHTTPURL(tt.pattern, tt.url); got != tt.want {
				t.Errorf("MatchHTTPURL(%q, %q) = %v, want %v", tt.pattern, tt.url, got, tt.want)
			}
		})
	}
}

func TestNormalizeHTTPMatchPattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
		wantErr bool
	}{
		{"example.com", "*://example.com/*", false},
		{"*.example.com", "*://*.example.com/*", false},
		{"https://example.com", "https://example.com/*", false},
		{"https://example.com:8443/files/*.zip", "https://example.com:8443/files/*.zip", false},
		{"*://example.com", "*://example.com/*", false},
		{"HTTPS://Example.com", "https://Example.com/*", false},
		{"", "", true},
		{"example.com/path", "", true},
		{"*", "", true},
		{"ftp://example.com/*", "", true},
		{"https://", "", true},
		{"*.127.0.0.1", "", true},
		{"http://example.com:0/*", "", true},
		{"http://example.com:99999/*", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			got, err := NormalizeHTTPMatchPattern(tt.pattern)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("NormalizeHTTPMatchPattern(%q) error = nil, want error", tt.pattern)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeHTTPMatchPattern(%q) error = %v", tt.pattern, err)
			}
			if got != tt.want {
				t.Fatalf("NormalizeHTTPMatchPattern(%q) = %q, want %q", tt.pattern, got, tt.want)
			}
		})
	}
}
