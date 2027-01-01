package http

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/GopeedLab/gopeed/internal/httpclient"
	"github.com/GopeedLab/gopeed/pkg/base"
	fhttp "github.com/GopeedLab/gopeed/pkg/protocol/http"
	"github.com/GopeedLab/gopeed/pkg/util"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/simplifiedchinese"
	unicodeenc "golang.org/x/text/encoding/unicode"
)

type RequestError = httpclient.StatusError

// extractIfRangeValidator returns only validators that are strong enough for
// If-Range. Any entity-tag header blocks Last-Modified fallback: a weak or
// malformed ETag does not make the date validator strong.
func extractIfRangeValidator(header http.Header) string {
	etag := strings.TrimSpace(header.Get(base.HttpHeaderETag))
	if etag != "" {
		if isStrongETag(etag) {
			return etag
		}
		return ""
	}

	lastModified := strings.TrimSpace(header.Get(base.HttpHeaderLastModified))
	date := strings.TrimSpace(header.Get("Date"))
	if lastModified == "" || date == "" {
		return ""
	}
	modifiedAt, modifiedErr := http.ParseTime(lastModified)
	responseAt, responseErr := http.ParseTime(date)
	if modifiedErr != nil || responseErr != nil || responseAt.Sub(modifiedAt) < time.Second {
		return ""
	}
	return lastModified
}

func isStrongETag(value string) bool {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return false
	}
	for i := 1; i < len(value)-1; i++ {
		b := value[i]
		if b == 0x21 || (b >= 0x23 && b <= 0x7e) || b >= 0x80 {
			continue
		}
		return false
	}
	return true
}

func NewRequestError(code int) *RequestError {
	return &RequestError{Code: code}
}

func extractRequestError(err error) *RequestError {
	var re *RequestError
	if errors.As(err, &re) {
		return re
	}

	return nil
}

// buildRequest creates an HTTP request using the redirect URL if available.
func (f *Fetcher) buildRequest(ctx context.Context, req *base.Request) (httpReq *http.Request, err error) {
	return f.buildRequestWithURL(ctx, req, true)
}

// buildRequestWithOriginalURL creates an HTTP request using the original URL.
// This is used for retrying when the redirect URL has expired.
func (f *Fetcher) buildRequestWithOriginalURL(ctx context.Context, req *base.Request) (httpReq *http.Request, err error) {
	return f.buildRequestWithURL(ctx, req, false)
}

// buildRequestWithURL creates an HTTP request.
// If useRedirect is true and a redirect URL exists, it will be used; otherwise the original URL is used.
func (f *Fetcher) buildRequestWithURL(ctx context.Context, req *base.Request, useRedirect bool) (httpReq *http.Request, err error) {
	var reqUrl string
	var noReferer bool
	f.redirectLock.Lock()
	if useRedirect && f.redirectURL != "" {
		reqUrl = f.redirectURL
		noReferer = f.redirectNoReferer
	} else {
		reqUrl = req.URL
	}
	f.redirectLock.Unlock()

	var (
		method string
		body   io.Reader
	)
	headers := http.Header{}
	if req.Extra == nil {
		method = http.MethodGet
	} else {
		extra := req.Extra.(*fhttp.ReqExtra)
		if extra.Method != "" {
			method = extra.Method
		} else {
			method = http.MethodGet
		}
		if len(extra.Header) > 0 {
			for k, v := range extra.Header {
				headers.Set(k, strings.TrimSpace(v))
			}
		}
		if extra.Body != "" {
			body = bytes.NewBufferString(extra.Body)
		}
	}
	if noReferer {
		headers.Del("Referer")
	}
	if _, ok := headers[base.HttpHeaderUserAgent]; !ok {
		headers.Set(base.HttpHeaderUserAgent, strings.TrimSpace(f.config.UserAgent))
	}

	if ctx != nil {
		httpReq, err = http.NewRequestWithContext(ctx, method, reqUrl, body)
	} else {
		httpReq, err = http.NewRequest(method, reqUrl, body)
	}
	if err != nil {
		return
	}
	httpReq.Header = headers
	if host := headers.Get(base.HttpHeaderHost); host != "" {
		httpReq.Host = host
	}
	return httpReq, nil
}

