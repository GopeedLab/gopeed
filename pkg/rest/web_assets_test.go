package rest

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/fstest"
)

func TestWebAssetsRevalidateAtSameURL(t *testing.T) {
	bundle := fstest.MapFS{
		"index.html":            {Data: []byte(`<script src="flutter_bootstrap.js"></script>`)},
		"flutter_bootstrap.js":  {Data: []byte("bootstrap")},
		"main.dart.js":          {Data: []byte("application")},
		"assets/fonts/icon.otf": {Data: []byte("first font")},
	}

	get := func(handler http.Handler, path, tag string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("If-None-Match", tag)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Header().Get("Cache-Control") != "no-cache" || response.Header().Get("ETag") == "" {
			t.Fatalf("%s missing cache policy or validator: %v", path, response.Header())
		}
		return response
	}

	const fontPath = "/assets/fonts/icon.otf"
	first := newWebAssetsHandler(bundle, true)
	entry := get(first, "/", "")
	if entry.Code != http.StatusOK || entry.Body.String() != string(bundle["index.html"].Data) {
		t.Fatalf("entry response: %d %q", entry.Code, entry.Body.String())
	}
	font := get(first, fontPath, "")
	if font.Code != http.StatusOK || font.Body.String() != "first font" {
		t.Fatalf("font response: %d %q", font.Code, font.Body.String())
	}
	tag := font.Header().Get("ETag")
	if cached := get(first, fontPath, tag); cached.Code != http.StatusNotModified || cached.Body.Len() != 0 {
		t.Fatalf("conditional font response: %d %q", cached.Code, cached.Body.String())
	}

	bundle["assets/fonts/icon.otf"] = &fstest.MapFile{Data: []byte("other font")}
	second := newWebAssetsHandler(bundle, true)
	if unchanged := get(second, "/", entry.Header().Get("ETag")); unchanged.Code != http.StatusNotModified {
		t.Fatalf("unchanged entry status: %d", unchanged.Code)
	}
	updated := get(second, fontPath, tag)
	if updated.Code != http.StatusOK || updated.Header().Get("ETag") == tag || updated.Body.String() != "other font" {
		t.Fatalf("updated font response: %d %v %q", updated.Code, updated.Header(), updated.Body.String())
	}
}

type countingWebAssetFS struct {
	fstest.MapFS
	opens []string
}

func (f *countingWebAssetFS) Open(name string) (fs.File, error) {
	f.opens = append(f.opens, name)
	return f.MapFS.Open(name)
}

func TestWebAssetsHashOnlyRequestedFile(t *testing.T) {
	bundle := &countingWebAssetFS{MapFS: fstest.MapFS{
		"main.dart.js": {Data: []byte("application")},
		"unused.js":    {Data: []byte("unused")},
	}}
	handler := newWebAssetsHandler(bundle, true)
	if len(bundle.opens) != 0 {
		t.Fatalf("before serving: opened %v", bundle.opens)
	}

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/main.dart.js", nil))
	if !slices.Equal(bundle.opens, []string{"main.dart.js", "main.dart.js"}) {
		t.Fatalf("first request: opened %v", bundle.opens)
	}
	bundle.opens = nil
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/main.dart.js", nil))
	if !slices.Equal(bundle.opens, []string{"main.dart.js"}) {
		t.Fatalf("repeat request: opened %v", bundle.opens)
	}
}
