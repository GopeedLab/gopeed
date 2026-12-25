package download

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/protocol/http"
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
	onFail  func()
}

func (s *renameFailStorage) Put(bucket, key string, value any) error {
	if bucket == bucketTask && s.failPut.Swap(false) {
		if s.onFail != nil {
			s.onFail()
		}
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
		"CON", "con.txt", "PRN.log", "AUX", "NUL", "COM1", "com9.txt", "LPT1", "lpt9.backup",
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
	if err := running.Rename(runningID, "renamed.bin"); err == nil || !strings.Contains(err.Error(), "completed tasks") {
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
	if err := waiting.Rename(waitingID, "renamed.bin"); err == nil || !strings.Contains(err.Error(), "completed tasks") {
		t.Fatalf("waiting rename error = %v", err)
	}

	// BT folder task: out of scope for rename.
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

	// Single-file BT tasks are out of scope too.
	btFile := newRenameDownloader(t, nil, &renameTestManager{
		generationTestManager: &generationTestManager{},
		protocolName:          "bt",
		res:                   &base.Resource{Size: 1, Files: []*base.FileInfo{{Name: "one.bin", Size: 1}}},
	})
	btFileDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(btFileDir, "one.bin"), []byte("bt"), 0o600); err != nil {
		t.Fatal(err)
	}
	btFileID := createDoneRenameTask(t, btFile, &base.Options{Path: btFileDir, Name: "one.bin"})
	if err := btFile.Rename(btFileID, "renamed.bin"); err == nil || !strings.Contains(err.Error(), "bt task") {
		t.Fatalf("single-file bt rename error = %v", err)
	}

	// The remaining eligibility rules are checked on a completed task by
	// flipping one state at a time.
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	file := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(file, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	task := d.GetTask(id)
	checkRejected := func(what string) {
		t.Helper()
		if err := d.Rename(id, "renamed.bin"); err == nil {
			t.Fatalf("%s rename unexpectedly succeeded", what)
		}
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("%s rejection changed original file: %v", what, err)
		}
	}
	func() {
		task.statusLock.Lock()
		task.Status = base.DownloadStatusError
		task.statusLock.Unlock()
		checkRejected("failed")
		task.statusLock.Lock()
		task.Status = base.DownloadStatusDone
		task.statusLock.Unlock()
	}()
	func() {
		task.statusLock.Lock()
		task.NeedsPreparation = true
		task.statusLock.Unlock()
		checkRejected("unprepared")
		task.statusLock.Lock()
		task.NeedsPreparation = false
		task.statusLock.Unlock()
	}()
	func() {
		task.statusLock.Lock()
		task.Uploading = true
		task.statusLock.Unlock()
		checkRejected("uploading")
		task.statusLock.Lock()
		task.Uploading = false
		task.statusLock.Unlock()
	}()
	func() {
		task.statusLock.Lock()
		task.ParentID = "group-id"
		task.statusLock.Unlock()
		checkRejected("task group")
		task.statusLock.Lock()
		task.ParentID = ""
		task.statusLock.Unlock()
	}()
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

func TestRenameConcurrentToSameDestinationPreservesBothFiles(t *testing.T) {
	storage := NewMemStorage()
	d := newRenameDownloader(t, storage, newRenameTestManager(nil))
	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first.bin")
	secondPath := filepath.Join(dir, "second.bin")
	if err := os.WriteFile(firstPath, []byte("payload-first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, []byte("payload-second"), 0o600); err != nil {
		t.Fatal(err)
	}
	doneIDs := make(chan string, 2)
	d.Listener(func(event *Event) {
		if event.Key == EventKeyDone && event.Task != nil {
			doneIDs <- event.Task.ID
		}
	})
	createDone := func(opts *base.Options) string {
		t.Helper()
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
	firstID := createDone(&base.Options{Path: dir, Name: "first.bin"})
	secondID := createDone(&base.Options{Path: dir, Name: "second.bin"})

	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, id := range []string{firstID, secondID} {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			<-start
			errs[i] = d.Rename(id, "same.bin")
		}(i, id)
	}
	close(start)
	wg.Wait()

	successes := 0
	winner := ""
	for i, err := range errs {
		if err == nil {
			successes++
			winner = []string{firstID, secondID}[i]
			continue
		}
		if !errors.Is(err, fs.ErrExist) && !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("loser rename error = %v, want destination conflict", err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent rename successes = %d, want exactly 1 (errs=%v)", successes, errs)
	}

	targetPath := filepath.Join(dir, "same.bin")
	firstContent, err := os.ReadFile(firstPath)
	if err != nil {
		firstContent = nil
	}
	secondContent, err := os.ReadFile(secondPath)
	if err != nil {
		secondContent = nil
	}
	targetContent, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatal(err)
	}
	present := map[string]bool{}
	for _, content := range [][]byte{firstContent, secondContent, targetContent} {
		if content != nil {
			present[string(content)] = true
		}
	}
	if !present["payload-first"] || !present["payload-second"] {
		t.Fatalf("original payloads were not both preserved: first=%q second=%q target=%q", firstContent, secondContent, targetContent)
	}
	if len(present) != 2 {
		t.Fatalf("unexpected payload set after concurrent rename: first=%q second=%q target=%q", firstContent, secondContent, targetContent)
	}

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	restarted := newRenameDownloader(t, storage, newRenameTestManager(nil))
	wantContents := map[string]string{firstID: "payload-first", secondID: "payload-second"}
	for id, payload := range wantContents {
		restored := restarted.GetTask(id)
		if restored == nil {
			t.Fatalf("task %s missing after restart", id)
		}
		gotPath := restored.Meta.SingleFilepath()
		content, err := os.ReadFile(gotPath)
		if err != nil || string(content) != payload {
			t.Fatalf("task %s restored path %q content=%q err=%v, want %q", id, gotPath, content, err, payload)
		}
		if id == winner && gotPath != targetPath {
			t.Fatalf("winner task %s path = %q, want %q", id, gotPath, targetPath)
		}
		if id != winner && gotPath != map[string]string{firstID: firstPath, secondID: secondPath}[id] {
			t.Fatalf("loser task %s path changed to %q", id, gotPath)
		}
	}
}

func TestRenameRollbackDoesNotOverwriteReoccupiedOldName(t *testing.T) {
	storage := &renameFailStorage{Storage: NewMemStorage()}
	d := newRenameDownloader(t, storage, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	storage.onFail = func() {
		if err := os.WriteFile(oldPath, []byte("reoccupied"), 0o600); err != nil {
			t.Errorf("reoccupy old name: %v", err)
		}
	}
	storage.failPut.Store(true)
	err := d.Rename(id, "renamed.bin")
	if err == nil {
		t.Fatal("rename succeeded despite persistence failure")
	}
	if !strings.Contains(err.Error(), "already occupied") && !strings.Contains(err.Error(), "restore renamed path") {
		t.Fatalf("rollback error missing reoccupation detail: %v", err)
	}
	occupied, readErr := os.ReadFile(oldPath)
	if readErr != nil || string(occupied) != "reoccupied" {
		t.Fatalf("reoccupied old name was overwritten: content=%q err=%v", occupied, readErr)
	}
	renamed, readErr := os.ReadFile(filepath.Join(dir, "renamed.bin"))
	if readErr != nil || string(renamed) != "payload" {
		t.Fatalf("renamed payload lost after failed rollback: content=%q err=%v", renamed, readErr)
	}
	task := d.GetTask(id)
	if task.Meta.Opts.Name != "original.bin" || task.Meta.Res.Files[0].Name != "generation.bin" {
		t.Fatalf("in-memory metadata was not restored: %+v", task.Meta)
	}
	var saved Task
	if exists, err := storage.Get(bucketTask, id, &saved); err != nil || !exists || saved.Meta.Opts.Name != "original.bin" {
		t.Fatalf("persisted task changed after failed rollback: exists=%v err=%v meta=%+v", exists, err, saved.Meta)
	}
}

func TestRenameRejectsReservedDeviceNamesAndAllowsLookalikes(t *testing.T) {
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "original.bin")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "original.bin"})
	for _, invalid := range []string{"CON", "con.txt", "NUL", "PRN", "AUX", "COM1", "lpt9.txt"} {
		if err := d.Rename(id, invalid); err == nil || !strings.Contains(err.Error(), "reserved device name") {
			t.Fatalf("Rename(%q) error = %v, want reserved device name", invalid, err)
		}
	}
	for _, valid := range []string{"console.txt", "CONSOLE", "COM10.txt", "Album.v2"} {
		if err := d.Rename(id, valid); err != nil {
			t.Fatalf("Rename(%q) unexpectedly failed: %v", valid, err)
		}
		if err := d.Rename(id, "original.bin"); err != nil {
			t.Fatal(err)
		}
	}
}

func boolValue(v bool) *bool { return &v }

func waitTaskExtractStatus(t *testing.T, d *Downloader, id string, want ExtractStatus) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		task := d.GetTask(id)
		if task != nil && task.Progress != nil {
			task.statusLock.Lock()
			got := task.Progress.ExtractStatus
			task.statusLock.Unlock()
			if got == want {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	task := d.GetTask(id)
	got := ExtractStatus("<missing>")
	if task != nil && task.Progress != nil {
		got = task.Progress.ExtractStatus
	}
	t.Fatalf("task %s extract status = %s, want %s", id, got, want)
}

func TestRenameRejectsAutoExtractInDoneGapAndAllowsAfterExtraction(t *testing.T) {
	fm := newRenameTestManager(&base.Resource{Size: 1024, Files: []*base.FileInfo{{Name: "archive.zip", Size: 1024}}})
	d := newRenameDownloader(t, nil, fm)
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "archive.zip")
	if err := createTestZip(zipPath); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{}, 1)
	var gapErr error
	d.Listener(func(event *Event) {
		if event.Key == EventKeyDone && event.Task != nil {
			gapErr = d.Rename(event.Task.ID, "renamed.zip")
			select {
			case done <- struct{}{}:
			default:
			}
		}
	})
	id, err := d.CreateDirect(&base.Request{URL: "generation://zip"}, &base.Options{
		Path:  dir,
		Name:  "archive.zip",
		Extra: &http.OptsExtra{AutoExtract: boolValue(true)},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("task did not finish")
	}
	if gapErr == nil || !strings.Contains(gapErr.Error(), "extraction") {
		t.Fatalf("rename in Done/extraction registration gap = %v, want extraction rejection", gapErr)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("gap rejection changed the archive: %v", err)
	}

	waitTaskExtractStatus(t, d, id, ExtractStatusDone)
	if _, err := os.Stat(filepath.Join(dir, "test.txt")); err != nil {
		t.Fatalf("extracted file missing: %v", err)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("archive missing after completed extraction: %v", err)
	}
	if err := d.Rename(id, "renamed.zip"); err != nil {
		t.Fatalf("rename after completed extraction failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "renamed.zip")); err != nil {
		t.Fatalf("renamed archive missing: %v", err)
	}
}

func TestRenameRejectsQueuedArchiveWhileExtractionQueueBlocked(t *testing.T) {
	fm := newRenameTestManager(&base.Resource{Size: 1024, Files: []*base.FileInfo{{Name: "archive.zip", Size: 1024}}})
	d := newRenameDownloader(t, nil, fm)
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "archive.zip")
	if err := createTestZip(zipPath); err != nil {
		t.Fatal(err)
	}

	q := GetExtractionQueue()
	started := make(chan struct{})
	release := make(chan struct{})
	blocker := q.Enqueue(NewExtractionJob("rename-block-"+t.Name(), func() {
		close(started)
		<-release
	}))
	var unblockOnce sync.Once
	unblock := func() {
		unblockOnce.Do(func() { close(release) })
		blocker.Wait()
	}
	defer unblock()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("extraction queue blocker did not start")
	}

	id := createDoneRenameTask(t, d, &base.Options{
		Path:  dir,
		Name:  "archive.zip",
		Extra: &http.OptsExtra{AutoExtract: boolValue(true)},
	})
	waitTaskExtractStatus(t, d, id, ExtractStatusQueued)
	if err := d.Rename(id, "renamed.zip"); err == nil || !strings.Contains(err.Error(), "queued") {
		t.Fatalf("queued archive rename error = %v, want queued rejection", err)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("queued rejection changed the archive: %v", err)
	}
	unblock()
	waitTaskExtractStatus(t, d, id, ExtractStatusDone)
}

