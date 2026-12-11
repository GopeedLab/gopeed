package bt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anacrolix/torrent/metainfo"
)

const (
	defaultMaxFilenameLength = 255
	partFileSuffix           = ".part"
)

var lookupMaxFilenameLength = maxFilenameLength

func existingAncestorDir(dir string) string {
	if dir == "" {
		return ""
	}
	cur := filepath.Clean(dir)
	if abs, err := filepath.Abs(cur); err == nil {
		cur = abs
	}
	for {
		if fi, err := os.Stat(cur); err == nil {
			if fi.IsDir() {
				return cur
			}
			return filepath.Dir(cur)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}

func validateTorrentPaths(info *metainfo.Info, downloadDir string) error {
	if info == nil || downloadDir == "" {
		return nil
	}
	maxLen, unit := lookupMaxFilenameLength(downloadDir)
	return validateTorrentPathsWithLimit(info, maxLen, unit)
}

func validateTorrentPathsWithLimit(info *metainfo.Info, maxLen int, unit string) error {
	if info == nil || maxLen <= 0 {
		return nil
	}
	for _, file := range info.UpvertedFiles() {
		_, relPath := torrentFileLayout(info, file)
		segments := splitPathSegments(relPath)
		for i, seg := range segments {
			isFile := i == len(segments)-1
			segLen := filenameComponentLength(seg)
			if !isFile {
				if segLen > maxLen {
					return fmt.Errorf("torrent directory name %q exceeds filesystem limit (%d > %d %s)", seg, segLen, maxLen, unit)
				}
				continue
			}
			if segLen > maxLen {
				return fmt.Errorf("torrent file name %q exceeds filesystem limit (%d > %d %s)", seg, segLen, maxLen, unit)
			}
			if file.Length > 0 {
				partLen := filenameComponentLength(seg + partFileSuffix)
				if partLen > maxLen {
					return fmt.Errorf("torrent file name %q exceeds filesystem limit with %s suffix (%d > %d %s)", seg, partFileSuffix, partLen, maxLen, unit)
				}
			}
		}
	}
	return nil
}

func splitPathSegments(relPath string) []string {
	if relPath == "" {
		return nil
	}
	raw := strings.FieldsFunc(relPath, func(r rune) bool {
		return r == '/' || r == '\\' || r == filepath.Separator
	})
	segments := make([]string, 0, len(raw))
	for _, seg := range raw {
		if seg == "" || seg == "." {
			continue
		}
		segments = append(segments, seg)
	}
	return segments
}
