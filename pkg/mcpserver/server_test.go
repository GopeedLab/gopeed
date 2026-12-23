package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStreamableHTTPTools(t *testing.T) {
	downloadServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Gopeed-Test"); got != "mcp-object" {
			t.Errorf("download request header = %q, want %q", got, "mcp-object")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer downloadServer.Close()

	downloader := download.NewDownloader(&download.DownloaderConfig{
		Storage:    download.NewMemStorage(),
		StorageDir: t.TempDir(),
	})
	if err := downloader.Setup(); err != nil {
		t.Fatal(err)
	}
	defer downloader.Close()

	httpServer := httptest.NewServer(NewHandler(downloader))
	defer httpServer.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "gopeed-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(tools.Tools))
	var getTaskTool *mcp.Tool
	var resolveTaskTool *mcp.Tool
	var createTaskTool *mcp.Tool
	for _, tool := range tools.Tools {
		got = append(got, tool.Name)
		switch tool.Name {
		case "get_task":
			getTaskTool = tool
		case "resolve_task":
			resolveTaskTool = tool
		case "create_task":
			createTaskTool = tool
		}
	}
	want := []string{
		"check_extension_update",
		"continue_task",
		"create_task",
		"delete_task",
		"get_download_speed",
		"get_extension",
		"get_task",
		"get_task_stats",
		"get_task_status",
		"install_extension",
		"list_extensions",
		"list_tasks",
		"pause_task",
		"resolve_task",
		"set_extension_enabled",
		"uninstall_extension",
		"update_extension",
		"update_extension_settings",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tool names = %v, want %v", got, want)
	}
	if getTaskTool == nil {
		t.Fatal("get_task tool not found")
	}
	if resolveTaskTool == nil || createTaskTool == nil {
		t.Fatal("download tools not found")
	}
	for _, instruction := range []string{
		"always call resolve_task before creating tasks",
		"exact file.req",
		"especially labels",
		"POST /api/v1/tasks/batch",
	} {
		if !strings.Contains(serverInstructions, instruction) {
			t.Errorf("global MCP instructions are missing %q: %s", instruction, serverInstructions)
		}
	}
	for _, instruction := range []string{"Always resolve a supported URL or URI", "res.files", "exact file.req", "opts.selectFiles"} {
		if !strings.Contains(resolveTaskTool.Description, instruction) {
			t.Errorf("resolve_task description is missing %q: %s", instruction, resolveTaskTool.Description)
		}
	}
	for _, instruction := range []string{"after resolve_task", "opts.name", "labels", "opts.selectFiles"} {
		if !strings.Contains(createTaskTool.Description, instruction) {
			t.Errorf("create_task description is missing %q: %s", instruction, createTaskTool.Description)
		}
	}
	if instructions := session.InitializeResult().Instructions; instructions != serverInstructions {
		t.Fatalf("server instructions = %q, want %q", instructions, serverInstructions)
	}
	for _, tool := range []*mcp.Tool{resolveTaskTool, createTaskTool} {
		inputSchema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(inputSchema, []byte(`"extra":true`)) {
			t.Fatalf("%s input schema contains unconstrained boolean schema for extra: %s", tool.Name, inputSchema)
		}
		if !bytes.Contains(inputSchema, []byte(`"labels"`)) {
			t.Fatalf("%s input schema does not expose request labels needed by extension-resolved files: %s", tool.Name, inputSchema)
		}
		var schema map[string]any
		if err := json.Unmarshal(inputSchema, &schema); err != nil {
			t.Fatal(err)
		}
		reqExtra := nestedSchemaProperty(t, schema, "req", "extra")
		branches, ok := reqExtra["oneOf"].([]any)
		if !schemaIncludesType(reqExtra, "object") || !schemaIncludesType(reqExtra, "null") || !ok || len(branches) != 3 {
			t.Fatalf("%s req.extra schema = %#v, want HTTP, BitTorrent, or null", tool.Name, reqExtra)
		}
		if tool.Name == "resolve_task" {
			properties := schema["properties"].(map[string]any)
			if _, exists := properties["opts"]; exists || len(properties) != 1 {
				t.Fatalf("resolve_task must expose only req: %s", inputSchema)
			}
			continue
		}
		optsExtra := nestedSchemaProperty(t, schema, "opts", "extra")
		if !schemaIncludesType(optsExtra, "object") || optsExtra["additionalProperties"] != false {
			t.Fatalf("%s opts.extra schema = %#v, want concrete HTTP task settings", tool.Name, optsExtra)
		}
		opts := nestedSchemaProperty(t, schema, "opts")
		optsProperties, ok := opts["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s opts schema has no properties: %s", tool.Name, inputSchema)
		}
		if _, exists := optsProperties["skipAutoCategorize"]; !exists {
			t.Fatalf("%s opts schema is missing skipAutoCategorize: %s", tool.Name, inputSchema)
		}
	}
	resolveOutput, err := json.Marshal(resolveTaskTool.OutputSchema)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(resolveOutput, []byte(`"suggestedDownloadDir"`)) {
		t.Fatalf("resolve_task output schema is missing suggestedDownloadDir: %s", resolveOutput)
	}
	outputSchema, err := json.Marshal(getTaskTool.OutputSchema)
	if err != nil {
		t.Fatal(err)
	}
	for _, property := range [][]byte{[]byte(`"task"`), []byte(`"id"`), []byte(`"req"`), []byte(`"res"`), []byte(`"opts"`)} {
		if !bytes.Contains(outputSchema, property) {
			t.Fatalf("get_task output schema %s does not contain property %s", outputSchema, property)
		}
	}

	resolveResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "resolve_task",
		Arguments: map[string]any{
			"req": map[string]any{
				"url": downloadServer.URL,
				"extra": map[string]any{
					"method": "GET",
					"header": map[string]any{"X-Gopeed-Test": "mcp-object"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolveResult.IsError {
		t.Fatalf("resolve_task returned tool error: %+v", resolveResult.Content)
	}

	invalidExtraResult, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "resolve_task",
		Arguments: map[string]any{
			"req": map[string]any{
				"url": downloadServer.URL,
				"extra": map[string]any{
					"trackers": []any{"udp://tracker.example.com:80"},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !invalidExtraResult.IsError {
		t.Fatal("resolve_task accepted BitTorrent settings for an HTTP URL")
	}

	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_tasks",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("list_tasks returned tool error: %+v", result.Content)
	}
	structured, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structured content type = %T", result.StructuredContent)
	}
	if tasks, ok := structured["tasks"].([]any); !ok || len(tasks) != 0 {
		t.Fatalf("tasks = %#v, want empty array", structured["tasks"])
	}

	result, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"req": map[string]any{
				"url":    downloadServer.URL,
				"extra":  map[string]any{"header": map[string]any{"X-Gopeed-Test": "mcp-object"}},
				"labels": map[string]any{"mediaKind": "subtitle", "language": "en"},
			},
			"opts": map[string]any{"path": t.TempDir()},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("create_task returned tool error: %+v", result.Content)
	}
	created := result.StructuredContent.(map[string]any)
	getCreated, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"id": created["id"]},
	})
	if err != nil || getCreated.IsError {
		t.Fatalf("get_task after extension-file create: result=%+v err=%v", getCreated, err)
	}
	task := getCreated.StructuredContent.(map[string]any)["task"].(map[string]any)
	req := task["req"].(map[string]any)
	labels := req["labels"].(map[string]any)
	if labels["mediaKind"] != "subtitle" || labels["language"] != "en" {
		t.Fatalf("extension request labels were not preserved: %#v", labels)
	}
	for _, name := range []string{"get_task", "get_task_stats"} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      name,
			Arguments: map[string]any{"id": created["id"]},
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if result.IsError {
			t.Fatalf("%s returned tool error: %+v", name, result.Content)
		}
	}
}

