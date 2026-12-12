package util

import (
	"os"
	"path/filepath"
	"unicode/utf16"
	"unicode/utf8"
)

// MaxFilenameLength is the fallback component limit when a volume cannot be queried.
const MaxFilenameLength = 255

// FilenameLimit describes one directory entry, not the full path.
// Max counts UTF-8 bytes unless UTF16 is set.
type FilenameLimit struct {
	Max   int
	UTF16 bool
}

// FilenameLimitForDir looks up the target volume even when the download
// directory (for example a new category) hasn't been created yet.
func FilenameLimitForDir(dir string) FilenameLimit {
	return volumeFilenameLimit(existingAncestorDir(dir))
}

func existingAncestorDir(dir string) string {
	cur, err := filepath.Abs(dir)
	if err != nil {
		cur = filepath.Clean(dir)
	}
	for {
		if fi, err := os.Stat(cur); err == nil && fi.IsDir() {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}

func (l FilenameLimit) Unit() string {
	if l.UTF16 {
		return "UTF-16 code units"
	}
	return "bytes"
}

func (l FilenameLimit) Len(name string) int {
	if !l.UTF16 {
		return len(name)
	}
	n := 0
	for _, r := range name {
		n += utf16.RuneLen(r)
	}
	return n
}

// prefix never splits a UTF-8 sequence or a pair of UTF-16 code units.
func (l FilenameLimit) prefix(name string, remaining int) string {
	for i, r := range name {
		if l.UTF16 {
			remaining -= utf16.RuneLen(r)
		} else {
			remaining -= utf8.RuneLen(r)
		}
		if remaining < 0 {
			return name[:i]
		}
	}
	return name
}
