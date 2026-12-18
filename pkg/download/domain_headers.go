package download

import (
	"net/http"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
)

// applyDomainHeaders merges configured domain header rules into an HTTP/HTTPS
// request before it is resolved or created. Rule headers only fill in defaults:
// headers already set on the request keep the higher priority.
func (d *Downloader) applyDomainHeaders(req *base.Request) {
	if req == nil || strings.TrimSpace(req.URL) == "" {
		return
	}
	d.configLock.RLock()
	headers := d.cfg.DownloaderStoreConfig.DomainHeadersForURL(req.URL)
	d.configLock.RUnlock()
	if len(headers) == 0 {
		return
	}
	if err := base.ParseReqExtra[fhttp.ReqExtra](req); err != nil {
		return
	}
	if req.Extra == nil {
		req.Extra = &fhttp.ReqExtra{Header: headers}
		return
	}
	extra, ok := req.Extra.(*fhttp.ReqExtra)
	if !ok || extra == nil {
		return
	}
	if extra.Header == nil {
		extra.Header = make(map[string]string, len(headers))
	}
	existing := make(map[string]struct{}, len(extra.Header))
	for key := range extra.Header {
		existing[strings.ToLower(key)] = struct{}{}
	}
	for key, value := range headers {
		if _, exists := existing[strings.ToLower(key)]; exists {
			continue
		}
		extra.Header[http.CanonicalHeaderKey(key)] = value
	}
}
