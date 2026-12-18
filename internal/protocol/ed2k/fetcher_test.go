package ed2k

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/monkeyWie/goed2k"
)

const testLink = "ed2k://|file|cn_windows_10_multi-edition_vl_version_1709_updated_sept_2017_x64_dvd_100090774.iso|4630972416|8867C5E54405FF9452225B66EFEE690A|/"

func TestFetcher_Resolve(t *testing.T) {
	f := (&FetcherManager{}).Build()
	f.Setup(controller.NewController())

	f.Meta().Opts = &base.Options{Path: t.TempDir()}
	err := f.Resolve(&base.Request{URL: testLink})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	meta := f.Meta()
	if meta.Res == nil {
		t.Fatal("Resolve() resource is nil")
	}
	if got, want := meta.Res.Hash, "8867C5E54405FF9452225B66EFEE690A"; got != want {
		t.Fatalf("Resolve() hash = %s, want %s", got, want)
	}
	if got, want := meta.Res.Size, int64(4630972416); got != want {
		t.Fatalf("Resolve() size = %d, want %d", got, want)
	}
	if got, want := meta.Res.Files[0].Name, "cn_windows_10_multi-edition_vl_version_1709_updated_sept_2017_x64_dvd_100090774.iso"; got != want {
		t.Fatalf("Resolve() name = %q, want %q", got, want)
	}
}

func TestFetcherManager_ParseName(t *testing.T) {
	got := (&FetcherManager{}).ParseName(testLink)
	want := "cn_windows_10_multi-edition_vl_version_1709_updated_sept_2017_x64_dvd_100090774.iso"
	if got != want {
		t.Fatalf("ParseName() = %q, want %q", got, want)
	}
}

func TestFetcherPatchKeepsStagedFile(t *testing.T) {
	f := (&FetcherManager{}).Build()
	f.Setup(controller.NewController())
	f.Meta().Opts = &base.Options{Path: t.TempDir(), Name: "old.bin"}
	if err := f.Resolve(&base.Request{URL: testLink}); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	stageDir := t.TempDir()
	f.Meta().StageDir = stageDir
	f.Meta().StageSuffix = ".part"
	oldPath := f.Meta().WriteSingleFilepath()
	if err := os.WriteFile(oldPath, []byte("staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Patch(nil, &base.Options{Name: "new.bin"}); err != nil {
		t.Fatalf("Patch() error = %v", err)
	}
	meta := f.Meta()
	if meta.Opts.Name != "new.bin" {
		t.Fatalf("Opts.Name = %q, want new.bin", meta.Opts.Name)
	}
	// The transfer keeps writing to the staged path it started with; the
	// final name is applied when the staged file is committed.
	got, err := os.ReadFile(oldPath)
	if err != nil {
		t.Fatalf("staged file must not be moved by Patch: %v", err)
	}
	if string(got) != "staged" {
		t.Fatalf("staged file content = %q, want staged", got)
	}
	newPath := meta.WriteSingleFilepath()
	if newPath == oldPath {
		t.Fatalf("staged path did not change: %q", newPath)
	}
	if _, err := os.Stat(newPath); !os.IsNotExist(err) {
		t.Fatalf("Patch must not create the new staged path: %v", err)
	}
}

// localFetcher keeps the ED2K core offline: bootstrap sources stay empty so the
// test never talks to real servers.
func localFetcher(t *testing.T, dir string) (*Fetcher, *FetcherManager) {
	t.Helper()
	fm := &FetcherManager{}
	f, ok := fm.Build().(*Fetcher)
	if !ok {
		t.Fatal("Build() did not return *Fetcher")
	}
	f.Setup(controller.NewController())
	f.config = &config{}
	f.Meta().Opts = &base.Options{Path: dir}
	t.Cleanup(func() { _ = fm.Close() })
	return f, fm
}

// blockingDiskTask stalls the core disk worker until the test releases it, which
// keeps the file release queued by Close pending deterministically.
type blockingDiskTask struct {
	block chan struct{}
}

func (b *blockingDiskTask) Transfer() *goed2k.Transfer {
	return nil
}

func (b *blockingDiskTask) Call() goed2k.AsyncOperationResult {
	<-b.block
	return nil
}

func TestFetcherCloseWaitsForTransferFileRelease(t *testing.T) {
	dir := t.TempDir()
	f, _ := localFetcher(t, dir)

	if err := f.Resolve(&base.Request{URL: testLink}); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if err := f.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	handle := f.currentHandle()
	if !handle.IsValid() {
		t.Fatal("Start() did not register a transfer")
	}
	// A running download keeps the target file open until the core releases it.
	file := handle.GetFile()
	if file == nil {
		t.Fatal("transfer file handle was not opened")
	}
	blocker := &blockingDiskTask{block: make(chan struct{})}
	var releaseOnce sync.Once
	releaseBlock := func() { releaseOnce.Do(func() { close(blocker.block) }) }
	defer releaseBlock()
	f.liveClient().Session().SubmitDiskTask(blocker)

	closed := make(chan error, 1)
	go func() { closed <- f.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Close() = %v before the pending transfer file release was processed", err)
	case <-time.After(300 * time.Millisecond):
	}
	releaseBlock()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close() did not return after the disk queue drained")
	}

	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("transfer file handle still open after Close(): %v", err)
	}
	// Force delete removes the download folder right after Close().
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll() after Close() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, testFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("download file survived force delete: %v", err)
	}
}

func TestFetcherCloseAndPauseAreIdempotent(t *testing.T) {
	f, _ := localFetcher(t, t.TempDir())
	if err := f.Resolve(&base.Request{URL: testLink}); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if err := f.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	// A failed delete pauses the fetcher after Close removed the transfer.
	if err := f.Pause(); err != nil {
		t.Fatalf("Pause() after Close() error = %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
}

func TestFetcherCloseWithoutTransferDoesNotStartClient(t *testing.T) {
	f, fm := localFetcher(t, t.TempDir())
	if err := f.Resolve(&base.Request{URL: testLink}); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if err := f.Pause(); err != nil {
		t.Fatalf("Pause() error = %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if fm.currentClient() != nil {
		t.Fatal("Pause()/Close() started an ED2K client without a transfer")
	}
}

const testFileName = "cn_windows_10_multi-edition_vl_version_1709_updated_sept_2017_x64_dvd_100090774.iso"
