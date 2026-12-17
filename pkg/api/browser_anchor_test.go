package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

func TestBrowserAnchorLifecycle(t *testing.T) {
	d := download.NewDownloader(&download.DownloaderConfig{StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	config, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	saved := *config
	saved.MaxRunning = 0
	saved.DownloadDir = t.TempDir()
	if err := d.PutConfig(&saved); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifest := `{"name":"demo","title":"Demo","version":"1","settings":[{"name":"cookie","value":"secret"}],
        "browser":{"anchors":[
           {"id":"watch","urls":["*://*.example.org/watch/*"],"title":"Save video","tooltip":"Save this clip","showIcon":false,"style":"height: 32px; border-radius: 8px;","cookies":true,"mounts":[{"selector":"#actions","placement":"left","showOn":"hover"},{"selector":"#legacy","placement":"beforeend","offset":{"x":3,"y":1}}],"excludeUrls":["*://*.example.org/watch/private/*"]},
           {"id":"public","urls":["*://*.example.org/watch/*"],"mounts":[{"selector":"#actions"}]},
           {"id":"anonymous","urls":["*://*.example.org/watch/*"],"cookies":false,"mounts":[{"selector":"#actions"}]},
           {"id":"row","urls":["https://example.org/list/*"],"excludeUrls":["https://example.org/list/ads/*"],"mounts":[{"selector":"a"}],"source":{"attribute":"href"}}]},
        "scripts":[{"event":"onResolve","match":{"urls":["*://*.example.org/watch/*"]},"entry":"video.js"},
            {"event":"onResolve","match":{"urls":["*://*.example.org/plain/*"]},"entry":"other.js"}]}`
	for name, data := range map[string]string{
		"manifest.json": manifest,
		"video.js": `gopeed.events.onResolve(ctx => {
            if ("anchor" in ctx || "identity" in ctx.req.browser?.anchor) throw new Error("unexpected anchor shape")
            const header = ctx.req.extra.header
            if (header["User-Agent"] !== "Test UA") throw new Error("missing UA")
            if (ctx.req.browser?.anchor.id === "watch" && header.Cookie !== "test=local") throw new Error("missing browser cookie")
            const quality = { name:"quality", type:"number", title:"Quality", options:[{label:"HD",value:720}] }
            ctx.res = {options:[quality], files:[{name:ctx.req.browser?.anchor.id + ".mp4",
                req:{url:ctx.req.url, labels:{demo:"1"}, extension:{options:{quality:720, tracks:["en"]}}},
                thumbnail:"https://example.org/poster.jpg",
                options:[{...quality, value:720},{name:"tracks",title:"Tracks",type:"string",multiple:true,
                 options:[{label:"English",value:"en"}]}]}]}
        })`,
		"other.js": `gopeed.events.onResolve(ctx => {ctx.res={files:[{name:ctx.req.browser?.anchor == null ? "plain.txt" : "wrong.txt", req:{url:ctx.req.url}}]}})`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
		t.Fatal(err)
	}
	const match = "/api/v1/extensions/anchors/match"
	const resolve = "/api/v1/resolve"
	const page = "https://example.org/watch"
	lookup := func(page string) []download.MatchedAnchor {
		t.Helper()
		return serviceTestRequest[[]download.MatchedAnchor](t, service, http.MethodPost, match, map[string]string{"url": page})
	}
	matches := lookup(page)
	if len(matches) != 3 || matches[0].Identity != "demo" {
		t.Fatalf("invalid matches: %+v", matches)
	}
	anchors := []download.AnchorButton{matches[0].Anchor, matches[1].Anchor, matches[2].Anchor}
	if anchors[0].Tooltip != "Save this clip" || anchors[1].Tooltip != "" {
		t.Fatal("tooltip must stay local to its anchor")
	}
	if anchors[0].Style != "height: 32px; border-radius: 8px;" || anchors[1].Style != "" {
		t.Fatal("button style was lost or shared")
	}
	if anchors[0].ShowIcon == nil || *anchors[0].ShowIcon || anchors[1].ShowIcon != nil {
		t.Fatal("explicit false and omitted showIcon must remain distinct")
	}
	mounts := anchors[0].Mounts
	if len(mounts) != 2 || mounts[0].ShowOn != "hover" || mounts[1].ShowOn != "" || mounts[0].Selector != "#actions" || mounts[0].Placement != "left" ||
		mounts[1].Selector != "#legacy" || mounts[1].Placement != "beforeend" || mounts[1].Offset == nil || mounts[1].Offset.X != 3 {
		t.Fatalf("lost ordered mount positions: %+v", mounts)
	}
	if !anchors[0].Cookies || anchors[1].Cookies || anchors[2].Cookies {
		t.Fatal("cookie permission must be specific to the selected anchor and off by default")
	}
	if matches[0].Title != "Demo" || anchors[0].Title != "Save video" {
		t.Fatal("provider and anchor titles should remain independent")
	}
	_, raw := service.JSON(http.MethodPost, match, nil, []byte(`{"url":"https://example.org/watch"}`), nil)
	for _, private := range []string{"secret", "settings", "video.js", dir, "urls", "excludeUrls", "entry", "labels", "private"} {
		if bytes.Contains(raw, []byte(private)) {
			t.Fatalf("private data in matches: %s", raw)
		}
	}
	// A previous match must not strip the filters from the installed manifest.
	if got := lookup("https://sub.example.org/watch/private/1"); len(got) != 2 || got[0].Anchor.ID != "public" {
		t.Fatalf("anchor exclusion did not apply: %+v", got)
	}
	if got := lookup("https://example.org/list/1"); len(got) != 1 || got[0].Anchor.ID != "row" {
		t.Fatalf("listing with no matching page resolver: %+v", got)
	}
	for _, page := range []string{"https://example.org/watchlist", "https://example.org.evil/watch",
		"https://example.org/list/ads/2", "https://example.org/plain"} {
		if got := lookup(page); got == nil || len(got) != 0 {
			t.Fatalf("expected empty array for %q, got %#v", page, got)
		}
	}
	for _, bad := range []string{`{}`, `{"url":"example.org"}`, `{"url":"https://user:pass@example.org/watch"}`,
		`{"url":"file:///private"}`, `{"url":"javascript:alert(1)"}`} {
		_, raw := service.JSON(http.MethodPost, match, nil, []byte(bad), nil)
		var result model.Result[any]
		if json.Unmarshal(raw, &result) != nil || result.Code != model.CodeInvalidParam {
			t.Fatalf("expected invalid match request, got %s", raw)
		}
	}
	installed := serviceTestRequest[[]download.Extension](t, service, http.MethodGet, "/api/v1/extensions", nil)
	if len(installed) != 1 || len(installed[0].Browser.Anchors[0].ExcludeURLs) != 1 {
		t.Fatal("matching changed the management API")
	}
	extra := map[string]any{"header": map[string]string{"Cookie": "test=local", "User-Agent": "Test UA"}}
	target := map[string]any{"url": "https://example.org/watch?v=1", "extra": extra}
	anchor := map[string]any{"id": "watch"}
	target["browser"] = map[string]any{"anchor": anchor}
	target["extension"] = map[string]any{"identity": "demo", "fallback": false, "options": map[string]any{"quality": 1, "enabled": false}}
	request := map[string]any{"req": target}
	res := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, resolve, request).Res
	file := res.Files[0]
	if file.Req.BrowserAnchor().ID != "watch" || file.Req.Extra != nil || file.Req.Extension.Options["enabled"] != false || file.Name != "watch.mp4" || len(res.Options) != 1 || len(file.Options) != 2 || !file.Options[1].Multiple || file.Thumbnail != "https://example.org/poster.jpg" || file.Req.Extension.Options["quality"] != float64(720) {
		t.Fatalf("lost resolver data: %+v", file)
	}
	plain := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, "/api/v1/resolve",
		map[string]any{"req": map[string]string{"url": "https://example.org/plain"}})
	if plain.Res.Files[0].Name != "plain.txt" {
		t.Fatal("ordinary resolution should not have a browser anchor")
	}

	file.Req.Extension.Options = map[string]any{"quality": 480, "enabled": false, "tracks": []string{"en", "fr"}}
	batch := serviceTestRequest[download.CreateTaskBatchResult](t, service, http.MethodPost, "/api/v1/tasks/batch", &base.CreateTaskBatch{Reqs: []*base.CreateTaskBatchItem{{Req: file.Req}}})
	task := serviceTestRequest[download.Task](t, service, http.MethodGet, "/api/v1/tasks/"+batch.TaskIDs[0], nil)
	req := task.Meta.Req
	if req.BrowserAnchor().ID != "watch" || req.Extension.Identity != "demo" || *req.Extension.Fallback || req.Labels["demo"] != "1" || req.Extension.Options["quality"] != float64(480) || req.Extension.Options["enabled"] != false || len(req.Extension.Options["tracks"].([]any)) != 2 {
		t.Fatalf("lost request: %+v", req)
	}
	checkRejected := func(url string) {
		t.Helper()
		target["url"] = url
		body, _ := json.Marshal(request)
		_, raw := service.JSON(http.MethodPost, resolve, nil, body, nil)
		var result model.Result[any]
		if json.Unmarshal(raw, &result) != nil || result.Code == model.CodeOk {
			t.Fatalf("expected rejection, got %s", raw)
		}
	}
	// Another button from this extension opted in. Neither that permission nor
	// an override supplied by the caller can grant these buttons cookies.
	for _, id := range []string{"public", "anonymous"} {
		anchor["id"] = id
		anchor["cookies"] = true
		extra["header"] = map[string]string{"Cookie": "test=local", "User-Agent": "Test UA"}
		checkRejected("https://example.org/watch?v=1")
		delete(anchor, "cookies")
		extra["header"] = map[string]string{"User-Agent": "Test UA"}
		public := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, resolve, request)
		if public.Res.Files[0].Name != id+".mp4" {
			t.Fatal("a UA-only request should resolve using the selected anchor")
		}
	}
	anchor["id"] = "watch"
	for _, bad := range []map[string]string{{"Authorization": "bad"}, {"Cookie": "test=local", "User-Agent": "Test UA\r\nX: bad"}} {
		extra["header"] = bad
		checkRejected("https://example.org/watch?v=1")
	}
	extra["header"] = map[string]string{"Cookie": "test=local", "User-Agent": "Test UA"}
	target["rawUrl"] = "https://example.org/plain"
	checkRejected("https://example.org/watch?v=1")
	delete(target, "rawUrl")
	target["labels"] = map[string]string{"other": "true"}
	checkRejected("https://example.org/watch?v=1")
	delete(target, "labels")
	checkRejected("javascript:alert(1)")
	checkRejected("https://user:pass@example.org/watch")
	anchor["id"] = "different"
	checkRejected("https://example.org/watch?v=2")
	anchor["id"] = "watch"
	// A button may have been rendered before an extension update. Never reuse
	// an old permission or keep exposing a button removed from the manifest.
	update := func(data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
			t.Fatal(err)
		}
	}
	update(strings.Replace(manifest, `"cookies":true`, `"cookies":false`, 1))
	if got := lookup(page); len(got) != 3 || got[0].Anchor.Cookies {
		t.Fatalf("stale permission after update: %+v", got)
	}
	checkRejected("https://example.org/watch?v=2")
	update(strings.Replace(manifest, `"browser":`, `"removed":`, 1))
	if got := lookup(page); len(got) != 0 {
		t.Fatal("removed buttons survived an extension update")
	}
	checkRejected("https://example.org/watch?v=2")
	update(manifest)
	if got := lookup(page); len(got) != 3 || !got[0].Anchor.Cookies {
		t.Fatalf("updated buttons not installed: %+v", got)
	}
	if err := d.SwitchExtension("demo", false); err != nil {
		t.Fatal(err)
	}
	checkRejected("https://example.org/watch?v=2")
	if got := lookup(page); len(got) != 0 {
		t.Fatal("disabled extension advertised")
	}
	for _, bad := range []string{
		`{"id":"missing","mounts":[{"selector":"a"}]}`,
		`{"id":"empty","urls":[],"mounts":[{"selector":"a"}]}`,
		`{"id":"missing","urls":[" "],"mounts":[{"selector":"a"}]}`,
		`{"id":"x","mounts":[{"selector":"a"}]},{"id":"x","mounts":[{"selector":"b"}]}`,
		`{"id":"x","mounts":[]}`,
		`{"id":"x","mounts":[{"selector":"a","showOn":"bad"}]}`,
		`{"id":"x","mounts":[{"placement":"top-right","showOn":"hover"}]}`,
		`{"id":"x","mounts":[{"selector":"a"},{"selector":"b","placement":"script"}]}`,
		`{"id":"x","mounts":[{"placement":"left"}]}`,
		`{"id":"x","mounts":[{"selector":"  ","placement":"top-right"}]}`,
		`{"id":"x","mounts":[{"placement":"top-right"},{"selector":"a"}]}`,
		`{"id":"x","mounts":[{"placement":"top-right","all":true}]}`,
		`{"id":"x","mounts":[{"placement":"top-right"}],"source":{"attribute":"href"}}`,
		`{"id":"x","mounts":[{"selector":"a"}],"source":{"attribute":"value"}}`,
		`{"id":"x","mounts":[{"selector":"a"}],"cookies":"true"}`,
	} {
		bad = strings.ReplaceAll(bad, `"id":"x"`, `"id":"x","urls":["https://example.org/*"]`)
		data := strings.Replace(manifest, `{"id":"public","urls":["*://*.example.org/watch/*"],"mounts":[{"selector":"#actions"}]}`, bad, 1)
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.InstallExtensionByFolder(dir, true); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestBrowserAnchorIsolatesOwner(t *testing.T) {
	d := download.NewDownloader(&download.DownloaderConfig{StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	service, err := NewService(d)
	if err != nil {
		t.Fatal(err)
	}
	install := func(manifest, source string) {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		if source != "" {
			if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
			t.Fatal(err)
		}
	}
	// A and B deliberately use identical action IDs and URL rules. Both scripts
	// in A must see the same request. B must never see A's anchored request.
	const anchors = `"browser":{"anchors":[
		{"id":"row","urls":["http://127.0.0.1/list/*"],"source":{"attribute":"href"},"mounts":[{"selector":"a","all":true}],"cookies":true},
		{"id":"video","urls":["http://127.0.0.1/video/*"],"mounts":[{"selector":"#actions"}],"cookies":true}
	]}`
	const script = `{"event":"onResolve","entry":"index.js","match":{"urls":["http://127.0.0.1/video/*"]}}`
	const setup = `gopeed.events.onResolve(ctx=>{
		const name = ctx.req.browser?.anchor?.id || "client"
		const put = value => {ctx.res={files:[{name:value,req:{url:"https://example.org/file"}}]}}
	`
	install(`{"name":"a","title":"A","version":"1",`+anchors+`,"scripts":[`+script+`,`+script+`]}`, setup+`
		if (ctx.req.url.includes("/empty")) return
		if (ctx.req.url.includes("/zero-files")) { ctx.res = {files: []}; return }
		if (ctx.req.browser?.anchor && (ctx.req.extra.header.Cookie !== "test=fixture" || ctx.req.extra.header["User-Agent"] !== "Fixture")) return
		if (!ctx.res) put(name + "-A1")
		else if (ctx.res.files[0].name === name + "-A1") put(name + "-A2")
	})`)
	install(`{"name":"b","title":"B","version":"1",`+anchors+`,"scripts":[`+script+`,
		{"event":"onResolve","entry":"index.js","match":{"urls":["http://127.0.0.1/other/*"]}}]}`, setup+`
		put((ctx.res?.files[0]?.name || name) + "-B")
	})`)
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Cookie") != "" || r.UserAgent() == "Fixture" {
			t.Error("browser headers reached the protocol fallback")
		}
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Length", "4")
		_, _ = w.Write([]byte("page"))
	}))
	defer upstream.Close()
	page := upstream.URL + "/list/1"
	target := upstream.URL + "/video/1?p=27"
	const route = "/api/v1/resolve"
	yes, no := true, false
	req := model.ResolveTask{Req: &base.Request{URL: target, Extension: &base.ExtensionRequest{Identity: "a", Fallback: &no}, Browser: &base.BrowserRequest{Anchor: &base.AnchorRef{ID: "row"}}, Extra: map[string]any{"header": map[string]string{"Cookie": "test=fixture", "User-Agent": "Fixture"}}}}
	reject := func(r model.ResolveTask) {
		t.Helper()
		body, _ := json.Marshal(r)
		_, raw := service.JSON(http.MethodPost, route, nil, body, nil)
		var result model.Result[any]
		if json.Unmarshal(raw, &result) != nil || result.Code == model.CodeOk {
			t.Fatalf("expected rejection, got %s", raw)
		}
	}
	buttons := serviceTestRequest[[]download.MatchedAnchor](t, service, http.MethodPost, "/api/v1/extensions/anchors/match", map[string]string{"url": page})
	if len(buttons) != 2 || buttons[0].Identity != "a" || buttons[1].Identity != "b" ||
		buttons[0].Anchor.ID != "row" || buttons[1].Anchor.ID != "row" {
		t.Fatalf("expected separate actions on the same page: %+v", buttons)
	}
	check := func(r model.ResolveTask, want string) {
		t.Helper()
		got := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, route, r).Res
		if len(got.Files) != 1 || got.Files[0].Name != want {
			t.Fatalf("want %q, got %+v", want, got.Files)
		}
	}
	// Ordinary clients can name an extension without manufacturing an anchor.
	named := model.ResolveTask{ID: "preview", Req: &base.Request{URL: target, Extension: &base.ExtensionRequest{Identity: "a"}}}
	check(named, "client-A2")
	named.Req.Extension.Identity = "b"
	check(named, "client-B")
	named.Req.Extension.Identity = "missing"
	reject(named)
	noOwner := req
	noOwner.Req = req.Req.WithResolveDefaults(req.Req)
	noOwner.Req.Extension.Identity = ""
	reject(noOwner)
	check(req, "row-A2")
	other := req
	other.Req = req.Req.WithResolveDefaults(req.Req)
	other.Req.Extension.Identity = "b"
	check(other, "row-B")
	video := req
	video.Req = &base.Request{URL: target, Browser: &base.BrowserRequest{Anchor: &base.AnchorRef{ID: "video"}}, Extension: req.Req.Extension, Extra: req.Req.Extra}
	check(video, "video-A2")
	plain := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, "/api/v1/resolve", map[string]any{"req": map[string]string{"url": target}}).Res
	if plain.Files[0].Name != "client-A2-B" {
		t.Fatalf("ordinary resolution lost the client chain: %s", plain.Files[0].Name)
	}
	// Both a miss and an empty result respect fallback. With fallback off
	// neither the competing resolver nor the HTTP server may handle the link.
	requireNoResult := func(call model.ResolveTask) {
		t.Helper()
		before := hits.Load()
		body, _ := json.Marshal(call)
		status, raw := service.JSON(http.MethodPost, route, nil, body, nil)
		var result model.Result[any]
		if json.Unmarshal(raw, &result) != nil || status != http.StatusOK || result.Code != model.CodeError ||
			result.Msg != "no extension returned downloadable files" || result.Data != nil || hits.Load() != before {
			t.Fatalf("expected an extension-only failure without HTTP, got %s", raw)
		}
	}
	for _, path := range []string{"/other/1", "/video/empty", "/video/zero-files"} {
		for _, anchor := range []*base.AnchorRef{nil, req.Req.BrowserAnchor()} {
			input := &base.Request{URL: upstream.URL + path, Browser: &base.BrowserRequest{Anchor: anchor}, Extension: &base.ExtensionRequest{Identity: "a", Fallback: &no}}
			if anchor != nil {
				input.Extra = req.Req.Extra
			}
			call := model.ResolveTask{ID: "preview", Req: input}
			requireNoResult(call)
			for _, fallback := range []*bool{nil, &yes} {
				call.Req.Extension.Fallback = fallback
				before := hits.Load()
				result := serviceTestRequest[download.ResolveResult](t, service, http.MethodPost, route, call)
				if hits.Load() == before || result.ID != call.ID || result.Res == nil || len(result.Res.Files) != 1 {
					t.Fatalf("missing ordinary fallback for %s: %+v", path, result)
				}
				serviceTestRequest[any](t, service, http.MethodDelete, route+"/"+result.ID, nil)
			}
		}
	}
	// No identity still permits every matching extension with fallback off.
	check(model.ResolveTask{Req: &base.Request{URL: target, Extension: &base.ExtensionRequest{Fallback: &no}}}, "client-A2-B")
	requireNoResult(model.ResolveTask{Req: &base.Request{URL: upstream.URL + "/unmatched", Extension: &base.ExtensionRequest{Fallback: &no}}})
	if err := d.SwitchExtension("a", false); err != nil {
		t.Fatal(err)
	}
	reject(req)
	check(other, "row-B")
}
