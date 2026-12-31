//go:build !windows
// +build !windows

package util

import "strings"

func replaceInvalidFilenameChars(name string) string {
	name = strings.ReplaceAll(name, "/", "_")
	return strings.ReplaceAll(name, ":", "_")
}

func trimFilenameEnd(name string) string {
	return name
}
