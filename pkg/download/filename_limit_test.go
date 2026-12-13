package download

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

func TestAutoRenameUsesDestinationLimit(t *testing.T) {
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	root := t.TempDir()
	limit := util.FilenameLimitForDir(root)
	// This fits intact on typical UTF-16 volumes but exceeds 255 UTF-8 bytes.
	const titleLength = 110
	title := strings.Repeat("界", titleLength) + ".txt"
	wantTitle := func(suffix string) string {
		n := min(titleLength, (limit.Max-len(suffix))/limit.Len("界"))
		return strings.Repeat("界", n) + suffix
	}
	url := startCategoryFileServer(t, title, []byte("download"))
	for _, tc := range []struct{ custom, want string }{
		{"", wantTitle(".txt")},
		{"", wantTitle(" (1).txt")},
		{strings.Repeat("x", limit.Max) + ".txt", strings.Repeat("x", limit.Max-4) + ".txt"},
		{strings.Repeat("x", limit.Max) + ".txt", strings.Repeat("x", limit.Max-8) + " (1).txt"},
	} {
		id, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: root, Name: tc.custom})
		if err != nil {
			t.Fatal(err)
		}
		waitForTaskTerminal(t, d, id, 5*time.Second)
		if got := d.GetTask(id).Meta.Opts.Name; got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
		data, err := os.ReadFile(filepath.Join(root, tc.want))
		if err != nil || string(data) != "download" {
			t.Fatalf("downloaded content = %q, %v", data, err)
		}
	}
}

func TestExtensionDefersFilenameLimitUntilDestinationIsKnown(t *testing.T) {
	d := newCancellationDownloader(t)
	defer d.Close()
	title := strings.Repeat("界", 110)
	installCancellationExtension(t, d, "onResolve", fmt.Sprintf(`gopeed.events.onResolve(ctx => {
   const title = %q;
   ctx.res = {name: title, files: [{name: title + ".txt", req: {url: "https://example.com/file"}}]};
 });`, title+"/end"))
	rr, err := d.Resolve(&base.Request{URL: "https://example.com/long-name"})
	if err != nil {
		t.Fatal(err)
	}
	want := title + "_end"
	if rr.Res.Name != want || rr.Res.Files[0].Name != want+".txt" {
		t.Fatalf("unexpected resolved names: %d, %d, want %d, %d", len(rr.Res.Name), len(rr.Res.Files[0].Name), len(want), len(want)+4)
	}
}

func TestTaskGroupUsesParentFilenameLimit(t *testing.T) {
	d := newTaskGroupDownloader(t, nil, 0)
	root := t.TempDir()
	batch := taskGroupBatch(root, 1)
	batch.GroupName = strings.Repeat("界", 40)
	result, err := d.CreateDirectBatchWithResult(batch)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.groups[result.ParentID].Path; got != filepath.Join(root, batch.GroupName) {
		t.Fatalf("group path = %q", got)
	}
}
