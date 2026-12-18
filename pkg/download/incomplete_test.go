package download

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
)

type gatedDownloadServer struct {
	data    []byte
	limit   int
	started chan struct{}
	release chan struct{}
	once    sync.Once
	relOnce sync.Once
}

func (s *gatedDownloadServer) signalStarted() {
	s.once.Do(func() { close(s.started) })
}

func (s *gatedDownloadServer) releaseAll() {
	s.relOnce.Do(func() { close(s.release) })
}

func startGatedDownloadServer(t *testing.T, fileName string, data []byte, limit int) (string, *gatedDownloadServer) {
	t.Helper()
	s := &gatedDownloadServer{
		data:    data,
		limit:   limit,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="`+fileName+`"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(s.data)))
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		if _, err := w.Write(s.data[:s.limit]); err != nil {
			s.signalStarted()
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
		s.signalStarted()
		<-s.release
		_, _ = w.Write(s.data[s.limit:])
	})
	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		s.releaseAll()
		server.Close()
	})
	return server.URL + "/download", s
}

func putIncompleteConfig(t *testing.T, d *Downloader, downloadDir, incompleteDir, extension string, enabled bool) {
	t.Helper()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = downloadDir
	cfg.Incomplete = &base.IncompleteConfig{Enabled: enabled, Dir: incompleteDir, Extension: extension}
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func waitForNonEmptyFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("file %s was not created in time", path)
}

func assertFileContent(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("content of %s = %q, want %q", path, got, want)
	}
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("%s must not exist", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat %s: %v", path, err)
	}
}

