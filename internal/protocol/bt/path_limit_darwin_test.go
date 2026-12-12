//go:build darwin

package bt

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/util"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/sys/unix"
)

// TestValidateTorrentPathsMatchesAPFSCreation compares the validator with real
// APFS directory and file creation for names around the component limit.
func TestValidateTorrentPathsMatchesAPFSCreation(t *testing.T) {
	root := t.TempDir()
	var stat unix.Statfs_t
	if err := unix.Statfs(root, &stat); err != nil {
		t.Skipf("cannot identify temp filesystem: %v", err)
	}
	fs := strings.TrimRight(string(stat.Fstypename[:]), "\x00")
	if fs != "apfs" {
		t.Skipf("temporary filesystem is %s, not APFS", fs)
	}
	limit := util.FilenameLimitForDir(root)
	for _, kind := range []string{"ascii", "cjk", "supplementary"} {
		lengths := []int{255, 256}
		if kind == "supplementary" {
			lengths = []int{125, 126, 127, 128}
		}
		if kind == "cjk" {
			lengths = []int{85, 86, 112, 255, 256}
		}
		for _, n := range lengths {
			name := strings.Repeat("a", n)
			switch kind {
			case "cjk":
				name = strings.Repeat("\u754c", n)
			case "supplementary":
				name = strings.Repeat("\U0001F6A7", n)
			}
			for _, isFile := range []bool{false, true} {
				candidate := name
				if isFile {
					// Downloads are written to <name>.part before completion.
					candidate += partFileSuffix
				}
				target := filepath.Join(root, candidate)
				var createErr error
				if isFile {
					var f *os.File
					f, createErr = os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
					if createErr == nil {
						_ = f.Close()
					}
				} else {
					createErr = os.Mkdir(target, 0700)
				}
				if createErr != nil && !errors.Is(createErr, syscall.ENAMETOOLONG) {
					t.Fatalf("%s n=%d file=%t: unexpected creation error: %v", kind, n, isFile, createErr)
				}
				if createErr == nil {
					_ = os.RemoveAll(target)
				}

				var info *metainfo.Info
				if isFile {
					info = &metainfo.Info{Name: name, Length: 1}
				} else {
					info = &metainfo.Info{Name: "bundle", Files: []metainfo.FileInfo{{Length: 1, Path: []string{name, "x"}}}}
				}
				gotErr := validateTorrentPathsWithLimit(info, limit, nil)
				if (gotErr == nil) != (createErr == nil) {
					t.Errorf("%s n=%d file=%t: validator err=%v, creation err=%v", kind, n, isFile, gotErr, createErr)
				}
			}
		}
	}
}
