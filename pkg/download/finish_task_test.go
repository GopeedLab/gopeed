package download

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

type finishTestData struct {
	Marker string
}

type finishTestManager struct {
	mu            sync.Mutex
	name          string
	finishErr     error
	uploadedBytes int64
	finishes      atomic.Int32
	pauses        atomic.Int32
	uploads       atomic.Int32
	restores      atomic.Int32
	finishStarted chan struct{}
	finishRelease <-chan struct{}
	finishOnce    sync.Once
}

func (m *finishTestManager) protocol() string {
	if m.name != "" {
		return m.name
	}
	return "finish"
}

func (m *finishTestManager) Name() string { return m.protocol() }

func (m *finishTestManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{{Type: fetcher.FilterTypeUrl, Pattern: m.protocol()}}
}

func (m *finishTestManager) Build() fetcher.Fetcher {
	return &finishTestFetcher{
		manager: m,
		meta:    &fetcher.FetcherMeta{},
		data:    &finishTestData{},
	}
}

func (m *finishTestManager) ParseName(string) string { return "finish.bin" }
func (m *finishTestManager) AutoRename() bool        { return false }
func (m *finishTestManager) DefaultConfig() any      { return map[string]any{} }
func (m *finishTestManager) Store(f fetcher.Fetcher) (any, error) {
	fetcher := f.(*finishTestFetcher)
	m.mu.Lock()
	defer m.mu.Unlock()
	snapshot := *fetcher.data
	return &snapshot, nil
}
func (m *finishTestManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return &finishTestData{}, func(meta *fetcher.FetcherMeta, value any) fetcher.Fetcher {
		m.restores.Add(1)
		return &finishTestFetcher{
			manager: m,
			meta:    meta,
			data:    value.(*finishTestData),
		}
	}
}
func (m *finishTestManager) Close() error { return nil }

func (m *finishTestManager) finishedWithError() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.finishErr
}

func (m *finishTestManager) uploaded() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.uploadedBytes
}

type finishTestFetcher struct {
	manager    *finishTestManager
	meta       *fetcher.FetcherMeta
	data       *finishTestData
	done       chan error
	uploadDone chan struct{}
	closeOnce  sync.Once
}

func (f *finishTestFetcher) Setup(*controller.Controller) {
	if f.done == nil {
		f.done = make(chan error, 1)
	}
	if f.uploadDone == nil {
		f.uploadDone = make(chan struct{})
	}
}

func (f *finishTestFetcher) Resolve(req *base.Request) error {
	f.meta.Req = req
	f.meta.Res = &base.Resource{
		Size:  1,
		Files: []*base.FileInfo{{Name: "finish.bin", Size: 1}},
	}
	return nil
}

func (f *finishTestFetcher) Start() error {
	select {
	case f.done <- nil:
	default:
	}
	return nil
}

func (f *finishTestFetcher) Patch(req *base.Request, opts *base.Options) error {
	if req != nil && req.URL != "" {
		f.meta.Req.URL = req.URL
	}
	if opts != nil {
		f.meta.Opts = opts
	}
	return nil
}

func (f *finishTestFetcher) Pause() error {
	f.manager.pauses.Add(1)
	return nil
}

func (f *finishTestFetcher) Close() error {
	f.stopUploading()
	return nil
}

func (f *finishTestFetcher) Finish() error {
	f.manager.finishes.Add(1)
	if err := f.manager.finishedWithError(); err != nil {
		return err
	}
	f.stopUploading()
	if f.manager.finishStarted != nil {
		f.manager.finishOnce.Do(func() { close(f.manager.finishStarted) })
	}
	if f.manager.finishRelease != nil {
		<-f.manager.finishRelease
	}
	return nil
}

func (f *finishTestFetcher) stopUploading() {
	f.closeOnce.Do(func() { close(f.uploadDone) })
}

func (f *finishTestFetcher) Upload() error {
	f.manager.uploads.Add(1)
	return nil
}

func (f *finishTestFetcher) UploadedBytes() int64 {
	return f.manager.uploaded()
}

func (f *finishTestFetcher) WaitUpload() error {
	<-f.uploadDone
	return nil
}

func (f *finishTestFetcher) Stats() *fetcher.Stats      { return nil }
func (f *finishTestFetcher) Meta() *fetcher.FetcherMeta { return f.meta }
func (f *finishTestFetcher) Progress() fetcher.Progress { return fetcher.Progress{1} }
func (f *finishTestFetcher) Wait() error                { return <-f.done }

