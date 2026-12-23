//go:build linux

package util

import "golang.org/x/sys/unix"

func volumeFilenameLimit(target string) FilenameLimit {
	var stat unix.Statfs_t
	if err := unix.Statfs(target, &stat); err == nil && stat.Namelen > 0 {
		return FilenameLimit{Max: int(stat.Namelen)}
	}
	return FilenameLimit{Max: MaxFilenameLength}
}
