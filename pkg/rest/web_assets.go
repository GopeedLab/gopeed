package rest

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

const webAssetsPrefix = "/_gopeed/web/"

func newWebAssetsHandler(webFS fs.FS) http.Handler {
	if webFS == nil {
		return http.NotFoundHandler()
	}

	// Embedded web files are fixed for the lifetime of the server.
	handler := sync.OnceValue(func() http.Handler {
		assets, err := prepareWebAssets(webFS)
		if err != nil {
			slog.Error("prepare web assets", "error", err)
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "Web assets unavailable", http.StatusInternalServerError)
			})
		}
		return assets
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler().ServeHTTP(w, r)
	})
}

func prepareWebAssets(webFS fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(webFS, "index.html")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files := http.FileServerFS(webFS)
	bootstrap := []byte(`src="flutter_bootstrap.js"`)
	if !bytes.Contains(index, bootstrap) {
		legacyFiles := http.FileServer(newEmbedCacheFileSystem(http.FS(webFS)))
		return gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			legacyFiles.ServeHTTP(w, r)
		})), nil
	}

	// Include every packaged file so that a font-only rebuild also gets a new URL.
	hash := sha256.New()
	if err := fs.WalkDir(webFS, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(webFS, name)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%q %x\n", name, sha256.Sum256(data))
		return nil
	}); err != nil {
		return nil, err
	}
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	prefix := webAssetsPrefix + digest + "/"
	// Use a relative URL so the entry page can still be served behind a prefix.
	index = bytes.Replace(index, bootstrap, []byte(`src="`+prefix[1:]+`flutter_bootstrap.js"`), 1)
	versioned := http.StripPrefix(strings.TrimSuffix(prefix, "/"), files)

	return gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		switch {
		case r.URL.Path == "/":
			// A weak ETag works for both the plain and gzip responses. Using no
			// modification time forces clients with the old validator to refresh.
			w.Header().Set("ETag", `W/"`+digest+`"`)
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
		case strings.HasPrefix(r.URL.Path, prefix):
			name := strings.TrimPrefix(r.URL.Path, prefix)
			if !fs.ValidPath(name) || name == "." || name == "index.html" {
				http.NotFound(w, r)
				return
			}
			file, err := fs.Stat(webFS, name)
			if err != nil || file.IsDir() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			versioned.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, webAssetsPrefix):
			http.NotFound(w, r)
		default:
			files.ServeHTTP(w, r)
		}
	})), nil
}
