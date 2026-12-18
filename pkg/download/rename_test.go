package download

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

type renameTestManager struct {
	*generationTestManager
	protocolName string
	res          *base.Resource
}

func newRenameTestManager(res *base.Resource) *renameTestManager {
	return &renameTestManager{generationTestManager: &generationTestManager{}, res: res}
}

func (m *renameTestManager) Name() string {
	if m.protocolName != "" {
		return m.protocolName
	}
	return "generation"
}

func (m *renameTestManager) Build() fetcher.Fetcher {
	return &renameTestFetcher{
		generationTestFetcher: &generationTestFetcher{manager: m.generationTestManager, meta: &fetcher.FetcherMeta{}},
		res:                   m.res,
	}
}

func (m *renameTestManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, _ any) fetcher.Fetcher {
		return &renameTestFetcher{
			generationTestFetcher: &generationTestFetcher{manager: m.generationTestManager, meta: meta},
			res:                   m.res,
		}
	}
}

type renameTestFetcher struct {
	*generationTestFetcher
	res *base.Resource
}

func (f *renameTestFetcher) Resolve(req *base.Request) error {
	if err := f.generationTestFetcher.Resolve(req); err != nil {
		return err
	}
	if f.res != nil {
		f.meta.Res = util.DeepClone(f.res)
	}
	return nil
}

type renameFailStorage struct {
	Storage
	failPut atomic.Bool
}

func (s *renameFailStorage) Put(bucket, key string, value any) error {
	if bucket == bucketTask && s.failPut.Swap(false) {
		return errors.New("persist rename failed")
	}
	return s.Storage.Put(bucket, key, value)
}

func newRenameDownloader(t *testing.T, storage Storage, fm fetcher.FetcherManager) *Downloader {
	t.Helper()
	if storage == nil {
		storage = NewMemStorage()
	}
	d := NewDownloader(&DownloaderConfig{
		Storage:       storage,
		StorageDir:    t.TempDir(),
		TempDir:       t.TempDir(),
		FetchManagers: []fetcher.FetcherManager{fm},
	})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.Close()
	})
	d.cfg.MaxRunning = 1
	return d
}

func createDoneRenameTask(t *testing.T, d *Downloader, opts *base.Options) string {
	t.Helper()
	doneIDs := make(chan string, 1)
	d.Listener(func(event *Event) {
		if event.Key == EventKeyDone && event.Task != nil {
			select {
			case doneIDs <- event.Task.ID:
			default:
			}
		}
	})
	id, err := d.CreateDirect(&base.Request{URL: "generation://rename"}, opts)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case doneID := <-doneIDs:
		if doneID != id {
			t.Fatalf("unexpected done task %s, want %s", doneID, id)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("task did not finish")
	}
	return id
}

func TestRenameCompletedSingleFilePersistsAcrossRestart(t *testing.T) {
	storage := NewMemStorage()
	fm := newRenameTestManager(nil)
	d := newRenameDownloader(t, storage, fm)
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	if err := d.Rename(id, "renamed.bin"); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, "renamed.bin")
	content, err := os.ReadFile(newPath)
	if err != nil || string(content) != "payload" {
		t.Fatalf("renamed file = %q, err = %v", content, err)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old path still exists: %v", err)
	}
	task := d.GetTask(id)
	if task.Name() != "renamed.bin" || task.Meta.Opts.Name != "renamed.bin" || task.Meta.Res.Files[0].Name != "renamed.bin" {
		t.Fatalf("task metadata was not updated: %+v", task.Meta)
	}
	if got := task.Meta.SingleFilepath(); got != newPath {
		t.Fatalf("single filepath = %q, want %q", got, newPath)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := newRenameDownloader(t, storage, newRenameTestManager(nil))
	restored := restarted.GetTask(id)
	if restored == nil {
		t.Fatal("task missing after restart")
	}
	if restored.Name() != "renamed.bin" || restored.Meta.Opts.Name != "renamed.bin" || restored.Meta.Res.Files[0].Name != "renamed.bin" {
		t.Fatalf("restored metadata lost rename: %+v", restored.Meta)
	}
	// A restored done task has no live fetcher; it must still be renameable.
	if err := restarted.Rename(id, "after-restart.bin"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "after-restart.bin")); err != nil {
		t.Fatalf("rename after restart failed: %v", err)
	}
}

func TestRenameCompletedFolderKeepsChildren(t *testing.T) {
	fm := newRenameTestManager(&base.Resource{
		Name:  "Album",
		Size:  2,
		Files: []*base.FileInfo{{Name: "a.txt", Size: 1}, {Name: "b.txt", Size: 1}},
	})
	d := newRenameDownloader(t, nil, fm)
	dir := t.TempDir()
	oldDir := filepath.Join(dir, "Album")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(oldDir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir})
	task := d.GetTask(id)
	if task.Meta.FolderPath() != oldDir {
		t.Fatalf("folder path = %q, want %q", task.Meta.FolderPath(), oldDir)
	}
	if err := d.Rename(id, "NewAlbum"); err != nil {
		t.Fatal(err)
	}
	newDir := filepath.Join(dir, "NewAlbum")
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(newDir, name)); err != nil {
			t.Fatalf("child %s missing after folder rename: %v", name, err)
		}
	}
	if _, err := os.Stat(oldDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old folder still exists: %v", err)
	}
	if task.Name() != "NewAlbum" || task.Meta.Res.Name != "NewAlbum" || task.Meta.Opts.Name != "NewAlbum" {
		t.Fatalf("folder metadata was not updated: %+v", task.Meta)
	}
	if task.Meta.FolderPath() != newDir {
		t.Fatalf("folder path = %q, want %q", task.Meta.FolderPath(), newDir)
	}
	if len(task.Meta.Res.Files) != 2 || task.Meta.Res.Files[0].Name != "a.txt" {
		t.Fatalf("folder children changed: %+v", task.Meta.Res.Files)
	}
}

