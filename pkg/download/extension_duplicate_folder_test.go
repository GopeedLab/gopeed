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
			name string
			url  string
			want string
		}{
			{name: "path equals resource name", url: "https://example.com/share", want: ""},
			{name: "path starts with resource name", url: "https://example.com/share/nested", want: "docs"},
			{name: "path with similar prefix", url: "https://example.com/share/similar", want: "冰环-extra"},
		} {
			t.Run(test.name, func(t *testing.T) {
				rr, err := downloader.Resolve(&base.Request{URL: test.url})
				if err != nil {
					t.Fatal(err)
				}
				if rr.Res.Name != "冰环" {
					t.Fatalf("resource name = %q, want %q", rr.Res.Name, "冰环")
				}
				if len(rr.Res.Files) != 1 {
					t.Fatalf("files = %d, want 1", len(rr.Res.Files))
				}
				if got := rr.Res.Files[0].Path; got != test.want {
					t.Fatalf("file path = %q, want %q", got, test.want)
				}
			})
		}
	})
}