// A redirect can suppress the Referer for the rest of the chain. net/http
// otherwise regenerates it on every hop, including from the original headers.
func redirectSuppressesReferer(req *http.Request) bool {
	for ; req != nil && req.Response != nil; req = req.Response.Request {
		suppress := false
		// The last recognized policy in a fallback list wins.
		for _, value := range req.Response.Header.Values("Referrer-Policy") {
			for token := range strings.SplitSeq(value, ",") {
				switch strings.ToLower(strings.TrimSpace(token)) {
				case "no-referrer":
					suppress = true
				case "no-referrer-when-downgrade", "origin", "origin-when-cross-origin",
					"same-origin", "strict-origin", "strict-origin-when-cross-origin", "unsafe-url":
					suppress = false
				}
			}
		}
		if suppress {
			return true
		}
	}
	return false
}

func checkDownloadRedirect(req *http.Request, via []*http.Request) error {
	// Installing CheckRedirect replaces net/http's default limit.
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if redirectSuppressesReferer(req) {
		req.Header.Del("Referer")
	}
	return nil
}

// Range workers skip redirects, so cache the policy alongside the final URL.
func (f *Fetcher) updateRedirectURL(req *http.Request) {
	f.redirectLock.Lock()
	defer f.redirectLock.Unlock()
	if req == nil {
		f.redirectURL = ""
		f.redirectNoReferer = false
		return
	}
	f.redirectURL = req.URL.String()
	f.redirectNoReferer = redirectSuppressesReferer(req)
}

// hasRedirectURL checks if a redirect URL exists and is different from the original URL.
func (f *Fetcher) hasRedirectURL() bool {
	f.redirectLock.Lock()
	defer f.redirectLock.Unlock()
	return f.redirectURL != "" && f.redirectURL != f.meta.Req.URL
}

// isRedirectExpiredError checks if the error indicates that the redirect URL may have expired.
// This includes 403 (Forbidden), 401 (Unauthorized), 410 (Gone), and network errors.
func isRedirectExpiredError(err error) bool {
	if err == nil {
		return false
	}

	// Check for specific HTTP error codes that might indicate URL expiration
	if re := extractRequestError(err); re != nil {
		switch re.Code {
		case 401, 403, 404, 410:
			return true
		}
	}

	return false
}

// tryFallbackToOriginalURL attempts to make a request using the original URL
// when the redirect URL has expired. Returns the response if successful.
func (f *Fetcher) tryFallbackToOriginalURL(ctx context.Context, cancel context.CancelFunc, client *http.Client, rangeStart int64, rangeEnd *int64, rangeRequested bool, ifRange string) (*http.Response, error) {
	httpReq, err := f.buildRequestWithOriginalURL(ctx, f.meta.Req)
	if err != nil {
		return nil, err
	}

	if rangeRequested {
		httpReq.Header.Set(base.HttpHeaderRange, formatRangeHeader(rangeStart, rangeEnd))
		if ifRange != "" {
			httpReq.Header.Set(base.HttpHeaderIfRange, ifRange)
		}
	}

	resp, err := f.doRequest(client, httpReq, cancel)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != base.HttpCodeOK && resp.StatusCode != base.HttpCodePartialContent {
		resp.Body.Close()
		return nil, NewRequestError(resp.StatusCode)
	}

	return resp, nil
}

