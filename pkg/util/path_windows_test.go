package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsDownloadNames(t *testing.T) {
	for _, tc := range []struct {
		name, want string
	}{
		{"report.pdf. ", "report.pdf"},
		{"notes ", "notes"},
		{"chapter\t2.txt", "chapter_2.txt"},
		{"x\x01y\x1f.txt", "x_y_.txt"},
		{".draft 1.2.txt", ".draft 1.2.txt"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir := t.TempDir()
			limit := FilenameLimitForDir(dir)
			got, err := limit.UniqueName(dir, tc.name)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, got), nil, 0600); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0].Name() != got || got != tc.want {
				t.Errorf("UniqueName(%q) = %q, on disk %v, want %q", tc.name, got, files, tc.want)
			}
			if safe := limit.SafeFilename(tc.name); safe != tc.want {
				t.Errorf("SafeFilename(%q) = %q, want %q", tc.name, safe, tc.want)
			}
		})
	}
}

func TestWindowsDownloadNameAfterTruncation(t *testing.T) {
	limit := FilenameLimit{Max: 8, UTF16: true}
	if got := limit.SafeFilename("chapter two"); got != "chapter" {
		t.Errorf("got %q, want chapter", got)
	}
	if got, err := limit.UniqueName(t.TempDir(), "chapter two"); err != nil || got != "chapter" {
		t.Errorf("got %q, %v, want chapter", got, err)
	}
}

func TestWindowsDuplicateWithTrailingDots(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.pdf"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	limit := FilenameLimitForDir(dir)
	if got, err := limit.UniqueName(dir, "report.pdf..."); err != nil || got != "report (1).pdf" {
		t.Errorf("got %q, %v, want report (1).pdf", got, err)
	}
	if _, err := limit.UniqueName(dir, "... "); err == nil {
		t.Error("expected an error for an empty name after trimming")
	}
}
