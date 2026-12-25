package util

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// renameNoReplaceLinkFallback implements a no-overwrite rename for regular
// files by atomically claiming the destination with a hard link before
// removing the source. It never overwrites the destination and fails for
// entries that cannot be hard linked.
func renameNoReplaceLinkFallback(oldpath, newpath string) error {
	info, err := os.Lstat(oldpath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: errors.New("atomic no-overwrite rename is not supported for this entry")}
	}
	if err := os.Link(oldpath, newpath); err != nil {
		return err
	}
	if err := os.Remove(oldpath); err != nil {
		_ = os.Remove(newpath)
		return err
	}
	return nil
}

func renameNoReplaceUnsupported(oldpath, newpath string, cause error) error {
	return &os.LinkError{
		Op:  "rename",
		Old: oldpath,
		New: newpath,
		Err: fmt.Errorf("atomic no-overwrite rename is not supported: %w", cause),
	}
}

func renameNoReplaceExistError(oldpath, newpath string) error {
	return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: fs.ErrExist}
}
