package rest

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"strconv"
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

func TestWebAssetsGzipBodylessResponses(t *testing.T) {
	mainJS := []byte(strings.Repeat("console.log('hello world');\n", 64))
	h := newWebAssetsHandler(fstest.MapFS{
		"index.html":            {Data: []byte(`<script src="flutter_bootstrap.js"></script>`)},
		"main.dart.js":          {Data: mainJS},
		"empty.txt":             {Data: nil},
		"assets/fonts/icon.otf": {Data: []byte("first font")},
	}, true)

	srv := httptest.NewServer(h)
	defer srv.Close()
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// Obtain the ETag for a cached asset first.
	seedReq, err := http.NewRequest(http.MethodGet, srv.URL+"/assets/fonts/icon.otf", nil)
	if err != nil {
		t.Fatal(err)
	}
	seedReq.Header.Set("Accept-Encoding", "gzip")
	seedResp, err := client.Do(seedReq)
	if err != nil {
		t.Fatal(err)
	}
	seedResp.Body.Close()
	etag := seedResp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag on immutable web asset")
	}

	t.Run("304 Not Modified with gzip accepted", func(t *testing.T) {
		rec := httptest.NewRecorder()
		recReq := httptest.NewRequest(http.MethodGet, "/assets/fonts/icon.otf", nil)
		recReq.Header.Set("Accept-Encoding", "gzip")
		recReq.Header.Set("If-None-Match", etag)
		h.ServeHTTP(rec, recReq)

		if rec.Code != http.StatusNotModified {
			t.Fatalf("recorder status = %d, want 304", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("recorder Content-Encoding = %q, want empty", got)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("recorder 304 body length = %d, want 0", rec.Body.Len())
		}

		req, err := http.NewRequest(http.MethodGet, srv.URL+"/assets/fonts/icon.otf", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("If-None-Match", etag)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusNotModified {
			t.Fatalf("server status = %d, want 304", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Fatalf("server Content-Encoding = %q, want empty", got)
		}
		if len(body) != 0 {
			t.Fatalf("server 304 body length = %d, want 0", len(body))
		}
	})

	for _, tc := range []struct {
		name         string
		path         string
		wantLocation string
	}{
		{"301 index.html redirect", "/index.html", "./"},
		{"301 directory redirect", "/assets", "assets/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept-Encoding", "gzip")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusMovedPermanently {
				t.Fatalf("status = %d, want 301", resp.StatusCode)
			}
			if got := resp.Header.Get("Location"); got != tc.wantLocation {
				t.Fatalf("Location = %q, want %q", got, tc.wantLocation)
			}
			if got := resp.Header.Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want empty", got)
			}
			if len(body) != 0 {
				t.Fatalf("301 body length = %d, want 0", len(body))
			}
		})
	}

	t.Run("HEAD request with gzip accepted", func(t *testing.T) {
		rec := httptest.NewRecorder()
		recReq := httptest.NewRequest(http.MethodHead, "/main.dart.js", nil)
		recReq.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, recReq)

		if rec.Code != http.StatusOK {
			t.Fatalf("recorder status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("recorder Content-Encoding = %q, want empty", got)
		}
		if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(mainJS)) {
			t.Fatalf("recorder Content-Length = %q, want %d", got, len(mainJS))
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("recorder HEAD body length = %d, want 0", rec.Body.Len())
		}

		req, err := http.NewRequest(http.MethodHead, srv.URL+"/main.dart.js", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("server status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Fatalf("server Content-Encoding = %q, want empty", got)
		}
		if got := resp.Header.Get("Content-Length"); got != strconv.Itoa(len(mainJS)) {
			t.Fatalf("server Content-Length = %q, want %d", got, len(mainJS))
		}
		if len(body) != 0 {
			t.Fatalf("server HEAD body length = %d, want 0", len(body))
		}
	})

	t.Run("empty file served without gzip trailer", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/empty.txt", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty", got)
		}
		if len(body) != 0 {
			t.Fatalf("empty file body length = %d, want 0", len(body))
		}
	})

	t.Run("404 response compresses error body", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/missing.js", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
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
		if string(body) != "404 page not found\n" {
			t.Fatalf("body = %q, want %q", string(body), "404 page not found\n")
		}
	})
}

func TestGzipMiddlewareEdgeCases(t *testing.T) {
	t.Run("204 No Content has no gzip encoding or body", func(t *testing.T) {
		h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
			// Second WriteHeader and body write after 204 must not enable gzip.
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ignored"))
		}))
		srv := httptest.NewServer(h)
		defer srv.Close()

		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want empty", got)
		}
		if len(body) != 0 {
			t.Fatalf("body length = %d, want 0", len(body))
		}
	})

	t.Run("sniffs Content-Type before compressing", func(t *testing.T) {
		h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(nil)
			_, _ = w.Write([]byte("hello plain text"))
		}))
		srv := httptest.NewServer(h)
		defer srv.Close()

		req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if got := resp.Header.Get("Content-Type"); got != "text/plain; charset=utf-8" {
			t.Fatalf("Content-Type = %q, want text/plain; charset=utf-8", got)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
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
		if string(body) != "hello plain text" {
			t.Fatalf("body = %q, want %q", string(body), "hello plain text")
		}
	})

	t.Run("1xx interim status passes through before compressed body", func(t *testing.T) {
		h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Add("Link", "</main.dart.js>; rel=preload; as=script")
			w.WriteHeader(http.StatusEarlyHints)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<p>ok</p>"))
		}))
		srv := httptest.NewServer(h)
		defer srv.Close()

		var got1xx int
		trace := &httptrace.ClientTrace{
			Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
				got1xx = code
				return nil
			},
		}
		req, err := http.NewRequestWithContext(httptrace.WithClientTrace(t.Context(), trace), http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		if got1xx != http.StatusEarlyHints {
			t.Fatalf("interim status = %d, want 103", got1xx)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200", resp.StatusCode)
		}
		if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("Content-Encoding = %q, want gzip", got)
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
		if string(body) != "<p>ok</p>" {
			t.Fatalf("body = %q, want %q", string(body), "<p>ok</p>")
		}
	})
}
