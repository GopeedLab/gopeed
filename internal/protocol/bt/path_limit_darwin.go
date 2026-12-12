//go:build darwin

package bt

import (
	"strings"

	"golang.org/x/sys/unix"
)

// _PC_NAME_MAX from Darwin <sys/unistd.h>.
const pcNameMax = 4

func maxFilenameLength(dir string) (int, string) {
	if target := existingAncestorDir(dir); target != "" {
		var stat unix.Statfs_t
		if err := unix.Statfs(target, &stat); err == nil {
			fsType := strings.TrimRight(string(stat.Fstypename[:]), "\x00")
			if fsType == "apfs" || fsType == "hfs" {
				return defaultMaxFilenameLength, "characters"
			}
		}
		if n, err := unix.Pathconf(target, pcNameMax); err == nil && n > 0 {
			return n, "bytes"
		}
	}
	return defaultMaxFilenameLength, "bytes"
}

func filenameComponentLength(name string) int {
	return len(name)
}
