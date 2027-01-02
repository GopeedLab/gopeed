package util

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Match url with pattern by chrome extension match pattern style.
// Magnet URI patterns such as magnet:?* are also supported, with * as a wildcard.
// https://developer.chrome.com/docs/extensions/mv3/match_patterns/
// Keep HTTP(S) matching changes in sync with the browser-extension JavaScript matcher and its tests.
func Match(pattern string, u string) bool {
	url, err := url.Parse(u)
	if err != nil {
		return false
	}
	// Magnet URIs have no authority or path; match the raw scheme-specific
	// part instead, preserving query punctuation and percent-encoding.
	if strings.HasPrefix(pattern, "magnet:") && !strings.HasPrefix(pattern, "magnet://") {
		if url.Scheme != "magnet" {
			return false
		}
		_, target, _ := strings.Cut(u, ":")
		expression := regexp.QuoteMeta(strings.TrimPrefix(pattern, "magnet:"))
		expression = strings.ReplaceAll(expression, `\*`, ".*")
		matched, _ := regexp.MatchString("^"+expression+"$", target)
		return matched
	}
	scheme, host, path := parsePattern(pattern)
	if scheme != "*" && scheme != url.Scheme {
		return false
	}
	host, port := splitHostPattern(host)
	if !matchHost(host, url.Hostname()) {
		return false
	}
	if !matchPort(port, url) {
		return false
	}
	if !matchPath(path, url.Path) {
		return false
	}
	return true
}

func parsePattern(pattern string) (scheme string, host string, path string) {
	parts := strings.Split(pattern, "://")
	if len(parts) == 2 {
		scheme = parts[0]
		pattern = parts[1]
	} else {
		scheme = ""
	}
	parts = strings.SplitN(pattern, "/", 2)
	if len(parts) == 2 {
		host = parts[0]
		path = "/" + parts[1]
	} else {
		host = pattern
		path = "/"
	}
	return
}

// splitHostPattern splits an optional port off a host pattern such as
// "example.com:8080" or "[::1]:8080". The port is empty when the pattern
// has none, and IPv6 brackets are removed from the host.
func splitHostPattern(pattern string) (host string, port string) {
	host = pattern
	if i := strings.LastIndex(pattern, ":"); i != -1 && !strings.Contains(pattern[i:], "]") {
		host, port = pattern[:i], pattern[i+1:]
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return
}

var defaultPorts = map[string]string{
	"http":  "80",
	"https": "443",
}

// matchPort reports whether the URL port matches the pattern port. A pattern
// without a port, or with "*", matches any port.
func matchPort(pattern string, u *url.URL) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	port := u.Port()
	if port == "" {
		port = defaultPorts[u.Scheme]
	}
	return pattern == port
}

// matchHost matches a host case-insensitively, as host names are.
func matchHost(pattern string, host string) bool {
	pattern = strings.ToLower(pattern)
	host = strings.ToLower(host)
	if pattern == "*" {
		return true
	}
	if strings.HasPrefix(pattern, "*.") {
		return host == pattern[2:] || strings.HasSuffix(host, pattern[1:])
	}
	return pattern == host
}

func matchPath(pattern string, path string) bool {
	if pattern == "*" {
		return true
	}
	if !strings.HasSuffix(pattern, "*") && !strings.HasSuffix(pattern, "/") {
		pattern += "/"
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}

	if strings.Contains(pattern, "*") {
		expression := regexp.QuoteMeta(pattern)
		expression = strings.ReplaceAll(expression, `\*`, ".*")
		matched, _ := regexp.MatchString("^"+expression+"$", path)
		return matched
	}
	return pattern == path
}

// MatchHTTPURL reports whether rawURL is an HTTP or HTTPS URL matched by
// pattern. Shorthand host patterns such as "example.com" or "*.example.com"
// expand to "*://<host>/*", bare origins such as "https://example.com" expand
// to "https://example.com/*", and full patterns are passed to Match as written.
func MatchHTTPURL(pattern string, rawURL string) bool {
	normalized, err := NormalizeHTTPMatchPattern(pattern)
	if err != nil {
		return false
	}
	target := strings.TrimSpace(rawURL)
	u, err := url.Parse(target)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if u.Hostname() == "" {
		return false
	}
	return Match(normalized, target)
}

// NormalizeHTTPMatchPattern validates an HTTP header rule pattern and returns
// the match pattern passed to Match. Patterns without a scheme accept only a
// host with an optional port and expand to "*://<host>/*". Patterns with a
// scheme accept the http, https and "*" schemes and expand a missing path to
// "/*".
func NormalizeHTTPMatchPattern(pattern string) (string, error) {
	raw := strings.TrimSpace(pattern)
	if raw == "" {
		return "", fmt.Errorf("pattern is required")
	}
	scheme, rest, hasScheme := strings.Cut(raw, "://")
	if hasScheme {
		scheme = strings.ToLower(scheme)
		if scheme != "http" && scheme != "https" && scheme != "*" {
			return "", fmt.Errorf("scheme %q is not supported", scheme)
		}
		if rest == "" {
			return "", fmt.Errorf("pattern %q is invalid", pattern)
		}
		authority, path, hasPath := strings.Cut(rest, "/")
		if !hasPath {
			path = "*"
		}
		if err := validatePatternAuthority(authority, true); err != nil {
			return "", err
		}
		if hasControlOrSpace(path) {
			return "", fmt.Errorf("pattern %q contains invalid characters", pattern)
		}
		return scheme + "://" + authority + "/" + path, nil
	}
	if strings.ContainsAny(raw, "/?#@") || hasControlOrSpace(raw) {
		return "", fmt.Errorf("pattern %q is invalid", pattern)
	}
	if err := validatePatternAuthority(raw, false); err != nil {
		return "", err
	}
	return "*://" + raw + "/*", nil
}

func hasControlOrSpace(value string) bool {
	for i := 0; i < len(value); i++ {
		b := value[i]
		if b <= 0x20 || b == 0x7f {
			return true
		}
	}
	return false
}

func validatePatternAuthority(authority string, allowCatchAll bool) error {
	if authority == "" {
		return fmt.Errorf("host is required")
	}
	if hasControlOrSpace(authority) {
		return fmt.Errorf("host %q is invalid", authority)
	}
	host, port := splitHostPattern(authority)
	if port != "" && port != "*" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return fmt.Errorf("port %q is invalid", port)
		}
	}
	host = strings.ToLower(host)
	if host == "*" {
		if allowCatchAll {
			return nil
		}
		return fmt.Errorf("pattern must include a host")
	}
	if strings.HasPrefix(host, "*.") {
		base := host[2:]
		if base == "" {
			return fmt.Errorf("wildcard host is invalid")
		}
		if net.ParseIP(base) != nil {
			return fmt.Errorf("wildcard cannot match an IP address")
		}
		return validatePatternHostname(base)
	}
	if strings.Contains(host, "*") {
		return fmt.Errorf("wildcard is only allowed as a leading *.")
	}
	if ip := net.ParseIP(host); ip != nil {
		return nil
	}
	return validatePatternHostname(host)
}

func validatePatternHostname(host string) error {
	if host == "" {
		return fmt.Errorf("host is required")
	}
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