func TestDownloader_IncompleteStagingMovesOnDone(t *testing.T) {
	payload := bytes.Repeat([]byte("incomplete-staging-payload-"), 4096)
	url, server := startGatedDownloadServer(t, "payload.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)
	done := watchTaskDone(t, d)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	task := d.GetTask(taskID)
	if task == nil {
		t.Fatal("task not found")
	}
	stagedPath := filepath.Join(incompleteDir, taskID, "payload.bin.part")
	finalPath := filepath.Join(downloadDir, "payload.bin")
	waitForNonEmptyFile(t, stagedPath)
	assertNotExists(t, finalPath)
	if task.Meta.StageDir != filepath.Join(incompleteDir, taskID) || task.Meta.StageSuffix != ".part" {
		t.Fatalf("task staging meta = %q %q", task.Meta.StageDir, task.Meta.StageSuffix)
	}

	server.releaseAll()
	waitTaskDone(t, done)
	assertFileContent(t, finalPath, payload)
	assertNotExists(t, stagedPath)
	assertNotExists(t, filepath.Join(incompleteDir, taskID))
	if task.Meta.StageDir != "" || task.Meta.StageSuffix != "" {
		t.Fatalf("staging fields were not cleared after completion: %q %q", task.Meta.StageDir, task.Meta.StageSuffix)
	}
}

func TestDownloader_IncompleteStagingDisabledByDefault(t *testing.T) {
	payload := []byte("regular-download")
	url := startCategoryFileServer(t, "regular.bin", payload)
	downloadDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Incomplete == nil || cfg.Incomplete.Enabled {
		t.Fatalf("incomplete config must default to disabled, got %+v", cfg.Incomplete)
	}
	cfg.DownloadDir = downloadDir
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	done := watchTaskDone(t, d)
	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	waitTaskDone(t, done)
	assertFileContent(t, filepath.Join(downloadDir, "regular.bin"), payload)
	if task := d.GetTask(taskID); task.Meta.Staged() {
		t.Fatalf("disabled staging must not set StageDir: %q", task.Meta.StageDir)
	}
}

func TestDownloader_IncompleteStagingCleansOnDelete(t *testing.T) {
	payload := bytes.Repeat([]byte("delete-me-"), 8192)
	url, server := startGatedDownloadServer(t, "cleanup.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	stagedPath := filepath.Join(incompleteDir, taskID, "cleanup.bin.part")
	waitForNonEmptyFile(t, stagedPath)

	if err := d.Delete(&TaskFilter{IDs: []string{taskID}}, false); err != nil {
		t.Fatal(err)
	}
	server.releaseAll()
	assertNotExists(t, stagedPath)
	assertNotExists(t, filepath.Join(incompleteDir, taskID))
	assertNotExists(t, filepath.Join(downloadDir, "cleanup.bin"))
}

func TestDownloader_IncompleteStagingDuplicateNames(t *testing.T) {
	payload := bytes.Repeat([]byte("duplicate-name-"), 4096)
	url, server := startGatedDownloadServer(t, "same.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	firstID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	waitForNonEmptyFile(t, filepath.Join(incompleteDir, firstID, "same.bin.part"))

	secondID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	second := d.GetTask(secondID)
	if second == nil {
		t.Fatal("second task not found")
	}
	waitForNonEmptyFile(t, filepath.Join(incompleteDir, secondID, "same (1).bin.part"))
	secondRename := second.Meta.Opts.Name
	if secondRename != "same (1).bin" {
		t.Fatalf("second task name = %q, want same (1).bin", secondRename)
	}

	server.releaseAll()
	waitTaskStatus(t, d, d.GetTask(firstID), base.DownloadStatusDone)
	waitTaskStatus(t, d, second, base.DownloadStatusDone)
	assertFileContent(t, filepath.Join(downloadDir, "same.bin"), payload)
	assertFileContent(t, filepath.Join(downloadDir, "same (1).bin"), payload)
}

func TestDownloader_IncompleteStagingPauseResume(t *testing.T) {
	payload := bytes.Repeat([]byte("resume-staging-payload-"), 4096)
	url, server := startGatedDownloadServer(t, "resume.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	task := d.GetTask(taskID)
	stagedPath := filepath.Join(incompleteDir, taskID, "resume.bin.part")
	waitForNonEmptyFile(t, stagedPath)
	if err := d.Pause(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	server.releaseAll()
	waitTaskStatus(t, d, task, base.DownloadStatusPause)
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("staged partial file must survive pause: %v", err)
	}
	assertNotExists(t, filepath.Join(downloadDir, "resume.bin"))

	if err := d.Continue(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, d, task, base.DownloadStatusDone, base.DownloadStatusError)
	if task.Status != base.DownloadStatusDone {
		t.Fatalf("task status = %q, error = %+v", task.Status, task.Error)
	}
	assertFileContent(t, filepath.Join(downloadDir, "resume.bin"), payload)
	assertNotExists(t, stagedPath)
	assertNotExists(t, filepath.Join(incompleteDir, taskID))
}

func TestDownloader_IncompleteStagingRestoresRenamedFile(t *testing.T) {
	payload := []byte("renamed-content")
	url := startCategoryFileServer(t, "original.bin", payload)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)
	done := watchTaskDone(t, d)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir, Name: "custom.bin"})
	if err != nil {
		t.Fatal(err)
	}
	waitTaskDone(t, done)
	assertFileContent(t, filepath.Join(downloadDir, "custom.bin"), payload)
	assertNotExists(t, filepath.Join(downloadDir, "custom.bin.part"))
	assertNotExists(t, filepath.Join(incompleteDir, taskID))
}

func TestDownloader_IncompleteStagingDoesNotAffectPreparedTasks(t *testing.T) {
	payload := bytes.Repeat([]byte("existing-task-payload-"), 4096)
	url, server := startGatedDownloadServer(t, "existing.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = downloadDir
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	task := d.GetTask(taskID)
	finalPath := filepath.Join(downloadDir, "existing.bin")
	waitForNonEmptyFile(t, finalPath)
	if err := d.Pause(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	server.releaseAll()
	waitTaskStatus(t, d, task, base.DownloadStatusPause)

	// Enabling staging later must not move an already prepared task.
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)
	if err := d.Continue(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, d, task, base.DownloadStatusDone, base.DownloadStatusError)
	if task.Status != base.DownloadStatusDone {
		t.Fatalf("task status = %q, error = %+v", task.Status, task.Error)
	}
	if task.Meta.Staged() {
		t.Fatalf("prepared task must not gain staging metadata: %q", task.Meta.StageDir)
	}
	assertFileContent(t, finalPath, payload)
	entries, err := os.ReadDir(incompleteDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("incomplete directory should stay empty, got %v", entries)
	}
}

func TestDownloader_IncompleteConfigValidation(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	downloadDir := t.TempDir()
	allowedDir := t.TempDir()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = downloadDir

	cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: ""}
	if err := d.PutConfig(cfg); err == nil {
		t.Fatal("enabled incomplete staging without a directory must be rejected")
	}
	cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: allowedDir, Extension: ".p/art"}
	if err := d.PutConfig(cfg); err == nil {
		t.Fatal("invalid incomplete extension must be rejected")
	}
	cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: allowedDir, Extension: ".part"}
	if err := d.PutConfig(cfg); err != nil {
		t.Fatalf("valid incomplete config rejected: %v", err)
	}
	stored, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Incomplete == nil || !stored.Incomplete.Enabled || stored.Incomplete.Dir != allowedDir {
		t.Fatalf("incomplete config not round-tripped: %+v", stored.Incomplete)
	}

	whiteListed := NewDownloader(&DownloaderConfig{WhiteDownloadDirs: []string{allowedDir}})
	if err := whiteListed.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { whiteListed.Clear() })
	wcfg, err := whiteListed.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	wcfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: outside, Extension: ".part"}
	if err := whiteListed.PutConfig(wcfg); err == nil {
		t.Fatal("incomplete directory outside the white list must be rejected")
	}
	wcfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: allowedDir, Extension: ".part"}
	if err := whiteListed.PutConfig(wcfg); err != nil {
		t.Fatalf("white-listed incomplete directory rejected: %v", err)
	}
}

