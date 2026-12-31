package download

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/pkg/base"
)

// hlsEpisodeServer serves /<episode>/index.m3u8 playlists whose segment body is
// the episode name. Segment requests wait until release is closed.
func hlsEpisodeServer(t *testing.T, release <-chan struct{}) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		episode, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if file == "index.m3u8" {
			w.Write([]byte("#EXTM3U\n#EXTINF:4,\nseg.ts\n#EXT-X-ENDLIST\n"))
			return
		}
		if r.Method == http.MethodGet {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Write([]byte(episode))
	}))
	t.Cleanup(server.Close)
	return server
}

func hlsTestDownloader(t *testing.T, storage Storage, storageDir string, downloadDir string) *Downloader {
	t.Helper()
	downloader := NewDownloader(&DownloaderConfig{Storage: storage, StorageDir: storageDir})
	if err := downloader.Setup(); err != nil {
		t.Fatal(err)
	}
	cfg, err := downloader.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DownloadDir = downloadDir
	cfg.AutoDeleteMissingFileTasks = true
	if err := downloader.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return downloader
}

// waitForTaskStarted waits until the engine has prepared the task and started
// its fetcher; the running status alone is set before both.
func waitForTaskStarted(t *testing.T, started <-chan string, id string) {
	t.Helper()
	select {
	case got := <-started:
		if got != id {
			t.Fatalf("started task = %s, want %s", got, id)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("task %s did not start", id)
	}
}

func notifyStarted(downloader *Downloader) <-chan string {
	started := make(chan string, 8)
	downloader.Listener(func(event *Event) {
		if event.Key == EventKeyStart {
			started <- event.Task.ID
		}
	})
	return started
}

func TestDownloader_HlsSameNameTasksKeepBothFiles(t *testing.T) {
	release := make(chan struct{})
	server := hlsEpisodeServer(t, release)
	downloadDir := t.TempDir()
	downloader := hlsTestDownloader(t, NewMemStorage(), t.TempDir(), downloadDir)
	defer downloader.Clear()
	started := notifyStarted(downloader)

	episodes := []string{"episode-1", "episode-2", "episode-3"}
	ids := make([]string, len(episodes))
	for i, episode := range episodes {
		id, err := downloader.CreateDirect(&base.Request{URL: server.URL + "/" + episode + "/index.m3u8"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		waitForTaskStarted(t, started, id)
		ids[i] = id
	}
	close(release)

	names := []string{"index.ts", "index (1).ts", "index (2).ts"}
	for i, id := range ids {
		waitForTaskStatus(t, downloader, id, base.DownloadStatusDone, 10*time.Second)
		if got, want := filepath.Clean(downloader.GetTask(id).Meta.SingleFilepath()), filepath.Join(downloadDir, names[i]); got != want {
			t.Errorf("%s saved as %s, want %s", episodes[i], got, want)
		}
		data, err := os.ReadFile(downloader.GetTask(id).Meta.SingleFilepath())
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != episodes[i] {
			t.Errorf("%s content = %q", episodes[i], data)
		}
	}
}

func TestDownloader_HlsPausedTaskSurvivesRestart(t *testing.T) {
	release := make(chan struct{})
	server := hlsEpisodeServer(t, release)
	downloadDir, storageDir := t.TempDir(), t.TempDir()
	downloader := hlsTestDownloader(t, NewBoltStorage(storageDir), storageDir, downloadDir)
	started := notifyStarted(downloader)

	id, err := downloader.CreateDirect(&base.Request{URL: server.URL + "/episode/index.m3u8"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForTaskStarted(t, started, id)
	if err := downloader.Pause(&TaskFilter{IDs: []string{id}}); err != nil {
		t.Fatal(err)
	}
	if err := downloader.Close(); err != nil {
		t.Fatal(err)
	}
	close(release)

	// AutoDeleteMissingFileTasks drops tasks whose file is missing on startup.
	restarted := hlsTestDownloader(t, NewBoltStorage(storageDir), storageDir, downloadDir)
	defer restarted.Clear()
	if restarted.GetTask(id) == nil {
		t.Fatal("paused task was removed on restart")
	}
	if err := restarted.Continue(&TaskFilter{IDs: []string{id}}); err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, restarted, id, base.DownloadStatusDone, 10*time.Second)
	data, err := os.ReadFile(filepath.Join(downloadDir, "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "episode" {
		t.Errorf("content = %q", data)
	}
}

func TestDownloader_HlsDeleteUnfinishedTask(t *testing.T) {
	release := make(chan struct{})
	server := hlsEpisodeServer(t, release)
	downloadDir := t.TempDir()
	downloader := hlsTestDownloader(t, NewMemStorage(), t.TempDir(), downloadDir)
	defer downloader.Clear()
	started := notifyStarted(downloader)

	var ids []string
	for _, episode := range []string{"finished", "deleted", "deleted-with-files", "renamed"} {
		id, err := downloader.CreateDirect(&base.Request{URL: server.URL + "/" + episode + "/index.m3u8"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		waitForTaskStarted(t, started, id)
		ids = append(ids, id)
	}
	if err := downloader.Pause(&TaskFilter{IDs: ids[1:]}); err != nil {
		t.Fatal(err)
	}
	close(release)
	waitForTaskStatus(t, downloader, ids[0], base.DownloadStatusDone, 10*time.Second)

	// None of the unfinished tasks may touch the finished file or leave an
	// empty output behind.
	if err := downloader.Delete(&TaskFilter{IDs: ids[1:2]}, false); err != nil {
		t.Fatal(err)
	}
	if err := downloader.Delete(&TaskFilter{IDs: ids[2:3]}, true); err != nil {
		t.Fatal(err)
	}
	if err := downloader.Patch(ids[3], nil, &base.Options{Name: "renamed.ts"}); err != nil {
		t.Fatal(err)
	}
	if err := downloader.Continue(&TaskFilter{IDs: ids[3:]}); err != nil {
		t.Fatal(err)
	}
	waitForTaskStatus(t, downloader, ids[3], base.DownloadStatusDone, 10*time.Second)
	if err := downloader.Delete(&TaskFilter{IDs: ids[3:]}, true); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(downloadDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "index.ts" {
		t.Fatalf("download dir = %v, want only index.ts", entries)
	}
	data, err := os.ReadFile(filepath.Join(downloadDir, "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "finished" {
		t.Errorf("content = %q", data)
	}
}