// doRequest sends req and waits for its response headers at most the
// response header timeout. cancel must cancel req's context; it is called only
// if the headers do not arrive in time, so the body is not affected and stays
// under the read timeout. The timeout covers the whole exchange, including
// redirects and the browser impersonation retry of internal/httpclient, which
// reuses the request context. A timed-out request fails like any other and is
// left to the retry policy.
func (f *Fetcher) doRequest(client *http.Client, req *http.Request, cancel context.CancelFunc) (*http.Response, error) {
	timeout := f.headerTimeout
	if timeout <= 0 {
		timeout = responseHeaderTimeout
	}
	timer := time.AfterFunc(timeout, cancel)
	// Prefer a byte-addressable representation. Never request compressed offsets.
	if req.Header.Get("Accept-Encoding") == "" || req.Header.Get("Range") != "" {
		req.Header.Set("Accept-Encoding", "identity")
	}
	resp, err := client.Do(req)
	if timer.Stop() {
		if err == nil {
			if decodeErr := decodeResponse(resp); decodeErr != nil {
				resp.Body.Close()
				return nil, decodeErr
			}
		}
		return resp, err
	}
	// The timer fired: the request was cancelled while waiting for headers.
	if resp != nil {
		resp.Body.Close()
	}
	return nil, fmt.Errorf("%w after %v", errResponseHeaderTimeout, timeout)
}

func formatRangeHeader(start int64, end *int64) string {
	if end == nil {
		return fmt.Sprintf("bytes=%d-", start)
	}
	return fmt.Sprintf(base.HttpHeaderRangeFormat, start, *end)
}

// buildClient creates an HTTP client with the default connection timeout.
// Used for resolve phase where we don't have connection time data yet.
func (f *Fetcher) buildClient() *http.Client {
	return f.buildClientWithTimeout(connectTimeout)
}

// buildFastFailClient creates an HTTP client with fast-fail timeout.
// Uses max(minFastFailTimeout, maxConnTime) for fast-fail retry during download phase.
func (f *Fetcher) buildFastFailClient() *http.Client {
	maxConn := f.maxConnTime.Load()
	if maxConn == 0 {
		// No successful connection yet, use default timeout
		return f.buildClientWithTimeout(connectTimeout)
	}

	timeout := maxConn
	if timeout >= minFastFailTimeout {
		// If greater than minFastFailTimeout, increase by 50% for safety margin
		timeout = int64(float64(timeout) * 1.5)
	} else {
		timeout = minFastFailTimeout
	}
	return f.buildClientWithTimeout(time.Duration(timeout))
}

// buildClientWithTimeout creates an HTTP client with the specified connection timeout.
func (f *Fetcher) buildClientWithTimeout(timeout time.Duration) *http.Client {
	jar, _ := cookiejar.New(nil)
	client, err := httpclient.NewClient(httpclient.Options{
		Client: httpclient.ClientOptions{
			Jar:           jar,
			CheckRedirect: checkDownloadRedirect,
		},
		Transport: httpclient.TransportOptions{
			DialContext: (&net.Dialer{
				Timeout: timeout,
			}).DialContext,
			Proxy: f.ctl.GetProxy(f.meta.Req.Proxy),
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: f.meta.Req.SkipVerifyCert,
			},
			TLSHandshakeTimeout: timeout,
		},
		Impersonation: httpclient.ImpersonationOptions{
			Mode:    httpclient.ImpersonationAuto,
			Session: f.impersonationSession,
		},
	})
	if err != nil {
		panic(fmt.Sprintf("build HTTP client: %v", err))
	}
	return client
}

// ============================================================================
// Filename Parsing
// ============================================================================

// parseFilename extracts filename from Content-Disposition header
func parseFilename(contentDisposition string) string {
	// Try RFC 5987 extended notation first (filename*=)
	if filename := parseFilenameExtended(contentDisposition); filename != "" {
		return filename
	}

	// Try standard MIME parsing
	_, params, err := mime.ParseMediaType(contentDisposition)
	if err == nil {
		if filename := params["filename"]; filename != "" {
			return decodeFilenameParam(filename)
		}
	}

	// Fallback to manual parsing
	return parseFilenameFallback(contentDisposition)
}

