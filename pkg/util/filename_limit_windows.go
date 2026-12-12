//go:build windows

package util

import "golang.org/x/sys/windows"

func volumeFilenameLimit(target string) FilenameLimit {
	fallback := FilenameLimit{Max: MaxFilenameLength, UTF16: true}
	targetPtr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return fallback
	}
	volBuf := make([]uint16, len(target)+2)
	if err := windows.GetVolumePathName(targetPtr, &volBuf[0], uint32(len(volBuf))); err != nil {
		return fallback
	}
	var maxComp uint32
	if err := windows.GetVolumeInformation(&volBuf[0], nil, 0, nil, &maxComp, nil, nil, 0); err == nil && maxComp > 0 {
		return FilenameLimit{Max: int(maxComp), UTF16: true}
	}
	return fallback
}
