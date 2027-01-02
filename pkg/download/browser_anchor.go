package download

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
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
	Mode     string                   `json:"mode,omitempty"`
	Extract  map[string]AnchorExtract `json:"extract,omitempty"`
	Labels   map[string]string        `json:"labels,omitempty"`
	ShowIcon *bool                    `json:"showIcon,omitempty"`
	ID       string                   `json:"id"`
	Mounts   []AnchorMount            `json:"mounts"`
	Title    string                   `json:"title,omitempty"`
	Tooltip  string                   `json:"tooltip,omitempty"`
	Style    string                   `json:"style,omitempty"`
	Source   *AnchorSource            `json:"source,omitempty"`
	Cookies  bool                     `json:"cookies,omitempty"`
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

type AnchorExtract struct {
	Index     bool                     `json:"index,omitempty"`
	Scope     string                   `json:"scope,omitempty"`
	Closest   string                   `json:"closest,omitempty"`
	Selector  string                   `json:"selector,omitempty"`
	Attribute string                   `json:"attribute,omitempty"`
	All       bool                     `json:"all,omitempty"`
	Required  bool                     `json:"required,omitempty"`
	Text      bool                     `json:"text,omitempty"`
	Fields    map[string]AnchorExtract `json:"fields,omitempty"`
}

var variableName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_]*$")
var variableRef = regexp.MustCompile("{{([a-zA-Z_][a-zA-Z0-9_]*)}}")

func checkExtract(rules map[string]AnchorExtract) error {
	for key, r := range rules {
		if !variableName.MatchString(key) || !slices.Contains([]string{"", "document", "target"}, r.Scope) {
			return fmt.Errorf("invalid extract rule %q", key)
		}
		n := 0
		if r.Attribute != "" {
			if !slices.Contains([]string{"href", "src", "title", "id", "name", "aria-label"}, r.Attribute) && !strings.HasPrefix(r.Attribute, "data-") {
				return fmt.Errorf("unsupported attribute %q", r.Attribute)
			}
			n++
		}
		if r.Index {
			if r.All || r.Scope == "document" || strings.TrimSpace(r.Closest) == "" || strings.TrimSpace(r.Selector) == "" {
				return fmt.Errorf("extract %q index requires closest and selector on a single target", key)
			}
			n++
		}
		if r.Text {
			n++
		}
		if len(r.Fields) > 0 {
			n++
			if err := checkExtract(r.Fields); err != nil {
				return err
			}
		}
		if n != 1 {
			return fmt.Errorf("extract %q needs exactly one of attribute, text, fields or index", key)
		}
	}
	return nil
}

type AnchorSource struct {
	Closest   string `json:"closest,omitempty"`
	Selector  string `json:"selector,omitempty"`
	Attribute string `json:"attribute"`
}

func (b *ExtensionBrowser) validate(scripts []*Script) error {
	for _, anchor := range b.Anchors {
		if !slices.ContainsFunc(scripts, func(s *Script) bool {
			if s.Event != string(EventOnResolve) || s.Match == nil {
				return false
			}
			if len(s.Match.Urls) > 0 {
				return true
			}
			for _, key := range s.Match.Labels {
				if _, ok := anchor.Labels[key]; ok {
					return true
				}
			}
			return false
		}) {
			return errors.New("browser anchors require an onResolve script with match.urls or matching labels in this extension")
		}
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
	if !slices.Contains([]string{"", "direct", "options", "picker"}, a.Mode) {
		return errors.New("unsupported download mode")
	}
	if err := checkExtract(a.Extract); err != nil {
		return err
	}
	for key, template := range a.Labels {
		if strings.TrimSpace(key) == "" {
			return errors.New("empty label name")
		}
		for _, m := range variableRef.FindAllStringSubmatch(template, -1) {
			if _, ok := a.Extract[m[1]]; !ok {
				return fmt.Errorf("unknown variable %q", m[1])
			}
		}
	}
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

func validBrowserURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// Only a verified button may supply browser context. Build a fresh request so
// rawUrl or protocol extras cannot override the selected target.
func (ext *Extension) browserRequest(req *base.Request) (*base.Request, error) {
	if ext.Browser == nil || !validBrowserURL(req.URL) || (req.RawURL != "" && req.RawURL != req.URL) {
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
		for key, value := range req.Labels {
			template, ok := a.Labels[key]
			if !ok || (!variableRef.MatchString(template) && template != value) {
				return nil, errors.New("undeclared or invalid browser label")
			}
		}
		target := &base.Request{Labels: req.Labels, URL: req.URL, RawURL: req.URL, Browser: req.Browser, Extension: req.Extension}
		if len(extra.Header) > 0 {
			target.Extra = map[string]any{"header": extra.Header}
		}
		return target, nil
	}
	return nil, errors.New("unknown browser anchor")
}
