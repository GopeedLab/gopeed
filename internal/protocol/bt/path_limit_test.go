package bt

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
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

func buildSyntheticTorrent(t *testing.T, info metainfo.Info) (*metainfo.MetaInfo, string) {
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
	dataURI := "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	return mi, dataURI
}

type metadataOnlyStorage struct{}

type completeMetadataPiece struct {
	metadataPiece
}

func (completeMetadataPiece) Completion() storage.Completion {
	return storage.Completion{Complete: true, Ok: true}
}

func (metadataOnlyStorage) OpenTorrent(context.Context, *metainfo.Info, metainfo.Hash) (storage.TorrentImpl, error) {
	return storage.TorrentImpl{
		Piece: func(metainfo.Piece) storage.PieceImpl {
			return completeMetadataPiece{}
		},
	}, nil
}

func TestValidateTorrentPaths(t *testing.T) {
	dir255 := strings.Repeat("界", 85) // 255 UTF-8 bytes
	dir258 := strings.Repeat("界", 86) // 258 UTF-8 bytes
	file250 := strings.Repeat("a", 250)
	file252 := strings.Repeat("a", 252)
	file256 := strings.Repeat("a", 256)

	tests := []struct {
		name        string
		info        metainfo.Info
		limit       int
		wantErr     bool
		wantContain string
	}{
		{
			name: "multi-file subdirectory at 255-byte boundary passes",
			info: metainfo.Info{
				Name: "bundle",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{dir255, "a.txt"}},
					{Length: 10, Path: []string{dir255, "b.txt"}},
				},
			},
			limit:   255,
			wantErr: false,
		},
		{
			name: "multi-file subdirectory at 258 bytes fails naming segment",
			info: metainfo.Info{
				Name: "bundle",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{dir258, "a.txt"}},
					{Length: 10, Path: []string{dir258, "b.txt"}},
				},
			},
			limit:       255,
			wantErr:     true,
			wantContain: dir258,
		},
		{
			name: "overlong root directory name fails",
			info: metainfo.Info{
				Name: dir258,
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{"a.txt"}},
				},
			},
			limit:       255,
			wantErr:     true,
			wantContain: dir258,
		},
		{
			name: "single file exceeding limit fails",
			info: metainfo.Info{
				Name:   file256,
				Length: 10,
			},
			limit:       255,
			wantErr:     true,
			wantContain: file256,
		},
		{
			name: "non-empty file overflowing limit with .part suffix fails",
			info: metainfo.Info{
				Name:   file252,
				Length: 10,
			},
			limit:       255,
			wantErr:     true,
			wantContain: ".part",
		},
		{
			name: "non-empty file fitting with .part suffix passes",
			info: metainfo.Info{
				Name:   file250,
				Length: 10,
			},
			limit:   255,
			wantErr: false,
		},
		{
			name: "zero-length file at 252 bytes passes without .part check",
			info: metainfo.Info{
				Name:   file252,
				Length: 0,
			},
			limit:   255,
			wantErr: false,
		},
		{
			name: "respects stricter filesystem limit such as eCryptfs 143 bytes",
			info: metainfo.Info{
				Name: "bundle",
				Files: []metainfo.FileInfo{
					{Length: 10, Path: []string{strings.Repeat("x", 150), "a.txt"}},
				},
			},
			limit:       143,
			wantErr:     true,
			wantContain: "143",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTorrentPathsWithLimit(&tc.info, tc.limit, "bytes")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				if tc.wantContain != "" && !strings.Contains(err.Error(), tc.wantContain) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.wantContain)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateTorrentPathsUsesExistingAncestor(t *testing.T) {
	baseDir := t.TempDir()
	if _, unit := maxFilenameLength(baseDir); unit == "characters" {
		t.Skip("APFS/HFS accepts this UTF-16 length")
	}
	nonExistent := filepath.Join(baseDir, "nested", "not-created-yet")

	got := existingAncestorDir(nonExistent)
	if got != baseDir {
		t.Fatalf("existingAncestorDir(%q) = %q, want %q", nonExistent, got, baseDir)
	}

	dir258 := strings.Repeat("界", 86)
	info := &metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 10, Path: []string{dir258, "a.txt"}},
		},
	}
	err := validateTorrentPaths(info, nonExistent)
	if err == nil {
		t.Fatal("expected error for 258-byte directory on non-existent target dir")
	}
	if !strings.Contains(err.Error(), dir258) {
		t.Fatalf("error %q does not name offending directory segment", err.Error())
	}
}