func nestedSchemaProperty(t *testing.T, schema map[string]any, path ...string) map[string]any {
	t.Helper()
	current := schema
	for _, name := range path {
		properties, ok := current["properties"].(map[string]any)
		if !ok {
			t.Fatalf("schema has no properties while resolving %v: %#v", path, current)
		}
		current, ok = properties[name].(map[string]any)
		if !ok {
			t.Fatalf("schema property %q is missing while resolving %v: %#v", name, path, properties)
		}
	}
	return current
}

func schemaIncludesType(schema map[string]any, want string) bool {
	switch value := schema["type"].(type) {
	case string:
		return value == want
	case []any:
		for _, item := range value {
			if item == want {
				return true
			}
		}
	}
	return false
}

func TestStreamableHTTPRejectsCrossOriginRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", nil)
	req.Header.Set("Origin", "https://example.com")
	recorder := httptest.NewRecorder()

	downloader := download.NewDownloader(&download.DownloaderConfig{Storage: download.NewMemStorage()})
	NewHandler(downloader).ServeHTTP(recorder, req)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestDownloadRequestPreservesExtensionLabels(t *testing.T) {
	labels := map[string]string{
		"mediaKind": "subtitle",
		"language":  "zh-Hans",
		"format":    "srt",
	}
	req, err := (&downloadRequest{
		URL:    "https://www.youtube.com/api/timedtext?v=example",
		RawURL: "https://www.youtube.com/watch?v=example",
		Labels: labels,
	}).baseRequest()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(req.Labels, labels) {
		t.Fatalf("request labels = %#v, want %#v", req.Labels, labels)
	}
	if req.RawURL != "https://www.youtube.com/watch?v=example" {
		t.Fatalf("raw URL was not preserved: %q", req.RawURL)
	}
}

