package download

import (
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

func newAutoExitTestDownloader(t *testing.T) *Downloader {
	t.Helper()
	d := NewDownloader(&DownloaderConfig{Storage: NewMemStorage()})
	if err := d.Setup(); err != nil {
		t.Fatal(err)
	}
	return d
}

func setAutoExitConfig(t *testing.T, d *Downloader, enabled bool) {
	t.Helper()
	cfg, err := d.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.AutoExitWhenAllDone = enabled
	if err := d.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func addAutoExitTask(d *Downloader, id string, status base.Status) *Task {
	task := &Task{
		ID:        id,
		Protocol:  "http",
		Meta:      &fetcher.FetcherMeta{Req: &base.Request{URL: "http://example.com/" + id}},
		Status:    status,
		Progress:  &Progress{},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	initTask(task)
	d.lock.Lock()
	d.tasks = append(d.tasks, task)
	d.lock.Unlock()
	return task
}

func TestDownloaderShouldAutoExit(t *testing.T) {
	tests := []struct {
		name    string
		enabled bool
		setup   func(d *Downloader)
		want    bool
	}{
		{
			name:    "disabled keeps the app open",
			enabled: false,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
			},
			want: false,
		},
		{
			name:    "enabled with no tasks does not exit",
			enabled: true,
			setup:   func(d *Downloader) {},
			want:    false,
		},
		{
			name:    "enabled with a done task exits",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
			},
			want: true,
		},
		{
			name:    "error task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
				addAutoExitTask(d, "failed", base.DownloadStatusError)
			},
			want: false,
		},
		{
			name:    "paused task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
				addAutoExitTask(d, "paused", base.DownloadStatusPause)
			},
			want: false,
		},
		{
			name:    "waiting task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
				addAutoExitTask(d, "waiting", base.DownloadStatusWait)
			},
			want: false,
		},
		{
			name:    "running task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "done", base.DownloadStatusDone)
				addAutoExitTask(d, "running", base.DownloadStatusRunning)
			},
			want: false,
		},
		{
			name:    "ready task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				addAutoExitTask(d, "ready", base.DownloadStatusReady)
			},
			want: false,
		},
		{
			name:    "uploading done task keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "seeding", base.DownloadStatusDone)
				task.Uploading = true
			},
			want: false,
		},
		{
			name:    "queued extraction keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "archive", base.DownloadStatusDone)
				task.Progress.ExtractStatus = ExtractStatusQueued
			},
			want: false,
		},
		{
			name:    "waiting archive parts keep the app open",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "archive", base.DownloadStatusDone)
				task.Progress.ExtractStatus = ExtractStatusWaitingParts
			},
			want: false,
		},
		{
			name:    "extracting archive keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "archive", base.DownloadStatusDone)
				task.Progress.ExtractStatus = ExtractStatusExtracting
			},
			want: false,
		},
		{
			name:    "failed extraction keeps the app open",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "archive", base.DownloadStatusDone)
				task.Progress.ExtractStatus = ExtractStatusError
			},
			want: false,
		},
		{
			name:    "finished extraction with done task exits",
			enabled: true,
			setup: func(d *Downloader) {
				task := addAutoExitTask(d, "archive", base.DownloadStatusDone)
				task.Progress.ExtractStatus = ExtractStatusDone
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newAutoExitTestDownloader(t)
			defer d.Clear()
			setAutoExitConfig(t, d, tt.enabled)
			tt.setup(d)
			if got := d.ShouldAutoExit(); got != tt.want {
				t.Fatalf("ShouldAutoExit() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDownloaderAutoExitConfigRoundTrip(t *testing.T) {
	storage := NewMemStorage()
	first := NewDownloader(&DownloaderConfig{Storage: storage})
	if err := first.Setup(); err != nil {
		t.Fatal(err)
	}
	cfg, err := first.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AutoExitWhenAllDone {
		t.Fatal("AutoExitWhenAllDone must default to false")
	}
	cfg.AutoExitWhenAllDone = true
	if err := first.PutConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second := NewDownloader(&DownloaderConfig{Storage: storage})
	if err := second.Setup(); err != nil {
		t.Fatal(err)
	}
	defer second.Clear()
	restored, err := second.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !restored.AutoExitWhenAllDone {
		t.Fatal("AutoExitWhenAllDone was not restored from storage")
	}
	addAutoExitTask(second, "done", base.DownloadStatusDone)
	if !second.ShouldAutoExit() {
		t.Fatal("ShouldAutoExit() = false after restoring enabled config")
	}
	setAutoExitConfig(t, second, false)
	if second.ShouldAutoExit() {
		t.Fatal("ShouldAutoExit() = true after disabling auto exit")
	}
}
