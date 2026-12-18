package download

import (
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
)

func TestDownloader_Extension_DuplicateResourceFolderPath(t *testing.T) {
	setupDownloader(func(downloader *Downloader) {
		if _, err := downloader.InstallExtensionByFolder("./testdata/extensions/duplicate_folder", false); err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			name      string
			url       string
			wantName  string
			wantPaths []string
		}{
			{
				name:      "path equals resource name",
				url:       "https://example.com/share",
				wantName:  "冰环",
				wantPaths: []string{""},
			},
			{
				name:      "path starts with resource name",
				url:       "https://example.com/share/nested",
				wantName:  "冰环",
				wantPaths: []string{"docs"},
			},
			{
				name:      "path with similar prefix",
				url:       "https://example.com/share/similar",
				wantName:  "冰环",
				wantPaths: []string{"冰环-extra"},
			},
			{
				name:      "path with backslash separator",
				url:       "https://example.com/share/backslash",
				wantName:  "冰环",
				wantPaths: []string{"docs"},
			},
			{
				name:      "path repeats folder more than once",
				url:       "https://example.com/share/deep",
				wantName:  "冰环",
				wantPaths: []string{"冰环/docs"},
			},
			{
				name:      "path with leading and trailing slashes",
				url:       "https://example.com/share/slashes",
				wantName:  "冰环",
				wantPaths: []string{"docs"},
			},
			{
				name:      "multiple files mix duplicate and similar prefix",
				url:       "https://example.com/share/mixed",
				wantName:  "冰环",
				wantPaths: []string{"", "冰环-extra"},
			},
			{
				name:      "sanitized resource name matches sanitized path",
				url:       "https://example.com/share/sanitized",
				wantName:  "冰环_分享",
				wantPaths: []string{"docs"},
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				rr, err := downloader.Resolve(&base.Request{URL: test.url})
				if err != nil {
					t.Fatal(err)
				}
				if rr.Res.Name != test.wantName {
					t.Fatalf("resource name = %q, want %q", rr.Res.Name, test.wantName)
				}
				if len(rr.Res.Files) != len(test.wantPaths) {
					t.Fatalf("files = %d, want %d", len(rr.Res.Files), len(test.wantPaths))
				}
				for i, want := range test.wantPaths {
					if got := rr.Res.Files[i].Path; got != want {
						t.Fatalf("file %d path = %q, want %q", i, got, want)
					}
				}
			})
		}
	})
}
