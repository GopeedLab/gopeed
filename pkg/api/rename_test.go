package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	restmodel "github.com/GopeedLab/gopeed/pkg/rest/model"
)

type renameAPIManager struct {
	protocol  string
	holdOpen  bool
	startErr  error
	uploading bool
}

func (m *renameAPIManager) Name() string {
	if m.protocol != "" {
		return m.protocol
	}
	return "rename-api"
}
func (m *renameAPIManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{{Type: fetcher.FilterTypeUrl, Pattern: "rename-api"}}
}
func (m *renameAPIManager) Build() fetcher.Fetcher {
	f := &renameAPIFetcher{manager: m, meta: &fetcher.FetcherMeta{}}
	if m.uploading {
		return &renameAPIUploadFetcher{renameAPIFetcher: f}
	}
	return f
}
func (m *renameAPIManager) ParseName(string) string            { return "rename-api.bin" }
func (m *renameAPIManager) AutoRename() bool                   { return false }
func (m *renameAPIManager) DefaultConfig() any                 { return map[string]any{} }
func (m *renameAPIManager) Store(fetcher.Fetcher) (any, error) { return nil, nil }
func (m *renameAPIManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, _ any) fetcher.Fetcher {
		f := &renameAPIFetcher{manager: m, meta: meta}
		if m.uploading {
			return &renameAPIUploadFetcher{renameAPIFetcher: f}
		}
		return f
	}
}
func (m *renameAPIManager) Close() error { return nil }

type renameAPIFetcher struct {
	manager *renameAPIManager
	meta    *fetcher.FetcherMeta
	done    chan error
}

func (f *renameAPIFetcher) Setup(*controller.Controller) {
	if f.done == nil {
		f.done = make(chan error, 2)
	}
}
func (f *renameAPIFetcher) Resolve(req *base.Request) error {
	f.meta.Req = req
	f.meta.Res = &base.Resource{Size: 1, Files: []*base.FileInfo{{Name: "rename-api.bin", Size: 1}}}
	return nil
}
func (f *renameAPIFetcher) Start() error {
	if f.manager.startErr != nil {
		return f.manager.startErr
	}
	if !f.manager.holdOpen {
		f.done <- nil
	}
	return nil
}
func (f *renameAPIFetcher) Patch(req *base.Request, opts *base.Options) error { return nil }
func (f *renameAPIFetcher) Pause() error                                      { return nil }
func (f *renameAPIFetcher) Close() error                                      { return nil }
func (f *renameAPIFetcher) Stats() *fetcher.Stats                             { return nil }
func (f *renameAPIFetcher) Meta() *fetcher.FetcherMeta                        { return f.meta }
func (f *renameAPIFetcher) Progress() fetcher.Progress                        { return fetcher.Progress{1} }
func (f *renameAPIFetcher) Wait() error                                       { return <-f.done }

type renameAPIUploadFetcher struct {
	*renameAPIFetcher
	uploadDone chan struct{}
	once       sync.Once
}

func (f *renameAPIUploadFetcher) Setup(c *controller.Controller) {
	f.renameAPIFetcher.Setup(c)
	if f.uploadDone == nil {
		f.uploadDone = make(chan struct{})
	}
}
func (f *renameAPIUploadFetcher) Close() error {
	f.once.Do(func() {
		if f.uploadDone != nil {
			close(f.uploadDone)
		}
	})
	return nil
}
func (f *renameAPIUploadFetcher) Upload() error        { return nil }
func (f *renameAPIUploadFetcher) UploadedBytes() int64 { return 1 }
func (f *renameAPIUploadFetcher) WaitUpload() error {
	<-f.uploadDone
	return nil
}