func newFinishTestDownloader(t *testing.T, storage Storage, manager fetcher.FetcherManager) *Downloader {
	t.Helper()
	if storage == nil {
		storage = NewMemStorage()
	}
	d := NewDownloader(&DownloaderConfig{
		Storage:         storage,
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
	return d
}

func createFinishTestTask(t *testing.T, d *Downloader, scheme string) string {
	t.Helper()
	id, err := d.CreateDirect(&base.Request{URL: scheme + "://task"}, &base.Options{
		Path: t.TempDir(),
		Name: "finish.bin",
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func waitFinishTaskUploaded(t *testing.T, d *Downloader, id string, want int64) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		task := d.GetTask(id)
		if task != nil {
			task.statusLock.Lock()
			uploaded := task.Progress != nil && task.Progress.Uploaded == want
			task.statusLock.Unlock()
			if uploaded {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %s did not record uploaded bytes %d", id, want)
}

func storedTaskRecord(t *testing.T, d *Downloader, id string) *Task {
	t.Helper()
	var stored Task
	exists, err := d.storage.Get(bucketTask, id, &stored)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatalf("task %s record not found", id)
	}
	return &stored
}

func TestFinishTaskStopsUploadingAndPersistsState(t *testing.T) {
	manager := &finishTestManager{uploadedBytes: 4096}
	d := newFinishTestDownloader(t, nil, manager)
	id := createFinishTestTask(t, d, "finish")
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)
	waitFinishTaskUploaded(t, d, id, 4096)

	task := d.GetTask(id)
	if !task.Uploading {
		t.Fatal("completed uploader task should still be seeding before FinishTask")
	}
	if err := d.FinishTask(id); err != nil {
		t.Fatalf("FinishTask() error = %v", err)
	}
	if got := manager.finishes.Load(); got != 1 {
		t.Fatalf("fetcher Finish calls = %d, want 1", got)
	}

	task.lock.Lock()
	status := task.Status
	uploading := task.Uploading
	uploaded := task.Progress.Uploaded
	task.lock.Unlock()
	if status != base.DownloadStatusDone || uploading {
		t.Fatalf("task after FinishTask = status %s, uploading %t; want done, false", status, uploading)
	}
	if uploaded != 4096 {
		t.Fatalf("uploaded bytes after FinishTask = %d, want 4096", uploaded)
	}

	stored := storedTaskRecord(t, d, id)
	if stored.Status != base.DownloadStatusDone || stored.Uploading || stored.Progress.Uploaded != 4096 {
		t.Fatalf("persisted task after FinishTask = status %s, uploading %t, uploaded %d", stored.Status, stored.Uploading, stored.Progress.Uploaded)
	}

	if err := d.FinishTask(id); err != nil {
		t.Fatalf("repeated FinishTask() error = %v", err)
	}
	if got := manager.finishes.Load(); got != 2 {
		t.Fatalf("repeated fetcher Finish calls = %d, want 2", got)
	}
	if stored := storedTaskRecord(t, d, id); stored.Uploading || stored.Status != base.DownloadStatusDone {
		t.Fatalf("repeated FinishTask changed persisted state: %+v", stored)
	}
}

func TestFinishTaskSucceedsAfterSeedingAlreadyEnded(t *testing.T) {
	manager := &finishTestManager{uploadedBytes: 512}
	d := newFinishTestDownloader(t, nil, manager)
	id := createFinishTestTask(t, d, "finish")
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)

	task := d.GetTask(id)
	fetcher := task.fetcher.(*finishTestFetcher)
	fetcher.stopUploading()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		task.statusLock.Lock()
		uploading := task.Uploading
		task.statusLock.Unlock()
		if !uploading {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	if err := d.FinishTask(id); err != nil {
		t.Fatalf("FinishTask() after seeding ended error = %v", err)
	}
	if got := manager.finishes.Load(); got != 1 {
		t.Fatalf("fetcher Finish calls = %d, want 1", got)
	}
	if stored := storedTaskRecord(t, d, id); stored.Uploading || stored.Status != base.DownloadStatusDone {
		t.Fatalf("persisted task after FinishTask = %+v, want done without uploading", stored)
	}
}

func TestFinishTaskSerializesWithWaitUploadCallback(t *testing.T) {
	release := make(chan struct{})
	manager := &finishTestManager{
		uploadedBytes: 256,
		finishStarted: make(chan struct{}),
		finishRelease: release,
	}
	d := newFinishTestDownloader(t, nil, manager)
	id := createFinishTestTask(t, d, "finish")
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)
	waitFinishTaskUploaded(t, d, id, 256)

	result := make(chan error, 1)
	go func() { result <- d.FinishTask(id) }()
	select {
	case <-manager.finishStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("FinishTask did not reach fetcher Finish")
	}
	// The upload waiter is unblocked here and must wait for FinishTask's task
	// lock instead of racing its Uploading=false snapshot.
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("FinishTask() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FinishTask did not finish")
	}
	time.Sleep(50 * time.Millisecond)

	task := d.GetTask(id)
	task.lock.Lock()
	status := task.Status
	uploading := task.Uploading
	task.lock.Unlock()
	if status != base.DownloadStatusDone || uploading {
		t.Fatalf("task after concurrent wait callback = status %s, uploading %t", status, uploading)
	}
	if stored := storedTaskRecord(t, d, id); stored.Uploading || stored.Status != base.DownloadStatusDone {
		t.Fatalf("persisted task after concurrent wait callback = %+v", stored)
	}
}

func TestFinishTaskFailureDoesNotMutateState(t *testing.T) {
	manager := &finishTestManager{
		uploadedBytes: 128,
		finishErr:     errors.New("finish failed"),
	}
	d := newFinishTestDownloader(t, nil, manager)
	id := createFinishTestTask(t, d, "finish")
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)
	waitFinishTaskUploaded(t, d, id, 128)

	task := d.GetTask(id)
	t.Cleanup(func() {
		task.fetcher.(*finishTestFetcher).stopUploading()
	})
	if err := d.FinishTask(id); err == nil {
		t.Fatal("FinishTask() error = nil, want underlying failure")
	}
	if got := manager.finishes.Load(); got != 1 {
		t.Fatalf("fetcher Finish calls = %d, want 1", got)
	}
	task.lock.Lock()
	status := task.Status
	uploading := task.Uploading
	task.lock.Unlock()
	if status != base.DownloadStatusDone || !uploading {
		t.Fatalf("task after failed FinishTask = status %s, uploading %t; want done, true", status, uploading)
	}
	if stored := storedTaskRecord(t, d, id); !stored.Uploading || stored.Status != base.DownloadStatusDone {
		t.Fatalf("persisted task after failed FinishTask = %+v, want uploading preserved", stored)
	}
}

func TestFinishTaskRejectsUnsupportedTasks(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		manager := &finishTestManager{}
		d := newFinishTestDownloader(t, nil, manager)
		if err := d.FinishTask("missing"); !errors.Is(err, ErrTaskNotFound) {
			t.Fatalf("FinishTask(missing) error = %v, want ErrTaskNotFound", err)
		}
	})

	t.Run("not done", func(t *testing.T) {
		manager := &finishTestManager{}
		d := newFinishTestDownloader(t, nil, manager)
		cfg, err := d.GetConfig()
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxRunning = 0
		if err := d.PutConfig(cfg); err != nil {
			t.Fatal(err)
		}
		id := createFinishTestTask(t, d, "finish")
		if got := d.taskStatus(d.GetTask(id)); got != base.DownloadStatusWait {
			t.Fatalf("queued task status = %s, want wait", got)
		}
		if err := d.FinishTask(id); !errors.Is(err, ErrUnsupportedOperation) {
			t.Fatalf("FinishTask(queued) error = %v, want unsupported operation", err)
		}
		if got := manager.finishes.Load(); got != 0 {
			t.Fatalf("fetcher Finish calls = %d, want 0", got)
		}
	})

	t.Run("protocol without finisher", func(t *testing.T) {
		manager := &generationTestManager{}
		d := newFinishTestDownloader(t, nil, manager)
		id := createFinishTestTask(t, d, "generation")
		waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)
		if err := d.FinishTask(id); !errors.Is(err, ErrUnsupportedOperation) {
			t.Fatalf("FinishTask(non-finisher) error = %v, want unsupported operation", err)
		}
	})
}

