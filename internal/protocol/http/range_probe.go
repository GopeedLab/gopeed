package http

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
)

const (
	// rangeProbeTimeout is short: the Resolve response is left unread while the
	// probe runs, and without an answer the download simply stays sequential.
	rangeProbeTimeout = 5 * time.Second
	// rangeProbeMinSize skips resources too small to gain from splitting.
	rangeProbeMinSize = 1024 * 1024
)

// probeRangeSupport asks for the first byte of a resource whose full response
// did not say whether ranges are supported; some servers honor Range without
// sending Accept-Ranges. The full response stays open, so a URL that rejects a
// second request can still be downloaded from it.
func (f *Fetcher) probeRangeSupport(ctx context.Context, resp *http.Response) bool {
	if resp.StatusCode != base.HttpCodeOK || resp.ContentLength < rangeProbeMinSize {
		return false
	}
	// An explicit Accept-Ranges value, such as "none", is the server's answer.
	if resp.Header.Get(base.HttpHeaderAcceptRanges) != "" {
		return false
	}
	// Only a plain GET is safe to repeat.
	sent := resp.Request
	if sent == nil || sent.Method != http.MethodGet || (sent.Body != nil && sent.Body != http.NoBody) ||
		sent.Header.Get(base.HttpHeaderRange) != "" {
		return false
	}
	if f.ctl.ManagedProduction != nil && f.ctl.ManagedProduction(sent.URL.String()) {
		return false
	}

	probeCtx, cancel := context.WithTimeout(ctx, rangeProbeTimeout)
	defer cancel()
	// Repeat the request that was answered, after any redirects.
	probeReq := sent.Clone(probeCtx)
	end := int64(0)
	probeReq.Header.Set(base.HttpHeaderRange, formatRangeHeader(0, &end))
	probe, err := f.doRequest(f.buildClient(), probeReq, cancel)
	if err != nil {
		return false
	}
	defer probe.Body.Close()

	if probe.StatusCode != base.HttpCodePartialContent {
		return false
	}
	if _, _, err := validateRangeResponse(probe, 0, &end, resp.ContentLength); err != nil {
		return false
	}
	// A different entity tag means the two responses are not the same file.
	etag, probeETag := resp.Header.Get(base.HttpHeaderETag), probe.Header.Get(base.HttpHeaderETag)
	if etag != "" && probeETag != "" && etag != probeETag {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(probe.Body, 2))
	return err == nil && len(body) == 1
}
