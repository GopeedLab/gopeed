package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/GopeedLab/gopeed/pkg/download"
	restmodel "github.com/GopeedLab/gopeed/pkg/rest/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func extensionSessionWithDownloader(t *testing.T) (*mcp.ClientSession, *download.Downloader) {
	t.Helper()
	d := download.NewDownloader(&download.DownloaderConfig{Storage: download.NewMemStorage(), StorageDir: t.TempDir()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	server := httptest.NewServer(NewHandler(d))
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "extension-test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: server.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session, d
}

func extensionSession(t *testing.T) *mcp.ClientSession {
	t.Helper()
	session, _ := extensionSessionWithDownloader(t)
	return session
}

func extensionTool(t *testing.T, session *mcp.ClientSession, name string, args any) map[string]any {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("%s: %v", name, res.Content[0])
	}
	return res.StructuredContent.(map[string]any)
}

func TestMCPExtensionMultipleSettings(t *testing.T) {
	session := extensionSession(t)
	dir := t.TempDir()
	manifest := `{"name":"choices","title":"Choices","version":"1.0.0","settings":[{"name":"tracks","title":"Tracks","type":"number","multiple":true,"options":[{"label":"First","value":0},{"label":"Second","value":1}]}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	extensionTool(t, session, "install_extension", map[string]any{"path": dir})
	args := func(v any) map[string]any {
		return map[string]any{"identity": "choices", "settings": map[string]any{"tracks": v}}
	}
	extensionTool(t, session, "update_extension_settings", args([]int{0, 1}))
	for _, v := range []any{1, []int{0, 0}, []int{2}, []string{"0"}} {
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_extension_settings", Arguments: args(v)})
		if err != nil || !result.IsError {
			t.Fatalf("invalid selection %v: %v %v", v, result, err)
		}
	}
	detail := extensionTool(t, session, "get_extension", map[string]any{"identity": "choices", "includeSettingValues": true})
	field := detail["settings"].([]any)[0].(map[string]any)
	if field["multiple"] != true || fmt.Sprint(field["value"]) != "[0 1]" {
		t.Fatal(field)
	}
}

func TestMCPExtensionLifecycle(t *testing.T) {
	session := extensionSession(t)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../download/testdata/extensions/basic")); err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ordinary HTTP resource"))
	}))
	t.Cleanup(origin.Close)
	call := func(name string, args any) map[string]any {
		t.Helper()
		return extensionTool(t, session, name, args)
	}
	if got := call("list_extensions", nil)["extensions"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	id := call("install_extension", map[string]any{"path": dir})
	if id["identity"] != "basic" {
		t.Fatalf("installed %v", id)
	}
	detail := call("get_extension", id)
	if detail["version"] != "0.0.1" || detail["enabled"] != true || detail["devPath"] != dir || detail["devMode"] != true {
		t.Fatalf("get_extension = %v", detail)
	}
	call("update_extension_settings", map[string]any{"identity": "basic", "settings": map[string]any{"ua": "fixture-token"}})
	setting := func(detail map[string]any) map[string]any { return detail["settings"].([]any)[0].(map[string]any) }
	if got := setting(call("get_extension", id))["value"]; got != nil {
		t.Fatal("get_extension returned a configured value by default")
	}
	withValues := map[string]any{"identity": "basic", "includeSettingValues": true}
	if got := setting(call("get_extension", withValues))["value"]; got != "fixture-token" {
		t.Fatalf("configured value = %v", got)
	}

	// Match the fixture on the original URL. HTTP fallback uses the local server.
	req := map[string]any{"req": map[string]string{"url": origin.URL + "/sample", "rawUrl": "https://github.com/sample"}}
	res := call("resolve_task", req)["res"].(map[string]any)
	files := res["files"].([]any)
	if len(files) != 2 || files[0].(map[string]any)["name"] != "test-0.txt" || files[1].(map[string]any)["name"] != "test-1.txt" {
		t.Fatalf("extension files = %v", files)
	}
	call("set_extension_enabled", map[string]any{"identity": "basic", "enabled": false})
	fallback := call("resolve_task", req)["res"].(map[string]any)["files"].([]any)
	if len(fallback) != 1 || fallback[0].(map[string]any)["name"] == "test-0.txt" {
		t.Fatalf("disabled extension still handled the URL: %v", fallback)
	}
	newDir := t.TempDir()
	if err := os.CopyFS(newDir, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	call("install_extension", map[string]any{"path": newDir})
	detail = call("get_extension", withValues)
	if detail["enabled"] != false || detail["devPath"] != newDir || setting(detail)["value"] != "fixture-token" {
		t.Fatalf("refreshed installation = %v", detail)
	}
	installed := call("list_extensions", nil)["extensions"].([]any)
	if len(installed) != 1 || installed[0].(map[string]any)["identity"] != "basic" || installed[0].(map[string]any)["enabled"] != false {
		t.Fatalf("list_extensions = %v", installed)
	}
	if got := call("check_extension_update", id)["newVersion"]; got != "" {
		t.Fatalf("unexpected candidate %v", got)
	}
	for _, test := range []struct {
		name string
		args any
	}{
		{"get_extension", map[string]any{"identity": "missing"}},
		{"install_extension", map[string]any{}},
		{"install_extension", map[string]any{"path": "relative"}},
		{"install_extension", map[string]any{"path": dir, "url": "https://example.org/repo"}},
		{"set_extension_enabled", id},
		{"update_extension_settings", map[string]any{"identity": "basic", "settings": map[string]any{"ua": 123}}},
		{"update_extension_settings", map[string]any{"identity": "basic", "settings": map[string]any{"unknown": true}}},
		{"update_extension", id},
	} {
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: test.name, Arguments: test.args})
		if err == nil && !res.IsError {
			t.Errorf("%s accepted %v", test.name, test.args)
		}
	}
	call("set_extension_enabled", map[string]any{"identity": "basic", "enabled": true})
	call("uninstall_extension", id)
	if got := call("list_extensions", nil)["extensions"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(newDir, "manifest.json")); err != nil {
		t.Fatal("development source after uninstall:", err)
	}
}

func TestMCPExtensionPasswordSettingMasking(t *testing.T) {
	session, d := extensionSessionWithDownloader(t)
	dir := t.TempDir()
	manifest := `{
  "name": "mcp-password-settings-test",
  "title": "MCP password settings test",
  "version": "0.0.1",
  "settings": [
    {"name": "token", "title": "Token", "type": "password", "value": "initial-secret"},
    {"name": "plain", "title": "Plain", "type": "string", "value": "plain-default"}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(name string, args any) map[string]any {
		t.Helper()
		return extensionTool(t, session, name, args)
	}
	id := call("install_extension", map[string]any{"path": dir})
	identity := id["identity"].(string)
	settingValue := func(settings []*download.Setting, name string) any {
		for _, setting := range settings {
			if setting.Name == name {
				return setting.Value
			}
		}
		t.Fatalf("setting %q not found", name)
		return nil
	}
	settingFromDetail := func(detail map[string]any, name string) any {
		for _, raw := range detail["settings"].([]any) {
			setting := raw.(map[string]any)
			if setting["name"] == name {
				return setting["value"]
			}
		}
		t.Fatalf("setting %q not found", name)
		return nil
	}

	withoutValues := call("get_extension", id)
	if got := settingFromDetail(withoutValues, "token"); got != nil {
		t.Fatalf("get_extension default token value = %v, want nil", got)
	}
	if got := settingFromDetail(withoutValues, "plain"); got != nil {
		t.Fatalf("get_extension default plain value = %v, want nil", got)
	}

	withValues := map[string]any{"identity": identity, "includeSettingValues": true}
	mcpDetail := call("get_extension", withValues)
	if got := settingFromDetail(mcpDetail, "token"); got != restmodel.ExtensionPasswordMask {
		t.Fatalf("get_extension token value = %v, want mask", got)
	}
	if got := settingFromDetail(mcpDetail, "plain"); got != "plain-default" {
		t.Fatalf("get_extension plain value = %v, want plain-default", got)
	}
	stored, err := d.GetExtension(identity)
	if err != nil {
		t.Fatal(err)
	}
	if got := settingValue(stored.Settings, "token"); got != "initial-secret" {
		t.Fatalf("stored password value = %v, want initial-secret", got)
	}

	call("update_extension_settings", map[string]any{
		"identity": identity,
		"settings": map[string]any{"token": restmodel.ExtensionPasswordMask, "plain": "updated"},
	})
	stored, err = d.GetExtension(identity)
	if err != nil {
		t.Fatal(err)
	}
	if got := settingValue(stored.Settings, "token"); got != "initial-secret" {
		t.Fatalf("masked update password value = %v, want initial-secret", got)
	}
	if got := settingValue(stored.Settings, "plain"); got != "updated" {
		t.Fatalf("plain value after masked update = %v, want updated", got)
	}

	call("update_extension_settings", map[string]any{
		"identity": identity,
		"settings": map[string]any{"token": "new-secret"},
	})
	stored, err = d.GetExtension(identity)
	if err != nil {
		t.Fatal(err)
	}
	if got := settingValue(stored.Settings, "token"); got != "new-secret" {
		t.Fatalf("updated password value = %v, want new-secret", got)
	}
	mcpDetail = call("get_extension", withValues)
	if got := settingFromDetail(mcpDetail, "token"); got != restmodel.ExtensionPasswordMask {
		t.Fatalf("get_extension token value after update = %v, want mask", got)
	}
	if got := settingFromDetail(mcpDetail, "plain"); got != "updated" {
		t.Fatalf("get_extension plain value after update = %v, want updated", got)
	}
}

func TestMCPExtensionConcurrentReadsAndWrites(t *testing.T) {
	session := extensionSession(t)
	dir, err := filepath.Abs("../download/testdata/extensions/basic")
	if err != nil {
		t.Fatal(err)
	}
	id := extensionTool(t, session, "install_extension", map[string]any{"path": dir})
	t.Run("clients", func(t *testing.T) {
		for _, name := range []string{"list_extensions", "get_extension", "update_extension_settings", "install_extension"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				for i := 0; i < 8; i++ {
					var args any
					switch name {
					case "get_extension":
						args = id
					case "install_extension":
						args = map[string]any{"path": dir}
					case "update_extension_settings":
						args = map[string]any{"identity": id["identity"], "settings": map[string]any{"ua": fmt.Sprint(i)}}
					}
					extensionTool(t, session, name, args)
				}
			})
		}
	})
}

