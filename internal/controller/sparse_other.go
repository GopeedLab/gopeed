//go:build !windows

package controller

import "os"

// Elsewhere the usual filesystems leave the gap before a far write unallocated
// without being asked to.
func markSparse(*os.File) {}

func clearSparse(*os.File) {}
