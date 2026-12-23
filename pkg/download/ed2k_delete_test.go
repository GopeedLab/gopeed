package download

import (
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/internal/protocol/ed2k"
	"github.com/GopeedLab/gopeed/pkg/base"
)

const ed2kDeleteTestLink = "ed2k://|file|ed2k-delete-test.bin|1048576|8867C5E54405FF9452225B66EFEE690A|/"

// newED2KDeleteTestDownloader keeps the ED2K core offline by clearing its
// bootstrap sources, so the test never contacts real servers.
func newED2KDeleteTestDownloader(t *testing.T, storage Storage) *Downloader {
	t.Helper()
	cfg := &DownloaderConfig{
		Storage:       storage,
		StorageDir:    t.TempDir(),
		TempDir:       t.TempDir(),
		FetchManagers: []fetcher.FetcherManager{new(ed2k.FetcherManager)},
	}
	cfg.Init()
	cfg.DownloaderStoreConfig = &base.DownloaderStoreConfig{
		GithubMirror: &base.GithubMirrorConfig{Enabled: false, Mirrors: []base.GithubMirror{}},
		ProtocolConfig: map[string]any{
			"ed2k": map[string]any{
				"serverAddr": "",
				"serverMet":  "",
				"nodesDat":   "",
			},
		},
	}
	d := NewDownloader(cfg)
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func startTestED2KTask(t *testing.T, d *Downloader, dir string) string {
	t.Helper()
	started := make(chan struct{}, 1)
	d.Listener(func(event *Event) {
		if event.Key == EventKeyStart && event.Task != nil && event.Err == nil {
			select {
			case started <- struct{}{}:
			default:
			}
		}
	})
	id, err := d.CreateDirect(&base.Request{URL: ed2kDeleteTestLink}, &base.Options{Path: dir})
	if err != nil {
		t.Fatalf("CreateDirect() error = %v", err)
	}
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("ed2k task did not start")
	}
	return id
}

func TestED2KForceDeleteRunningTask(t *testing.T) {
	d := newED2KDeleteTestDownloader(t, NewMemStorage())
	dir := t.TempDir()
	id := startTestED2KTask(t, d, dir)

	task := d.GetTask(id)
	if task == nil {
		t.Fatal("started task is not listed")
	}
	targetPath := task.Meta.SingleFilepath()
	// Partial download data exists while the task is still running.
	if err := os.WriteFile(targetPath, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write partial download: %v", err)
	}

	if err := d.Delete(&TaskFilter{IDs: []string{id}}, true); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if d.GetTask(id) != nil {
		t.Fatal("force deleted task is still listed")
	}
	if _, err := os.Stat(targetPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("force delete kept the download file: %v", err)
	}
}

// ed2kSaveDeleteFailStorage fails one checkpoint removal, which makes the
// delete roll back after the fetcher was already closed.
type ed2kSaveDeleteFailStorage struct {
	Storage
	fail atomic.Bool
}

func (s *ed2kSaveDeleteFailStorage) Delete(bucket, key string) error {
	if bucket == bucketSave && s.fail.CompareAndSwap(true, false) {
		return errors.New("checkpoint deletion failed")
	}
	return s.Storage.Delete(bucket, key)
}

func TestED2KFailedDeleteDoesNotReportTransferNotFound(t *testing.T) {
	s := &ed2kSaveDeleteFailStorage{Storage: NewMemStorage()}
	d := newED2KDeleteTestDownloader(t, s)
	dir := t.TempDir()
	id := startTestED2KTask(t, d, dir)
	targetPath := d.GetTask(id).Meta.SingleFilepath()
	if err := os.WriteFile(targetPath, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write partial download: %v", err)
	}

	s.fail.Store(true)
	err := d.Delete(&TaskFilter{IDs: []string{id}}, true)
	if err == nil {
		t.Fatal("expected the checkpoint deletion to fail the delete")
	}
	// Rollback pauses the closed fetcher; a removed transfer must stay a no-op.
	if strings.Contains(err.Error(), "transfer not found") {
		t.Fatalf("Delete() surfaced a closed-transfer pause error: %v", err)
	}
	if !strings.Contains(err.Error(), "checkpoint deletion failed") {
		t.Fatalf("Delete() error = %v, want the storage failure", err)
	}
	if d.GetTask(id) == nil {
		t.Fatal("failed delete did not restore the task")
	}
	if _, err := os.Stat(targetPath); err != nil {
		t.Fatalf("failed delete removed the download file: %v", err)
	}

	// The restored task can be force deleted again on the same closed fetcher.
	if err := d.Delete(&TaskFilter{IDs: []string{id}}, true); err != nil {
		t.Fatalf("retried Delete() error = %v", err)
	}
	if d.GetTask(id) != nil {
		t.Fatal("retried delete left the task listed")
	}
	if _, err := os.Stat(targetPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("retried force delete kept the download file: %v", err)
	}
}
