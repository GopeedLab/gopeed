//go:build windows

package util

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// RenameNoReplace renames oldpath to newpath without replacing an existing
// destination. MoveFileEx without MOVEFILE_REPLACE_EXISTING fails atomically
// when the destination already exists.
func RenameNoReplace(oldpath, newpath string) error {
	from, err := windows.UTF16PtrFromString(oldpath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newpath)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(from, to, 0); err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, fs.ErrExist) {
			return renameNoReplaceExistError(oldpath, newpath)
		}
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: err}
	}
	return nil
}
