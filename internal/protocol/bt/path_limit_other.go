//go:build !linux && !darwin && !windows

package bt

func maxFilenameLength(dir string) (int, string) {
	return defaultMaxFilenameLength, "bytes"
}

func filenameComponentLength(name string) int {
	return len(name)
}
