package base

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/util"
)

// HTTPHeaderRule configures custom HTTP headers for download requests whose
// URL matches Pattern. Pattern keeps the value entered by the user and is
// evaluated by util.MatchHTTPURL when a request is resolved or created.
type HTTPHeaderRule struct {
	// Pattern is either a host shorthand such as "example.com" or
	// "*.example.com", a bare origin such as "https://example.com" or a full
	// match pattern such as "https://example.com:8443/files/*.zip".
	Pattern string `json:"pattern"`
	// Headers are added to matching HTTP/HTTPS requests. Header names are
	// matched case-insensitively; values are sent with surrounding whitespace
	// trimmed by the HTTP fetcher.
	Headers map[string]string `json:"headers"`
}

// ValidateHTTPHeaderRules checks every configured rule. Empty configuration is
// valid and keeps the existing download behavior unchanged.
func (cfg *DownloaderStoreConfig) ValidateHTTPHeaderRules() error {
	if cfg == nil {
		return nil
	}
	for i, rule := range cfg.HTTPHeaderRules {
		if err := validateHTTPHeaderRule(rule); err != nil {
			return fmt.Errorf("http header rule %d: %w", i, err)
		}
	}
	return nil
}

// HTTPHeaderRulesForURL returns the custom headers whose rules match rawURL.
// Only http and https URLs match. Rules merge in list order: a later rule
// overrides an earlier rule for the same case-insensitive header name, while
// unrelated headers from both rules are preserved. Invalid rules are ignored
// so a damaged persisted config cannot inject malformed headers.
func (cfg *DownloaderStoreConfig) HTTPHeaderRulesForURL(rawURL string) map[string]string {
	if cfg == nil || len(cfg.HTTPHeaderRules) == 0 {
		return nil
	}
	merged := make(map[string]string)
	for _, rule := range cfg.HTTPHeaderRules {
		if validateHTTPHeaderRule(rule) != nil {
			continue
		}
		if !util.MatchHTTPURL(rule.Pattern, rawURL) {
			continue
		}
		for key, value := range rule.Headers {
			merged[http.CanonicalHeaderKey(key)] = value
		}
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func validateHTTPHeaderRule(rule *HTTPHeaderRule) error {
	if rule == nil {
		return fmt.Errorf("rule is empty")
	}
	if _, err := util.NormalizeHTTPMatchPattern(rule.Pattern); err != nil {
		return fmt.Errorf("pattern %q is invalid: %w", rule.Pattern, err)
	}
	seen := make(map[string]string, len(rule.Headers))
	for key, value := range rule.Headers {
		if !isHTTPHeaderFieldName(key) {
			return fmt.Errorf("invalid header name %q", key)
		}
		if !isHTTPHeaderFieldValue(value) {
			return fmt.Errorf("invalid header value for %q", key)
		}
		lower := strings.ToLower(key)
		if previous, exists := seen[lower]; exists {
			return fmt.Errorf("duplicate header name %q and %q", previous, key)
		}
		seen[lower] = key
	}
	return nil
}

func isHTTPHeaderFieldName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
			continue
		}
		switch b {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		}
		return false
	}
	return true
}

func isHTTPHeaderFieldValue(value string) bool {
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b == '\t' {
			continue
		}
		if b < 0x20 || b == 0x7f {
			return false
		}
	}
	return true
}