func TestRenameRejectsArchiveWaitingForMultiPartCompletion(t *testing.T) {
	fm := newRenameTestManager(&base.Resource{Size: 1024, Files: []*base.FileInfo{{Name: "archive.zip.002", Size: 1024}}})
	d := newRenameDownloader(t, nil, fm)
	dir := t.TempDir()
	related := NewTask()
	related.Protocol = "generation"
	related.Meta = &fetcher.FetcherMeta{
		Req:  &base.Request{URL: "generation://related"},
		Res:  &base.Resource{Size: 1024, Files: []*base.FileInfo{{Name: "archive.zip.002", Size: 1024}}},
		Opts: &base.Options{Path: dir, Name: "archive.zip.002"},
	}
	related.Progress = &Progress{}
	related.Status = base.DownloadStatusWait
	initTask(related)
	d.lock.Lock()
	d.tasks = append(d.tasks, related)
	d.lock.Unlock()
	defer func() {
		d.lock.Lock()
		kept := d.tasks[:0]
		for _, task := range d.tasks {
			if task != related {
				kept = append(kept, task)
			}
		}
		d.tasks = kept
		d.lock.Unlock()
	}()

	partPath := filepath.Join(dir, "archive.zip.001")
	if err := os.WriteFile(partPath, []byte("not-yet-a-valid-zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{
		Path:  dir,
		Name:  "archive.zip.001",
		Extra: &http.OptsExtra{AutoExtract: boolValue(true)},
	})
	waitTaskExtractStatus(t, d, id, ExtractStatusWaitingParts)
	if err := d.Rename(id, "renamed.zip.001"); err == nil || !strings.Contains(err.Error(), "waitingParts") {
		t.Fatalf("waitingParts rename error = %v, want waitingParts rejection", err)
	}
	if _, err := os.Stat(partPath); err != nil {
		t.Fatalf("waitingParts rejection changed the part file: %v", err)
	}
}

