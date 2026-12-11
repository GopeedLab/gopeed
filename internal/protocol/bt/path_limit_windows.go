//go:build windows

package bt

import (
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

func maxFilenameLength(dir string) (int, string) {
	target := existingAncestorDir(dir)
	if target == "" {
		return defaultMaxFilenameLength, "UTF-16 code units"
	}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return defaultMaxFilenameLength, "UTF-16 code units"
	}
	volBuf := make([]uint16, len(target)+2)
	if err := windows.GetVolumePathName(targetPtr, &volBuf[0], uint32(len(volBuf))); err != nil {
		return defaultMaxFilenameLength, "UTF-16 code units"
	}
	var maxComp uint32
	if err := windows.GetVolumeInformation(&volBuf[0], nil, 0, nil, &maxComp, nil, nil, 0); err == nil && maxComp > 0 {
		return int(maxComp), "UTF-16 code units"
	}
	return defaultMaxFilenameLength, "UTF-16 code units"
}

func filenameComponentLength(name string) int {
	return len(utf16.Encode([]rune(name)))
}
