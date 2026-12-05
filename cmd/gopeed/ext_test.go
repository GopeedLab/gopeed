package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/printer"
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

func checkFile(t *testing.T, receipt result.Download, index int, path, relativePath, content string) {
	t.Helper()
	if receipt.Status != "completed" || index >= len(receipt.Files) ||
		receipt.Files[index] != (result.File{Path: path, RelativePath: relativePath, Size: int64(len(content))}) {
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
	if !strings.Contains(diag, "\rdownloading... [") {
		t.Fatalf("missing progress: %s", diag)
	}
	var receipt result.Download
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	checkFile(t, receipt, 0, filepath.Join(dir, "blob-blob", "hello.txt"), "blob-blob/hello.txt", "hello world")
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
		checkFile(t, receipt, i, filepath.Join(dir, "pair", "sub", name), "pair/sub/"+name, name)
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
	const initial = "\rdownloading... [□□□□□□□□□□□□□□□□□□□□] 0.0%    unknown/s    unknown"
	const complete = "\rcomplete [■■■■■■■■■■■■■■■■■■■■] 100.0%    8B/s    8B"
	if !strings.HasPrefix(out, initial) || !strings.Contains(out, complete) || !strings.HasSuffix(out, "\nsaving path: "+dir) || diag != "" {
		t.Fatalf("%q %q", out, diag)
	}

	out, diag = invoke(t, 0, "-D", "./downloads", "--format=text", url)
	if !strings.HasSuffix(out, "\nsaving path: ./downloads") || diag != "" {
		t.Fatalf("relative directory: stdout=%q stderr=%q", out, diag)
	}
	out, diag = invoke(t, 1, "-D", dir, "--checksum", strings.Repeat("0", 32), url)
	if !strings.HasPrefix(out, initial) || !strings.Contains(out, "\rfail [") ||
		!strings.Contains(out, "\nreason: checksum mismatch:") || diag != "" {
		t.Fatalf("failed download: stdout=%q stderr=%q", out, diag)
	}

	out, diag = invoke(t, 0, "-D", dir, url, "--format=json")
	var receipt result.Download
	if err := json.Unmarshal([]byte(out), &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Files) != 1 || receipt.Files[0].Path == filepath.Join(dir, "demo.txt") || strings.Contains(diag, "\rdownloading... [") {
		t.Fatalf("repeat: %s, %s", out, diag)
	}
	checkFile(t, receipt, 0, receipt.Files[0].Path, filepath.Base(receipt.Files[0].Path), payload)

	out, _ = invoke(t, 1, "-D", dir, "--format=json", "--checksum", strings.Repeat("0", 32), url)
	var failure result.Failure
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

// A registered printer can consume the stream and write just the final value
// for every command, including failures.
func TestAdditionalPrinter(t *testing.T) {
	printers := printer.Builtins()
	printers["sample"] = func(opts printer.Options) printer.Printer {
		return printer.Printer{Print: func(events iter.Seq[result.Event]) error {
			for event := range events {
				if final, ok := event.(result.Final); ok {
					_, err := fmt.Fprintf(opts.Stdout, "sample(%T)", final.Value)
					return err
				}
			}
			return nil
		}}
	}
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
		{[]string{"ext", "eval", "-e", `throw Error("failed")`}, 1, "sample(result.Failure)"},
	} {
		var out bytes.Buffer
		code := runCLI(append(tc.args, "--format", "sample"), &out, io.Discard, printers)
		if code != tc.code || out.String() != tc.want {
			t.Errorf("%v: %d %q", tc.args, code, out.String())
		}
	}
	var help bytes.Buffer
	if code := runCLI([]string{"--help"}, io.Discard, &help, printers); code != 0 || !strings.Contains(help.String(), "json, sample, text") {
		t.Fatal(help.String())
	}
}

func TestLiveProgress(t *testing.T) {
	const half = 64 * 1024
	for _, name := range []string{"text", "json", "summary"} {
		t.Run(name, func(t *testing.T) {
			resume := make(chan struct{})
			var once sync.Once
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				chunk := make([]byte, half)
				w.Header().Set("Content-Length", fmt.Sprint(2*half))
				w.Write(chunk)
				w.(http.Flusher).Flush()
				select {
				case <-resume:
				case <-r.Context().Done():
					return
				case <-time.After(10 * time.Second):
					t.Error("printer did not consume the halfway event during transfer")
				}
				w.Write(chunk)
			}))
			defer server.Close()
			printers := printer.Builtins()
			printers["summary"] = func(opts printer.Options) printer.Printer {
				return printer.Printer{Print: func(events iter.Seq[result.Event]) error {
					var halfway, completed bool
					for event := range events {
						switch e := event.(type) {
						case result.Progress:
							halfway = halfway || (e.State == result.Running && e.Downloaded == half)
							completed = completed || e.State == result.Completed
						case result.Final:
							_, err := fmt.Fprintf(opts.Stdout, "halfway=%t completed=%t result=%T", halfway, completed, e.Value)
							return err
						}
					}
					return nil
				}}
			}

			var out bytes.Buffer
			open := printers[name]
			printers[name] = func(opts printer.Options) printer.Printer {
				p := open(opts)
				printEvents := p.Print
				p.Print = func(events iter.Seq[result.Event]) error {
					return printEvents(func(yield func(result.Event) bool) {
						for event := range events {
							if !yield(event) {
								return
							}
							update, ok := event.(result.Progress)
							if !ok || update.State != result.Running || update.Downloaded != half {
								continue
							}
							if name == "text" {
								if !strings.Contains(out.String(), "\rdownloading... [■■■■■■■■■■□□□□□□□□□□] 50.0%") {
									t.Errorf("halfway progress bar: %q", out.String())
								}
							} else if out.Len() != 0 {
								t.Errorf("unexpected output during transfer: %q", out.String())
							}
							once.Do(func() { close(resume) })
						}
					})
				}
				return p
			}
			code := runCLI([]string{"-D", t.TempDir(), "--format", name, server.URL + "/slow.bin"}, &out, io.Discard, printers)
			if code != 0 {
				t.Fatalf("exit=%d stdout=%q", code, out.String())
			}
			switch name {
			case "summary":
				if out.String() != "halfway=true completed=true result=result.Download" {
					t.Fatal(out.String())
				}
			case "json":
				var receipt result.Download
				if err := json.Unmarshal(out.Bytes(), &receipt); err != nil || len(receipt.Files) != 1 || receipt.Files[0].Size != 2*half {
					t.Fatalf("JSON receipt: %s, %v", out.String(), err)
				}
			}
		})
	}
}