func TestRenameRejectsArchiveAfterDeleteAfterExtractCleanup(t *testing.T) {
	fm := newRenameTestManager(&base.Resource{Size: 1024, Files: []*base.FileInfo{{Name: "archive.zip", Size: 1024}}})
	d := newRenameDownloader(t, nil, fm)
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "archive.zip")
	if err := createTestZip(zipPath); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{
		Path:  dir,
		Name:  "archive.zip",
		Extra: &http.OptsExtra{AutoExtract: boolValue(true), DeleteAfterExtract: true},
	})
	waitTaskExtractStatus(t, d, id, ExtractStatusDone)
	if _, err := os.Stat(zipPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("archive still exists after delete-after-extract cleanup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "test.txt")); err != nil {
		t.Fatalf("extracted file missing after cleanup: %v", err)
	}
	if err := d.Rename(id, "renamed.zip"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("rename of deleted archive error = %v, want missing source rejection", err)
	}
}

func TestRenameRejectsExtractingArchiveState(t *testing.T) {
	d := newRenameDownloader(t, nil, newRenameTestManager(nil))
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "archive.zip")
	if err := os.WriteFile(oldPath, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := createDoneRenameTask(t, d, &base.Options{Path: dir, Name: "archive.zip"})
	task := d.GetTask(id)
	task.statusLock.Lock()
	task.Progress.ExtractStatus = ExtractStatusExtracting
	task.statusLock.Unlock()
	if err := d.Rename(id, "renamed.zip"); err == nil || !strings.Contains(err.Error(), "extracting") {
		t.Fatalf("extracting rename error = %v, want extracting rejection", err)
	}
	task.statusLock.Lock()
	task.Progress.ExtractStatus = ExtractStatusNone
	task.statusLock.Unlock()
	if err := d.Rename(id, "renamed.zip"); err != nil {
		t.Fatalf("rename after clearing extracting state failed: %v", err)
	}
}
