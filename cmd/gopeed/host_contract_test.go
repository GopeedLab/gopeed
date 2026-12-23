package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/printer"
)

func TestHostEvalFileAndRPCSelection(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file := filepath.Join(dir, "probe with spaces.js")
	if err := os.WriteFile(file, []byte("({value: 42})"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	args := []string{"ext", "eval", "--webview-provider", "rpc", "--webview-network", "tcp", "--webview-address", "127.0.0.1:1", "--format", "json", file}
	if code := runCLI(args, &stdout, &stderr, printer.Builtins()); code != 0 || strings.TrimSpace(stdout.String()) != "{\"value\":42}" {
		t.Fatalf("code=%d response=%q diagnostics=%q", code, stdout.String(), stderr.String())
	}
	rpc, err := resolveRPCConfig(webViewConfig{token: "test"})
	if err != nil || rpc.Network != "unix" || filepath.Base(rpc.Address) != "gopeed_webview.sock" || rpc.Token != "test" {
		t.Fatalf("default RPC settings: %+v %v", rpc, err)
	}
}

func TestHostRequestOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	manifest := `{"name":"args","title":"args","version":"1","scripts":[{"event":"onResolve","match":{"urls":["*://example.org/*"]},"entry":"index.js"}],"settings":[{"name":"quality","type":"string"}]}`
	script := `gopeed.events.onResolve(ctx=>{ctx.res={name:ctx.req.labels.collection,files:[{name:gopeed.settings.quality,req:{url:ctx.req.url}}]}})`
	for name, data := range map[string]string{"manifest.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, diag bytes.Buffer
	args := []string{"resolve", "--format=json", "--extension", dir, "--label", "collection=sample", "--setting", "quality=HD file", "--", "https://example.org/test"}
	if code := runCLI(args, &out, &diag, printer.Builtins()); code != 0 {
		t.Fatalf("code=%d %s %s", code, out.String(), diag.String())
	}
	var result struct {
		Res struct {
			Name  string
			Files []struct{ Name string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Res.Name != "sample" || len(result.Res.Files) != 1 || result.Res.Files[0].Name != "HD file" {
		t.Fatalf("%s %v", out.String(), err)
	}
}

func TestHostMultipleSettings(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	manifest := `{"name":"lists","title":"lists","version":"1","scripts":[{"event":"onResolve","match":{"urls":["*://example.org/*"]},"entry":"index.js"}],"settings":[{"name":"tracks","type":"number","multiple":true,"options":[{"value":0},{"value":2}]},{"name":"name","type":"string"}]}`
	script := `gopeed.events.onResolve(ctx=>{const {name,tracks}=gopeed.settings;ctx.res={name:typeof name+"-"+typeof tracks[0]+"-"+tracks.join("-"),files:[{name:"file",req:{url:ctx.req.url}}]}})`
	for name, data := range map[string]string{"manifest.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"[0,2]", "0,2", "[0,3]"} {
		var out, diag bytes.Buffer
		args := []string{"resolve", "--format=json", "--extension", dir, "--setting", "tracks=" + value, "--setting", "name=[1,2]", "--", "https://example.org/test"}
		code := runCLI(args, &out, &diag, printer.Builtins())
		if value == "[0,2]" {
			if code != 0 || !strings.Contains(out.String(), "string-number-0-2") {
				t.Fatalf("%d %s %s", code, out.String(), diag.String())
			}
		} else if code == 0 {
			t.Fatalf("invalid override %s accepted", value)
		}
	}
}

func TestHostDiagnostics(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args    []string
		code    int
		message string
	}{
		{[]string{"ext", "eval", "--webview-provider", "other", "-e", "true"}, 1, "unsupported webview provider"},
		{[]string{"ext", "eval", "--webview-provider", "rpc", "--webview-network", "tcp", "-e", "true"}, 1, "both network and address"},
		{[]string{"ext", "eval", "-e", "true", "file.js"}, 2, "either an inline script or a file"},
		{[]string{"resolve", "--setting", "x=1", "url"}, 2, "--setting requires --extension"},
		{[]string{"resolve", "--extension", "missing", "url"}, 1, "manifest.json"},
	} {
		args := append(tc.args, "--format=json")
		var out, diag bytes.Buffer
		code := runCLI(args, &out, &diag, printer.Builtins())
		var failure struct{ Status, Error string }
		if err := json.Unmarshal(out.Bytes(), &failure); err != nil || code != tc.code || failure.Status != "failed" || !strings.Contains(failure.Error, tc.message) {
			t.Errorf("%v: code=%d out=%s diag=%s", args, code, out.String(), diag.String())
		}
	}
}
