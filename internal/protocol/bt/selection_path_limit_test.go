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

func btFileIndex(t *testing.T, f *btDownloadHarness, name string) int {
	t.Helper()
	for i, file := range f.Meta().Res.Files {
		if file.Name == name {
			return i
		}
	}
	t.Fatalf("%s absent from metadata", name)
	return -1
}

// The fixture sorts video.mp4 (48 KiB, or 48 KiB + 100 bytes) before
// readme.txt (16 KiB), so with 16 KiB pieces readme.txt shares its first piece
// with the end of video.mp4 only in the unaligned case.
func TestBTSelectionOverlongPathPieceSharing(t *testing.T) {
	// 256 bytes exceeds the 255 limit on every filesystem, including APFS.
	overlong := strings.Repeat("a", 256)
	readme := btPayload(16*1024, "readme")
	for _, tc := range []struct {
		name     string
		videoLen int
		shared   bool
	}{
		{"aligned", 48 * 1024, false},
		{"shared piece", 48*1024 + 100, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			magnet := overlongSelectionFixture(t, overlong, readme, btPayload(tc.videoLen, "video"))

			t.Run("readme only", func(t *testing.T) {
				f := btDownloadFetcher(t, nil)
				btResolve(t, f, magnet)
				dir := filepath.Join(t.TempDir(), "out")
				f.Meta().Opts = &base.Options{Path: dir}
				selection := []int{btFileIndex(t, f, "readme.txt")}
				if err := f.Patch(nil, &base.Options{SelectFiles: selection}); err != nil {
					t.Fatal(err)
				}
				if tc.shared {
					if err := f.ValidatePath(dir); err == nil || !strings.Contains(err.Error(), overlong) {
						t.Fatalf("ValidatePath = %v, want error naming the overlong segment", err)
					}
					if err := f.Start(); err == nil || !strings.Contains(err.Error(), overlong) {
						t.Fatalf("Start = %v, want error naming the overlong segment", err)
					}
					if _, err := os.Stat(dir); !os.IsNotExist(err) {
						t.Fatalf("download directory created before validation failed: %v", err)
					}
					if got := f.Meta().Opts.SelectFiles; len(got) != 1 || got[0] != selection[0] {
						t.Fatalf("validation changed the user's selection to %v", got)
					}
					return
				}
				if err := f.ValidatePath(dir); err != nil {
					t.Fatalf("ValidatePath = %v, want nil", err)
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

			for _, mode := range []string{"video only", "empty selection", "every file selected"} {
				t.Run(mode, func(t *testing.T) {
					f := btDownloadFetcher(t, nil)
					btResolve(t, f, magnet)
					dir := filepath.Join(t.TempDir(), "out")
					f.Meta().Opts = &base.Options{Path: dir}
					var selection []int
					switch mode {
					case "video only":
						selection = []int{btFileIndex(t, f, "video.mp4")}
					case "every file selected":
						selection = []int{0, 1}
					}
					if selection != nil {
						if err := f.Patch(nil, &base.Options{SelectFiles: selection}); err != nil {
							t.Fatal(err)
						}
					}
					if err := f.ValidatePath(dir); err == nil || !strings.Contains(err.Error(), overlong) {
						t.Fatalf("ValidatePath = %v, want error naming the overlong segment", err)
					}
					if err := f.Start(); err == nil || !strings.Contains(err.Error(), overlong) {
						t.Fatalf("Start = %v, want error naming the overlong segment", err)
					}
					if _, err := os.Stat(dir); !os.IsNotExist(err) {
						t.Fatalf("download directory created before validation failed: %v", err)
					}
				})
			}
		})
	}
}

// The file store creates every zero-length file when it opens a torrent, so an
// overlong path to an unselected empty file must be rejected before any write.
func TestBTSelectionValidatesUnselectedZeroLengthFile(t *testing.T) {
	readme := btPayload(16*1024, "readme")
	for _, tc := range []struct {
		name    string
		segment string
		wantErr bool
	}{
		{"overlong directory", strings.Repeat("a", 256), true},
		{"valid directory", strings.Repeat("a", 20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			magnet := overlongSelectionFixture(t, tc.segment, readme, []byte{})
			f := btDownloadFetcher(t, nil)
			btResolve(t, f, magnet)
			dir := filepath.Join(t.TempDir(), "out")
			f.Meta().Opts = &base.Options{Path: dir}
			selection := []int{btFileIndex(t, f, "readme.txt")}
			if err := f.Patch(nil, &base.Options{SelectFiles: selection}); err != nil {
				t.Fatal(err)
			}
			if tc.wantErr {
				if err := f.ValidatePath(dir); err == nil || !strings.Contains(err.Error(), tc.segment) {
					t.Fatalf("ValidatePath = %v, want error naming the overlong segment", err)
				}
				if err := f.Start(); err == nil || !strings.Contains(err.Error(), tc.segment) {
					t.Fatalf("Start = %v, want error naming the overlong segment", err)
				}
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Fatalf("download directory created before validation failed: %v", err)
				}
				if got := f.Meta().Opts.SelectFiles; len(got) != 1 || got[0] != selection[0] {
					t.Fatalf("validation changed the user's selection to %v", got)
				}
				return
			}
			if err := f.ValidatePath(dir); err != nil {
				t.Fatalf("ValidatePath = %v, want nil", err)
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
		})
	}
}
