package ftp

import (
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	pftp "github.com/GopeedLab/gopeed/pkg/protocol/ftp"
)

// The target file is sparse while it is written on Windows. A finished one must
// be a regular file again.
func TestFinishedFileIsNotSparse(t *testing.T) {
	srv := StartFTPServer(t, ServerOptions{})
	want := srv.WriteFile(t, "pub/f.bin", RandomBytes(3*mib+12345, 4))

	f := buildFetcher(testManager(srv))
	resolveTask(t, f, ftpURL(srv, "ftp", "", "pub/f.bin"), &pftp.OptsExtra{Connections: 4})
	startAndWait(t, f)
	checkFile(t, f.Meta().SingleFilepath(), want)
	info, err := os.Stat(f.Meta().SingleFilepath())
	if err != nil {
		t.Fatal(err)
	}
	if info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0 {
		t.Error("finished file is still sparse")
	}
}
