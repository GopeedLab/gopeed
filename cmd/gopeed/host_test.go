package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

func TestHostArguments(t *testing.T) {
	if out, diag := invoke(t, 0, "host"); out != "" || diag != "" {
		t.Fatalf("expected silent EOF: stdout=%q stderr=%q", out, diag)
	}
	if out, help := invoke(t, 0, "host", "--help"); out != "" || !strings.Contains(help, "stdin and stdout") || strings.Contains(help, "-format") {
		t.Fatalf("unexpected host help: stdout=%q stderr=%q", out, help)
	}
	for _, args := range [][]string{
		{"host", "--stdio"},
		{"host", "--format", "json"},
		{"host", "url"},
		{"host", "--label", "a=b"},
		{"host", "--setting", "missing-value"},
		{"host", "--proxy", "ftp://localhost"},
		{"host", "--proxy", "http://user@localhost"},
		{"host", "--proxy", "not-a-proxy"},
	} {
		if out, diag := invoke(t, 2, args...); out != "" || diag == "" {
			t.Fatalf("%v: stdout=%q stderr=%q", args, out, diag)
		}
	}
	if out, diag := invoke(t, 1, "host", "--extension", "missing"); out != "" || !strings.Contains(diag, "manifest.json") {
		t.Fatalf("startup failure: stdout=%q stderr=%q", out, diag)
	}
}

func TestHostFrames(t *testing.T) {
	// Even a malformed line consumes one reply. A pipelined client must
	// still be able to associate every subsequent reply with its request.
	input := strings.Join([]string{
		`{"broken"`,
		`{"path":"/api/v1/info"}`,
		`{"method":"GET","path":"https://other.invalid/api/v1/info"}`,
		`{"method":"GET","path":"/api/v1/info?invalid=%xx"}`,
		`{"method":"GET","path":"/api/v1/tasks/missing%40test%2Fid/status"}`,
		`{"method":"GET","path":"/api/v1/info","data":"` + strings.Repeat("x", 128<<10) + `"}`,
		`{"method":"GET","path":"/api/v1/config"}`,
	}, "\r\n")
	var out bytes.Buffer
	if err := runHost(commandOptions{}, strings.NewReader(input), &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	const invalid = model.CodeInvalidParam
	expect := []model.RespCode{invalid, invalid, invalid, invalid, model.CodeTaskNotFound, model.CodeOk, model.CodeOk}
	for i, code := range expect {
		line, err := out.ReadBytes('\n')
		var reply model.Result[struct{ DownloadDir string }]
		if err != nil || json.Unmarshal(line, &reply) != nil || reply.Code != code {
			t.Fatalf("line %d: %q, %v", i, line, err)
		}
		if i == len(expect)-1 {
			dir := reply.Data.DownloadDir
			if _, err := os.Stat(filepath.Dir(dir)); !os.IsNotExist(err) || !filepath.IsAbs(dir) {
				t.Fatalf("host directory was not cleaned up: %q, %v", dir, err)
			}
		}
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected trailing output: %s", &out)
	}
}

func TestHostLazyPreview(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"manifest.json": `{"name":"gallery","title":"Gallery","version":"1","settings":[{"name":"album","type":"string"}],"scripts":[{"event":"onResolve","match":{"urls":["https://gallery.invalid/*"]},"entry":"index.js"}]}`,
		"index.js": `gopeed.events.onResolve(ctx => {
			console.log("extension diagnostic")
			let count = 0
			ctx.res = {loadFiles({folderId, cursor}) {
				if (!folderId) return {items:[{folderId:"photos",name:gopeed.settings.album}]}
				const name = ctx.req.labels.prefix + ++count + ".txt"
				const url = gopeed.runtime.blob.createObjectURL(new Blob([name]))
				return {items:[{name,req:{url}}], nextCursor: cursor ? "" : "more"}
			}}
		})`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "run-cli", "host", "--extension", dir, "--setting", "album=相册")
	cmd.Dir = t.TempDir()
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	cmd.Stderr = &diag
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("%v: %s", err, &diag)
		}
		if !strings.Contains(diag.String(), "extension diagnostic") {
			t.Errorf("missing extension log on stderr: %s", &diag)
		}
	}()

	dec := json.NewDecoder(out)
	send := func(method, path string, data any, dest any) {
		t.Helper()
		if err := json.NewEncoder(in).Encode(map[string]any{"method": method, "path": path, "data": data}); err != nil {
			t.Fatal(err)
		}
		var reply model.Result[json.RawMessage]
		if err := dec.Decode(&reply); err != nil {
			t.Fatal(err)
		}
		if dest == nil {
			if reply.Code == 0 {
				t.Fatalf("%s unexpectedly succeeded", path)
			}
			return
		}
		if reply.Code != 0 || json.Unmarshal(reply.Data, dest) != nil {
			t.Fatalf("%s: %+v", path, reply)
		}
	}
	const path = "/api/v1/resolve"
	req := base.ResolveTask{Req: &base.Request{URL: "https://gallery.invalid/demo", Labels: map[string]string{"prefix": "local-"}}}
	var rr download.ResolveResult
	send("POST", path+"?supportsLazyFiles=true", req, &rr)
	if rr.PreviewID == "" || rr.Res == nil || rr.Res.LazyFiles == nil ||
		len(rr.Res.LazyFiles.Items) != 1 || rr.Res.LazyFiles.Items[0].Name != "相册" {
		t.Fatalf("root: %+v", rr)
	}
	page := download.PageRequest{ID: rr.PreviewID, Folder: rr.Res.LazyFiles.Items[0].Folder}
	var first, second base.LazyPage
	send("POST", path+"/files", page, &first)
	page.Cursor = first.Next
	send("POST", path+"/files", page, &second)
	if first.Next == "" || second.Next != "" || len(second.Items) != 1 || second.Items[0].Name != "local-2.txt" {
		t.Fatalf("lost preview state: %+v %+v", first, second)
	}
	var released any
	send("DELETE", path+"/preview/"+rr.PreviewID, nil, &released)
	send("POST", path+"/files", page, nil)
}

