//go:build !linux && !darwin && !windows

package util

// RenameNoReplace renames oldpath to newpath without replacing an existing
// destination. Only regular files can be claimed safely with a hard link on
// these platforms; other entries fail instead of overwriting a destination.
func RenameNoReplace(oldpath, newpath string) error {
	return renameNoReplaceLinkFallback(oldpath, newpath)
}
