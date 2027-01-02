package controller

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fileRange struct {
	Offset int64
	Length int64
}

func allocatedRanges(t *testing.T, file *os.File, size int64) []fileRange {
	t.Helper()
	query := fileRange{Length: size}
	out := make([]fileRange, 64)
	entry := uint32(unsafe.Sizeof(query))
	var returned uint32
	err := windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_QUERY_ALLOCATED_RANGES,
		(*byte)(unsafe.Pointer(&query)), entry,
		(*byte)(unsafe.Pointer(&out[0])), uint32(len(out))*entry, &returned, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out[:returned/entry]
}

func isSparse(t *testing.T, name string) bool {
	t.Helper()
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	attrs := info.Sys().(*syscall.Win32FileAttributeData).FileAttributes
	return attrs&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0
}

func requireSparseSupport(t *testing.T) {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "probe"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	err = setSparse(file, true)
	if errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
		t.Skipf("no sparse file support in the temporary directory: %v", err)
	}
}

func TestTouchFarWriteLeavesGapUnallocated(t *testing.T) {
	requireSparseSupport(t)
	const (
		size  = 64 << 20
		block = 64 << 10
	)
	for _, tt := range []struct {
		name      string
		touchSize int64
	}{
		{"known size", size},
		{"size discovered later", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := (&DefaultFileController{}).Touch(filepath.Join(t.TempDir(), "file.bin"), tt.touchSize)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err := file.Truncate(size); err != nil {
				t.Fatal(err)
			}

			// The last connection writes before the others get there.
			if _, err := file.WriteAt(make([]byte, block), size-block); err != nil {
				t.Fatal(err)
			}
			ranges := allocatedRanges(t, file, size)
			if len(ranges) != 1 || ranges[0] != (fileRange{Offset: size - block, Length: block}) {
				t.Fatalf("allocated ranges after a far write = %+v, want only the written block", ranges)
			}
		})
	}
}

func TestCompleteClearsSparse(t *testing.T) {
	requireSparseSupport(t)
	c := &DefaultFileController{}
	name := filepath.Join(t.TempDir(), "file.bin")
	const data = "complete file"
	file, err := c.Touch(name, int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteAt([]byte(data), 0); err != nil {
		t.Fatal(err)
	}
	if !isSparse(t, name) {
		t.Fatal("file is not sparse while it is being downloaded")
	}

	c.Complete(file)
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if isSparse(t, name) {
		t.Fatal("file is still sparse after Complete")
	}
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != data {
		t.Fatalf("content = %q, want %q", got, data)
	}
}