// Resolve two independent files with the same URL through a real extension,
// then send each complete request back through the MCP transport.
func TestMCPResolvedExtensionFilesRoundTrip(t *testing.T) {
	ctx := context.Background()
	d := download.NewDownloader(&download.DownloaderConfig{
		Storage: download.NewMemStorage(), StorageDir: t.TempDir(),
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	folder := t.TempDir()
	manifest := `{"name":"mcp-roundtrip","title":"MCP roundtrip","version":"0.0.1","scripts":[{"event":"onResolve","match":{"urls":["*://example.test/*"]},"entry":"index.js"},{"event":"onStart","match":{"labels":["mcp-fixture"]},"entry":"index.js"}]}`
	script := `gopeed.events.onResolve(ctx => {
      ctx.res = { files: ["video","subtitle"].map(kind => ({
        name: kind + ".txt",
        req: {url:ctx.req.url, labels:{"mcp-fixture":"1",kind}}
      })) };
    });
    gopeed.events.onStart(async ctx => {
      const kind=ctx.task.meta.req.labels.kind;
      const url=await gopeed.runtime.blob.createObjectURL(new Blob([kind],{type:"text/plain"}));
      await ctx.task.meta.req.setUrl(url);
    });`
	for name, content := range map[string]string{"manifest.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.InstallExtensionByFolder(folder, false); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewHandler(d))
	defer srv.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "roundtrip", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: srv.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if r.IsError {
			b, _ := json.Marshal(r.Content)
			t.Fatalf("%s: %s (args: %#v)", name, b, args)
		}
		return r.StructuredContent.(map[string]any)
	}
	result := call("resolve_task", map[string]any{"req": map[string]any{"url": "https://example.test/media"}})
	if id, _ := result["id"].(string); id != "" {
		t.Fatalf("unexpected resource ID %q", id)
	}
	files := result["res"].(map[string]any)["files"].([]any)
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	output := t.TempDir()
	for _, value := range files {
		file := value.(map[string]any)
		req := file["req"].(map[string]any)
		created := call("create_task", map[string]any{"req": req, "opts": map[string]any{"name": file["name"], "path": output}})
		task := call("get_task", map[string]any{"id": created["id"]})["task"].(map[string]any)
		if !reflect.DeepEqual(task["req"].(map[string]any)["labels"], req["labels"]) {
			t.Fatalf("labels lost: %v", task)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, kind := range []string{"video", "subtitle"} {
		for {
			data, err := os.ReadFile(filepath.Join(output, kind+".txt"))
			if err == nil && string(data) == kind {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s download: data=%q err=%v", kind, data, err)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}
