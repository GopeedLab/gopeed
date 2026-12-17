package api

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/download"
)

func TestFilePreview(t *testing.T) {
	d := download.NewDownloader(&download.DownloaderConfig{StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	service, err := NewService(d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string]string{
		"manifest.json": `{"name":"preview","title":"Preview","version":"1","scripts":[{"event":"onResolve","match":{"urls":["https://example.org/*"]},"entry":"main.js"}]}`,
		"main.js": `gopeed.events.onResolve(ctx=>{
const audio={name:"audio",type:"boolean",title:"Audio"}
ctx.res={options:[audio],files:[{name:"test",req:{url:ctx.req.url},options:[{...audio,value:false},{name:"quality",type:"number",title:"Quality",value:720}],
async onOptionsChange({name,options,values}){return {name:name+(values.audio?".m4a":values.quality+".mp4"),options:values.audio?options.slice(0,1):options}}
},{name:"fixed.mp4",req:{url:ctx.req.url}}]}
})`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
		t.Fatal(err)
	}
	const path = "/api/v1/resolve"
	res := serviceTestRequest[download.ResolveResult](t, service, "POST", path, map[string]any{"req": map[string]string{"url": "https://example.org/watch"}})
	if res.PreviewID == "" || res.Res.Files[0].Name != "test720.mp4" {
		t.Fatalf("%+v", res)
	}
	for _, audio := range []bool{true, false} {
		out := serviceTestRequest[download.PreviewOutput](t, service, "POST", path+"/options", download.PreviewInput{ID: res.PreviewID, Batch: map[string]any{"audio": audio}, Files: []download.PreviewEdit{{Index: 0, Overrides: map[string]any{"quality": 480}}}})
		r := out.Files[0]
		if audio && (len(r.Options) != 1 || r.Name != "test.m4a") || !audio && (len(r.Options) != 2 || r.Name != "test480.mp4") {
			t.Fatalf("%+v", r)
		}
	}
	out := serviceTestRequest[download.PreviewOutput](t, service, "POST", path+"/options", download.PreviewInput{
		ID: res.PreviewID, Files: []download.PreviewEdit{{Index: 0, Overrides: map[string]any{"quality": "bad"}}, {Index: 1}},
	})
	if len(out.Files) != 2 || out.Files[0].Error == "" || out.Files[1].Name != "fixed.mp4" {
		t.Fatalf("partial result: %+v", out)
	}
	for _, rows := range [][]download.PreviewEdit{{{Index: -1}}, {{Index: 2}}, {{Index: 0}, {Index: 0}}} {
		if _, err := d.PreviewOptions(download.PreviewInput{ID: res.PreviewID, Files: rows}); err == nil {
			t.Fatal("invalid indexes accepted")
		}
	}
	for range 2 {
		serviceTestRequest[any](t, service, "DELETE", path+"/preview/"+res.PreviewID, nil)
	}
	if _, err := d.PreviewOptions(download.PreviewInput{ID: res.PreviewID}); err == nil {
		t.Fatal("released preview still active")
	}

	// A later preview is owned by the extension, even if the client never closes it.
	again := serviceTestRequest[download.ResolveResult](t, service, "POST", path, map[string]any{"req": map[string]string{"url": "https://example.org/watch"}})
	if again.PreviewID == "" || again.PreviewID == res.PreviewID {
		t.Fatal("preview id was reused")
	}
	if err := d.SwitchExtension("preview", false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PreviewOptions(download.PreviewInput{ID: again.PreviewID}); err == nil {
		t.Fatal("disabled extension kept its preview")
	}
}
