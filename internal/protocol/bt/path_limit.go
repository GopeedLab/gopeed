package bt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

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

func validateTorrentPaths(info *metainfo.Info, downloadDir string, selected ...[]int) error {
	if info == nil || downloadDir == "" {
		return nil
	}
	maxLen, unit := lookupMaxFilenameLength(downloadDir)
	var selection []int
	if len(selected) > 0 {
		selection = selected[0]
	}
	return validateTorrentPathsWithSelection(info, maxLen, unit, selection)
}

func utf16ComponentLength(name string) int { return len(utf16.Encode([]rune(name))) }

func validateTorrentPathsWithSelection(info *metainfo.Info, maxLen int, unit string, selected []int) error {
	return validateTorrentPathsSelected(info, maxLen, unit, selected)
}

func validateTorrentPathsWithLimit(info *metainfo.Info, maxLen int, unit string) error {
	return validateTorrentPathsSelected(info, maxLen, unit, nil)
}

func validateTorrentPathsSelected(info *metainfo.Info, maxLen int, unit string, selected []int) error {
	if info == nil || maxLen <= 0 {
		return nil
	}
	files := info.UpvertedFiles()
	selectionSet := make(map[int]bool)
	if len(selected) > 0 {
		for _, idx := range selected {
			if idx >= 0 && idx < len(files) {
				selectionSet[idx] = true
			}
		}
	}
	// An empty selection and a selection containing every file both mean all
	// files. In those cases there is no need to calculate piece dependencies.
	allSelected := len(selected) == 0 || len(selectionSet) == len(files)
	if !allSelected {
		pieces := make(map[int]struct{})
		for idx := range selectionSet {
			file := &files[idx]
			for piece := file.BeginPieceIndex(info.PieceLength); piece < file.EndPieceIndex(info.PieceLength); piece++ {
				pieces[piece] = struct{}{}
			}
		}
		for i := range files {
			if selectionSet[i] {
				continue
			}
			file := &files[i]
			for piece := file.BeginPieceIndex(info.PieceLength); piece < file.EndPieceIndex(info.PieceLength); piece++ {
				if _, ok := pieces[piece]; ok {
					selectionSet[i] = true
					break
				}
			}
		}
	}
	for fileIndex, file := range files {
		if !allSelected && !selectionSet[fileIndex] {
			continue
		}
		_, relPath := torrentFileLayout(info, file)
		segments := splitPathSegments(relPath)
		for i, seg := range segments {
			isFile := i == len(segments)-1
			segLen := filenameComponentLengthForUnit(seg, unit)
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
				partLen := filenameComponentLengthForUnit(seg+partFileSuffix, unit)
				if partLen > maxLen {
					return fmt.Errorf("torrent file name %q exceeds filesystem limit with %s suffix (%d > %d %s)", seg, partFileSuffix, partLen, maxLen, unit)
				}
			}
		}
	}
	return nil
}

func filenameComponentLengthForUnit(name, unit string) int {
	if unit == "characters" || unit == "UTF-16 code units" {
		return utf16ComponentLength(name)
	}
	return filenameComponentLength(name)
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