func TestFinishTaskLeavesPauseBehaviorUnchanged(t *testing.T) {
	manager := &finishTestManager{uploadedBytes: 64}
	d := newFinishTestDownloader(t, nil, manager)
	id := createFinishTestTask(t, d, "finish")
	waitForTaskStatus(t, d, id, base.DownloadStatusDone, 3*time.Second)
	waitFinishTaskUploaded(t, d, id, 64)

	task := d.GetTask(id)
	t.Cleanup(func() {
		task.fetcher.(*finishTestFetcher).stopUploading()
	})
	if err := d.Pause(&TaskFilter{IDs: []string{id}}); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("Pause(done task) error = %v, want ErrTaskNotFound", err)
	}
	if err := d.Pause(nil); err != nil {
		t.Fatalf("Pause(nil) error = %v", err)
	}
	task.lock.Lock()
	status := task.Status
	uploading := task.Uploading
	task.lock.Unlock()
	if status != base.DownloadStatusDone || !uploading {
		t.Fatalf("pause changed done seeding task: status %s, uploading %t", status, uploading)
	}
	if got := manager.finishes.Load(); got != 0 {
		t.Fatalf("pause called fetcher Finish %d times, want 0", got)
	}
}

func TestFinishTaskPersistsUploadingFalseAcrossRestart(t *testing.T) {
	storageDir := t.TempDir()
	first := &finishTestManager{uploadedBytes: 2048}
	d1 := newFinishTestDownloader(t, NewBoltStorage(storageDir), first)
	id := createFinishTestTask(t, d1, "finish")
	waitForTaskStatus(t, d1, id, base.DownloadStatusDone, 3*time.Second)
	waitFinishTaskUploaded(t, d1, id, 2048)
	if err := d1.FinishTask(id); err != nil {
		t.Fatalf("FinishTask() error = %v", err)
	}
	if err := d1.Close(); err != nil {
		t.Fatal(err)
	}

	second := &finishTestManager{uploadedBytes: 2048}
	d2 := newFinishTestDownloader(t, NewBoltStorage(storageDir), second)
	time.Sleep(100 * time.Millisecond)
	task := d2.GetTask(id)
	if task == nil {
		t.Fatal("finished task missing after restart")
	}
	task.statusLock.Lock()
	status := task.Status
	uploading := task.Uploading
	uploaded := task.Progress.Uploaded
	task.statusLock.Unlock()
	if status != base.DownloadStatusDone || uploading || uploaded != 2048 {
		t.Fatalf("restarted task = status %s, uploading %t, uploaded %d; want done, false, 2048", status, uploading, uploaded)
	}
	if restored, uploads := second.restores.Load(), second.uploads.Load(); restored != 0 || uploads != 0 {
		t.Fatalf("restart resumed seeding: restores=%d uploads=%d", restored, uploads)
	}
	if err := d2.FinishTask(id); err != nil {
		t.Fatalf("FinishTask() on already finished restarted task error = %v", err)
	}
	if got := second.finishes.Load(); got != 1 {
		t.Fatalf("restarted fetcher Finish calls = %d, want 1", got)
	}
	if stored := storedTaskRecord(t, d2, id); stored.Uploading || stored.Status != base.DownloadStatusDone {
		t.Fatalf("restarted persisted task after FinishTask = %+v", stored)
	}
}

