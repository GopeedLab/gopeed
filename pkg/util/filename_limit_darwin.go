//go:build darwin

package util

import (
	"strings"

	"golang.org/x/sys/unix"
)

// _PC_NAME_MAX from Darwin <sys/unistd.h>.
const pcNameMax = 4

func volumeFilenameLimit(target string) FilenameLimit {
	maxLen := MaxFilenameLength
	if n, err := unix.Pathconf(target, pcNameMax); err == nil && n > 0 {
		maxLen = n
	}
	// APFS and HFS count UTF-16 code units, even for UTF-8 paths.
	var stat unix.Statfs_t
	if unix.Statfs(target, &stat) == nil {
		switch strings.TrimRight(string(stat.Fstypename[:]), "\x00") {
		case "apfs", "hfs":
			return FilenameLimit{Max: maxLen, UTF16: true}
		}
	}
	return FilenameLimit{Max: maxLen}
}
