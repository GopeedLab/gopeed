package ftp

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/jlaffaye/ftp"
	"github.com/spf13/afero"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

// A server may list names the local disk cannot hold, such as a time stamp
// with colons. On Windows the part after a colon becomes an alternate data
// stream, so both logs landed in one empty-looking file.
func TestDownloadDirUnsafeNames(t *testing.T) {
	fs := afero.NewMemMapFs()
	remote := map[string]string{
		"logs/app 12:00.log":   "noon",
		"logs/app 12:30.log":   "half past",
		"logs/app 12_00.log":   "already safe",
		"logs/run 1:2/out.txt": "nested",
		"logs/plain.txt":       "plain",
	}
	for name, content := range remote {
		if err := afero.WriteFile(fs, "/"+name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, noMLST := range []bool{false, true} {
		t.Run(fmt.Sprintf("noMLST=%v", noMLST), func(t *testing.T) {
			checkUnsafeNames(t, StartFTPServer(t, ServerOptions{Fs: fs, NoMLST: noMLST}))
		})
	}
}

func checkUnsafeNames(t *testing.T, srv *FTPServer) {
	t.Helper()
	f := buildFetcher(testManager(srv))
	dir := t.TempDir()
	if err := resolveOpts(f, &base.Request{URL: ftpURL(srv, "ftp", "", "logs")}, &base.Options{Path: dir}); err != nil {
		t.Fatal(err)
	}
	// A saved task keeps its resource as JSON; the server names must survive.
	f.Meta().Res = util.DeepClone(f.Meta().Res)
	for _, file := range f.Meta().Res.Files {
		if file.Name == "plain.txt" && file.RemotePath != "" {
			t.Errorf("plain.txt has remote path %q, want none", file.RemotePath)
		}
	}
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
	if err := waitFetcher(t, f); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"app 12_00.log":     "already safe",
		"app 12_00 (1).log": "noon",
		"app 12_30.log":     "half past",
		"run 1_2/out.txt":   "nested",
		"plain.txt":         "plain",
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(dir, "logs", filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if string(got) != content {
			t.Errorf("%s = %q, want %q", name, got, content)
		}
	}
}

func TestLocalNames(t *testing.T) {
	var entries []*ftp.Entry
	for _, name := range []string{"A_1.txt", "a:1.txt", "b:", "b_", ".c:d", "plain.txt"} {
		entries = append(entries, &ftp.Entry{Name: name})
	}
	want := map[string]string{
		"a:1.txt": "a_1 (1).txt", // A_1.txt is the same file on Windows
		"b:":      "b_ (1)",
		".c:d":    ".c_d",
	}
	if got := localNames(entries); !maps.Equal(got, want) {
		t.Fatalf("localNames = %q, want %q", got, want)
	}
}