func TestHostDownload(t *testing.T) {
	// Keep the Blob alive from resolve through creation, even when the
	// caller uses separate API requests and no explicit task path.
	output := t.TempDir()
	proxy, err := parseProxy("http://127.0.0.1:7890")
	if err != nil {
		t.Fatal(err)
	}
	opts := commandOptions{extension: "../../pkg/download/testdata/extensions/blob", dir: output, proxy: proxy}
	input, writer := io.Pipe()
	reader, out := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := runHost(opts, input, out, io.Discard)
		input.CloseWithError(err)
		out.CloseWithError(err)
		done <- err
	}()
	defer func() {
		writer.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
		reader.Close()
	}()
	enc, dec := json.NewEncoder(writer), json.NewDecoder(reader)
	call := func(method, path string, data, dest any) {
		t.Helper()
		if err := enc.Encode(map[string]any{"method": method, "path": "/api/v1/" + path, "data": data}); err != nil {
			t.Fatal(err)
		}
		reply := model.Result[any]{Data: dest}
		if err := dec.Decode(&reply); err != nil || reply.Code != model.CodeOk {
			t.Fatalf("%s: %v %s", path, err, reply.Msg)
		}
	}
	var cfg base.DownloaderStoreConfig
	call("GET", "config", nil, &cfg)
	if cfg.DownloadDir != output || len(cfg.Categories) == 0 || cfg.Proxy == nil || !cfg.Proxy.Enable || cfg.Proxy.Host != proxy.Host {
		t.Fatalf("expected configured directory, categories and proxy, got %q %d %+v", cfg.DownloadDir, len(cfg.Categories), cfg.Proxy)
	}
	var rr download.ResolveResult
	call("POST", "resolve", base.ResolveTask{Req: &base.Request{URL: "https://example.com/blob"}}, &rr)
	if rr.Res == nil || len(rr.Res.Files) != 1 {
		t.Fatalf("expected one file, got %+v", rr)
	}
	file := rr.Res.Files[0]
	var id string
	call("POST", "tasks", map[string]any{"req": file.Req, "opts": base.Options{Name: file.Name}}, &id)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var task struct{ Status string }
		call("GET", "tasks/"+id+"/status", nil, &task)
		if task.Status == "done" {
			break
		}
		if task.Status == "error" || time.Now().After(deadline) {
			t.Fatalf("download %s: %s", id, task.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	content, err := os.ReadFile(filepath.Join(output, "hello.txt"))
	if err != nil || string(content) != "hello world" {
		t.Fatalf("saved file %q: %v", content, err)
	}
}

func TestHostBrokenPipe(t *testing.T) {
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	request := strings.NewReader(`{"method":"GET","path":"/api/v1/info"}`)
	if err := runHost(commandOptions{}, request, writer, io.Discard); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("broken stdout: %v", err)
	}
}
