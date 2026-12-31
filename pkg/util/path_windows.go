package util

import "strings"

func replaceInvalidFilenameChars(name string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
}

func trimFilenameEnd(name string) string {
	return strings.TrimRight(name, " .")
}
