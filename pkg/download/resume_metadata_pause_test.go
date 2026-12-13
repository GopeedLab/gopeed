package download

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	btProtocol "github.com/GopeedLab/gopeed/internal/protocol/bt"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

// writeTestTorrent writes a torrent without trackers and returns its path and
// the magnet link for it, which never gets metadata without peers.
func writeTestTorrent(t *testing.T, name string) (string, string) {
	t.Helper()
	info := metainfo.Info{
		Name:        name,
		PieceLength: 16384,
		Pieces:      make([]byte, 20),
		Files: []metainfo.FileInfo{
			{Path: []string{"a.bin"}, Length: 100},
			{Path: []string{"b.bin"}, Length: 100},
		},
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	mi := metainfo.MetaInfo{InfoBytes: infoBytes}
	path := filepath.Join(t.TempDir(), name+".torrent")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := mi.Write(file); err != nil {
		t.Fatal(err)
	}
	return path, "magnet:?xt=urn:btih:" + mi.HashInfoBytes().HexString()
}

// restoredMagnetDownloader returns a restarted downloader with a single running
// slot and one paused task per name. Each task is resolved, so resuming it skips
// Resolve. The first one is a magnet that still needs metadata.
func restoredMagnetDownloader(t *testing.T, names ...string) (*Downloader, []string) {
	t.Helper()
	storageDir := t.TempDir()
	open := func() *Downloader {
		d := NewDownloader(&DownloaderConfig{Storage: NewBoltStorage(storageDir), StorageDir: storageDir, TempDir: t.TempDir(),
			FetchManagers: []fetcher.FetcherManager{&btProtocol.FetcherManager{}}})
		if err := d.Setup(); err != nil {
			t.Fatal(err)
		}
		return d
	}

	d := open()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxRunning = 1
	// No peer discovery at all, so the magnet stays without metadata and the
	// test does not reach the network.
	cfg.ProtocolConfig["bt"] = map[string]any{"disableDht": true, "disablePex": true,
		"autoUpdateTrackers": false, "trackerSubscribeUrls": []string{}, "customTrackers": []string{}}
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	var ids, magnets []string
	downloadDir := t.TempDir()
	for _, name := range names {
		torrentPath, magnet := writeTestTorrent(t, name)
		id, err := d.CreateDirect(&base.Request{URL: torrentPath}, &base.Options{Path: downloadDir, SelectFiles: []int{1}})
		if err != nil {
			t.Fatal(err)
		}
		waitTaskStarted(t, d, id)
		if err := d.Pause(&TaskFilter{IDs: []string{id}}); err != nil {
			t.Fatal(err)
		}
		ids, magnets = append(ids, id), append(magnets, magnet)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	d = open()
	t.Cleanup(func() { d.Close() })
	d.GetTask(ids[0]).Meta.Req.URL = magnets[0]
	return d, ids
}

// waitTaskStarted waits until the start handler has released the task.
func waitTaskStarted(t *testing.T, d *Downloader, id string) {
	t.Helper()
	task := d.GetTask(id)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		task.lock.Lock()
		resolved := task.Meta.Res != nil && !task.NeedsPreparation
		task.lock.Unlock()
		if resolved {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("task did not start")
}

func within(t *testing.T, what string, fn func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("%s blocked while waiting for metadata", what)
	}
}

func TestPauseDuringRestoredMetadataWait(t *testing.T) {
	d, ids := restoredMagnetDownloader(t, "restored")
	filter := &TaskFilter{IDs: ids}

	// Twice, so a cancelled start can be resumed again.
	for i := 0; i < 2; i++ {
		within(t, "Continue", func() error { return d.Continue(&TaskFilter{IDs: ids}) })
		time.Sleep(500 * time.Millisecond)
		within(t, "Pause", func() error { return d.Pause(filter) })

		task := d.GetTask(ids[0])
		task.lock.Lock()
		status, res, selected := task.Status, task.Meta.Res, task.Meta.Opts.SelectFiles
		task.lock.Unlock()
		if status != base.DownloadStatusPause {
			t.Fatalf("status = %s, want pause", status)
		}
		if res == nil || !reflect.DeepEqual(selected, []int{1}) {
			t.Fatalf("saved resource or selection lost: res=%v selected=%v", res, selected)
		}
	}
}

func TestContinueAnotherTaskDuringRestoredMetadataWait(t *testing.T) {
	d, ids := restoredMagnetDownloader(t, "waiting", "next")

	within(t, "Continue", func() error { return d.Continue(&TaskFilter{IDs: ids[:1]}) })
	time.Sleep(500 * time.Millisecond)
	within(t, "Continue of the second task", func() error { return d.Continue(&TaskFilter{IDs: ids[1:]}) })
	within(t, "GetTasks", func() error { d.GetTasks(); return nil })

	waiting, next := d.GetTask(ids[0]), d.GetTask(ids[1])
	if status := d.taskStatus(waiting); status != base.DownloadStatusWait {
		t.Fatalf("first task status = %s, want wait", status)
	}
	if status := d.taskStatus(next); status != base.DownloadStatusRunning {
		t.Fatalf("second task status = %s, want running", status)
	}
}
