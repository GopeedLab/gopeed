package rest

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestAcceptsGzip(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{"simple gzip", []string{"gzip"}, true},
		{"case insensitive", []string{"GZIP"}, true},
		{"with other codings", []string{"br, gzip;q=1.0, deflate"}, true},
		{"explicit zero quality", []string{"gzip;q=0"}, false},
		{"unparsable quality value", []string{"gzip;q=abc"}, false},
		{"overflow quality value", []string{"gzip;q=1e999"}, false},
		{"nan quality value", []string{"gzip;q=NaN"}, false},
		{"explicit zero float quality", []string{"gzip;q=0.0"}, false},
		{"spaces and case in quality param", []string{"br, gzip ; Q = 0.000"}, false},
		{"quality after other param", []string{"gzip;level=1;q=0"}, false},
		{"substring xgzip", []string{"xgzip"}, false},
		{"substring not-gzip", []string{"not-gzip"}, false},
		{"prefix gzip2", []string{"gzip2"}, false},
		{"empty header", nil, false},
		{"multiple header lines with gzip", []string{"br", "gzip"}, true},
		{"multiple header lines all declining gzip", []string{"gzip;q=0", "deflate"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			for _, v := range tt.values {
				h.Add("Accept-Encoding", v)
			}
			if got := acceptsGzip(h); got != tt.want {
				t.Fatalf("acceptsGzip(%q) = %v, want %v", tt.values, got, tt.want)
			}
		})
	}
}

func TestWebAssetsGzipNegotiation(t *testing.T) {
	content := []byte(strings.Repeat("console.log('hello world');\n", 64))
	h := newWebAssetsHandler(fstest.MapFS{
		"main.dart.js": {Data: content},
	}, false)
	srv := httptest.NewServer(h)
	defer srv.Close()

	tests := []struct {
		name           string
		acceptEncoding []string
		rangeHeader    string
		wantStatus     int
		wantGzip       bool
		wantRange      bool
	}{
		{"gzip accepted", []string{"gzip"}, "", http.StatusOK, true, false},
		{"identity requested", nil, "", http.StatusOK, false, false},
		{"q=0 declines gzip", []string{"gzip;q=0"}, "", http.StatusOK, false, false},
		{"substring xgzip declines gzip", []string{"xgzip"}, "", http.StatusOK, false, false},
		{"multiple accept-encoding lines", []string{"br", "gzip"}, "", http.StatusOK, true, false},
		{"range request served uncompressed", []string{"gzip"}, "bytes=10-109", http.StatusPartialContent, false, true},
		{"uppercase GZIP compresses", []string{"GZIP"}, "", http.StatusOK, true, false},
		{"multiple lines with q=0 declines gzip", []string{"br", "gzip;q=0"}, "", http.StatusOK, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+"/main.dart.js", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range tt.acceptEncoding {
				req.Header.Add("Accept-Encoding", v)
			}
			if tt.rangeHeader != "" {
				req.Header.Set("Range", tt.rangeHeader)
			}
			resp, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if gotVary := resp.Header.Get("Vary"); gotVary != "Accept-Encoding" {
				t.Fatalf("Vary = %q, want Accept-Encoding", gotVary)
			}
			gotEncoding := resp.Header.Get("Content-Encoding")
			if tt.wantGzip {
				if gotEncoding != "gzip" {
					t.Fatalf("Content-Encoding = %q, want gzip", gotEncoding)
				}
				gz, err := gzip.NewReader(resp.Body)
				if err != nil {
					t.Fatalf("gzip.NewReader: %v", err)
				}
				body, err := io.ReadAll(gz)
				gz.Close()
				if err != nil {
					t.Fatalf("read gzip body: %v", err)
				}
				if string(body) != string(content) {
					t.Fatalf("decompressed body length = %d, want %d", len(body), len(content))
				}
				return
			}

			if gotEncoding != "" {
				t.Fatalf("Content-Encoding = %q, want empty", gotEncoding)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			wantBody := content
			if tt.wantRange {
				wantBody = content[10:110]
			}
			if string(body) != string(wantBody) {
				t.Fatalf("body length = %d, want %d", len(body), len(wantBody))
			}
		})
	}
}
