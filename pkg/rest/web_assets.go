package rest

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
)

func newWebAssetsHandler(webFS fs.FS, immutable bool) http.Handler {
	if webFS == nil {
		return http.NotFoundHandler()
	}

	files := http.FileServerFS(webFS)
	var tags sync.Map
	return gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")

		// Match FileServer's handling of directory indexes and index redirects.
		urlPath := r.URL.Path
		if immutable && !strings.HasSuffix(urlPath, "/index.html") {
			name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
			if strings.HasSuffix(urlPath, "/") {
				name = path.Join(name, "index.html")
			}
			if tag, ok := tags.Load(name); ok {
				w.Header().Set("ETag", tag.(string))
			} else if tag := webFileETag(webFS, name); tag != "" {
				tags.Store(name, tag)
				w.Header().Set("ETag", tag)
			}
		}
		files.ServeHTTP(w, r)
	}))
}

func webFileETag(webFS fs.FS, name string) string {
	info, err := fs.Stat(webFS, name)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := webFS.Open(name)
	if err != nil {
		return ""
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}
	// A weak validator can be shared by the original and gzip responses.
	return fmt.Sprintf(`W/"%x"`, hash.Sum(nil))
}
