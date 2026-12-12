//go:build !linux && !darwin && !windows

package util

func volumeFilenameLimit(target string) FilenameLimit {
	return FilenameLimit{Max: MaxFilenameLength}
}