// appendFilenameExtension adds a MIME-derived extension when the resolved
// filename has no usable extension. Some image hosts use opaque path segments
// that look like extensions, even though the response Content-Type is the
// only reliable source for the file type.
func appendFilenameExtension(filename, contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return filename
	}
	// Says nothing about the file type: an extensionless binary (kubectl)
	// would become .bin.
	if mediaType == "application/octet-stream" {
		return filename
	}

	extensions, err := mime.ExtensionsByType(mediaType)
	if err != nil || len(extensions) == 0 {
		return filename
	}

	ext := path.Ext(filename)
	if len(ext) > 1 && len(ext) <= 20 {
		return filename
	}
	// The first registered extension can be an uncommon alias, such as .jfif for JPEG.
	switch mediaType {
	case "text/plain":
		return filename + ".txt"
	case "image/jpeg":
		return filename + ".jpg"
	case "text/html":
		return filename + ".html"
	case "video/mp4":
		return filename + ".mp4"
	}
	return filename + extensions[0]
}

// parseFilenameExtended handles RFC 5987 extended notation (filename*=)
// Format: filename*=charset'language'value.
func parseFilenameExtended(cd string) string {
	value := dispositionParam(cd, "filename*")
	// The value must not be quoted, but some servers do it and browsers accept it.
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	parts := strings.SplitN(value, "'", 3)
	if len(parts) != 3 {
		return ""
	}

	decoded, err := url.PathUnescape(parts[2])
	if err != nil {
		return ""
	}
	if enc, err := htmlindex.Get(parts[0]); err == nil && enc != unicodeenc.UTF8 {
		if converted, err := enc.NewDecoder().String(decoded); err == nil {
			return converted
		}
	}
	return decoded
}

// decodeFilenameParam decodes filename parameter value
// Handles HTML entities, MIME encoded-word, URL encoding, and GBK encoding fallback
func decodeFilenameParam(filename string) string {
	// First, unescape HTML entities (e.g., &amp; -> &, &lt; -> <, &gt; -> >)
	// This must be done before other decoding to handle cases where servers
	// HTML-encode special characters in filenames
	filename = unescapeHTMLEntities(filename)

	// Handle RFC 2047 encoded words (=?charset?encoding?text?=)
	if strings.HasPrefix(filename, "=?") {
		decoder := &mime.WordDecoder{CharsetReader: encodedWordReader}
		if decoded, err := decoder.DecodeHeader(filename); err == nil && decoded != filename {
			return decoded
		}
	}

	// Try URL decoding - use PathUnescape for filenames to handle %2B correctly
	decoded := util.TryUrlPathUnescape(filename)

	// If not valid UTF-8, try GBK decoding (common for Chinese websites)
	if !utf8.ValidString(decoded) {
		if gbkDecoded := tryDecodeGBK(decoded); gbkDecoded != "" {
			return gbkDecoded
		}
	}

	return decoded
}

// encodedWordReader decodes the charsets that mime.WordDecoder does not know,
// such as GBK, Shift_JIS and the "UTF8" alias.
func encodedWordReader(charset string, input io.Reader) (io.Reader, error) {
	enc, err := htmlindex.Get(charset)
	if err != nil {
		return nil, err
	}
	switch enc {
	case unicodeenc.UTF8:
		// Keep the bytes: a character may be split across two encoded words.
		return input, nil
	case encoding.Replacement:
		// Known but undecodable, every name would become "\uFFFD".
		return nil, fmt.Errorf("unsupported charset %q", charset)
	}
	return enc.NewDecoder().Reader(input), nil
}

// htmlEntityReplacer replaces every entity in a single left-to-right pass, so an
// escaped ampersand such as "&amp;lt;" becomes "&lt;" and is not decoded twice.
var htmlEntityReplacer = strings.NewReplacer(
	"&amp;", "&",
	"&lt;", "<",
	"&gt;", ">",
	"&quot;", "\"",
	"&#39;", "'",
	"&apos;", "'",
)

// unescapeHTMLEntities unescapes common HTML entities in filenames
// This handles cases where servers HTML-encode special characters like & to &amp;
func unescapeHTMLEntities(s string) string {
	return htmlEntityReplacer.Replace(s)
}

