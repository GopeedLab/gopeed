package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/download"
)

// Run the normal CLI entry point in its own process to check argument routing,
// exit status and the stdout/stderr contract used by extension tooling.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "ext" {
		main()
		return
	}
	os.Exit(m.Run())
}

func extCommand(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, append([]string{"ext"}, args...)...)
	cmd.Dir = t.TempDir()
	return cmd
}

func TestExtEvalJSON(t *testing.T) {
	cmd := extCommand(t, "eval", "-e", `console.log("console output"); gopeed.logger.info("extension output"); new Blob(["xyz"]).size`)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "3" {
		t.Fatalf("eval: stdout=%q stderr=%q err=%v", out, stderr.String(), err)
	}
	for _, message := range []string{"console output", "extension output"} {
		if !strings.Contains(stderr.String(), message) {
			t.Errorf("missing %q in stderr: %s", message, stderr.String())
		}
	}
}

func TestExtResolveAndDownload(t *testing.T) {
	fixture, err := filepath.Abs("../../pkg/download/testdata/extensions/blob")
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://example.com/blob"
	out, err := extCommand(t, "resolve", fixture, url).Output()
	if err != nil {
		t.Fatal(err)
	}
	var resolved download.ResolveResult
	if err := json.Unmarshal(out, &resolved); err != nil {
		t.Fatal(err)
	}
	if resolved.Res == nil || len(resolved.Res.Files) != 1 || resolved.Res.Files[0].Name != "hello.txt" {
		t.Fatalf("unexpected resolve result: %s", out)
	}

	outputDir := t.TempDir()
	out, err = extCommand(t, "download", fixture, url, outputDir).Output()
	if err != nil {
		t.Fatal(err)
	}
	var result downloadResult
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(outputDir, "blob-blob", "hello.txt")
	if len(result.Files) != 1 || result.Files[0].Status != "done" || result.Files[0].Path != wantPath {
		t.Fatalf("unexpected download result: %s", out)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil || string(data) != "hello world" {
		t.Fatalf("downloaded file: %q, %v", data, err)
	}
}

func TestExtUsage(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		code int
	}{{"--help", 0}, {"unknown", 2}, {"eval", 1}} {
		cmd := extCommand(t, tc.arg)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code || len(out) != 0 || stderr.Len() == 0 {
			t.Errorf("ext %s: status=%v stdout=%q stderr=%q err=%v", tc.arg, cmd.ProcessState, out, stderr.String(), err)
		}
	}
}
