package http

import (
	"bufio"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// Decode only HTTP content codings, never infer compression from the filename
// or Content-Type. Resolve, retries and redirect fallback all pass through here.
func decodeResponse(resp *http.Response) error {
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return nil
	}
	var codings []string
	if !resp.Uncompressed {
		for _, value := range resp.Header.Values("Content-Encoding") {
			for _, part := range strings.Split(value, ",") {
				coding := strings.ToLower(strings.TrimSpace(part))
				switch coding {
				case "", "identity":
				case "gzip", "x-gzip", "deflate", "br", "zstd":
					codings = append(codings, coding)
				default:
					return asTerminal(fmt.Errorf("unsupported HTTP content encoding %q", coding))
				}
			}
		}
		if len(codings) == 0 {
			return nil
		}
	}
	if resp.StatusCode == http.StatusPartialContent {
		return fmt.Errorf("%w: cannot decode a content-encoded byte range", errInvalidRangeResponse)
	}
	if len(codings) > 0 {
		slices.Reverse(codings)
		resp.Body = &decodedBody{source: resp.Body, codings: codings}
	}
	// The wire length, offsets and validators refer to encoded bytes. Use the
	// existing unknown-length sequential path, including after pause or restore.
	resp.Uncompressed = true
	resp.ContentLength = -1
	for _, key := range []string{"Content-Encoding", "Content-Length", "Content-Range", "Accept-Ranges"} {
		resp.Header.Del(key)
	}
	return nil
}

type decodedBody struct {
	source  io.ReadCloser
	codings []string
	mu      sync.Mutex
	reader  io.Reader
	closers []io.Closer
	outer   []*codingReader
}

// An inner decoder may consume the final bytes but ignore a simultaneous
// checksum or truncation error. Preserve that error until the final EOF check.
type codingReader struct {
	io.Reader
	err error
}

func (r *codingReader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	n, err := r.Reader.Read(p)
	r.err = err
	return n, err
}

func (b *decodedBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// Decoder constructors can block on headers. Keep them under the same
	// cancellation and read timeout as the rest of the body.
	if b.reader == nil {
		var r io.Reader = b.source
		for i, coding := range b.codings {
			var err error
			switch coding {
			case "gzip", "x-gzip":
				r, err = gzip.NewReader(r)
			case "deflate":
				r, err = deflateReader(r)
			case "br":
				r = brotli.NewReader(r)
			case "zstd":
				var decoder *zstd.Decoder
				decoder, err = zstd.NewReader(r, zstd.WithDecoderConcurrency(1))
				if err == nil {
					r = decoder.IOReadCloser()
				}
			}
			if err != nil {
				return 0, fmt.Errorf("decode HTTP %s: %w", coding, err)
			}
			if closer, ok := r.(io.Closer); ok {
				b.closers = append(b.closers, closer)
			}
			if i < len(b.codings)-1 {
				layer := &codingReader{Reader: r}
				b.outer = append(b.outer, layer)
				r = layer
			}
		}
		b.reader = r
	}
	n, err := b.reader.Read(p)
	if err == io.EOF {
		// Check each remaining trailer from the inside out. Do not drain
		// arbitrary trailing data after the inner stream has ended.
		for i := len(b.outer) - 1; i >= 0; i-- {
			var extra [1]byte
			if _, e := io.ReadFull(b.outer[i], extra[:]); e != io.EOF {
				if e == nil {
					e = fmt.Errorf("trailing data after HTTP %s stream", b.codings[i+1])
				}
				return n, e
			}
		}
	}
	return n, err
}

func (b *decodedBody) Close() error {
	// Close the transport first to interrupt a blocked Read before taking mu.
	err := b.source.Close()
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := len(b.closers) - 1; i >= 0; i-- {
		b.closers[i].Close()
	}
	b.closers = nil
	return err
}

// RFC 9110 §8.4.1.2 specifies zlib but some origins send raw DEFLATE.
// Peek without consuming input. Never retry a failed checksum as raw data.
func deflateReader(r io.Reader) (io.ReadCloser, error) {
	br := bufio.NewReader(r)
	h, err := br.Peek(2)
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	if h[0]&15 == 8 && h[0]>>4 <= 7 && (int(h[0])<<8|int(h[1]))%31 == 0 {
		return zlib.NewReader(br)
	}
	return flate.NewReader(br), nil
}
