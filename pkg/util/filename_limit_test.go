package util

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilenameLimitForDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "new", "nested")
	if got := existingAncestorDir(dir); got != root {
		t.Fatalf("ancestor = %q, want %q", got, root)
	}
	limit := FilenameLimitForDir(dir)
	if limit.Max <= 0 || limit != FilenameLimitForDir(root) {
		t.Fatalf("unexpected limit %+v", limit)
	}
	name := limit.SafeFilename(strings.Repeat("界", limit.Max) + ".txt")
	if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestFilenameLimitUnits(t *testing.T) {
	for _, tc := range []struct {
		limit       FilenameLimit
		input, want string
	}{
		{FilenameLimit{Max: 143}, strings.Repeat("界", 50) + ".pdf", strings.Repeat("界", 46) + ".pdf"},
		{FilenameLimit{Max: 255}, strings.Repeat("界", 84) + ".txt", strings.Repeat("界", 83) + ".txt"},
		{FilenameLimit{Max: 255, UTF16: true}, strings.Repeat("界", 252) + ".txt", strings.Repeat("界", 251) + ".txt"},
		{FilenameLimit{Max: 255, UTF16: true}, strings.Repeat("🚧", 126) + ".txt", strings.Repeat("🚧", 125) + ".txt"},
		{FilenameLimit{Max: 8, UTF16: true}, "界🚧🚧🚧.图", "界🚧🚧.图"},
	} {
		if got := tc.limit.SafeFilename(tc.input); got != tc.want || tc.limit.Len(got) > tc.limit.Max {
			t.Errorf("%+v: got %q, want %q", tc.limit, got, tc.want)
		}
	}
}

func TestUniqueNameReservesSuffix(t *testing.T) {
	dir := t.TempDir()
	limit := FilenameLimit{Max: 16, UTF16: true}
	name := "100%" + strings.Repeat("界", 8) + ".txt"
	for i := 0; i <= 10; i++ {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf(" (%d)", i)
		}
		want := "100%" + strings.Repeat("界", 8-len(suffix)) + suffix + ".txt"
		got, err := limit.UniqueName(dir, name)
		if err != nil || got != want {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
		if err := os.WriteFile(filepath.Join(dir, got), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
