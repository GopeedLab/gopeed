package bt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/anacrolix/torrent/metainfo"
)

// A torrent must not be able to write files outside the chosen download
// directory through ".." segments in its info name or file paths.
func TestFetcherRejectsTorrentPathTraversal(t *testing.T) {
	tests := []struct {
		name string
		info metainfo.Info
	}{
		{
			name: "path with dot-dot",
			info: metainfo.Info{
				Name: "bundle",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{"..", "..", "evil.txt"}},
				},
			},
		},
		{
			name: "best name is dot-dot",
			info: metainfo.Info{
				Name: "..",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{"evil.txt"}},
				},
			},
		},
		{
			name: "nested path with dot-dot",
			info: metainfo.Info{
				Name: "bundle",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{"nested", "..", "..", "..", "evil.txt"}},
				},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, dataURI := buildSyntheticTorrent(t, tc.info)
			h := btDownloadFetcher(t, nil)
			h.meta.Req = &base.Request{URL: dataURI}
			if err := h.Resolve(&base.Request{URL: dataURI}); err != nil {
				t.Fatalf("Resolve rejected metadata unexpectedly: %v", err)
			}
			parent := t.TempDir()
			downloadDir := filepath.Join(parent, "out")
			h.meta.Opts = &base.Options{Path: downloadDir}
			err := h.Start()
			if err == nil {
				t.Fatal("Start accepted a torrent whose path escapes the download directory")
			}
			if !strings.Contains(err.Error(), "not sub path") {
				t.Fatalf("Start error = %v, want path traversal rejection", err)
			}
			if _, statErr := os.Stat(filepath.Join(parent, "evil.txt")); !os.IsNotExist(statErr) {
				t.Fatalf("traversal file created outside download directory: %v", statErr)
			}
			if err := filepath.WalkDir(parent, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() {
					t.Errorf("unexpected file created during rejected start: %s", path)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Normal nested paths must still download to their expected location.
func TestFetcherAllowsNestedTorrentPath(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{
		"nested/deep/file.txt": btPayload(1024, "nested"),
	}, 0)
	f := btDownloadFetcher(t, nil)
	btResolve(t, f, fixture.Magnet)
	dir := t.TempDir()
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
}
