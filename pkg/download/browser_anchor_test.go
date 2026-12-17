package download

import "testing"

func TestMatchBrowserAnchorsPageRules(t *testing.T) {
	button := func(id, pattern string) BrowserAnchor {
		return BrowserAnchor{URLs: []string{pattern}, AnchorButton: AnchorButton{ID: id, Mounts: []AnchorMount{{Selector: "#actions"}}}}
	}
	const pattern = "https://*.example.org:443/video/*"
	d := &Downloader{extensions: []*Extension{
		{Identity: "first", Browser: &ExtensionBrowser{Anchors: []BrowserAnchor{
			button("clip", pattern), button("skip", "https://example.org/list/*"), button("album", "https://example.org/video/中/*"),
		}}},
		{Identity: "disabled", Disabled: true, Browser: &ExtensionBrowser{Anchors: []BrowserAnchor{button("clip", pattern)}}},
		{Identity: "second", Browser: &ExtensionBrowser{Anchors: []BrowserAnchor{button("clip", pattern)}}},
	}}
	got, err := d.MatchBrowserAnchors("https://example.org/video/%E4%B8%AD/1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Identity != "first" || got[1].Identity != "first" || got[2].Identity != "second" ||
		got[0].Anchor.ID != "clip" || got[1].Anchor.ID != "album" || got[2].Anchor.ID != "clip" {
		t.Fatalf("lost provider or manifest order: %+v", got)
	}
}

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
