package download

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

// ExtensionBrowser declares page integrations independently of resolver scripts.
type ExtensionBrowser struct {
	Anchors []BrowserAnchor `json:"anchors,omitempty"`
}

// BrowserAnchor defines a page button. Its URL rules apply to the page only.
type BrowserAnchor struct {
	AnchorButton
	URLs        []string `json:"urls"`
	ExcludeURLs []string `json:"excludeUrls,omitempty"`
}

// AnchorButton contains just the fields needed to mount and activate a button.
type AnchorButton struct {
	ShowIcon *bool         `json:"showIcon,omitempty"`
	ID       string        `json:"id"`
	Mounts   []AnchorMount `json:"mounts"`
	Title    string        `json:"title,omitempty"`
	Tooltip  string        `json:"tooltip,omitempty"`
	Style    string        `json:"style,omitempty"`
	Source   *AnchorSource `json:"source,omitempty"`
	Cookies  bool          `json:"cookies,omitempty"`
}

// AnchorMount is one candidate position for a button. The first usable
// candidate wins, even if multiple selectors match the same document.
type AnchorMount struct {
	ShowOn    string        `json:"showOn,omitempty"`
	Selector  string        `json:"selector,omitempty"`
	Placement string        `json:"placement,omitempty"`
	Offset    *AnchorOffset `json:"offset,omitempty"`
	All       bool          `json:"all,omitempty"`
}

type AnchorOffset struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type AnchorSource struct {
	Closest   string `json:"closest,omitempty"`
	Selector  string `json:"selector,omitempty"`
	Attribute string `json:"attribute"`
}

func (b *ExtensionBrowser) validate(scripts []*Script) error {
	if len(b.Anchors) > 0 && !slices.ContainsFunc(scripts, func(s *Script) bool {
		return s.Event == string(EventOnResolve) && s.Match != nil && len(s.Match.Urls) > 0
	}) {
		return errors.New("browser anchors require an onResolve script with match.urls in this extension")
	}
	ids := make(map[string]bool, len(b.Anchors))
	for _, a := range b.Anchors {
		if err := a.validate(); err != nil {
			return fmt.Errorf("invalid browser anchor %q: %w", a.ID, err)
		}
		if ids[a.ID] {
			return fmt.Errorf("duplicate browser anchor %q", a.ID)
		}
		ids[a.ID] = true
	}
	return nil
}

func (a BrowserAnchor) validate() error {
	if len(a.URLs) == 0 || slices.ContainsFunc(a.URLs, func(pattern string) bool { return strings.TrimSpace(pattern) == "" }) {
		return errors.New("urls must contain non-empty page patterns")
	}
	if strings.TrimSpace(a.ID) == "" {
		return errors.New("id is required")
	}
	if len(a.Mounts) == 0 {
		return errors.New("mounts must contain at least one position")
	}
	for i, mount := range a.Mounts {
		if mount.Selector != "" && strings.TrimSpace(mount.Selector) == "" {
			return errors.New("empty selector")
		}
		switch mount.ShowOn {
		case "", "always":
		case "hover":
			if mount.Selector == "" {
				return errors.New("hover requires an element selector")
			}
		default:
			return errors.New("unsupported showOn")
		}
		switch mount.Placement {
		case "", "beforebegin", "afterbegin", "beforeend", "afterend", "left", "right", "top", "bottom":
			if mount.Selector == "" {
				return errors.New("element placement requires a selector")
			}
		case "top-left", "top-right", "bottom-left", "bottom-right":
			if mount.Selector == "" {
				if i != len(a.Mounts)-1 {
					return errors.New("a viewport fallback must be last")
				}
				if mount.All || a.Source != nil {
					return errors.New("all and source require an element selector")
				}
			}
		default:
			return errors.New("unsupported placement")
		}
	}
	if a.Source != nil {
		attr := a.Source.Attribute
		if attr != "href" && attr != "src" && !(strings.HasPrefix(attr, "data-") && len(attr) > 5) {
			return errors.New("source requires an element and href, src or data-*")
		}
	}
	return nil
}

func (a BrowserAnchor) matchesPage(page string) bool {
	match := func(pattern string) bool { return util.Match(pattern, page) }
	return slices.ContainsFunc(a.URLs, match) && !slices.ContainsFunc(a.ExcludeURLs, match)
}

// MatchedAnchor contains no URL patterns, script entries or extension settings.
type MatchedAnchor struct {
	Identity string       `json:"identity"`
	Title    string       `json:"title"`
	Anchor   AnchorButton `json:"anchor"`
}

func validBrowserURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// MatchBrowserAnchors matches only the page. The target may be a different URL supplied by the DOM.
func (d *Downloader) MatchBrowserAnchors(page string) ([]MatchedAnchor, error) {
	if !validBrowserURL(page) {
		return nil, errors.New("invalid browser URL")
	}
	matches := []MatchedAnchor{}
	d.extensionsMu.RLock()
	defer d.extensionsMu.RUnlock()
	for _, ext := range d.extensions {
		if ext.Disabled || ext.Browser == nil {
			continue
		}
		for _, a := range ext.Browser.Anchors {
			if a.matchesPage(page) {
				matches = append(matches, MatchedAnchor{Identity: ext.Identity, Title: ext.Title, Anchor: a.AnchorButton})
			}
		}
	}
	return matches, nil
}

// Only a verified button may supply browser context. Build a fresh request so
// labels, rawUrl or protocol extras cannot override the selected target.
func (ext *Extension) browserRequest(req *base.Request) (*base.Request, error) {
	if ext.Browser == nil || !validBrowserURL(req.URL) || (req.RawURL != "" && req.RawURL != req.URL) || len(req.Labels) > 0 {
		return nil, errors.New("invalid browser anchor request")
	}
	var extra struct {
		Header map[string]string `json:"header"`
	}
	if err := util.MapToStruct(req.Extra, &extra); err != nil {
		return nil, errors.New("invalid browser request headers")
	}
	for name, value := range extra.Header {
		if (name != "Cookie" && name != "User-Agent") || strings.ContainsAny(value, "\r\n\x00") {
			return nil, errors.New("invalid browser request header")
		}
	}
	// The browser rechecks the page and same-origin cookie scope against
	// the live tab. Only the target URL and selected action are sent here.
	for _, a := range ext.Browser.Anchors {
		if a.ID != req.BrowserAnchor().ID {
			continue
		}
		if _, supplied := extra.Header["Cookie"]; supplied && !a.Cookies {
			return nil, errors.New("browser anchor did not request cookies")
		}
		target := &base.Request{URL: req.URL, RawURL: req.URL, Browser: req.Browser, Extension: req.Extension}
		if len(extra.Header) > 0 {
			target.Extra = map[string]any{"header": extra.Header}
		}
		return target, nil
	}
	return nil, errors.New("unknown browser anchor")
}
