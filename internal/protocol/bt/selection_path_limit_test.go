package bt

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
)

// overlongSelectionFixture seeds bundle/readme.txt and bundle/<overlong>/video.mp4
// from a loopback seeder. The overlong directory cannot exist on byte-limited
// filesystems, so the seeder reads the data from a short directory name through
// a custom FilePathMaker; piece hashes only cover content, so the torrent
// metadata can carry the overlong name.
func overlongSelectionFixture(t *testing.T, overlong string, readme, video []byte) string {
	t.Helper()
	src := t.TempDir()
	root := filepath.Join(src, "bundle")
	for name, data := range map[string][]byte{"readme.txt": readme, filepath.Join("long", "video.mp4"): video} {
		target := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	info := metainfo.Info{PieceLength: 16 * 1024}
	if err := info.BuildFromFilePath(root); err != nil {
		t.Fatal(err)
	}
	for i := range info.Files {
		for j, seg := range info.Files[i].Path {
			if seg == "long" {
				info.Files[i].Path[j] = overlong
			}
		}
	}
	raw, err := bencode.Marshal(&info)
	if err != nil {
		t.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: raw}

	cfg := torrent.TestingConfig(t)
	cfg.Seed = true
	cfg.DisableUTP = true
	cfg.DisableIPv6 = true
	cfg.DisableWebtorrent = true
	cfg.KeepAliveTimeout = time.Minute
	cfg.MaxAllocPeerRequestDataPerConn = 1 << 20
	cfg.DefaultStorage = storage.NewFileOpts(storage.NewFileClientOpts{
		ClientBaseDir: src,
		FilePathMaker: func(o storage.FilePathMakerOpts) string {
			parts := []string{o.Info.BestName()}
			for _, seg := range o.File.BestPath() {
				if seg == overlong {
					seg = "long"
				}
				parts = append(parts, seg)
			}
			return filepath.Join(parts...)
		},
	})
	seeder, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { seeder.Close() })
	seeded, _, err := seeder.AddTorrentSpec(torrent.TorrentSpecFromMetaInfo(mi))
	if err != nil {
		t.Fatal(err)
	}
	<-seeded.GotInfo()
	if err := seeded.VerifyDataContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	m, err := mi.MagnetV2()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(m.String())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Add("x.pe", seeder.ListenAddrs()[0].String())
	u.RawQuery = q.Encode()
	return u.String()
}

func TestBTSelectionAvoidsOverlongUnselectedPath(t *testing.T) {
	overlong := strings.Repeat("\u754c", 86) // 258 UTF-8 bytes
	if _, unit := maxFilenameLength(t.TempDir()); unit == "characters" {
		t.Skip("APFS/HFS accepts this UTF-16 length")
	}
	readme := btPayload(20*1024, "readme")
	video := btPayload(48*1024, "video")
	magnet := overlongSelectionFixture(t, overlong, readme, video)

	index := func(t *testing.T, f *btDownloadHarness, name string) int {
		t.Helper()
		for i, file := range f.Meta().Res.Files {
			if file.Name == name {
				return i
			}
		}
		t.Fatalf("%s absent from metadata", name)
		return -1
	}

	t.Run("selecting only the valid file downloads it", func(t *testing.T) {
		f := btDownloadFetcher(t, nil)
		btResolve(t, f, magnet)
		dir := filepath.Join(t.TempDir(), "out")
		f.Meta().Opts = &base.Options{Path: dir}
		if err := f.Patch(nil, &base.Options{SelectFiles: []int{index(t, f, "readme.txt")}}); err != nil {
			t.Fatal(err)
		}
		if err := f.ValidatePath(dir); err != nil {
			t.Fatalf("ValidatePath with only readme.txt selected = %v, want nil", err)
		}
		btStart(t, f)
		btAwaitDone(t, f)
		got, err := os.ReadFile(filepath.Join(dir, "bundle", "readme.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, readme) {
			t.Fatalf("readme.txt differs: got %d bytes, want %d", len(got), len(readme))
		}
		entries, err := os.ReadDir(filepath.Join(dir, "bundle"))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "readme.txt" {
			t.Fatalf("bundle directory contains %d entries, want only readme.txt", len(entries))
		}
	})

	t.Run("selecting the overlong path reports the segment", func(t *testing.T) {
		f := btDownloadFetcher(t, nil)
		btResolve(t, f, magnet)
		dir := filepath.Join(t.TempDir(), "out")
		f.Meta().Opts = &base.Options{Path: dir}
		if err := f.Patch(nil, &base.Options{SelectFiles: []int{index(t, f, "video.mp4")}}); err != nil {
			t.Fatal(err)
		}
		if err := f.ValidatePath(dir); err == nil || !strings.Contains(err.Error(), overlong) {
			t.Fatalf("ValidatePath with video.mp4 selected = %v, want error naming %q", err, overlong)
		}
		if err := f.Start(); err == nil || !strings.Contains(err.Error(), overlong) {
			t.Fatalf("Start with video.mp4 selected = %v, want error naming %q", err, overlong)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("download directory created despite validation failure: %v", err)
		}
	})
}
