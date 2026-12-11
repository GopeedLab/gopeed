//go:build linux

package bt

import "golang.org/x/sys/unix"

func maxFilenameLength(dir string) (int, string) {
	if target := existingAncestorDir(dir); target != "" {
		var stat unix.Statfs_t
		if err := unix.Statfs(target, &stat); err == nil && stat.Namelen > 0 {
			return int(stat.Namelen), "bytes"
		}
	}
	return defaultMaxFilenameLength, "bytes"
}

func filenameComponentLength(name string) int {
	return len(name)
}
