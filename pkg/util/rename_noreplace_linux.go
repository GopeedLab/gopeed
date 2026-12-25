//go:build linux

package util

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// RenameNoReplace renames oldpath to newpath without replacing an existing
// destination. It uses renameat2(RENAME_NOREPLACE) and falls back to a hard
// link claim for regular files on filesystems that do not support the flag.
func RenameNoReplace(oldpath, newpath string) error {
	err := unix.Renameat2(unix.AT_FDCWD, oldpath, unix.AT_FDCWD, newpath, unix.RENAME_NOREPLACE)
	if err == nil {
		return nil
	}
	if err == unix.EEXIST || errors.Is(err, fs.ErrExist) {
		return renameNoReplaceExistError(oldpath, newpath)
	}
	if err == unix.ENOSYS || err == unix.EINVAL || err == unix.EOPNOTSUPP {
		return renameNoReplaceLinkFallback(oldpath, newpath)
	}
	return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: err}
}
