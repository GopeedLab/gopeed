package api

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/download"
	restmodel "github.com/GopeedLab/gopeed/pkg/rest/model"
)

type apiFinishTestManager struct {
	withFinisher bool
	finishes     atomic.Int32
	mu           sync.Mutex
	fetchers     []*apiFinishBaseFetcher
}

func (m *apiFinishTestManager) Name() string { return "api-finish" }
func (m *apiFinishTestManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{{Type: fetcher.FilterTypeUrl, Pattern: "api-finish"}}
}
func (m *apiFinishTestManager) Build() fetcher.Fetcher {
	base := &apiFinishBaseFetcher{manager: m, meta: &fetcher.FetcherMeta{}}
	m.mu.Lock()
	m.fetchers = append(m.fetchers, base)
	m.mu.Unlock()
	if m.withFinisher {
		return &apiFinishFetcher{apiFinishBaseFetcher: base}
	}
	return base
}
func (m *apiFinishTestManager) ParseName(string) string            { return "api-finish.bin" }
func (m *apiFinishTestManager) AutoRename() bool                   { return false }
func (m *apiFinishTestManager) DefaultConfig() any                 { return map[string]any{} }
func (m *apiFinishTestManager) Store(fetcher.Fetcher) (any, error) { return nil, nil }
func (m *apiFinishTestManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, _ any) fetcher.Fetcher {
		return &apiFinishBaseFetcher{manager: m, meta: meta}
	}
}
func (m *apiFinishTestManager) Close() error {
	m.mu.Lock()
	fetchers := append([]*apiFinishBaseFetcher(nil), m.fetchers...)
	m.mu.Unlock()
	for _, f := range fetchers {
		_ = f.Close()
	}
	return nil
}

type apiFinishBaseFetcher struct {
	manager    *apiFinishTestManager
	meta       *fetcher.FetcherMeta
	done       chan error
	uploadDone chan struct{}
	closeOnce  sync.Once
}

func (f *apiFinishBaseFetcher) Setup(*controller.Controller) {
	if f.done == nil {
		f.done = make(chan error, 1)
	}
	if f.uploadDone == nil {
		f.uploadDone = make(chan struct{})
	}
}
func (f *apiFinishBaseFetcher) Resolve(req *base.Request) error {
	f.meta.Req = req
	f.meta.Res = &base.Resource{Size: 1, Files: []*base.FileInfo{{Name: "api-finish.bin", Size: 1}}}
	return nil
}
func (f *apiFinishBaseFetcher) Start() error {
	select {
	case f.done <- nil:
	default:
	}
	return nil
}
func (f *apiFinishBaseFetcher) Patch(req *base.Request, opts *base.Options) error {
	if req != nil && req.URL != "" {
		f.meta.Req.URL = req.URL
	}
	if opts != nil {
		f.meta.Opts = opts
	}
	return nil
}
func (f *apiFinishBaseFetcher) Pause() error { return nil }
func (f *apiFinishBaseFetcher) Close() error {
	f.stopUploading()
	return nil
}
func (f *apiFinishBaseFetcher) stopUploading() {
	f.closeOnce.Do(func() { close(f.uploadDone) })
}
func (f *apiFinishBaseFetcher) Upload() error        { return nil }
func (f *apiFinishBaseFetcher) UploadedBytes() int64 { return 16 }
func (f *apiFinishBaseFetcher) WaitUpload() error {
	<-f.uploadDone
	return nil
}
func (f *apiFinishBaseFetcher) Stats() *fetcher.Stats      { return nil }
func (f *apiFinishBaseFetcher) Meta() *fetcher.FetcherMeta { return f.meta }
func (f *apiFinishBaseFetcher) Progress() fetcher.Progress { return fetcher.Progress{1} }
func (f *apiFinishBaseFetcher) Wait() error                { return <-f.done }

type apiFinishFetcher struct {
	*apiFinishBaseFetcher
}

func (f *apiFinishFetcher) Finish() error {
	f.manager.finishes.Add(1)
	f.stopUploading()
	return nil
}

func newAPIFinishService(t *testing.T, manager *apiFinishTestManager) (*download.Downloader, *Service) {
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

func createAPIFinishTask(t *testing.T, d *download.Downloader) string {
	t.Helper()
	id, err := d.CreateDirect(&base.Request{URL: "api-finish://task"}, &base.Options{
		Path: t.TempDir(),
		Name: "api-finish.bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		status, err := d.RuntimeStatus(id)
		if err == nil && status.Status == base.DownloadStatusDone {
			return id
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("task did not become done")
	return ""
}

func decodeAPIResult(t *testing.T, raw []byte) restmodel.Result[json.RawMessage] {
	t.Helper()
	var result restmodel.Result[json.RawMessage]
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestFinishTaskEndpoint(t *testing.T) {
	t.Run("finished uploader task", func(t *testing.T) {
		manager := &apiFinishTestManager{withFinisher: true}
		d, service := newAPIFinishService(t, manager)
		id := createAPIFinishTask(t, d)
		if status, err := d.RuntimeStatus(id); err != nil || !status.Uploading || status.Status != base.DownloadStatusDone {
			t.Fatalf("task before finish = %+v, error=%v", status, err)
		}

		status, raw := service.JSON(http.MethodPut, "/api/v1/tasks/"+id+"/finish", nil, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("PUT finish status = %d, want 200", status)
		}
		if result := decodeAPIResult(t, raw); result.Code != restmodel.CodeOk {
			t.Fatalf("PUT finish response = %s", raw)
		}
		if got := manager.finishes.Load(); got != 1 {
			t.Fatalf("fetcher Finish calls = %d, want 1", got)
		}
		if runtime, err := d.RuntimeStatus(id); err != nil || runtime.Uploading || runtime.Status != base.DownloadStatusDone {
			t.Fatalf("task after finish = %+v, error=%v", runtime, err)
		}

		status, raw = service.JSON(http.MethodPut, "/api/v1/tasks/"+id+"/finish", nil, nil, nil)
		if result := decodeAPIResult(t, raw); status != http.StatusOK || result.Code != restmodel.CodeOk {
			t.Fatalf("repeated PUT finish = %d %s", status, raw)
		}
		if got := manager.finishes.Load(); got != 2 {
			t.Fatalf("repeated fetcher Finish calls = %d, want 2", got)
		}
	})

	t.Run("unsupported protocol", func(t *testing.T) {
		manager := &apiFinishTestManager{withFinisher: false}
		d, service := newAPIFinishService(t, manager)
		id := createAPIFinishTask(t, d)

		status, raw := service.JSON(http.MethodPut, "/api/v1/tasks/"+id+"/finish", nil, nil, nil)
		result := decodeAPIResult(t, raw)
		if status != http.StatusOK || result.Code != restmodel.CodeError {
			t.Fatalf("PUT finish unsupported = %d %s", status, raw)
		}
		if runtime, err := d.RuntimeStatus(id); err != nil || !runtime.Uploading || runtime.Status != base.DownloadStatusDone {
			t.Fatalf("unsupported finish changed task: %+v, error=%v", runtime, err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		manager := &apiFinishTestManager{withFinisher: true}
		_, service := newAPIFinishService(t, manager)
		status, raw := service.JSON(http.MethodPut, "/api/v1/tasks/missing/finish", nil, nil, nil)
		result := decodeAPIResult(t, raw)
		if status != http.StatusOK || result.Code != restmodel.CodeTaskNotFound {
			t.Fatalf("PUT finish missing = %d %s", status, raw)
		}
	})
}
