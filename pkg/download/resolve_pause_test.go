package download

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

// closeAbortsResolveManager builds fetchers whose first Resolve waits until the
// fetcher is closed, like a magnet link without peers waiting for metadata.
type closeAbortsResolveManager struct {
	*generationTestManager
	mu    sync.Mutex
	built int
}

func (m *closeAbortsResolveManager) Build() fetcher.Fetcher {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.built++
	f := &closeAbortsResolveFetcher{
		generationTestFetcher: m.generationTestManager.Build().(*generationTestFetcher),
		closed:                make(chan struct{}),
		block:                 m.built == 1,
	}
	return f
}

func (m *closeAbortsResolveManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, _ any) fetcher.Fetcher {
		f := m.Build().(*closeAbortsResolveFetcher)
		f.meta = meta
		return f
	}
}

type closeAbortsResolveFetcher struct {
	*generationTestFetcher
	closed    chan struct{}
	closeOnce sync.Once
	block     bool
}

func (f *closeAbortsResolveFetcher) Resolve(req *base.Request) error {
	if f.block {
		f.manager.resolveOnce.Do(func() { close(f.manager.resolveStarted) })
		<-f.closed
		return errors.New("fetcher closed during resolve")
	}
	return f.generationTestFetcher.Resolve(req)
}

func (f *closeAbortsResolveFetcher) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func TestPauseDuringResolveDoesNotBlock(t *testing.T) {
	m := &closeAbortsResolveManager{generationTestManager: &generationTestManager{resolveStarted: make(chan struct{})}}
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage(), StorageDir: t.TempDir(), TempDir: t.TempDir(), FetchManagers: []fetcher.FetcherManager{m}})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	id, err := d.CreateDirect(&base.Request{URL: "generation://pause"}, &base.Options{Path: t.TempDir(), Name: "pause.bin"})
	if err != nil {
		t.Fatal(err)
	}
	waitDeleteTest(t, m.resolveStarted)

	paused := make(chan error, 1)
	go func() { paused <- d.Pause(&TaskFilter{IDs: []string{id}}) }()
	select {
	case err := <-paused:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Pause blocked while Resolve was waiting")
	}
	if task := d.GetTask(id); task.Status != base.DownloadStatusPause {
		t.Fatalf("status = %s, want pause", task.Status)
	}

	// The aborted fetcher is replaced, so the task can be resumed.
	if err := d.Continue(&TaskFilter{IDs: []string{id}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for m.starts.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.starts.Load() == 0 {
		t.Fatal("task did not start after resume")
	}
}
