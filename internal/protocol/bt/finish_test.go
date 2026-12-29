package bt

import (
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
)

func TestFetcher_FinishRestoredTask(t *testing.T) {
	_, build := new(FetcherManager).Restore()
	f := build(&fetcher.FetcherMeta{
		Req:  &base.Request{URL: "./testdata/test.torrent"},
		Opts: &base.Options{},
	}, &fetcherData{})
	f.Setup(controller.NewController())

	if err := f.(fetcher.Finisher).Finish(); err != nil {
		t.Fatalf("Finish() got = %v, want nil", err)
	}
	if err := f.(fetcher.Finisher).Finish(); err != nil {
		t.Fatalf("repeated Finish() got = %v, want nil", err)
	}
	done := make(chan error, 1)
	go func() { done <- f.(fetcher.Uploader).WaitUpload() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WaitUpload() after Finish got = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitUpload() did not return after Finish")
	}
}

func TestFetcher_FinishStopsSeeding(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"": btPayload(32*1024, "finish-seed")}, 0)
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitDone(t, f)
	if !f.torrentReady.Load() {
		t.Fatal("torrent should be active while seeding")
	}

	if err := f.Finish(); err != nil {
		t.Fatalf("Finish() got = %v, want nil", err)
	}
	if f.torrentReady.Load() {
		t.Fatal("torrent remained active after Finish")
	}
	if err := f.Finish(); err != nil {
		t.Fatalf("repeated Finish() got = %v, want nil", err)
	}
	done := make(chan error, 1)
	go func() { done <- f.WaitUpload() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WaitUpload() after Finish got = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitUpload() did not return after Finish")
	}
	fixture.AssertFiles(t, dir)
}
