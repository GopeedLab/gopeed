package download

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

func buildTestTorrentDataURI(t *testing.T, info metainfo.Info) string {
	t.Helper()
	if info.PieceLength == 0 {
		info.PieceLength = 16 * 1024
	}
	if len(info.Pieces) == 0 {
		sum := sha1.Sum([]byte("test"))
		info.Pieces = sum[:]
	}
	private := true
	info.Private = &private
	raw, err := bencode.Marshal(&info)
	if err != nil {
		t.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: raw}
	var encoded bytes.Buffer
	if err := mi.Write(&encoded); err != nil {
		t.Fatal(err)
	}
	return "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
}

func TestBTCreateRejectsOverlongSubdir(t *testing.T) {
	probe := filepath.Join(t.TempDir(), strings.Repeat("界", 86))
	if err := os.Mkdir(probe, 0700); err == nil {
		t.Skip("temporary filesystem accepts an 86-character CJK component")
	}
	dir258 := strings.Repeat("界", 86) // 258 UTF-8 bytes
	overlongURI := buildTestTorrentDataURI(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 10, Path: []string{dir258, "a.txt"}},
			{Length: 10, Path: []string{dir258, "b.txt"}},
		},
	})

	d := NewDownloader(&DownloaderConfig{
		Storage:    NewMemStorage(),
		StorageDir: t.TempDir(),
		TempDir:    t.TempDir(),
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	downloadDir := t.TempDir()

	// Resolved flow: Resolve succeeds, CreateWithOptions returns creation failure naming the segment.
	rr, err := d.Resolve(&base.Request{URL: overlongURI})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	taskID, err := d.CreateWithOptions(rr.ID, &base.Options{Path: downloadDir})
	if err == nil {
		t.Fatalf("CreateWithOptions succeeded with task %q, want error", taskID)
	}
	if !strings.Contains(err.Error(), dir258) {
		t.Fatalf("CreateWithOptions error %q does not contain offending segment", err.Error())
	}
	if got := len(d.GetTasks()); got != 0 {
		t.Fatalf("expected 0 tasks after rejected CreateWithOptions, got %d", got)
	}

	// Direct flow: CreateDirect returns creation failure immediately without creating a task.
	taskID, err = d.CreateDirect(&base.Request{URL: overlongURI}, &base.Options{Path: downloadDir})
	if err == nil {
		t.Fatalf("CreateDirect succeeded with task %q, want error", taskID)
	}
	if !strings.Contains(err.Error(), dir258) {
		t.Fatalf("CreateDirect error %q does not contain offending segment", err.Error())
	}
	if got := len(d.GetTasks()); got != 0 {
		t.Fatalf("expected 0 tasks after rejected CreateDirect, got %d", got)
	}

	// Boundary check: 85 CJK characters (255 UTF-8 bytes) fits ext4/btrfs and is accepted.
	dir255 := strings.Repeat("界", 85)
	okURI := buildTestTorrentDataURI(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 10, Path: []string{dir255, "a.txt"}},
			{Length: 10, Path: []string{dir255, "b.txt"}},
		},
	})
	taskID, err = d.CreateDirect(&base.Request{URL: okURI}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatalf("CreateDirect with 255-byte directory failed: %v", err)
	}
	if taskID == "" {
		t.Fatal("expected non-empty task ID for valid 255-byte directory")
	}
}

func TestBTCreateDirectValidatesSelectedFiles(t *testing.T) {
	probe := filepath.Join(t.TempDir(), strings.Repeat("界", 86))
	if err := os.Mkdir(probe, 0700); err == nil {
		t.Skip("temporary filesystem accepts an 86-character CJK component")
	}
	dir258 := strings.Repeat("界", 86)
	uri := buildTestTorrentDataURI(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 16 * 1024, Path: []string{"readme.txt"}},
			{Length: 10, Path: []string{dir258, "video.mp4"}},
		},
	})
	newDownloader := func() *Downloader {
		d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir()})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Close() })
		return d
	}
	d := newDownloader()
	id, err := d.CreateDirect(&base.Request{URL: uri}, &base.Options{Path: t.TempDir(), SelectFiles: []int{0}})
	if err != nil || id == "" {
		t.Fatalf("CreateDirect selecting readme = (%q, %v), want success", id, err)
	}
	d = newDownloader()
	id, err = d.CreateDirect(&base.Request{URL: uri}, &base.Options{Path: t.TempDir(), SelectFiles: []int{1}})
	if err == nil || !strings.Contains(err.Error(), dir258) {
		t.Fatalf("CreateDirect selecting video = (%q, %v), want error naming overlong segment", id, err)
	}
	if got := len(d.GetTasks()); got != 0 {
		t.Fatalf("expected no task after rejected selection, got %d", got)
	}
}
