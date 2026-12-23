package util

import (
	"net/url"
	"regexp"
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