func TestFetcherValidatePathAndStartRejectOverlongSubdir(t *testing.T) {
	if _, unit := maxFilenameLength(t.TempDir()); unit == "characters" {
		t.Skip("APFS/HFS accepts this UTF-16 length")
	}
	dir258 := strings.Repeat("界", 86)
	_, dataURI := buildSyntheticTorrent(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 10, Path: []string{dir258, "a.txt"}},
			{Length: 10, Path: []string{dir258, "b.txt"}},
		},
	})

	h := btDownloadFetcher(t, nil)
	h.meta.Req = &base.Request{URL: dataURI}

	downloadDir := filepath.Join(t.TempDir(), "out")

	// ValidatePath works before Resolve (direct creation path).
	if err := h.ValidatePath(downloadDir); err == nil || !strings.Contains(err.Error(), dir258) {
		t.Fatalf("ValidatePath before Resolve = %v, want error containing %q", err, dir258)
	}

	// Resolve succeeds (no download directory chosen yet), then ValidatePath and Start reject it.
	if err := h.Resolve(&base.Request{URL: dataURI}); err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if err := h.ValidatePath(downloadDir); err == nil || !strings.Contains(err.Error(), dir258) {
		t.Fatalf("ValidatePath after Resolve = %v, want error containing %q", err, dir258)
	}

	h.meta.Opts = &base.Options{Path: downloadDir}
	if err := h.Start(); err == nil || !strings.Contains(err.Error(), dir258) {
		t.Fatalf("Start = %v, want error containing %q", err, dir258)
	}
	if _, err := os.Stat(downloadDir); !os.IsNotExist(err) {
		t.Fatalf("expected download directory %q not to be created on validation failure", downloadDir)
	}
}

func TestFetcherValidatePathHonorsSelectedFiles(t *testing.T) {
	if _, unit := maxFilenameLength(t.TempDir()); unit == "characters" {
		t.Skip("temporary filesystem counts filename characters")
	}
	dir258 := strings.Repeat("界", 86)
	_, dataURI := buildSyntheticTorrent(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 16 * 1024, Path: []string{"readme.txt"}},
			{Length: 10, Path: []string{dir258, "video.mp4"}},
		},
	})
	h := btDownloadFetcher(t, nil)
	h.meta.Req = &base.Request{URL: dataURI}
	dir := filepath.Join(t.TempDir(), "out")
	for _, tc := range []struct {
		name     string
		selected []int
		wantErr  bool
	}{
		{name: "readme", selected: []int{0}},
		{name: "video", selected: []int{1}, wantErr: true},
		{name: "all", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.meta.Opts = &base.Options{SelectFiles: tc.selected}
			err := h.ValidatePath(dir)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidatePath = %v, want error=%t", err, tc.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), dir258) {
				t.Fatalf("ValidatePath error %q does not name offending segment", err)
			}
		})
	}
}

func TestFetcherStartRejectsOverlongSubdirFromMagnet(t *testing.T) {
	if _, unit := maxFilenameLength(t.TempDir()); unit == "characters" {
		t.Skip("APFS/HFS accepts this UTF-16 length")
	}
	dir258 := strings.Repeat("界", 86)
	mi, _ := buildSyntheticTorrent(t, metainfo.Info{
		Name: "bundle",
		Files: []metainfo.FileInfo{
			{Length: 10, Path: []string{dir258, "a.txt"}},
		},
	})

	seedCfg := torrent.TestingConfig(t)
	seedCfg.Seed = true
	seedCfg.DisableUTP = true
	seedCfg.DisableIPv6 = true
	seedCfg.DisableWebtorrent = true
	seedCfg.KeepAliveTimeout = time.Minute
	seedCfg.DefaultStorage = metadataOnlyStorage{}
	seeder, err := torrent.NewClient(seedCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { seeder.Close() })

	if _, _, err := seeder.AddTorrentSpec(torrent.TorrentSpecFromMetaInfo(mi)); err != nil {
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
	magnetURI := u.String()

	h := btDownloadFetcher(t, nil)
	downloadDir := filepath.Join(t.TempDir(), "magnet-out")
	h.meta.Req = &base.Request{URL: magnetURI}
	h.meta.Opts = &base.Options{Path: downloadDir}

	// Before metadata arrives, ValidatePath cannot know the torrent paths yet.
	if err := h.ValidatePath(downloadDir); err != nil {
		t.Fatalf("ValidatePath before magnet metadata = %v, want nil", err)
	}

	// Start fetches metadata via magnet and rejects the overlong directory before writing to disk.
	err = h.Start()
	if err == nil || !strings.Contains(err.Error(), dir258) {
		t.Fatalf("Start on magnet = %v, want error containing %q", err, dir258)
	}
	if _, statErr := os.Stat(downloadDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected download directory %q not to be created on magnet validation failure", downloadDir)
	}
}

func TestValidateTorrentPathsPieceSharingUsesOriginalSelection(t *testing.T) {
	const pieceLen = 16 * 1024
	// a covers pieces 0-1, b pieces 1-2 and c piece 2 only: b shares a piece with a
	// and c shares one only with b.
	files := func(b, c string) metainfo.Info {
		return metainfo.Info{
			Name:        "bundle",
			PieceLength: pieceLen,
			Files: []metainfo.FileInfo{
				{Length: pieceLen + 100, Path: []string{"a", "a.bin"}},
				{Length: pieceLen, Path: []string{b, "b.bin"}},
				{Length: 100, Path: []string{c, "c.bin"}},
			},
		}
	}
	const limit = 10
	long := strings.Repeat("x", 20)
	for _, tc := range []struct {
		name     string
		b, c     string
		selected []int
		wantSeg  string
	}{
		{"neighbour sharing a piece is validated", long, "c", []int{0}, long},
		{"neighbour of a neighbour is not pulled in", "b", long, []int{0}, ""},
		{"selected overlong file fails", "b", long, []int{2}, long},
		{"file sharing a piece with the selection is validated", "b", long, []int{1}, long},
		{"every file selected validates all", "b", long, []int{0, 1, 2}, long},
		{"empty selection validates all", "b", long, nil, long},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := files(tc.b, tc.c)
			infoPtr := &info
			err := validateTorrentPathsSelected(infoPtr, limit, "bytes", tc.selected)
			if tc.wantSeg == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantSeg) {
				t.Fatalf("error = %v, want one naming %q", err, tc.wantSeg)
			}
		})
	}
}

