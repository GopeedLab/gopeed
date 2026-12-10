package rest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
)

func TestWebAssetsInvalidateCacheOnUpgrade(t *testing.T) {
	bundle := fstest.MapFS{
		"index.html":            {Data: []byte(`<script src="flutter_bootstrap.js"></script>`)},
		"flutter_bootstrap.js":  {Data: []byte("bootstrap")},
		"main.dart.js":          {Data: []byte("application")},
		"assets/fonts/icon.otf": {Data: []byte("first font")},
		"version.json":          {Data: []byte(`{"version":"2.0.1"}`)},
	}

	get := func(handler http.Handler, path, validator string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("If-None-Match", validator)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	first := newWebAssetsHandler(bundle)
	entry := get(first, "/", "")
	tag := entry.Header().Get("ETag")
	if entry.Code != http.StatusOK || entry.Header().Get("Cache-Control") != "no-cache" || tag == "" {
		t.Fatalf("unexpected entry response: %d %v", entry.Code, entry.Header())
	}
	prefix := webAssetsPrefix + strings.Trim(tag, `W/"`) + "/"
	if !strings.Contains(entry.Body.String(), prefix[1:]+"flutter_bootstrap.js") {
		t.Fatalf("entry does not load the versioned bootstrap: %s", entry.Body)
	}
	if cached := get(first, "/", tag); cached.Code != http.StatusNotModified {
		t.Fatalf("unchanged entry returned %d", cached.Code)
	}
	font := get(first, prefix+"assets/fonts/icon.otf", "")
	if font.Code != http.StatusOK || font.Body.String() != "first font" ||
		font.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected versioned font response: %d %v", font.Code, font.Header())
	}
	if version := get(first, "/version.json", ""); version.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("version.json can become stale: %v", version.Header())
	}

	// Keep the release version and entry HTML the same. Only an asset changed.
	bundle["assets/fonts/icon.otf"] = &fstest.MapFile{Data: []byte("second font")}
	second := newWebAssetsHandler(bundle)
	updated := get(second, "/", tag)
	if updated.Code != http.StatusOK || updated.Header().Get("ETag") == tag ||
		updated.Body.String() == entry.Body.String() {
		t.Fatalf("updated build did not invalidate the entry: %d %v", updated.Code, updated.Header())
	}
	oldFont := get(second, prefix+"assets/fonts/icon.otf", "")
	if oldFont.Code != http.StatusNotFound || strings.Contains(oldFont.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("old URL returned a cacheable response: %d %v", oldFont.Code, oldFont.Header())
	}
}

type countingWebAssetFS struct {
	fstest.MapFS
	bundleReads atomic.Int32
}

func (f *countingWebAssetFS) ReadFile(name string) ([]byte, error) {
	if name == "main.dart.js" {
		f.bundleReads.Add(1)
	}
	return f.MapFS.ReadFile(name)
}

func TestWebAssetsHashIsLazyAndShared(t *testing.T) {
	bundle := &countingWebAssetFS{MapFS: fstest.MapFS{
		"index.html":           {Data: []byte(`<script src="flutter_bootstrap.js"></script>`)},
		"flutter_bootstrap.js": {Data: []byte("bootstrap")},
		"main.dart.js":         {Data: []byte("application")},
	}}
	handler := newWebAssetsHandler(bundle)
	if got := bundle.bundleReads.Load(); got != 0 {
		t.Fatalf("before serving: read main.dart.js %d times, want 0", got)
	}

	var requests sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		requests.Go(func() {
			<-start
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
			if response.Code != http.StatusOK || response.Header().Get("ETag") == "" {
				t.Errorf("unexpected entry response: %d %v", response.Code, response.Header())
			}
		})
	}
	close(start)
	requests.Wait()
	if got := bundle.bundleReads.Load(); got != 1 {
		t.Fatalf("after serving: read main.dart.js %d times, want 1", got)
	}
}
