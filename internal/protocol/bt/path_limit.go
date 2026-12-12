package bt

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/GopeedLab/gopeed/pkg/util"
	"github.com/anacrolix/torrent/metainfo"
)

const partFileSuffix = ".part"

func validateTorrentPaths(info *metainfo.Info, downloadDir string, selected []int) error {
	if info == nil || downloadDir == "" {
		return nil
	}
	return validateTorrentPathsWithLimit(info, util.FilenameLimitForDir(downloadDir), selected)
}

func validateTorrentPathsWithLimit(info *metainfo.Info, limit util.FilenameLimit, selected []int) error {
	maxLen, unit := limit.Max, limit.Unit()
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
		// Two byte-disjoint, non-empty files can only share a piece at the
		// boundary of each, so recording the first and last piece of every
		// originally selected file is enough. The set is fixed before any
		// unselected file is examined, so an included neighbour cannot pull in
		// its own neighbours, and its size depends on the file count, not on
		// the number of pieces.
		boundary := make(map[int]struct{}, 2*len(selectionSet))
		for idx := range selectionSet {
			if first, last, ok := filePieceBounds(&files[idx], info.PieceLength); ok {
				boundary[first] = struct{}{}
				boundary[last] = struct{}{}
			}
		}
		for i := range files {
			if selectionSet[i] {
				continue
			}
			if first, last, ok := filePieceBounds(&files[i], info.PieceLength); ok {
				_, sharesFirst := boundary[first]
				_, sharesLast := boundary[last]
				if sharesFirst || sharesLast {
					selectionSet[i] = true
				}
			}
		}
	}
	for fileIndex, file := range files {
		// The file store creates every zero-length file when it opens the
		// torrent, whether or not it is selected, so those paths are always
		// checked (they are not written as .part files, see below).
		if !allSelected && !selectionSet[fileIndex] && file.Length > 0 {
			continue
		}
		_, relPath := torrentFileLayout(info, file)
		segments := splitPathSegments(relPath)
		for i, seg := range segments {
			isFile := i == len(segments)-1
			segLen := limit.Len(seg)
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
				partLen := segLen + len(partFileSuffix)
				if partLen > maxLen {
					return fmt.Errorf("torrent file name %q exceeds filesystem limit with %s suffix (%d > %d %s)", seg, partFileSuffix, partLen, maxLen, unit)
				}
			}
		}
	}
	return nil
}

// filePieceBounds returns the first and last piece a non-empty file touches.
func filePieceBounds(file *metainfo.FileInfo, pieceLength int64) (first, last int, ok bool) {
	if file.Length <= 0 || pieceLength <= 0 {
		return 0, 0, false
	}
	return file.BeginPieceIndex(pieceLength), file.EndPieceIndex(pieceLength) - 1, true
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
