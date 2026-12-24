package controller

import (
	"os"

	"golang.org/x/sys/windows"
)

// markSparse lets connections write anywhere in file without waiting for the
// bytes before their offset. In a regular NTFS file the first write past the
// data written so far fills the whole gap with zeros, and every other write to
// the file waits for it. Filesystems without sparse files, such as exFAT,
// reject the request and keep the regular behavior.
func markSparse(file *os.File) {
	_ = setSparse(file, true)
}

// clearSparse turns a completely written file back into a regular one. Some
// uses need that: virtual hard disk files, for example, must not be sparse
// (ERROR_VIRTUAL_DISK_LIMITATION).
func clearSparse(file *os.File) {
	_ = setSparse(file, false)
}

func setSparse(file *os.File, sparse bool) error {
	var buf [1]byte
	if sparse {
		buf[0] = 1
	}
	var returned uint32
	return windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE,
		&buf[0], uint32(len(buf)), nil, 0, &returned, nil)
}