func TestRestoredUploadCompletionPersists(t *testing.T) {
	dir := t.TempDir()
	first := newFinishTestDownloader(t, NewBoltStorage(dir), &finishTestManager{})
	id := createFinishTestTask(t, first, "finish")
	waitForTaskStatus(t, first, id, base.DownloadStatusDone, 3*time.Second)
	deadline := time.Now().Add(3 * time.Second)
	for record := storedTaskRecord(t, first, id); record.Status != base.DownloadStatusDone || !record.Uploading; record = storedTaskRecord(t, first, id) {
		if time.Now().After(deadline) {
			t.Fatal("seeding task not persisted")
		}
		time.Sleep(5 * time.Millisecond)
	}
	original := first.GetTask(id).fetcher.(*finishTestFetcher)
	defer original.stopUploading()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	manager := &finishTestManager{}
	second := newFinishTestDownloader(t, NewBoltStorage(dir), manager)
	deadline = time.Now().Add(3 * time.Second)
	for manager.uploads.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("upload not restored")
		}
		time.Sleep(5 * time.Millisecond)
	}
	second.GetTask(id).fetcher.(*finishTestFetcher).stopUploading()
	for storedTaskRecord(t, second, id).Uploading {
		if time.Now().After(deadline) {
			t.Fatal("upload completion not persisted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
