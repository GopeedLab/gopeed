package rest

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	statusCode  int
	wroteHeader bool
	committed   bool
}

func (g *gzipResponseWriter) WriteHeader(statusCode int) {
	if g.committed || g.wroteHeader {
		return
	}
	if statusCode >= 100 && statusCode < 200 {
		g.ResponseWriter.WriteHeader(statusCode)
		return
	}
	if statusCode == http.StatusNoContent || statusCode == http.StatusNotModified {
		g.committed = true
		g.ResponseWriter.WriteHeader(statusCode)
		return
	}
	g.statusCode = statusCode
	g.wroteHeader = true
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if !g.committed {
		statusCode := http.StatusOK
		if g.wroteHeader {
			statusCode = g.statusCode
		}
		h := g.ResponseWriter.Header()
		h.Del("Content-Length")
		h.Set("Content-Encoding", "gzip")
		if h.Get("Content-Type") == "" {
			h.Set("Content-Type", http.DetectContentType(b))
		}
		g.committed = true
		g.ResponseWriter.WriteHeader(statusCode)
		g.gz = gzip.NewWriter(g.ResponseWriter)
	}
	if g.gz == nil {
		return g.ResponseWriter.Write(b)
	}
	return g.gz.Write(b)
}

func (g *gzipResponseWriter) close() error {
	if g.gz != nil {
		return g.gz.Close()
	}
	if g.wroteHeader && !g.committed {
		g.committed = true
		g.ResponseWriter.WriteHeader(g.statusCode)
	}
	return nil
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept-Encoding")
		// HEAD responses carry no body, and Range responses carry the byte
		// length of the requested slice in Content-Length even when
		// Content-Encoding is set, so compressing them produces a body shorter
		// than the advertised length. Serve both as-is.
		if r.Method == http.MethodHead || !acceptsGzip(r.Header) || r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}

		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.close()

		next.ServeHTTP(gw, r)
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
