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

	"github.com/GopeedLab/gopeed/internal/fetcher"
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

	renamed, err := moveStagedFiles(stageDir, finalDir, ".part", "")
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

func TestMoveStagedFilesSingleFileUsesFinalName(t *testing.T) {
	t.Run("renamed final name", func(t *testing.T) {
		stageDir := t.TempDir()
		finalDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stageDir, "old.bin.part"), []byte("content"), 0644); err != nil {
			t.Fatal(err)
		}
		renamed, err := moveStagedFiles(stageDir, finalDir, ".part", "new.bin")
		if err != nil {
			t.Fatal(err)
		}
		if renamed != "" {
			t.Fatalf("renamed = %q, want empty for an unreserved final name", renamed)
		}
		assertFileContent(t, filepath.Join(finalDir, "new.bin"), []byte("content"))
		assertNotExists(t, filepath.Join(finalDir, "old.bin"))
		assertNotExists(t, filepath.Join(stageDir, "old.bin.part"))
	})
	t.Run("renamed final name collision", func(t *testing.T) {
		stageDir := t.TempDir()
		finalDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stageDir, "old.bin.part"), []byte("content"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(finalDir, "new.bin"), []byte("existing"), 0644); err != nil {
			t.Fatal(err)
		}
		renamed, err := moveStagedFiles(stageDir, finalDir, ".part", "new.bin")
		if err != nil {
			t.Fatal(err)
		}
		if renamed != "new (1).bin" {
			t.Fatalf("renamed = %q, want new (1).bin", renamed)
		}
		assertFileContent(t, filepath.Join(finalDir, "new.bin"), []byte("existing"))
		assertFileContent(t, filepath.Join(finalDir, "new (1).bin"), []byte("content"))
	})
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
	for _, extension := range []string{"", "   ", " .part "} {
		d := newSetupCategoryDownloader(t)
		cfg, err := d.GetConfig()
		if err != nil {
			t.Fatal(err)
		}
		cfg.DownloadDir = t.TempDir()
		cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: t.TempDir(), Extension: extension}
		if err := d.PutConfig(cfg); err != nil {
			t.Fatal(err)
		}
		stored, err := d.GetConfig()
		if err != nil {
			t.Fatal(err)
		}
		if stored.Incomplete == nil || stored.Incomplete.Extension != ".part" {
			t.Fatalf("extension %q normalized to %+v, want .part", extension, stored.Incomplete)
		}
		staging, err := d.incompleteStagingForTask("task-id", "http")
		if err != nil {
			t.Fatal(err)
		}
		if staging == nil || staging.suffix != ".part" {
			t.Fatalf("extension %q must fall back to .part, got %+v", extension, staging)
		}
		if !strings.HasSuffix(staging.dir, "task-id") {
			t.Fatalf("staging dir = %q, want per-task directory", staging.dir)
		}
	}
}

func TestStagedTargetKeyNormalizesSeparators(t *testing.T) {
	windowsPath := `C:\Users\demo\Downloads\same.bin`
	slashPath := "C:/Users/demo/Downloads/same.bin"
	if got, want := stagedTargetKey(windowsPath), stagedTargetKey(slashPath); got != want {
		t.Fatalf("stagedTargetKey(%q) = %q, want %q", windowsPath, got, want)
	}
	d := newSetupCategoryDownloader(t)
	meta := &fetcher.FetcherMeta{
		Res:  &base.Resource{Name: "", Files: []*base.FileInfo{{Name: "same.bin"}}},
		Opts: &base.Options{Path: `C:\Users\demo\Downloads`},
	}
	reserved := stagedFinalTarget(meta)
	d.reserveStagedTarget("task-1", reserved)
	candidate := filepath.Join(meta.Opts.Path, "same.bin")
	if !d.stagedTargetReserved(candidate, "task-2") {
		t.Fatalf("reservation for %q did not match candidate %q", reserved, candidate)
	}
	if d.stagedTargetReserved(candidate, "task-1") {
		t.Fatal("a task must not be blocked by its own reservation")
	}
}

func TestMoveFileAtomicDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "target.bin")
	if err := os.WriteFile(dst, []byte("existing"), 0644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "source.bin")
	if err := os.WriteFile(src, []byte("replacement"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := moveFileAtomic(src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("moveFileAtomic over existing file = %v, want os.ErrExist", err)
	}
	assertFileContent(t, dst, []byte("existing"))
	assertFileContent(t, src, []byte("replacement"))

	srcA := filepath.Join(dir, "a.bin")
	srcB := filepath.Join(dir, "b.bin")
	if err := os.WriteFile(srcA, []byte("from-a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcB, []byte("from-b"), 0644); err != nil {
		t.Fatal(err)
	}
	raceDst := filepath.Join(dir, "race.bin")
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, srcPath := range []string{srcA, srcB} {
		wg.Add(1)
		go func(i int, srcPath string) {
			defer wg.Done()
			<-start
			errs[i] = moveFileAtomic(srcPath, raceDst)
		}(i, srcPath)
	}
	close(start)
	wg.Wait()
	successes := 0
	for i, err := range errs {
		if err == nil {
			successes++
		} else if !errors.Is(err, os.ErrExist) {
			t.Fatalf("concurrent mover %d error = %v", i, err)
		}
	}
	if successes != 1 {
		t.Fatalf("concurrent movers succeeded %d times, want 1 (errors=%v)", successes, errs)
	}
	winnerContent, err := os.ReadFile(raceDst)
	if err != nil {
		t.Fatal(err)
	}
	if string(winnerContent) != "from-a" && string(winnerContent) != "from-b" {
		t.Fatalf("winner content = %q, want one complete source", winnerContent)
	}
	remaining := 0
	for _, srcPath := range []string{srcA, srcB} {
		if _, err := os.Stat(srcPath); err == nil {
			remaining++
		}
	}
	if remaining != 1 {
		t.Fatalf("remaining source files = %d, want 1", remaining)
	}
}

func TestMoveStagedFilesSkipsHLSInternalFiles(t *testing.T) {
	t.Run("json suffix", func(t *testing.T) {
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
		write(filepath.Join(".gopeed-hls-id", "journal.json"), "{}")
		write("real.json.json", "real")
		if _, err := moveStagedFiles(stageDir, finalDir, ".json", ""); err != nil {
			t.Fatal(err)
		}
		assertFileContent(t, filepath.Join(finalDir, "real.json"), []byte("real"))
		assertNotExists(t, filepath.Join(finalDir, ".gopeed-hls-id", "journal"))
		assertNotExists(t, filepath.Join(finalDir, ".gopeed-hls-id", "journal.json"))
	})
	t.Run("part suffix", func(t *testing.T) {
		stageDir := t.TempDir()
		finalDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stageDir, ".gopeed-hls-id.part"), []byte("internal"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stageDir, "data.txt.part"), []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := moveStagedFiles(stageDir, finalDir, ".part", ""); err != nil {
			t.Fatal(err)
		}
		assertFileContent(t, filepath.Join(finalDir, "data.txt"), []byte("data"))
		assertNotExists(t, filepath.Join(finalDir, ".gopeed-hls-id"))
	})
}

func TestMoveStagedFilesConcurrentSameNameNoOverwrite(t *testing.T) {
	finalDir := t.TempDir()
	payloads := []string{"first", "second", "third", "fourth"}
	stageDirs := make([]string, len(payloads))
	for i, payload := range payloads {
		stageDir := t.TempDir()
		stageDirs[i] = stageDir
		if err := os.WriteFile(filepath.Join(stageDir, "same.bin.part"), []byte(payload), 0644); err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	errs := make([]error, len(payloads))
	var wg sync.WaitGroup
	for i := range payloads {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = moveStagedFiles(stageDirs[i], finalDir, ".part", "")
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("mover %d failed: %v", i, err)
		}
	}
	entries, err := os.ReadDir(finalDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(payloads) {
		t.Fatalf("final entries = %d, want %d: %v", len(entries), len(payloads), entries)
	}
	got := map[string]bool{}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(finalDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got[string(content)] = true
	}
	for _, payload := range payloads {
		if !got[payload] {
			t.Fatalf("content %q was overwritten or lost; got %v", payload, got)
		}
	}
}

func TestDownloader_IncompleteStagingDuplicateNamesAfterRestart(t *testing.T) {
	payload := bytes.Repeat([]byte("restart-duplicate-"), 4096)
	url, server := startGatedDownloadServer(t, "same.bin", payload, 32*1024)
	storageDir := t.TempDir()
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	newBolt := func() *Downloader {
		d := NewDownloader(&DownloaderConfig{Storage: NewBoltStorage(storageDir), StorageDir: t.TempDir(), TempDir: t.TempDir()})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		return d
	}

	first := newBolt()
	putIncompleteConfig(t, first, downloadDir, incompleteDir, ".part", true)
	firstID, err := first.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	firstTask := first.GetTask(firstID)
	waitForNonEmptyFile(t, filepath.Join(incompleteDir, firstID, "same.bin.part"))
	if err := first.Pause(&TaskFilter{IDs: []string{firstID}}); err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, first, firstTask, base.DownloadStatusPause)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := newBolt()
	defer restarted.Close()
	loaded := restarted.GetTask(firstID)
	if loaded == nil || !loaded.Meta.Staged() || loaded.Meta.Opts.Name != "same.bin" {
		t.Fatalf("restarted task meta = %+v", loaded)
	}
	if !restarted.stagedTargetReserved(stagedFinalTarget(loaded.Meta), "another-task") {
		t.Fatal("staged target reservation was not rebuilt on startup")
	}
	if err := restarted.Continue(&TaskFilter{IDs: []string{firstID}}); err != nil {
		t.Fatal(err)
	}
	secondID, err := restarted.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	waitForNonEmptyFile(t, filepath.Join(incompleteDir, secondID, "same (1).bin.part"))
	secondTask := restarted.GetTask(secondID)
	if secondTask.Meta.Opts.Name != "same (1).bin" {
		t.Fatalf("second task name after restart = %q, want same (1).bin", secondTask.Meta.Opts.Name)
	}

	server.releaseAll()
	waitTaskStatus(t, restarted, loaded, base.DownloadStatusDone)
	waitTaskStatus(t, restarted, secondTask, base.DownloadStatusDone)
	assertFileContent(t, filepath.Join(downloadDir, "same.bin"), payload)
	assertFileContent(t, filepath.Join(downloadDir, "same (1).bin"), payload)
}

func TestDownloader_IncompleteStagingResetKeepsStagingMeta(t *testing.T) {
	payload := bytes.Repeat([]byte("reset-staging-"), 4096)
	url, server := startGatedDownloadServer(t, "reset.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	task := d.GetTask(taskID)
	stagedPath := filepath.Join(incompleteDir, taskID, "reset.bin.part")
	waitForNonEmptyFile(t, stagedPath)
	if err := d.Pause(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	server.releaseAll()
	waitTaskStatus(t, d, task, base.DownloadStatusPause)

	if err := d.resetTaskFetcher(task); err != nil {
		t.Fatalf("resetTaskFetcher: %v", err)
	}
	if !task.Meta.Staged() {
		t.Fatal("reset fetcher dropped the staging directory")
	}
	if task.Meta.StageDir != filepath.Join(incompleteDir, taskID) || task.Meta.StageSuffix != ".part" {
		t.Fatalf("reset staging meta = %q %q", task.Meta.StageDir, task.Meta.StageSuffix)
	}
	if task.Meta.Opts == nil || task.Meta.Opts.Name != "reset.bin" {
		t.Fatalf("reset meta lost options: %+v", task.Meta)
	}
	if !d.stagedTargetReserved(filepath.Join(downloadDir, "reset.bin"), "some-other-task") {
		t.Fatal("reset dropped the staged target reservation")
	}
	if got := stagedFinalTarget(task.Meta); stagedTargetKey(got) != stagedTargetKey(filepath.Join(downloadDir, "reset.bin")) {
		t.Fatalf("staged final target after reset = %q, want fallback to options", got)
	}
	assertNotExists(t, stagedPath)
}

func TestDownloader_ClearRemovesStagedResidue(t *testing.T) {
	payload := bytes.Repeat([]byte("clear-staging-"), 4096)
	url, server := startGatedDownloadServer(t, "clear.bin", payload, 32*1024)
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	d := newSetupCategoryDownloader(t)
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	taskID, err := d.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	stagedPath := filepath.Join(incompleteDir, taskID, "clear.bin.part")
	waitForNonEmptyFile(t, stagedPath)
	server.releaseAll()
	if err := d.Clear(); err != nil {
		t.Fatal(err)
	}
	assertNotExists(t, stagedPath)
	assertNotExists(t, filepath.Join(incompleteDir, taskID))
	d.stagedTargetsLock.Lock()
	remaining := len(d.stagedTargets)
	d.stagedTargetsLock.Unlock()
	if remaining != 0 {
		t.Fatalf("staged target reservations left after Clear: %d", remaining)
	}
}

// stagedRenameTestManager stages tasks like a renaming protocol manager and
// lets its fetcher change the final name in Patch like HLS and ED2K do.
type stagedRenameTestManager struct {
	*generationTestManager
}

func (m *stagedRenameTestManager) Name() string { return "stagedrename" }
func (m *stagedRenameTestManager) AutoRename() bool {
	return true
}
func (m *stagedRenameTestManager) Filters() []*fetcher.SchemeFilter {
	return []*fetcher.SchemeFilter{{Type: fetcher.FilterTypeUrl, Pattern: "stagedrename"}}
}
func (m *stagedRenameTestManager) Build() fetcher.Fetcher {
	return &stagedRenameTestFetcher{generationTestFetcher: &generationTestFetcher{manager: m.generationTestManager, meta: &fetcher.FetcherMeta{}}}
}
func (m *stagedRenameTestManager) Restore() (any, func(*fetcher.FetcherMeta, any) fetcher.Fetcher) {
	return nil, func(meta *fetcher.FetcherMeta, _ any) fetcher.Fetcher {
		return &stagedRenameTestFetcher{generationTestFetcher: &generationTestFetcher{manager: m.generationTestManager, meta: meta}}
	}
}

type stagedRenameTestFetcher struct {
	*generationTestFetcher
}

func (f *stagedRenameTestFetcher) Patch(req *base.Request, opts *base.Options) error {
	if opts != nil {
		if f.meta.Opts == nil {
			f.meta.Opts = &base.Options{}
		}
		if opts.Name != "" {
			f.meta.Opts.Name = opts.Name
		}
		if opts.Path != "" {
			f.meta.Opts.Path = opts.Path
		}
	}
	return nil
}

func TestDownloader_PatchReservesRenamedStagedTarget(t *testing.T) {
	manager := &stagedRenameTestManager{generationTestManager: &generationTestManager{holdOpen: true}}
	d := NewDownloader(&DownloaderConfig{
		Storage:       NewMemStorage(),
		StorageDir:    t.TempDir(),
		TempDir:       t.TempDir(),
		FetchManagers: []fetcher.FetcherManager{manager},
	})
	if err := d.Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)

	taskID, err := d.CreateDirect(&base.Request{URL: "stagedrename://test"}, &base.Options{Path: downloadDir, Name: "original.bin"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		task := d.GetTask(taskID)
		if task != nil && task.Meta != nil && task.Meta.Staged() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("task was not prepared with staging")
		}
		time.Sleep(5 * time.Millisecond)
	}
	oldTarget := filepath.Join(downloadDir, "original.bin")
	if !d.stagedTargetReserved(oldTarget, "another-task") {
		t.Fatal("prepared staged task did not reserve its final target")
	}

	if err := d.Patch(taskID, nil, &base.Options{Name: "renamed.bin"}); err != nil {
		t.Fatalf("Patch: %v", err)
	}
	task := d.GetTask(taskID)
	if task.Meta.Opts.Name != "renamed.bin" {
		t.Fatalf("Opts.Name after Patch = %q, want renamed.bin", task.Meta.Opts.Name)
	}
	if d.stagedTargetReserved(oldTarget, "another-task") {
		t.Fatal("Patch kept the reservation of the old staged target")
	}
	if !d.stagedTargetReserved(filepath.Join(downloadDir, "renamed.bin"), "another-task") {
		t.Fatal("Patch did not reserve the new staged target")
	}
	if fetch, ok := task.fetcher.(*stagedRenameTestFetcher); ok {
		fetch.done <- nil
	}
}

func TestIncompleteStagingForTaskEdgeCases(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	downloadDir := t.TempDir()
	putIncompleteConfig(t, d, downloadDir, "", "", false)
	staging, err := d.incompleteStagingForTask("", "http")
	if err != nil || staging != nil {
		t.Fatalf("disabled staging = (%v, %v), want (nil, nil)", staging, err)
	}

	incompleteDir := t.TempDir()
	putIncompleteConfig(t, d, downloadDir, incompleteDir, ".part", true)
	if _, err := d.incompleteStagingForTask("", "http"); err == nil {
		t.Fatal("empty task id must be rejected when staging is enabled")
	}
}

func TestStagedFinalTargetEdgeCases(t *testing.T) {
	if got := stagedFinalTarget(nil); got != "" {
		t.Fatalf("nil meta target = %q, want empty", got)
	}
	if got := stagedFinalTarget(&fetcher.FetcherMeta{}); got != "" {
		t.Fatalf("nil opts target = %q, want empty", got)
	}
	// A reset task lost its resource but keeps the prepared name in Opts.
	reset := &fetcher.FetcherMeta{Opts: &base.Options{Path: "/downloads", Name: "reset.bin"}}
	if got, want := stagedFinalTarget(reset), filepath.Join("/downloads", "reset.bin"); got != want {
		t.Fatalf("reset task target = %q, want %q", got, want)
	}
	partialReset := &fetcher.FetcherMeta{Opts: &base.Options{Path: "/downloads"}}
	if got := stagedFinalTarget(partialReset); got != "" {
		t.Fatalf("reset task without name target = %q, want empty", got)
	}
	folder := &fetcher.FetcherMeta{
		Opts: &base.Options{Path: "/downloads"},
		Res:  &base.Resource{Name: "folder"},
	}
	if got, want := stagedFinalTarget(folder), filepath.Join("/downloads", "folder"); got != want {
		t.Fatalf("folder target = %q, want %q", got, want)
	}
	renamedFolder := &fetcher.FetcherMeta{
		Opts: &base.Options{Path: "/downloads", Name: "renamed"},
		Res:  &base.Resource{Name: "folder"},
	}
	if got, want := stagedFinalTarget(renamedFolder), filepath.Join("/downloads", "renamed"); got != want {
		t.Fatalf("renamed folder target = %q, want %q", got, want)
	}
	emptyRes := &fetcher.FetcherMeta{
		Opts: &base.Options{Path: "/downloads"},
		Res:  &base.Resource{},
	}
	if got := stagedFinalTarget(emptyRes); got != "" {
		t.Fatalf("empty resource target = %q, want empty", got)
	}
}

func TestStagedTargetReservationEdgeCases(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	if got := stagedTargetKey(""); got != "" {
		t.Fatalf("empty target key = %q, want empty", got)
	}
	d.reserveStagedTarget("task-1", "")
	if d.stagedTargetReserved("", "task-2") {
		t.Fatal("empty candidate must not match a reservation")
	}
	if d.stagedTargetReserved("/downloads/file.bin", "task-2") {
		t.Fatal("empty reservation must not block a real candidate")
	}
	d.reserveStagedTarget("task-1", "/downloads/file.bin")
	if !d.stagedTargetReserved("/downloads/file.bin", "task-2") {
		t.Fatal("reservation should block another task")
	}
	d.releaseStagedTarget("task-1")
	if d.stagedTargetReserved("/downloads/file.bin", "task-2") {
		t.Fatal("released reservation should not block")
	}
}

func TestMoveStagedFilesEdgeCases(t *testing.T) {
	finalDir := t.TempDir()
	if renamed, err := moveStagedFiles(filepath.Join(t.TempDir(), "missing"), finalDir, ".part", ""); err != nil || renamed != "" {
		t.Fatalf("missing stage dir = (%q, %v), want empty nil", renamed, err)
	}

	notDir := filepath.Join(t.TempDir(), "stage.file")
	if err := os.WriteFile(notDir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := moveStagedFiles(notDir, finalDir, ".part", ""); err == nil {
		t.Fatal("stage path that is a file must be rejected")
	}

	stageDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(stageDir, "keep.bin"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, ".part"), []byte("suffix-only"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "data.bin.part"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := moveStagedFiles(stageDir, finalDir, "", ""); err != nil {
		t.Fatalf("empty suffix move = %v", err)
	}
	if _, err := os.Stat(filepath.Join(finalDir, "data.bin.part")); err == nil {
		t.Fatal("empty suffix must leave staged files untouched")
	}
	if _, err := moveStagedFiles(stageDir, finalDir, ".part", ""); err != nil {
		t.Fatalf("suffix move = %v", err)
	}
	assertFileContent(t, filepath.Join(finalDir, "data.bin"), []byte("data"))
	assertNotExists(t, filepath.Join(finalDir, "keep.bin"))
	assertNotExists(t, filepath.Join(finalDir, "keep.bin.part"))

	escapeStage := t.TempDir()
	if err := os.WriteFile(filepath.Join(escapeStage, "data.bin.part"), []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := moveStagedFiles(escapeStage, t.TempDir(), ".part", "../escape.bin"); err == nil {
		t.Fatal("single file name escaping the download directory must be rejected")
	}
}

func TestMoveFileWithErrorPaths(t *testing.T) {
	failRename := func(string, string) error { return errors.New("cross-device link") }

	dir := t.TempDir()
	dst := filepath.Join(dir, "dst.bin")
	if err := moveFileWith(filepath.Join(dir, "missing.bin"), dst, failRename); err == nil {
		t.Fatal("missing source must fail")
	}
	assertNotExists(t, dst)

	srcDir := filepath.Join(dir, "src-dir")
	if err := os.Mkdir(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	dst2 := filepath.Join(dir, "dst2.bin")
	if err := moveFileWith(srcDir, dst2, failRename); err == nil {
		t.Fatal("copying a directory must fail")
	}
	assertNotExists(t, dst2)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".gopeed-move-") {
			t.Fatalf("temporary copy %q was not cleaned up", entry.Name())
		}
	}

	if _, err := moveToFreeDestination(filepath.Join(dir, "missing.bin"), filepath.Join(dir, "free.bin")); err == nil {
		t.Fatal("moving a missing source must fail")
	}
	assertNotExists(t, filepath.Join(dir, "free.bin"))

	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := freeDestination(filepath.Join(blocker, "child.bin")); err == nil {
		t.Fatal("destination under a regular file must fail")
	}
}

func TestCommitStagedTaskGuards(t *testing.T) {
	d := newSetupCategoryDownloader(t)
	if err := d.commitStagedTask(nil, nil); err != nil {
		t.Fatalf("nil task commit = %v", err)
	}
	noLifetime := &Task{}
	if err := d.commitStagedTask(noLifetime, nil); err != nil {
		t.Fatalf("task without lifetime commit = %v", err)
	}

	newTask := func() *Task {
		return &Task{
			ID:         "staged-task",
			Status:     base.DownloadStatusRunning,
			lock:       new(sync.Mutex),
			statusLock: new(sync.Mutex),
			lifetime:   &taskLifetime{},
			Meta:       &fetcher.FetcherMeta{StageDir: t.TempDir(), StageSuffix: ".part", Opts: &base.Options{}},
		}
	}

	notStaged := newTask()
	notStaged.Meta.StageDir = ""
	if err := d.commitStagedTask(notStaged, nil); err != nil {
		t.Fatalf("non-staged task commit = %v", err)
	}
	notRunning := newTask()
	notRunning.Status = base.DownloadStatusDone
	if err := d.commitStagedTask(notRunning, nil); err != nil {
		t.Fatalf("done task commit = %v", err)
	}
	deleted := newTask()
	deleted.lifetime.deleted.Store(true)
	if err := d.commitStagedTask(deleted, nil); err != nil {
		t.Fatalf("deleted task commit = %v", err)
	}

	emptyOpts := newTask()
	emptyOpts.Meta.Opts = nil
	if err := d.commitStagedTask(emptyOpts, nil); err == nil {
		t.Fatal("staged task without download directory must fail")
	}

	badStage := newTask()
	if err := os.WriteFile(badStage.Meta.StageDir+".file", []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(badStage.Meta.StageDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badStage.Meta.StageDir, []byte("not a dir"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := d.commitStagedTask(badStage, nil); err == nil {
		t.Fatal("staged task whose stage path is a file must fail")
	}
}

func TestDownloader_IncompleteStagingSurvivesAutoCleanup(t *testing.T) {
	payload := bytes.Repeat([]byte("auto-cleanup-"), 4096)
	url, server := startGatedDownloadServer(t, "keep.bin", payload, 32*1024)
	storageDir := t.TempDir()
	downloadDir := t.TempDir()
	incompleteDir := t.TempDir()
	newBolt := func() *Downloader {
		d := NewDownloader(&DownloaderConfig{Storage: NewBoltStorage(storageDir), StorageDir: t.TempDir(), TempDir: t.TempDir()})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		return d
	}

	first := newBolt()
	cfg, err := first.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = downloadDir
	cfg.AutoDeleteMissingFileTasks = true
	cfg.Incomplete = &base.IncompleteConfig{Enabled: true, Dir: incompleteDir, Extension: ".part"}
	if err := first.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	taskID, err := first.CreateDirect(&base.Request{URL: url}, &base.Options{Path: downloadDir})
	if err != nil {
		t.Fatal(err)
	}
	task := first.GetTask(taskID)
	stagedPath := filepath.Join(incompleteDir, taskID, "keep.bin.part")
	waitForNonEmptyFile(t, stagedPath)
	if err := first.Pause(&TaskFilter{IDs: []string{taskID}}); err != nil {
		t.Fatal(err)
	}
	server.releaseAll()
	waitTaskStatus(t, first, task, base.DownloadStatusPause)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := newBolt()
	defer restarted.Close()
	loaded := restarted.GetTask(taskID)
	if loaded == nil {
		t.Fatal("staged task was deleted by startup auto-cleanup")
	}
	if !loaded.Meta.Staged() {
		t.Fatalf("restarted task lost staging meta: %+v", loaded.Meta)
	}
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("staged file was removed: %v", err)
	}
}

func TestCommitStagedTaskPublishesOnlyCurrentStagedFiles(t *testing.T) {
	newTask := func(stageDir, finalDir, optName, resName string, files ...*base.FileInfo) *Task {
		return &Task{
			ID:         "staged-current",
			Status:     base.DownloadStatusRunning,
			lock:       new(sync.Mutex),
			statusLock: new(sync.Mutex),
			lifetime:   &taskLifetime{},
			Meta: &fetcher.FetcherMeta{
				StageDir:    stageDir,
				StageSuffix: ".part",
				Opts:        &base.Options{Path: finalDir, Name: optName},
				Res:         &base.Resource{Name: resName, Files: files},
			},
		}
	}

	t.Run("single file after rename", func(t *testing.T) {
		d := newSetupCategoryDownloader(t)
		stageDir := t.TempDir()
		finalDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(stageDir, "old.bin.part"), []byte("stale"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stageDir, "new.bin.part"), []byte("fresh"), 0644); err != nil {
			t.Fatal(err)
		}
		task := newTask(stageDir, finalDir, "new.bin", "", &base.FileInfo{Name: "old.bin"})
		if err := d.commitStagedTask(task, nil); err != nil {
			t.Fatalf("commitStagedTask: %v", err)
		}
		assertFileContent(t, filepath.Join(finalDir, "new.bin"), []byte("fresh"))
		entries, err := os.ReadDir(finalDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Fatalf("final directory entries = %v, want only new.bin", entries)
		}
		assertNotExists(t, stageDir)
	})

	t.Run("folder after rename", func(t *testing.T) {
		d := newSetupCategoryDownloader(t)
		stageDir := t.TempDir()
		finalDir := t.TempDir()
		for _, dir := range []struct{ folder, content string }{{"oldfolder", "stale"}, {"newfolder", "fresh"}} {
			path := filepath.Join(stageDir, dir.folder, "a.bin.part")
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(dir.content), 0644); err != nil {
				t.Fatal(err)
			}
		}
		task := newTask(stageDir, finalDir, "newfolder", "oldfolder", &base.FileInfo{Name: "a.bin"})
		if err := d.commitStagedTask(task, nil); err != nil {
			t.Fatalf("commitStagedTask: %v", err)
		}
		assertFileContent(t, filepath.Join(finalDir, "newfolder", "a.bin"), []byte("fresh"))
		assertNotExists(t, filepath.Join(finalDir, "oldfolder"))
	})
}
