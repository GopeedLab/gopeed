package rest

import (
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (g gzipResponseWriter) Write(b []byte) (int, error) {
	return g.Writer.Write(b)
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		// Range responses carry the byte length of the requested slice in
		// Content-Length even when Content-Encoding is set, so compressing them
		// produces a body shorter than the advertised length. Serve those as-is.
		if !acceptsGzip(r.Header) || r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Content-Encoding", "gzip")

		gz := gzip.NewWriter(w)
		defer gz.Close()

		next.ServeHTTP(gzipResponseWriter{Writer: gz, ResponseWriter: w}, r)
	})
}

// acceptsGzip reports whether the client allows the gzip content-coding. It
// checks complete codings across all Accept-Encoding header lines and honors
// q=0 weights, instead of matching substrings like "xgzip" or "gzip;q=0".
func acceptsGzip(header http.Header) bool {
	for _, line := range header.Values("Accept-Encoding") {
		for token := range strings.SplitSeq(line, ",") {
			parts := strings.Split(token, ";")
			if !strings.EqualFold(strings.TrimSpace(parts[0]), "gzip") {
				continue
			}
			q := 1.0
			for _, param := range parts[1:] {
				key, value, ok := strings.Cut(strings.TrimSpace(param), "=")
				if !ok || !strings.EqualFold(strings.TrimSpace(key), "q") {
					continue
				}
				parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil {
					q = 0
				} else {
					q = parsed
				}
			}
			// q > 0 is false for NaN as well as zero and negative weights.
			return q > 0
		}
	}
	return false
}
