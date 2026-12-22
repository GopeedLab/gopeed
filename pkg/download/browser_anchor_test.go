package download

import (
	"github.com/GopeedLab/gopeed/pkg/base"
	"testing"
)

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

func TestAnchorExtractLabels(t *testing.T) {
	b := &ExtensionBrowser{Anchors: []BrowserAnchor{{URLs: []string{"https://example.org/*"}, AnchorButton: AnchorButton{ID: "selected", Mode: "direct", Mounts: []AnchorMount{{Selector: ".bar"}}, Extract: map[string]AnchorExtract{"items": {All: true, Fields: map[string]AnchorExtract{"id": {Attribute: "data-id"}}}}, Labels: map[string]string{"files": "{{items}}", "action": "save"}}}}}
	if err := b.validate([]*Script{{Event: "onResolve", Match: &Match{Labels: []string{"files"}}}}); err != nil {
		t.Fatal(err)
	}
	ext := Extension{Browser: b}
	req := &base.Request{URL: "https://example.org/", Browser: &base.BrowserRequest{Anchor: &base.AnchorRef{ID: "selected"}}, Labels: map[string]string{"files": `[{"id":"42"}]`, "action": "save"}}
	out, err := ext.browserRequest(req)
	if err != nil || out.Labels["files"] != req.Labels["files"] {
		t.Fatalf("labels lost: %v", err)
	}
	req.Labels["action"] = "other"
	if _, err := ext.browserRequest(req); err == nil {
		t.Fatal("accepted overwritten constant")
	}
	delete(req.Labels, "action")
	req.Labels["other"] = "1"
	if _, err := ext.browserRequest(req); err == nil {
		t.Fatal("accepted undeclared label")
	}
}

func TestAnchorIndexRule(t *testing.T) {
	valid := AnchorExtract{Index: true, Closest: ".list", Selector: ":scope > .row"}
	check := func(r AnchorExtract) error { return checkExtract(map[string]AnchorExtract{"position": r}) }
	if err := check(valid); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*AnchorExtract){
		func(r *AnchorExtract) { r.All = true },
		func(r *AnchorExtract) { r.Closest = " " },
		func(r *AnchorExtract) { r.Selector = "" },
		func(r *AnchorExtract) { r.Scope = "document" },
		func(r *AnchorExtract) { r.Text = true },
	} {
		bad := valid
		change(&bad)
		if check(bad) == nil {
			t.Errorf("accepted invalid index rule %+v", bad)
		}
	}
}
