package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/display"
	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
	"github.com/GopeedLab/gopeed/pkg/download"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "run-cli" {
		os.Args = os.Args[1:]
		main()
		return
	}
	os.Exit(m.Run())
}

func invoke(t *testing.T, wantCode int, args ...string) (string, string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary, append([]string{"run-cli"}, args...)...)
	cmd.Dir = t.TempDir()
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	err = cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != wantCode {
		t.Fatalf("gopeed %v: %v stdout=%q stderr=%q", args, err, out.String(), diag.String())
	}
	return out.String(), diag.String()
}

func checkFile(t *testing.T, receipt result.Download, index int, path, content string) {
	t.Helper()
	if receipt.Status != "completed" || index >= len(receipt.Files) ||
		receipt.Files[index] != (result.File{Path: path, Size: int64(len(content))}) {
		t.Fatalf("unexpected receipt: %+v", receipt)
	}
	actual, err := os.ReadFile(path)
	if err != nil || string(actual) != content {
		t.Fatalf("file %s: %q %v", path, actual, err)
	}
}

func TestEval(t *testing.T) {
	out, diag := invoke(t, 0, "ext", "eval", "-e", `console.log("console output"); gopeed.logger.info("extension output"); "hello"`, "--format", "json")
	if out != "\"hello\"\n" || !strings.Contains(diag, "console output") || !strings.Contains(diag, "extension output") {
		t.Fatalf("stdout=%q stderr=%q", out, diag)
	}
	out, _ = invoke(t, 0, "ext", "eval", "-e", `"hello"`)
	if out != "hello\n" {
		t.Fatal(out)
	}
}

func TestResolveAndDownloadLocalExtension(t *testing.T) {
	fixture, err := filepath.Abs("../../pkg/download/testdata/extensions/blob")
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://example.com/blob"
	out, _ := invoke(t, 0, "resolve", "--extension", fixture, url, "--format=json")
	var rr download.ResolveResult
	if err := json.Unmarshal([]byte(out), &rr); err != nil || rr.Res == nil || len(rr.Res.Files) != 1 || rr.Res.Files[0].Name != "hello.txt" {
		t.Fatalf("resolve: %s, %v", out, err)
	}
	out, _ = invoke(t, 0, "resolve", "--extension", fixture, url)
	if !strings.Contains(out, "hello.txt") || !strings.Contains(out, "11") {
		t.Fatal(out)
	}

	dir := t.TempDir()
	out, diag := invoke(t, 0, "--extension", fixture, url, "-D", dir, "--format", "json", "--verbose")
	if !strings.Contains(diag, "Downloading") {
		t.Fatalf("missing progress: %s", diag)
	}
	var receipt result.Download
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	checkFile(t, receipt, 0, filepath.Join(dir, "blob-blob", "hello.txt"), "hello world")
}

func TestExtensionDownloadsEveryFile(t *testing.T) {
	dir := t.TempDir()
	fixture := t.TempDir()
	manifest := `{"name":"pair","title":"pair","version":"1.0.0","scripts":[{"event":"onResolve","match":{"urls":["*://example.com/*"]},"entry":"index.js"}]}`
	script := `gopeed.events.onResolve(async ctx => {
		const files = [];
		for (const name of ["one", "two"]) {
			const url = await gopeed.runtime.blob.createObjectURL(new Blob([name]));
			files.push({name, path:"sub", req:{url}});
		}
		ctx.res = {name:"pair", files};
	});`
	for name, data := range map[string]string{"manifest.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(fixture, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := invoke(t, 0, "--extension", fixture, "--format=json", "-D", dir, "https://example.com/pair")
	var receipt result.Download
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Files) != 2 {
		t.Fatal(out)
	}
	for i, name := range []string{"one", "two"} {
		checkFile(t, receipt, i, filepath.Join(dir, "pair", "sub", name), name)
	}
}

func TestOrdinaryDownload(t *testing.T) {
	const payload = "contents"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "demo.txt", time.Time{}, strings.NewReader(payload))
	}))
	defer server.Close()
	url, dir := server.URL+"/demo.txt", t.TempDir()
	out, diag := invoke(t, 0, "-D", dir, "-C", "2", url)
	if !strings.Contains(out, filepath.Join(dir, "demo.txt")) || !strings.Contains(diag, "Downloading") {
		t.Fatalf("%q %q", out, diag)
	}

	out, diag = invoke(t, 0, "-D", dir, url, "--format=json")
	var receipt result.Download
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Files) != 1 || receipt.Files[0].Path == filepath.Join(dir, "demo.txt") || strings.Contains(diag, "Downloading") {
		t.Fatalf("repeat: %s, %s", out, diag)
	}
	checkFile(t, receipt, 0, receipt.Files[0].Path, payload)

	out, _ = invoke(t, 1, "-D", dir, "--format=json", "--checksum", strings.Repeat("0", 32), url)
	var failure display.Failure
	if err := json.Unmarshal([]byte(out), &failure); err != nil || failure.Status != "failed" || !strings.Contains(strings.ToLower(failure.Error), "checksum") {
		t.Fatalf("%s %v", out, err)
	}
}

func TestCLIUsage(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"resolve", "--help"}, {"ext", "eval", "--help"}} {
		_, help := invoke(t, 0, args...)
		if !strings.Contains(help, "json, text") {
			t.Fatal(help)
		}
	}
	for _, args := range [][]string{{"ext", "unknown"}, {"ext", "eval"}, {"--format", "unknown"}} {
		out, diag := invoke(t, 2, args...)
		if out != "" || diag == "" {
			t.Fatalf("%v: %q %q", args, out, diag)
		}
	}
}

// Register a third format and exercise the real dispatcher. The test format
// receives native values and failure results through the same renderer.
func TestAdditionalFormat(t *testing.T) {
	formats := display.Formats()
	formats["sample"] = display.Format{Write: func(w io.Writer, value any) error {
		_, err := fmt.Fprintf(w, "sample(%T)", value)
		return err
	}}
	fixture, err := filepath.Abs("../../pkg/download/testdata/extensions/blob")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"ext", "eval", "-e", `"value"`}, 0, "sample(string)"},
		{[]string{"resolve", "--extension", fixture, "https://example.com/blob"}, 0, "sample(*download.ResolveResult)"},
		{[]string{"--extension", fixture, "-D", t.TempDir(), "https://example.com/blob"}, 0, "sample(result.Download)"},
		{[]string{"ext", "eval", "-e", `throw Error("failed")`}, 1, "sample(display.Failure)"},
	} {
		var out bytes.Buffer
		code := runCLI(append(tc.args, "--format", "sample"), &out, io.Discard, formats)
		if code != tc.code || out.String() != tc.want {
			t.Errorf("%v: %d %q", tc.args, code, out.String())
		}
	}
	var help bytes.Buffer
	if code := runCLI([]string{"--help"}, io.Discard, &help, formats); code != 0 || !strings.Contains(help.String(), "json, sample, text") {
		t.Fatal(help.String())
	}
}