func TestRenameRejectsInvalidNamesAndConflicts(t *testing.T) {
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	for _, name := range []string{
		"", "   ", ".", "..", "../escape", "nested/name", `nested\name`, "/absolute",
		// Platform-invalid names rejected like createTaskGroup, so Windows never
		// folds or strips characters into a different on-disk name.
		"trailing.", "trailing. ", "bad:name", "bad*name", "bad?name", "bad\"name", "bad<name", "bad>name", "bad|name",
	} {
		if err := d.Rename(id, name); err == nil {
			t.Fatalf("Rename(%q) unexpectedly succeeded", name)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "taken.bin"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename(id, "taken.bin"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("conflict error = %v", err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("original file changed after failed renames: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "taken.bin"))
	if err != nil || string(content) != "other" {
		t.Fatalf("conflict target changed: %q, %v", content, err)
	}
	task := d.GetTask(id)
	if task.Name() != "original.bin" || task.Meta.Opts.Name != "original.bin" {
		t.Fatalf("metadata changed after failed renames: %+v", task.Meta)
	}
}

func TestRenameTrimsSurroundingWhitespace(t *testing.T) {
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	if err := d.Rename(id, "  trimmed.bin  "); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "trimmed.bin")); err != nil {
		t.Fatalf("trimmed file missing: %v", err)
	}
	task := d.GetTask(id)
	if task.Name() != "trimmed.bin" || task.Meta.Opts.Name != "trimmed.bin" || task.Meta.Res.Files[0].Name != "trimmed.bin" {
		t.Fatalf("trimmed metadata = %+v", task.Meta)
	}
}

func TestRenameRejectsMissingSource(t *testing.T) {
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	if err := os.Remove(oldPath); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename(id, "renamed.bin"); err == nil {
		t.Fatal("renaming a missing file succeeded")
	}
	task := d.GetTask(id)
	if task.Name() != "original.bin" || task.Meta.Opts.Name != "original.bin" {
		t.Fatalf("metadata changed when source was missing: %+v", task.Meta)
	}
}

func TestRenameRejectsNonFinishedAndBTMultiFileTasks(t *testing.T) {
	// Running task.
	runningManager := &generationTestManager{holdOpen: true}
	running := newRenameDownloader(t, nil, runningManager)
	runningID, err := running.CreateDirect(&base.Request{URL: "generation://running"}, &base.Options{Path: t.TempDir(), Name: "running.bin"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for runningManager.starts.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if runningManager.starts.Load() < 1 {
		t.Fatal("running task did not start")
	}
	if err := running.Rename(runningID, "renamed.bin"); err == nil || !strings.Contains(err.Error(), "finished or failed") {
		t.Fatalf("running rename error = %v", err)
	}
	if err := running.Pause(&TaskFilter{IDs: []string{runningID}}); err != nil {
		t.Fatal(err)
	}
	if err := running.Rename(runningID, "renamed.bin"); err == nil {
		t.Fatalf("paused rename unexpectedly succeeded")
	}

	// Waiting task.
	waiting := newRenameDownloader(t, nil, &generationTestManager{})
	waiting.cfg.MaxRunning = 0
	waitingID, err := waiting.CreateDirect(&base.Request{URL: "generation://waiting"}, &base.Options{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := waiting.Rename(waitingID, "renamed.bin"); err == nil || !strings.Contains(err.Error(), "finished or failed") {
		t.Fatalf("waiting rename error = %v", err)
	}

	// BT folder task: multiple files cannot be renamed safely.
	bt := newRenameDownloader(t, nil, &renameTestManager{
		generationTestManager: &generationTestManager{},
		protocolName:          "bt",
		res: &base.Resource{Name: "Torrent", Size: 2, Files: []*base.FileInfo{
			{Name: "one.bin", Size: 1},
			{Name: "two.bin", Size: 1},
		}},
	})
	btDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(btDir, "Torrent"), 0o755); err != nil {
		t.Fatal(err)
	}
	btID := createDoneRenameTask(t, bt, &base.Options{Path: btDir})
	if err := bt.Rename(btID, "RenamedTorrent"); err == nil || !strings.Contains(err.Error(), "bt task") {
		t.Fatalf("bt folder rename error = %v", err)
	}
}

func TestRenameRollsBackFileWhenPersistFails(t *testing.T) {
	storage := &renameFailStorage{Storage: NewMemStorage()}
	d := newRenameDownloader(t, storage, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	storage.failPut.Store(true)
	if err := d.Rename(id, "renamed.bin"); err == nil {
		t.Fatal("rename persisted despite storage failure")
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("original file was not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "renamed.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("renamed file remained after rollback: %v", err)
	}
	task := d.GetTask(id)
	if task.Name() != "original.bin" || task.Meta.Opts.Name != "original.bin" || task.Meta.Res.Files[0].Name != "generation.bin" {
		t.Fatalf("metadata was not restored: %+v", task.Meta)
	}
	var saved Task
	if exists, err := storage.Get(bucketTask, id, &saved); err != nil || !exists || saved.Meta.Opts.Name != "original.bin" {
		t.Fatalf("persisted task changed after rollback: exists=%v err=%v meta=%+v", exists, err, saved.Meta)
	}
}
