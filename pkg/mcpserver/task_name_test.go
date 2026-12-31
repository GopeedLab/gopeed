package mcpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPTaskNamesForUnresolvedResources(t *testing.T) {
	downloadServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Accept-Ranges", "bytes")
		_, _ = w.Write([]byte(strings.Repeat("x", 65536)))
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

	session, err := mcp.NewClient(&mcp.Implementation{Name: "gopeed-test", Version: "1.0.0"}, nil).
		Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: httpServer.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	callJSON := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s failed: res=%+v err=%v", name, res, err)
		}
		m, ok := res.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("%s structured content type = %T", name, res.StructuredContent)
		}
		return m
	}

	// Pause a freshly created direct task so its resource metadata has not been
	// replaced by a resolved file list; Task.Name() must still report its name.
	id, err := downloader.CreateDirect(
		&base.Request{URL: downloadServer.URL + "/files/report.zip"},
		&base.Options{Path: t.TempDir(), Name: "custom-name.zip"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := downloader.Pause(&download.TaskFilter{IDs: []string{id}}); err != nil {
		t.Fatal(err)
	}

	taskObj := callJSON("get_task", map[string]any{"id": id})["task"].(map[string]any)
	if got := taskObj["name"]; got != "custom-name.zip" {
		t.Errorf("get_task name = %q, want %q", got, "custom-name.zip")
	}

	listed := callJSON("list_tasks", map[string]any{})["tasks"].([]any)
	if len(listed) != 1 {
		t.Fatalf("list_tasks count = %d, want 1", len(listed))
	}
	if got := listed[0].(map[string]any)["name"]; got != "custom-name.zip" {
		t.Errorf("list_tasks name = %q, want %q", got, "custom-name.zip")
	}

	id2, err := downloader.CreateDirect(
		&base.Request{URL: downloadServer.URL + "/files/report.zip"},
		&base.Options{Path: t.TempDir()},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := downloader.Pause(&download.TaskFilter{IDs: []string{id2}}); err != nil {
		t.Fatal(err)
	}

	taskObj2 := callJSON("get_task", map[string]any{"id": id2})["task"].(map[string]any)
	if got := taskObj2["name"]; got != "report.zip" {
		t.Errorf("get_task url-derived name = %q, want %q", got, "report.zip")
	}
	foundInList := false
	for _, item := range callJSON("list_tasks", map[string]any{})["tasks"].([]any) {
		m := item.(map[string]any)
		if m["id"] == id2 {
			foundInList = true
			if got := m["name"]; got != "report.zip" {
				t.Errorf("list_tasks url-derived name = %q, want %q", got, "report.zip")
			}
		}
	}
	if !foundInList {
		t.Errorf("task %s missing from list_tasks", id2)
	}
}
