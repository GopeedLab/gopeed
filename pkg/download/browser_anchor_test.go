package download

import "testing"

func TestBrowserAnchorsRequireOwnResolver(t *testing.T) {
	ext := Extension{Name: "example", Title: "Demo", Version: "1", Browser: &ExtensionBrowser{Anchors: []BrowserAnchor{
		{URLs: []string{"https://example.org/*"}, AnchorButton: AnchorButton{ID: "video", Mounts: []AnchorMount{{Selector: "a"}}}},
	}}}
	for _, scripts := range [][]*Script{
		nil,
		{{Event: "onStart", Entry: "index.js", Match: &Match{Urls: []string{"https://example.org/*"}}}},
		{{Event: "onResolve", Entry: "index.js", Match: &Match{Labels: []string{"demo"}}}},
	} {
		ext.Scripts = scripts
		if err := ext.validate(); err == nil {
			t.Fatal("accepted browser buttons without an onResolve URL rule")
		}
	}
}
