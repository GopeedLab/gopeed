package base

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestExtensionOptionValues(t *testing.T) {
	request := &Request{Extension: &ExtensionRequest{}, URL: "https://example.com"}
	for _, value := range []any{"", 0, false, []int{32, 16}, []string{"zh", "en"}, []any{}} {
		request.Extension.Options = map[string]any{"selected": value}
		if err := request.Validate(); err != nil {
			t.Errorf("rejected %v: %v", value, err)
		}
	}
	for _, value := range []any{nil, []bool{false}, []any{1, "1"}, []int{1, 1}, map[string]string{"x": "y"}, strings.Repeat("x", 64<<10)} {
		request.Extension.Options = map[string]any{"selected": value}
		if err := request.Validate(); err == nil {
			t.Errorf("accepted invalid option type %T", value)
		}
	}
	request.Extension.Options = map[string]any{"": false}
	if request.Validate() == nil {
		t.Error("empty field name")
	}
}

func TestThumbnailStrings(t *testing.T) {
	const httpsCover = "https://example.org/cover.webp"
	const inline = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	res := &Resource{Files: []*FileInfo{
		{Name: "direct.mp4", Thumbnail: httpsCover},
		{Name: "embedded.mp4", Thumbnail: inline},
		{Name: "missing.mp4", Thumbnail: "data:image/png;base64,invalid"},
	}}
	res.SanitizeExtensionResult()
	for i, want := range []string{httpsCover, inline, ""} {
		file := res.Files[i]
		if file.Thumbnail != want || file.Name == "" {
			t.Errorf("file %d lost its name or has an unexpected preview", i)
		}
		raw, err := json.Marshal(file)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if got, ok := fields["thumbnail"]; ok != (want != "") || (ok && got != want) {
			t.Errorf("file %d serialized thumbnail as %v", i, got)
		}
	}
}

func TestExtensionPreviews(t *testing.T) {
	jpeg := func(n int) string {
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(append([]byte{0xff, 0xd8, 0xff}, make([]byte, n-3)...))
	}
	for _, bad := range []string{"http://example.org/poster.jpg", "https://user:pass@example.org/img", "data:image/svg+xml;base64,AAAA", "data:image/png;base64,AAAA", jpeg(192<<10) + "!!!!"} {
		if validThumbnail(bad) {
			t.Errorf("accepted unsafe preview: %.40s", bad)
		}
	}
	// Both a single large cover and a collection of smaller covers must survive.
	res := new(Resource)
	large, small := jpeg(3<<20), jpeg(128<<10)
	res.Files = append(res.Files, &FileInfo{Name: "large.mp4", Thumbnail: large})
	for i := 0; i < 17; i++ {
		res.Files = append(res.Files, &FileInfo{Name: "test.mp4", Thumbnail: small})
	}
	res.Files[0].Name = "quality/360p.mp4"
	res.SanitizeExtensionResult()
	if res.Files[0].Thumbnail != large || strings.Contains(res.Files[0].Name, "/") {
		t.Fatal("large thumbnail lost or unsafe filename")
	}
	for i, file := range res.Files[1:] {
		if file.Thumbnail != small {
			t.Errorf("lost thumbnail %d", i+1)
		}
	}
}

func TestExtensionRequestDefaults(t *testing.T) {
	yes, no := true, false
	parent := &Request{Browser: &BrowserRequest{Anchor: &AnchorRef{ID: "download"}}, Extension: &ExtensionRequest{Identity: "provider", Fallback: &yes, Options: map[string]any{"a": true, "b": 1, "c": []string{"a"}, "d": []string{"b"}}}, Labels: map[string]string{"private": "yes"}, Extra: map[string]any{"header": "secret"}}
	file := &Request{URL: "https://example.org/file", Extension: &ExtensionRequest{Fallback: &no, Options: map[string]any{"a": false, "b": 0, "c": []string{}}}}
	x, y := file.WithResolveDefaults(parent), file.WithResolveDefaults(parent)
	if x.Extra != nil || x.Labels != nil || *x.Extension.Fallback || x.Extension.Identity != "provider" || x.Extension.Options["a"] != false || x.Extension.Options["b"] != 0 || len(x.Extension.Options["c"].([]string)) != 0 {
		t.Fatalf("unexpected defaults: %+v", x)
	}
	x.Browser.Anchor.ID = "other"
	x.Extension.Options["d"].([]string)[0] = "other"
	*x.Extension.Fallback = true
	if y.Browser.Anchor.ID != "download" || y.Extension.Options["d"].([]string)[0] != "b" || *y.Extension.Fallback || no {
		t.Fatal("file requests share mutable defaults")
	}
}