func TestMCPGitExtensionUpdate(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is required for the HTTP Git fixture")
	}
	root, work := t.TempDir(), t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = work
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	bare := filepath.Join(root, "repo.git")
	run("init", "--bare", "-b", "main", bare)
	run("init", "-b", "main")
	server := httptest.NewServer(&cgi.Handler{Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}})
	t.Cleanup(server.Close)
	url := server.URL + "/repo"
	dir := filepath.Join(work, "extension")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	publish := func(version string) {
		t.Helper()
		manifest, err := json.Marshal(map[string]any{"name": "demo", "title": "Demo", "author": "test", "version": version, "repository": map[string]string{"url": url, "directory": "extension"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0600); err != nil {
			t.Fatal(err)
		}
		run("add", "extension")
		run("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-m", version)
		run("push", bare, "main")
	}
	publish("1.0.0")
	session := extensionSession(t)
	id := extensionTool(t, session, "install_extension", map[string]any{"url": url + "#extension"})
	if id["identity"] != "test@demo" {
		t.Fatal(id)
	}
	publish("1.1.0")
	if got := extensionTool(t, session, "check_extension_update", id)["newVersion"]; got != "1.1.0" {
		t.Fatal(got)
	}
	extensionTool(t, session, "update_extension", id)
	info := extensionTool(t, session, "get_extension", id)
	if info["version"] != "1.1.0" || info["devMode"] != false || info["enabled"] != true {
		t.Fatal(info)
	}
	extensionTool(t, session, "uninstall_extension", id)
}