func TestPrinterStopsEarly(t *testing.T) {
	fixture, err := filepath.Abs("../../pkg/download/testdata/extensions/blob")
	if err != nil {
		t.Fatal(err)
	}
	printers := printer.Builtins()
	printers["stop"] = func(opts printer.Options) printer.Printer {
		return printer.Printer{Print: func(events iter.Seq[result.Event]) error {
			for event := range events {
				if _, ok := event.(result.Progress); !ok {
					t.Fatalf("first event = %T", event)
				}
				break
			}
			for range events {
				t.Fatal("iterating again restarted the download")
			}
			return io.ErrClosedPipe
		}}
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"--format", "stop", "--extension", fixture, "-D", t.TempDir(), "https://example.com/blob"}, &stdout, &stderr, printers)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestCLIUpstreamProxy(t *testing.T) {
	const payload = "through the proxy"
	const target = "http://proxy-fixture.invalid/hello.txt"
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != target || r.Header.Get("Proxy-Authorization") != "Basic dXNlcjpwYXNz" {
			t.Errorf("unexpected proxy request for %s", r.URL)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		http.ServeContent(w, r, "hello.txt", time.Time{}, strings.NewReader(payload))
	}))
	defer proxy.Close()
	address := strings.Replace(proxy.URL, "://", "://user:pass@", 1)
	out, _ := invoke(t, 0, "resolve", "--proxy", address, "--format", "json", target)
	if !strings.Contains(out, "hello.txt") {
		t.Fatal(out)
	}
	dir := t.TempDir()
	invoke(t, 0, "--proxy", address, "-D", dir, target)
	got, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil || string(got) != payload {
		t.Fatalf("download through proxy: %q, %v", got, err)
	}
	out, _ = invoke(t, 0, "ext", "eval", "--format", "json", "--proxy", address, "-e", "fetch('"+target+"').then(r => r.text())")
	if strings.TrimSpace(out) != fmt.Sprintf("%q", payload) {
		t.Fatal(out)
	}
}
