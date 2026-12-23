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
async onOptionsChange({file:{name,options},options:values}){return {name:name+(values.audio?".m4a":values.quality+".mp4"),options:values.audio?options.slice(0,1):options}}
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

func TestResourcePreview(t *testing.T) {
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
let calls=0
ctx.res={options:[{name:"dm",title:"Danmaku",type:"boolean",value:false},{name:"quality",title:"Quality",type:"number"}],
 async onOptionsChange({req,res,options}) {
  if(req.url!=="https://example.org/watch")throw Error("missing request")
  const videos=res.files.filter(f=>f.key==="video")
  if(options.dm) videos.unshift({key:"dm",name:"chat.xml",req:{url:"https://example.org/xml"},options:[{name:"test",type:"boolean",title:"test",value:false}],onOptionsChange({options}){return {size:options.test?20:10}}})
  return {name:"batch"+(++calls),files:videos}
 },
 files:[{key:"video",name:"test",req:{url:ctx.req.url},options:[{name:"quality",type:"number",title:"Quality",value:720}],
 async onOptionsChange({file,req,options}){return {name:file.name+options.quality+".mp4"}}
 }]}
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
	if res.ExtensionIdentity == "" || res.ExtensionTitle != "Preview" {
		t.Fatalf("missing option provider: %+v", res)
	}
	if res.PreviewID == "" || res.Res.Files[0].Name != "test720.mp4" {
		t.Fatalf("%+v", res)
	}
	update := func(batch bool, edits ...download.PreviewEdit) download.PreviewOutput {
		t.Helper()
		return serviceTestRequest[download.PreviewOutput](t, service, "POST", path+"/options", download.PreviewInput{ID: res.PreviewID, Batch: map[string]any{"dm": batch}, Files: edits})
	}
	out := serviceTestRequest[download.PreviewOutput](t, service, "POST", path+"/options", download.PreviewInput{ID: res.PreviewID, Batch: map[string]any{"dm": true, "quality": 480}, Files: []download.PreviewEdit{{Index: 0}}})
	if out.Res == nil || out.Res.Name != "batch1" || len(out.Res.Files) != 2 || out.PreviousIndexes[0] != -1 || out.PreviousIndexes[1] != 0 {
		t.Fatalf("%+v", out)
	}
	if out.Res.Files[0].Req.RawURL != "https://example.org/watch" {
		t.Fatal("missing parent")
	}
	cleared := update(true, download.PreviewEdit{Index: 0}, download.PreviewEdit{Index: 1})
	if cleared.Res == nil || cleared.Res.Options[1].Value != nil {
		t.Fatalf("stale quality %+v", cleared)
	}
	row := update(true, download.PreviewEdit{Index: 0, Overrides: map[string]any{"test": true}})
	if row.Files[0].Size != 20 {
		t.Fatalf("%+v", row)
	}
	out = update(false, download.PreviewEdit{Index: 0}, download.PreviewEdit{Index: 1})
	if out.Res.Name != "batch3" || len(out.Res.Files) != 1 || out.PreviousIndexes[0] != 1 {
		t.Fatalf("%+v", out)
	}
	row = update(false, download.PreviewEdit{Index: 0, Overrides: map[string]any{"quality": 480}})
	if row.Files[0].Name != "test480.mp4" {
		t.Fatalf("%+v", row)
	}
}