// tryDecodeGBK attempts to decode string as GBK encoding
func tryDecodeGBK(s string) string {
	if len(s) == 0 {
		return ""
	}

	decoder := simplifiedchinese.GBK.NewDecoder()
	decoded, err := decoder.Bytes([]byte(s))
	if err != nil {
		return ""
	}
	result := string(decoded)
	if utf8.ValidString(result) {
		return result
	}
	return ""
}

// parseFilenameFallback is a fallback parser for non-standard Content-Disposition
func parseFilenameFallback(cd string) string {
	value := dispositionParam(cd, "filename")

	// Remove surrounding quotes
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}

	return decodeFilenameParam(value)
}

func dispositionParam(cd, key string) string {
	_, params, _ := strings.Cut(cd, ";")
	for params != "" {
		name, value, ok := strings.Cut(params, "=")
		if !ok {
			break
		}
		if i := strings.IndexByte(name, ';'); i >= 0 {
			params = params[i+1:]
			continue
		}

		end := findParamValueEnd(value)
		if end < 0 {
			end = len(value)
		}
		if strings.EqualFold(strings.TrimSpace(name), key) {
			return strings.TrimSpace(value[:end])
		}
		if end == len(value) {
			break
		}
		params = value[end+1:]
	}
	return ""
}

// findParamValueEnd finds the end position of a parameter value in a Content-Disposition header.
// It correctly handles quoted values where semicolons inside quotes should not be treated as delimiters.
// It also handles HTML entities in unquoted values (e.g., &amp; should not be split at the semicolon).
// Returns the end index (exclusive) of the value, or -1 if it extends to the end of the string.
// The index is relative to the given string, including any leading whitespace.
func findParamValueEnd(value string) int {
	// Callers slice the untrimmed value with the returned index, so account
	// for the whitespace skipped here (e.g. "filename*= UTF-8''a.zip; ...").
	offset := len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
	if end := paramValueEnd(value[offset:]); end != -1 {
		return offset + end
	}
	return -1
}

// paramValueEnd implements findParamValueEnd for a value without leading whitespace.
func paramValueEnd(value string) int {
	value = strings.TrimSpace(value)
	if len(value) == 0 {
		return 0
	}

	// If the value starts with a quote, find the matching closing quote
	if value[0] == '"' || value[0] == '\'' {
		quote := value[0]
		// Find the closing quote, handling escaped quotes
		for i := 1; i < len(value); i++ {
			if value[i] == '\\' {
				i++
				continue
			}
			if value[i] == quote {
				// Found closing quote, now look for ; after it
				remaining := value[i+1:]
				if semiIdx := strings.Index(remaining, ";"); semiIdx != -1 {
					return i + 1 + semiIdx
				}
				return -1 // No semicolon after closing quote
			}
		}
		// No closing quote found, treat rest of string as value
		return -1
	}

	// Unquoted value - find the next semicolon that's not part of an HTML entity
	// HTML entities have the pattern &...;  (e.g., &amp; &lt; &gt; &quot; &#39;)
	for i := 0; i < len(value); i++ {
		if value[i] == ';' {
			// Check if this semicolon is part of an HTML entity
			// Look backwards for an & character
			isEntity := false
			if i > 0 {
				// Look for & before this semicolon (within reasonable distance, max 10 chars)
				for j := i - 1; j >= 0 && j >= i-10; j-- {
					if value[j] == '&' {
						// Found &, this semicolon might be part of an HTML entity
						// Check if there are only alphanumeric or # between & and ;
						entityChars := value[j+1 : i]
						if len(entityChars) > 0 && isValidHTMLEntityChars(entityChars) {
							isEntity = true
						}
						break
					}
					// If we hit whitespace or another special char, stop looking
					if value[j] == ' ' || value[j] == '"' || value[j] == '\'' {
						break
					}
				}
			}

			if !isEntity {
				return i
			}
		}
	}
	return -1 // No semicolon, extends to end
}

// isValidHTMLEntityChars checks if a string contains only valid HTML entity characters
// (alphanumeric and #, typically for entities like &amp; &lt; &#39; etc.)
func isValidHTMLEntityChars(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '#') {
			return false
		}
	}
	return true
}