func TestValidateTorrentPathsAlwaysChecksZeroLengthFiles(t *testing.T) {
	const pieceLen = 16 * 1024
	long := strings.Repeat("x", 20)
	info := func(emptyName string) *metainfo.Info {
		return &metainfo.Info{
			Name:        "bundle",
			PieceLength: pieceLen,
			Files: []metainfo.FileInfo{
				{Length: pieceLen, Path: []string{"a", "a.bin"}},
				{Length: 0, Path: []string{emptyName, "empty.bin"}},
				{Length: pieceLen, Path: []string{"c", "c.bin"}},
			},
		}
	}
	// An unselected empty file under an overlong directory is rejected even
	// though it shares no piece with the selection.
	if err := validateTorrentPathsSelected(info(long), 10, "bytes", []int{0}); err == nil || !strings.Contains(err.Error(), long) {
		t.Fatalf("error = %v, want one naming %q", err, long)
	}
	if err := validateTorrentPathsSelected(info("e"), 10, "bytes", []int{0}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Empty files are not written as .part files, so a name that fits only
	// without the suffix is accepted, while it is rejected for non-empty files.
	exact := strings.Repeat("y", 10)
	empty := &metainfo.Info{Name: "b", PieceLength: pieceLen, Files: []metainfo.FileInfo{
		{Length: pieceLen, Path: []string{"a.bin"}},
		{Length: 0, Path: []string{exact}},
	}}
	if err := validateTorrentPathsSelected(empty, 10, "bytes", []int{0}); err != nil {
		t.Fatalf("empty file without .part suffix rejected: %v", err)
	}
	empty.Files[1].Length = 1
	if err := validateTorrentPathsSelected(empty, 10, "bytes", nil); err == nil {
		t.Fatal("non-empty file needing a .part suffix accepted")
	}
}

// The piece-sharing check must not allocate per piece: with a fixed file count
// allocations stay flat as the piece count grows.
func BenchmarkValidateTorrentPathsPartialSelection(b *testing.B) {
	const (
		pieceLen = 16 * 1024
		files    = 8
	)
	for _, pieces := range []int{1 << 10, 1 << 16, 1 << 20} {
		b.Run(fmt.Sprintf("pieces=%d", pieces), func(b *testing.B) {
			info := &metainfo.Info{Name: "bundle", PieceLength: pieceLen}
			per := int64(pieces) * pieceLen / files
			// Offset each file by 100 bytes so neighbours share boundary pieces.
			for i := 0; i < files; i++ {
				length := per
				if i%2 == 0 {
					length += 100
				}
				info.Files = append(info.Files, metainfo.FileInfo{Length: length, Path: []string{fmt.Sprintf("d%d", i), "f.bin"}})
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := validateTorrentPathsSelected(info, 255, "bytes", []int{0, 4}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