func newRenameAPIService(t *testing.T, manager *renameAPIManager) (*download.Downloader, *Service) {
	t.Helper()
	d := download.NewDownloader(&download.DownloaderConfig{
		StorageDir:      t.TempDir(),
		TempDir:         t.TempDir(),
		RefreshInterval: 10,
		FetchManagers:   []fetcher.FetcherManager{manager},
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	service, err := NewService(d)
	if err != nil {
		t.Fatal(err)
	}
	return d, service
}

func renameAPICall(service *Service, id, name string) (restmodel.Result[json.RawMessage], string) {
	body := []byte(`{"name":"` + name + `"}`)
	_, raw := service.JSON(http.MethodPost, "/api/v1/tasks/"+id+"/rename", nil, body, nil)
	var result restmodel.Result[json.RawMessage]
	_ = json.Unmarshal(raw, &result)
	return result, result.Msg
}

func waitRenameAPIStatus(t *testing.T, d *download.Downloader, id string, want base.Status) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		status, err := d.RuntimeStatus(id)
		if err == nil && status.Status == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %s did not reach status %s", id, want)
}

func TestRenameTaskAPIRejectsNonCompletedBTAndUploadingTasks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "rename-api.bin")
	if err := os.WriteFile(file, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("running and paused", func(t *testing.T) {
		manager := &renameAPIManager{holdOpen: true}
		d, service := newRenameAPIService(t, manager)
		id, err := d.CreateDirect(&base.Request{URL: "rename-api://task"}, &base.Options{Path: dir, Name: "rename-api.bin"})
		if err != nil {
			t.Fatal(err)
		}
		waitRenameAPIStatus(t, d, id, base.DownloadStatusRunning)
		if result, msg := renameAPICall(service, id, "renamed.bin"); result.Code != restmodel.CodeError || !strings.Contains(msg, "completed tasks") {
			t.Fatalf("running rename = code %d msg %q, want completed-task rejection", result.Code, msg)
		}
		if err := d.Pause(&download.TaskFilter{IDs: []string{id}}); err != nil {
			t.Fatal(err)
		}
		if result, msg := renameAPICall(service, id, "renamed.bin"); result.Code != restmodel.CodeError || !strings.Contains(msg, "completed tasks") {
			t.Fatalf("paused rename = code %d msg %q, want completed-task rejection", result.Code, msg)
		}
	})

	t.Run("failed", func(t *testing.T) {
		manager := &renameAPIManager{startErr: errors.New("download failed")}
		d, service := newRenameAPIService(t, manager)
		id, err := d.CreateDirect(&base.Request{URL: "rename-api://task"}, &base.Options{Path: dir, Name: "rename-api.bin"})
		if err != nil {
			t.Fatal(err)
		}
		waitRenameAPIStatus(t, d, id, base.DownloadStatusError)
		if result, msg := renameAPICall(service, id, "renamed.bin"); result.Code != restmodel.CodeError || !strings.Contains(msg, "completed tasks") {
			t.Fatalf("failed rename = code %d msg %q, want completed-task rejection", result.Code, msg)
		}
	})

	t.Run("single-file bt", func(t *testing.T) {
		manager := &renameAPIManager{protocol: "bt"}
		d, service := newRenameAPIService(t, manager)
		id, err := d.CreateDirect(&base.Request{URL: "rename-api://task"}, &base.Options{Path: dir, Name: "rename-api.bin"})
		if err != nil {
			t.Fatal(err)
		}
		waitRenameAPIStatus(t, d, id, base.DownloadStatusDone)
		if result, msg := renameAPICall(service, id, "renamed.bin"); result.Code != restmodel.CodeError || !strings.Contains(msg, "bt task") {
			t.Fatalf("bt rename = code %d msg %q, want bt rejection", result.Code, msg)
		}
	})

	t.Run("uploading", func(t *testing.T) {
		manager := &renameAPIManager{uploading: true}
		d, service := newRenameAPIService(t, manager)
		id, err := d.CreateDirect(&base.Request{URL: "rename-api://task"}, &base.Options{Path: dir, Name: "rename-api.bin"})
		if err != nil {
			t.Fatal(err)
		}
		waitRenameAPIStatus(t, d, id, base.DownloadStatusDone)
		if result, msg := renameAPICall(service, id, "renamed.bin"); result.Code != restmodel.CodeError || !strings.Contains(msg, "uploading") {
			t.Fatalf("uploading rename = code %d msg %q, want uploading rejection", result.Code, msg)
		}
	})
}
