package base

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// DomainHeaderRule configures custom HTTP headers for download requests whose
// URL hostname matches Domain.
type DomainHeaderRule struct {
	// Domain is an exact hostname such as "example.com", or a wildcard such as
	// "*.example.org" that matches subdomains of example.org. Matching is
	// case-insensitive, ignores the URL port and never matches example.org
	// itself for a wildcard rule.
	Domain string `json:"domain"`
	// Headers are added to matching HTTP/HTTPS requests. Header names are
	// matched case-insensitively; values are sent with surrounding whitespace
	// trimmed by the HTTP fetcher.
	Headers map[string]string `json:"headers"`
}

// ValidateDomainHeaderRules checks every configured rule. Empty configuration
// is valid and keeps the existing download behavior unchanged.
func (cfg *DownloaderStoreConfig) ValidateDomainHeaderRules() error {
	if cfg == nil {
		return nil
	}
	for i, rule := range cfg.DomainHeaderRules {
		if err := validateDomainHeaderRule(rule); err != nil {
			return fmt.Errorf("domain header rule %d: %w", i, err)
		}
	}
	return nil
}

// DomainHeadersForURL returns the custom headers whose rules match rawURL.
// Only http and https URLs match, and the URL port is ignored. Exact domain
// rules take precedence over wildcard rules, more specific wildcard rules win
// over broader ones, and later rules win ties. Invalid rules are ignored so a
// damaged persisted config cannot inject malformed headers.
func (cfg *DownloaderStoreConfig) DomainHeadersForURL(rawURL string) map[string]string {
	if cfg == nil || len(cfg.DomainHeaderRules) == 0 {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return nil
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil
	}

	type candidate struct {
		rule        *DomainHeaderRule
		specificity int
		index       int
	}
	var candidates []candidate
	for i, rule := range cfg.DomainHeaderRules {
		if validateDomainHeaderRule(rule) != nil {
			continue
		}
		pattern, wildcard, err := normalizeDomainPattern(rule.Domain)
		if err != nil {
			continue
		}
		matched := false
		if wildcard {
			matched = len(host) > len(pattern)+1 && strings.HasSuffix(host, "."+pattern)
		} else {
			matched = host == pattern
		}
		if !matched {
			continue
		}
		specificity := len(pattern)
		if !wildcard {
			specificity += 1000
		}
		candidates = append(candidates, candidate{rule: rule, specificity: specificity, index: i})
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].specificity != candidates[j].specificity {
			return candidates[i].specificity < candidates[j].specificity
		}
		return candidates[i].index < candidates[j].index
	})

	merged := make(map[string]string)
	for _, c := range candidates {
		keys := make([]string, 0, len(c.rule.Headers))
		for key := range c.rule.Headers {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			merged[http.CanonicalHeaderKey(key)] = c.rule.Headers[key]
		}
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func validateDomainHeaderRule(rule *DomainHeaderRule) error {
	if rule == nil {
		return fmt.Errorf("rule is empty")
	}
	if _, _, err := normalizeDomainPattern(rule.Domain); err != nil {
		return err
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

// normalizeDomainPattern returns the lowercase host pattern, whether it is a
// "*.example.org" wildcard and any validation error.
func normalizeDomainPattern(raw string) (pattern string, wildcard bool, err error) {
	domain := strings.ToLower(strings.TrimSpace(raw))
	domain = strings.TrimSuffix(domain, ".")
	if domain == "" {
		return "", false, fmt.Errorf("domain is required")
	}
	if strings.HasPrefix(domain, "*.") {
		wildcard = true
		domain = domain[2:]
	}
	if domain == "" {
		return "", false, fmt.Errorf("domain %q is invalid", raw)
	}
	if strings.ContainsAny(domain, " \t\r\n/*?#@[]") {
		return "", false, fmt.Errorf("domain %q is invalid", raw)
	}
	if ip := net.ParseIP(domain); ip != nil {
		if wildcard {
			return "", false, fmt.Errorf("wildcard cannot be used with IP address %q", raw)
		}
		return domain, false, nil
	}
	if strings.Contains(domain, ":") {
		return "", false, fmt.Errorf("domain %q must not include a port", raw)
	}
	if err := validateHostname(domain); err != nil {
		return "", false, fmt.Errorf("domain %q is invalid: %w", raw, err)
	}
	return domain, wildcard, nil
}

func validateHostname(host string) error {
	if len(host) > 253 {
		return fmt.Errorf("hostname is too long")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return fmt.Errorf("hostname has an empty label")
		}
		if len(label) > 63 {
			return fmt.Errorf("hostname label is too long")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("hostname label starts or ends with a hyphen")
		}
		for i := 0; i < len(label); i++ {
			b := label[i]
			if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-' || b == '_' {
				continue
			}
			return fmt.Errorf("hostname contains invalid characters")
		}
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
