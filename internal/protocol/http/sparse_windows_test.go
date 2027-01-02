package http

import (
	"bytes"
	gohttp "net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/protocol/http"
)

type throttledSeeker struct{ *bytes.Reader }

func (r throttledSeeker) Read(p []byte) (int, error) {
	time.Sleep(time.Millisecond)
	return r.Reader.Read(p)
}

// The target file is sparse while it is written on Windows. A finished one must
// be a regular file again.
func TestFetcher_FinishedFileIsNotSparse(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 256<<10)
	server := httptest.NewServer(gohttp.HandlerFunc(func(w gohttp.ResponseWriter, r *gohttp.Request) {
		gohttp.ServeContent(w, r, "f.bin", time.Time{}, throttledSeeker{bytes.NewReader(payload)})
	}))
	defer server.Close()

	for _, tt := range []struct {
		name       string
		prefetched bool
	}{
		{"several connections", false},
		{"fully prefetched", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := buildFetcher()
			f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "f.bin", Extra: &http.OptsExtra{Connections: 4}}
			if err := f.Resolve(&base.Request{URL: server.URL + "/f.bin"}); err != nil {
				t.Fatal(err)
			}
			for tt.prefetched && !f.prefetchDone.Load() {
				time.Sleep(time.Millisecond)
			}
			if err := f.Start(); err != nil {
				t.Fatal(err)
			}
			if err := f.Wait(); err != nil {
				t.Fatal(err)
			}

			name := f.meta.SingleFilepath()
			info, err := os.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			if info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_SPARSE_FILE != 0 {
				t.Error("finished file is still sparse")
			}
			got, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, payload) {
				t.Error("finished file differs from the source")
			}
		})
	}
}