func TestDownloader_IncompleteStagingBTIgnored(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, t.TempDir(), t.TempDir(), ".part", true)
	staging, err := d.incompleteStagingForTask("task-id", "bt")
	if err != nil {
		t.Fatal(err)
	}
	if staging != nil {
		t.Fatalf("bt tasks must not be staged, got %+v", staging)
	}
	staging, err = d.incompleteStagingForTask("task-id", "http")
	if err != nil {
		t.Fatal(err)
	}
	if staging == nil || staging.suffix != ".part" {
		t.Fatalf("http task staging = %+v", staging)
	}
}

func TestMoveFileWithCrossDeviceFallback(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	src := filepath.Join(srcDir, "payload.part")
	content := []byte("cross-device-copy")
	if err := os.WriteFile(src, content, 0640); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dstDir, "payload")
	err := moveFileWith(src, dst, func(string, string) error { return errors.New("cross-device link") })
	if err != nil {
		t.Fatalf("moveFileWith fallback failed: %v", err)
	}
	assertFileContent(t, dst, content)
	assertNotExists(t, src)
	entries, err := os.ReadDir(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "payload" {
		t.Fatalf("unexpected files left in destination dir: %v", entries)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0640 {
		t.Fatalf("mode = %o, want 640", info.Mode().Perm())
	}
}

func TestMoveStagedFilesRestoresNamesAndTree(t *testing.T) {
	stageDir := t.TempDir()
	finalDir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(stageDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join("bundle", "nested", "a.txt.part"), "a")
	write(filepath.Join("bundle", "b.txt.part"), "b")
	write(filepath.Join("bundle", ".gopeed-hls-temp", "seg-0"), "internal")
	if err := os.MkdirAll(filepath.Join(finalDir, "bundle"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(finalDir, "bundle", "b.txt"), []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}

	renamed, err := moveStagedFiles(stageDir, finalDir, ".part")
	if err != nil {
		t.Fatal(err)
	}
	if renamed == "" {
		t.Fatal("collision must report the renamed file")
	}
	assertFileContent(t, filepath.Join(finalDir, "bundle", "nested", "a.txt"), []byte("a"))
	assertFileContent(t, filepath.Join(finalDir, "bundle", "b.txt"), []byte("existing"))
	assertFileContent(t, filepath.Join(finalDir, "bundle", "b (1).txt"), []byte("b"))
	assertNotExists(t, filepath.Join(finalDir, "bundle", ".gopeed-hls-temp", "seg-0"))
	assertNotExists(t, filepath.Join(stageDir, "bundle", "nested", "a.txt.part"))
}

func TestIncompleteStagingConfigSurvivesBoltRestart(t *testing.T) {
	storageDir := t.TempDir()
	newBolt := func() *Downloader {
		d := NewDownloader(&DownloaderConfig{Storage: NewBoltStorage(storageDir), StorageDir: t.TempDir(), TempDir: t.TempDir()})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	incompleteDir := t.TempDir()
	downloadDir := t.TempDir()
	d := newBolt()
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".done", true)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := newBolt()
	defer restarted.Close()
	cfg, err := restarted.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Incomplete == nil || !cfg.Incomplete.Enabled || cfg.Incomplete.Dir != incompleteDir ||
		cfg.Incomplete.Extension != ".done" {
		t.Fatalf("incomplete config lost after restart: %+v", cfg.Incomplete)
	}
}

func TestIncompleteStagingSuffixDefaultApplied(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = t.TempDir()
	cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: t.TempDir(), Extension: ""}
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	staging, err := d.incompleteStagingForTask("task-id", "http")
	if err != nil {
		t.Fatal(err)
	}
	if staging == nil || staging.suffix != ".part" {
		t.Fatalf("empty extension must fall back to .part, got %+v", staging)
	}
	if !strings.HasSuffix(staging.dir, "task-id") {
		t.Fatalf("staging dir = %q, want per-task directory", staging.dir)
	}
}
