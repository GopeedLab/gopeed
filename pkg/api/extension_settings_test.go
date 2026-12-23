package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

func TestExtensionMultipleSettingsRoundTrip(t *testing.T) {
	dir, storage := t.TempDir(), t.TempDir()
	manifest := `{"name":"multi","title":"Multi","version":"1.0.0",
 "scripts":[{"event":"onResolve","match":{"urls":["*://127.0.0.1/*"]},"entry":"index.js"}],
 "settings":[
 {"name":"subs","title":"Subtitles","type":"string","multiple":true,"value":["en"],"options":[{"label":"Chinese","value":"zh"},{"label":"English","value":"en"}]},
 {"name":"tracks","title":"Tracks","type":"number","multiple":true,"required":true,"options":[{"label":"First","value":0},{"label":"Second","value":2}]},
 {"name":"prefix","title":"Prefix","type":"string","value":"old"}]}`
	script := `gopeed.events.onResolve(ctx => {
 const {subs,tracks,prefix}=gopeed.settings;
 if (!Array.isArray(subs)||!Array.isArray(tracks)||tracks.some(t=>typeof t!=="number")) throw new Error("expected arrays");
 ctx.res = {name:prefix, range:false, files:[{name:"video.mp4",size:0,
   options:[{name:"subs",title:"Subtitles",type:"string",multiple:true,value:subs.slice(),options:[{label:"Chinese",value:"zh"},{label:"English",value:"en"}]}],
   req:{url:"https://example.org/media",extension:{options:{subs:subs.slice(),tracks:tracks.slice()}}}}]};
 subs[0]="mutated";
 })`
	for name, src := range map[string]string{"manifest.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	open := func() (*download.Downloader, *Service) {
		d := download.NewDownloader(&download.DownloaderConfig{Storage: download.NewBoltStorage(storage), StorageDir: storage, TempDir: t.TempDir()})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		s, err := NewService(d)
		if err != nil {
			t.Fatal(err)
		}
		return d, s
	}
	d, s := open()
	if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
		t.Fatal(err)
	}
	const url = "/api/v1/extensions/multi"
	get := func() *download.Extension {
		return serviceTestRequest[*download.Extension](t, s, http.MethodGet, url, nil)
	}
	update := func(values map[string]any) {
		serviceTestRequest[any](t, s, http.MethodPut, url+"/settings", map[string]any{"settings": values})
	}
	if fields := get().Settings; !fields[0].Multiple || !reflect.DeepEqual(fields[0].Value, []any{"en"}) || !reflect.DeepEqual(fields[1].Value, []any{}) {
		t.Fatalf("unexpected initial settings %+v", fields)
	}
	if err := d.UpdateExtensionSettings("multi", map[string]any{"prefix": []string{"wrong"}}); err == nil {
		t.Fatal("typed array accepted by scalar setting")
	}
	update(map[string]any{"prefix": "saved", "subs": []string{"zh", "en"}, "tracks": []int{2, 0}})
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	d, s = open()
	defer d.Close()
	if fields := get().Settings; len(fields) != 3 || !fields[0].Multiple || !reflect.DeepEqual(fields[0].Value, []any{"zh", "en"}) || !reflect.DeepEqual(fields[1].Value, []any{float64(2), float64(0)}) {
		t.Fatalf("settings after restart: %+v", fields)
	}
	for _, change := range []string{`"subs":"en"`, `"subs":["missing"]`, `"subs":["en","en"]`, `"tracks":[]`, `"tracks":[0,"2"]`, `"tracks":[true]`, `"tracks":[{}]`, `"tracks":null`, `"prefix":[]`} {
		_, data := s.JSON(http.MethodPut, url+"/settings", nil, []byte(`{"settings":{"prefix":"bad",`+change+`}}`), nil)
		var result model.Result[any]
		if json.Unmarshal(data, &result) != nil || result.Code == model.CodeOk {
			t.Fatalf("accepted invalid %s: %s", change, data)
		}
	}
	for range 2 {
		r := serviceTestRequest[download.ResolveResult](t, s, http.MethodPost, "/api/v1/resolve", map[string]any{"req": map[string]string{"url": "http://127.0.0.1:1/watch"}})
		f := r.Res.Files[0]
		expected := map[string]any{"subs": []any{"zh", "en"}, "tracks": []any{float64(2), float64(0)}}
		if r.Res.Name != "saved" || !f.Options[0].Multiple || !reflect.DeepEqual(f.Options[0].Value, expected["subs"]) || !reflect.DeepEqual(f.Req.Extension.Options, expected) {
			t.Fatalf("unexpected script settings: %+v %+v", r.Res, f.Req)
		}
	}
	update(map[string]any{"subs": []string{}})
	if fields := get().Settings; !reflect.DeepEqual(fields[0].Value, []any{}) || !reflect.DeepEqual(fields[1].Value, []any{float64(2), float64(0)}) {
		t.Fatal("partial update cleared another setting")
	}
}
