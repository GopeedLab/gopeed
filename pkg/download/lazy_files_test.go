package download

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// Each test runs a real extension in its own preview engine.
func newLazyDownloader(t *testing.T, script string) *Downloader {
	t.Helper()
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	const manifest = `{"name":"pages","title":"Pages","version":"1","scripts":[{"event":"onResolve","match":{"urls":["https://example.org/*"]},"entry":"main.js"}]}`
	for name, data := range map[string]string{"manifest.json": manifest, "main.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.InstallExtensionByFolder(dir, true); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLazyDirectoryWalk(t *testing.T) {
	d := newLazyDownloader(t, `gopeed.events.onResolve(ctx=>{
          const file=n=>({name:n+'.txt',req:{url:'https://example.org/'+n}})
          const seen=new Set()
          ctx.res={
            onOptionsChange(){throw Error('resource callback must be ignored')},
            async loadFiles({folderId,cursor}){
              const k=folderId+':'+cursor
              if(seen.has(k))throw Error('uncached duplicate request')
              seen.add(k)
              if(!folderId) return cursor ? {items:[file('last')]} : {
                items:[{name:'many',folderId:'many'}, {name:'skip',folderId:'skip'},file('first')],
                nextCursor:'root-more'
              }
              if(folderId==='skip')throw Error('visited excluded directory')
              const start=Number(cursor||0)
              const items=Array.from({length:250},(_,i)=>file(start+i))
              return start<9750?{items,nextCursor:String(start+250)}:{items}
            }
          }
        })`)
	rr, err := d.ResolveTask(base.ResolveTask{Req: &base.Request{URL: "https://example.org/tree"}, SupportsLazyFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	id := rr.PreviewID
	p := rr.Res.LazyFiles
	if p == nil || len(p.Items) != 3 || p.Next == "" || *p.Items[2].Index != 0 || rr.Res.Name != "" || rr.Res.OnOptionsChange != nil {
		t.Fatalf("unexpected root: %+v", p)
	}
	q := PageRequest{ID: id, Folder: p.Items[0].Folder}
	if _, err := d.LoadFiles(PageRequest{ID: id, Folder: q.Folder, Cursor: p.Next}); err == nil {
		t.Fatal("root cursor accepted by child")
	}
	child, err := d.LoadFiles(q)
	if err != nil || len(child.Items) != 250 || child.Next == "" {
		t.Fatalf("first child page: %v", err)
	}
	if cached, err := d.LoadFiles(q); err != nil || cached != child {
		t.Fatalf("cached page: %v", err)
	}
	if lazyFileCount(t, d, id) != 251 {
		t.Fatal("eagerly read subsequent pages")
	}
	selection := TreeSelection{Root: true, Folders: []FolderSelection{{ID: p.Items[1].Folder, Selected: false}}, Files: []FileSelection{{Index: 1, Selected: false}}}
	request := SelectionRequest{ID: id, Selection: &selection}
	got := map[int]string{}
	pages := 0
	for {
		result, err := d.LoadSelection(request)
		if err != nil {
			t.Fatal(err)
		}
		pages++
		if request.Cursor != "" {
			again, err := d.LoadSelection(request)
			if err != nil || again != result {
				t.Fatalf("retry advanced cursor: %v", err)
			}
		}
		for _, f := range result.Files {
			if _, ok := got[*f.Index]; ok {
				t.Fatalf("duplicate %d", *f.Index)
			}
			got[*f.Index] = f.Path + "/" + f.Name
		}
		if result.Next == "" {
			break
		}
		request = SelectionRequest{ID: id, Cursor: result.Next}
	}
	if pages != 42 || len(got) != 10001 || got[0] != "/first.txt" || got[1] != "" || got[10001] != "many/9999.txt" {
		t.Fatalf("%d pages, %d unique files, last %q", pages, len(got), got[10001])
	}
	d.ReleasePreview(id)
	if _, err := d.LoadFiles(q); err == nil {
		t.Fatal("read released preview")
	}
}

func lazyFileCount(t *testing.T, d *Downloader, id string) int {
	t.Helper()
	p, err := d.lockTree(id)
	if err != nil {
		t.Fatal(err)
	}
	defer p.mu.Unlock()
	return len(p.lazy.files)
}

func TestLazyFileOptions(t *testing.T) {
	d := newLazyDownloader(t, `gopeed.events.onResolve(ctx => {
			const options=[{name:'images',type:'boolean',title:'Images',value:true}]
			ctx.res = { options, initialLevel: 2,
				onOptionsChange() { throw Error("global callback invoked") },
				async loadFiles({cursor}) {
					const name=cursor ? 'second' : 'first'
					const file={name:name+'.pdf',req:{url:'https://example.org/'+name},options,
						onOptionsChange({options}) {
							return {name:name+(options.images ? '.pdf' : '.text.pdf'),size:options.images ? 100 : 50}
						}
					}
					return cursor ? {items:[file]} : {items:[file],nextCursor:'more'}
				}
			}
		})`)
	rr, err := d.ResolveTask(base.ResolveTask{Req: &base.Request{URL: "https://example.org/list"}, SupportsLazyFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	defer d.ReleasePreview(rr.PreviewID)
	first := rr.Res.LazyFiles
	if rr.Res.InitialLevel != 2 || first == nil || len(first.Items) != 1 || first.Items[0].Size != 100 {
		t.Fatalf("unexpected root %+v", first)
	}
	change := PreviewInput{ID: rr.PreviewID, Batch: map[string]any{"images": false}, Files: []PreviewEdit{{Index: 0}}}
	result, err := d.PreviewOptions(change)
	if err != nil || len(result.Files) != 1 || result.Files[0].Name != "first.text.pdf" || result.Files[0].Size != 50 {
		t.Fatalf("batch preview: %+v %v", result, err)
	}
	second, err := d.LoadFiles(PageRequest{ID: rr.PreviewID, Cursor: first.Next})
	if err != nil || len(second.Items) != 1 || second.Items[0].Name != "second.text.pdf" || second.Items[0].Size != 50 {
		t.Fatalf("inherited batch: %+v %v", second, err)
	}
	change.Files = []PreviewEdit{{Index: 1, Overrides: map[string]any{"images": true}}}
	result, err = d.PreviewOptions(change)
	if err != nil || len(result.Files) != 1 || result.Files[0].Name != "second.pdf" {
		t.Fatalf("file override: %+v %v", result, err)
	}
	selected, err := d.LoadSelection(SelectionRequest{ID: rr.PreviewID, Selection: &TreeSelection{Root: true}})
	if err != nil || len(selected.Files) != 1 || selected.Files[0].Name != "first.text.pdf" || selected.Files[0].Req.ExtensionConfig().Options["images"] != false {
		t.Fatalf("batch on first page: %+v %v", selected, err)
	}
	selected, err = d.LoadSelection(SelectionRequest{ID: rr.PreviewID, Cursor: selected.Next})
	if err != nil || len(selected.Files) != 1 || selected.Files[0].Name != "second.pdf" || selected.Files[0].Req.ExtensionConfig().Options["images"] != true {
		t.Fatalf("override on second page: %+v %v", selected, err)
	}
}

func TestLazySelectionSplitsLargeUnpagedFolder(t *testing.T) {
	d := newLazyDownloader(t, `gopeed.events.onResolve(ctx=>{
          ctx.res={name:'   ',loadFiles(){return {items:Array.from({length:1201},(_,i)=>({name:i+".txt",req:{url:"https://example.org/"+i}}))}}}
        })`)
	task := base.ResolveTask{Req: &base.Request{URL: "https://example.org/list"}}
	if _, err := d.ResolveTask(task); err == nil {
		t.Fatal("legacy client received incomplete result")
	}
	task.SupportsLazyFiles = true
	result, err := d.ResolveTask(task)
	if err != nil {
		t.Fatal(err)
	}
	defer d.ReleasePreview(result.PreviewID)
	if result.Res.Name != "" {
		t.Fatal("blank root must not create a group")
	}
	in := SelectionRequest{ID: result.PreviewID, Selection: &TreeSelection{Root: true}}
	count := 0
	for {
		page, err := d.LoadSelection(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Files) == 0 || len(page.Files) > selectionPageSize {
			t.Fatalf("batch size: %d", len(page.Files))
		}
		for _, item := range page.Files {
			if *item.Index != count {
				t.Fatalf("index: %d, expected %d", *item.Index, count)
			}
			count++
		}
		if page.Next == "" {
			break
		}
		in = SelectionRequest{ID: result.PreviewID, Cursor: page.Next}
	}
	if count != 1201 {
		t.Fatalf("selected %d files", count)
	}
}

func TestLazyWalkRefreshesUnseenFilesAfterBatchChange(t *testing.T) {
	d := newLazyDownloader(t, `gopeed.events.onResolve(ctx => {
        let read = false
        const options = [{ name:'text', title:'Text', type:'boolean', value:false }]
        ctx.res = {options, loadFiles({folderId}) {
            if (!folderId) return {items:[{name:'reports', folderId:'remote'}]}
            if (read) throw Error('must reuse the loaded page')
            read = true
            return {items:[{
                name:'report.pdf', req:{url:'https://example.org/download'}, options,
                onOptionsChange({options}) {return {name: options.text ? 'report.txt' : 'report.pdf'}}
            }]}
        }}
    })`)
	res, err := d.ResolveTask(base.ResolveTask{Req: &base.Request{URL: "https://example.org/reports"}, SupportsLazyFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	id := res.PreviewID
	walk := func() *base.LazyItem {
		t.Helper()
		root, err := d.LoadSelection(SelectionRequest{ID: id, Selection: &TreeSelection{Root: true}})
		if err != nil || root.Next == "" || len(root.Files) != 0 {
			t.Fatalf("root: %+v %v", root, err)
		}
		page, err := d.LoadSelection(SelectionRequest{ID: id, Cursor: root.Next})
		if err != nil || len(page.Files) != 1 {
			t.Fatalf("child: %+v %v", page, err)
		}
		return page.Files[0]
	}
	first := walk()
	if _, err = d.PreviewOptions(PreviewInput{ID: id, Batch: map[string]any{"text": true}}); err != nil {
		t.Fatal(err)
	}
	second := walk()
	if first.Name != "report.pdf" || second.Name != "report.txt" || second.Req.ExtensionConfig().Options["text"] != true || *first.Index != *second.Index {
		t.Fatalf("stale or mutated preview: %+v, %+v", first, second)
	}
}

func TestLazyPageRetryIsAtomic(t *testing.T) {
	d := newLazyDownloader(t, `gopeed.events.onResolve(ctx=>{
        const file={name:'a',req:{url:'https://example.org/a'}}
        let attempt=0
        ctx.res={loadFiles({folderId,cursor}){
            if(!folderId)return {items:[{name:'dir',folderId:'secret'}]}
            if(cursor) return {items:[],nextCursor:cursor}
            attempt++
            if(attempt===1) return {items:[file,{name:'../bad',req:file.req}]}
            if(attempt===2) return {items:[file,{name:'loop',folderId}]}
            return {items:[file],nextCursor:'again'}
        }}
    })`)
	res, err := d.ResolveTask(base.ResolveTask{Req: &base.Request{URL: "https://example.org/retry"}, SupportsLazyFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	req := PageRequest{ID: res.PreviewID, Folder: res.Res.LazyFiles.Items[0].Folder}
	for range 2 {
		if _, err = d.LoadFiles(req); err == nil {
			t.Fatal("invalid page accepted")
		}
		if lazyFileCount(t, d, req.ID) != 0 {
			t.Fatal("failed page consumed a file index")
		}
	}
	page, err := d.LoadFiles(req)
	if err != nil || len(page.Items) != 1 || *page.Items[0].Index != 0 {
		t.Fatalf("retry: %+v %v", page, err)
	}
	req.Cursor = page.Next
	if _, err = d.LoadFiles(req); err == nil {
		t.Fatal("repeated cursor accepted")
	}
}
