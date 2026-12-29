package bt

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/GopeedLab/gopeed/internal/controller"
	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	btprotocol "github.com/GopeedLab/gopeed/pkg/protocol/bt"
	"github.com/anacrolix/torrent"
	pp "github.com/anacrolix/torrent/peer_protocol"
	"golang.org/x/time/rate"
)

type btDownloadHarness struct {
	*Fetcher
	pendingRequests atomic.Int64
}

// These tests exercise the BT fetcher, native storage and real peer protocol.
// All content is generated locally and served by a loopback seeder.
func btDownloadFetcher(t *testing.T, f fetcher.Fetcher) *btDownloadHarness {
	t.Helper()
	if f == nil {
		f = new(FetcherManager).Build()
	}
	ctl := controller.NewController()
	ctl.GetConfig = func(v any) {
		encoded, err := json.Marshal(new(FetcherManager).DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, v); err != nil {
			t.Fatal(err)
		}
	}
	f.Setup(ctl)
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		if err := closeClient(); err != nil {
			t.Error(err)
		}
	})
	h := &btDownloadHarness{Fetcher: f.(*Fetcher)}
	// Keep the test client on loopback and observe real cancellation replies.
	// Waiting for them avoids the pinned library's immediate cancel/resume
	// request scheduling bug, without relying on arbitrary sleep durations.
	cfg = torrent.TestingConfig(t)
	cfg.DisableTrackers = false
	cfg.Seed = true
	cfg.DisableUTP = true
	cfg.DisableIPv6 = true
	cfg.DisableWebtorrent = true
	cfg.KeepAliveTimeout = time.Minute
	cfg.MaxAllocPeerRequestDataPerConn = 1 << 20
	cfg.Callbacks.SentRequest = []func(torrent.PeerRequestEvent){func(torrent.PeerRequestEvent) {
		h.pendingRequests.Add(1)
	}}
	cfg.Callbacks.ReadMessage = func(_ *torrent.PeerConn, msg *pp.Message) {
		if !msg.Keepalive && (msg.Type == pp.Piece || msg.Type == pp.Reject) {
			h.pendingRequests.Add(-1)
		}
	}
	var err error
	client, err = torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func btResolve(t *testing.T, f *btDownloadHarness, source string) {
	t.Helper()
	if err := f.Resolve(&base.Request{URL: source}); err != nil {
		t.Fatal(err)
	}
}

func btStart(t *testing.T, f *btDownloadHarness) {
	t.Helper()
	if err := f.Start(); err != nil {
		t.Fatal(err)
	}
}

func btAwaitDone(t *testing.T, f *btDownloadHarness) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f.Wait() }()
	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("BT download failed: %v", err)
		}
		if !f.isDone() {
			t.Fatal("Wait returned before selected files were verified")
		}
	case <-timeout.C:
		var status strings.Builder
		client.WriteStatus(&status)
		t.Log(status.String())
		t.Fatalf("BT download did not finish: progress=%v stats=%+v pieces=%+v peers=%+v", f.Progress(), f.torrent.Stats(), f.torrent.PieceStateRuns(), f.Stats().Runtime)
	}
}

func btAwaitPartial(t *testing.T, f *btDownloadHarness) {
	t.Helper()
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			progress := f.Progress().TotalDownloaded()
			if progress >= 32*1024 && progress < f.Meta().Res.Size {
				return
			}
		case <-timeout.C:
			t.Fatal("BT transfer did not reach partial progress")
		}
	}
}

func btPause(t *testing.T, f *btDownloadHarness) {
	t.Helper()
	if err := f.Pause(); err != nil {
		t.Fatal(err)
	}
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		if f.pendingRequests.Load() == 0 {
			// The message callback runs under the client lock. Acquiring that
			// lock ensures the final cancellation reply has finished processing.
			client.Stats()
			return
		}
		select {
		case <-ticker.C:
		case <-timeout.C:
			t.Fatal("peer did not acknowledge cancelled requests")
		}
	}
}

func TestBTDownloadSources(t *testing.T) {
	for _, kind := range []string{"magnet", "torrent", "file URI", "data URI"} {
		t.Run(kind, func(t *testing.T) {
			fixture := newBTFixture(t, map[string][]byte{"": btPayload(96*1024, kind)}, 0)
			source := fixture.Magnet
			switch kind {
			case "torrent":
				source = fixture.TorrentFile
			case "file URI":
				source = fixture.FileURI()
			case "data URI":
				source = fixture.DataURI
			}
			f := btDownloadFetcher(t, nil)
			btResolve(t, f, source)
			if f.Meta().Opts != nil {
				t.Fatal("Resolve assigned download options")
			}
			f.storage.mu.RLock()
			bound := f.storage.owner != nil
			f.storage.mu.RUnlock()
			if bound {
				t.Fatal("Resolve bound download storage")
			}
			resolvedTorrent := f.torrent
			dir := filepath.Join(t.TempDir(), "chosen-after-resolve")
			f.Meta().Opts = &base.Options{Path: dir}
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Fatalf("output directory exists before Start: %v", err)
			}
			btStart(t, f)
			if f.torrent != resolvedTorrent {
				t.Fatal("Start replaced the resolved torrent")
			}
			btAwaitDone(t, f)
			fixture.AssertFiles(t, dir)
		})
	}
}

func TestBTDirectDownloadWithExtraTrackers(t *testing.T) {
	for _, source := range []string{"request", "config", "subscription"} {
		t.Run(source, func(t *testing.T) {
			fixture := makeBTFixture(t, map[string][]byte{
				"a.bin":        btPayload(20*1024, "direct-a"),
				"nested/b.bin": btPayload(48*1024, "direct-b"),
			}, 0, false, false)
			magnet, err := url.Parse(fixture.Magnet)
			if err != nil {
				t.Fatal(err)
			}
			query := magnet.Query()
			query.Del("tr")
			query.Del("x.pe")
			magnet.RawQuery = query.Encode()
			req := &base.Request{URL: magnet.String()}
			f := btDownloadFetcher(t, nil)
			if source == "request" {
				req.Extra = &btprotocol.ReqExtra{Trackers: []string{fixture.TrackerURL}}
			} else {
				backendConfig := new(FetcherManager).DefaultConfig().(*config)
				if source == "config" {
					backendConfig.CustomTrackers = []string{fixture.TrackerURL}
				} else {
					backendConfig.TrackerSubscribeURLs = []string{"https://subscription.example/list"}
					backendConfig.State.TrackerSources[backendConfig.TrackerSubscribeURLs[0]] = []string{fixture.TrackerURL}
				}
				f.ctl.GetConfig = func(dst any) {
					raw, err := json.Marshal(backendConfig)
					if err != nil {
						t.Error(err)
						return
					}
					if err := json.Unmarshal(raw, dst); err != nil {
						t.Error(err)
					}
				}
			}
			// CreateDirect supplies options before Downloader resolves the task.
			dir := filepath.Join(t.TempDir(), "direct-download")
			opts := &base.Options{Path: dir, SelectFiles: []int{}}
			f.Meta().Opts = opts
			resolved := make(chan error, 1)
			go func() { resolved <- f.Resolve(req) }()
			select {
			case err := <-resolved:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				f.torrentDropFunc()
				<-resolved
				t.Fatal("direct magnet download did not obtain metadata from its extra tracker")
			}
			if f.Meta().Opts != opts || len(opts.SelectFiles) != len(fixture.Files) {
				t.Fatal("resolution lost direct download options or did not select all files")
			}
			btStart(t, f)
			btAwaitDone(t, f)
			fixture.AssertFiles(t, dir)
		})
	}
}

func TestBTDownloadSelectedFiles(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{
		"a.bin": btPayload(20*1024, "a"), "nested/b.bin": btPayload(48*1024, "b"),
	}, 0)
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	selected := -1
	for i, file := range f.Meta().Res.Files {
		if file.Name == "b.bin" {
			selected = i
		}
	}
	if selected < 0 {
		t.Fatal("selected file absent from metadata")
	}
	f.Meta().Opts = &base.Options{Path: dir}
	if err := f.Patch(nil, &base.Options{SelectFiles: []int{selected}}); err != nil {
		t.Fatal(err)
	}
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir, filepath.Join("bundle", "nested", "b.bin"))
	if _, err := os.Stat(filepath.Join(dir, "bundle", "a.bin")); !os.IsNotExist(err) {
		t.Fatalf("unselected output remains: %v", err)
	}
	if f.Meta().Res.Size != 48*1024 {
		t.Fatal("selected resource size is incorrect")
	}
	if downloaded := f.Progress().TotalDownloaded(); downloaded != 48*1024 || f.ReceivedBytes() <= downloaded {
		t.Fatalf("selected progress = %d, received traffic = %d; want 48 KiB of progress and traffic across the shared piece", downloaded, f.ReceivedBytes())
	}
}

func TestBTProgressOnlyCountsVerifiedFileBytes(t *testing.T) {
	const fileSize = 56 * 1024
	fixture := makeBTFixtureWithPieceSize(t, map[string][]byte{
		"a.bin": btPayload(fileSize, "verified-a"),
		"b.bin": btPayload(fileSize, "verified-b"),
	}, 16*1024, false, true, 64*1024)
	f := btDownloadFetcher(t, nil)
	btResolve(t, f, fixture.Magnet)
	dir := t.TempDir()
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	deadline := time.Now().Add(8 * time.Second)
	for f.torrent.Files()[0].BytesCompleted() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	btPause(t, f)
	if f.torrent.Files()[0].BytesCompleted() == 0 || f.torrent.Piece(0).State().Complete {
		t.Fatal("expected some received bytes in a piece that is still incomplete")
	}
	if f.ReceivedBytes() == 0 {
		t.Fatal("received traffic must be visible before a piece is verified")
	}
	if progress := f.Progress(); len(progress) != 2 || progress[0] != 0 {
		t.Errorf("progress before the first file's piece is verified = %v, want zero for the first file", progress)
	}
	fixture.Limiter.SetLimit(rate.Inf)
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
	progress := f.Progress()
	if len(progress) != 2 || progress[0] != fileSize || progress[1] != fileSize {
		t.Fatalf("verified progress at completion = %v, want %d for each file", progress, fileSize)
	}
}

func TestBTUploadedBytesSamplesLiveTraffic(t *testing.T) {
	payload := btPayload(48*1024, "upload-counter")
	fixture := newBTFixture(t, map[string][]byte{"": payload}, 0)
	const saved = 1024
	f := &Fetcher{
		torrent:       fixture.Torrent,
		data:          &fetcherData{SeedBytes: saved},
		seedBaseBytes: saved,
	}
	f.torrentReady.Store(true)
	f.torrentUpload.Store(true)

	downloadFromSeed(t, fixture, fixture.Seeder)
	if got, want := f.UploadedBytes(), int64(saved+len(payload)); got != want {
		t.Fatalf("uploaded bytes = %d, want %d including the saved bytes", got, want)
	}
}

func downloadFromSeed(t *testing.T, fixture *btFixture, seeder *torrent.Client) {
	t.Helper()
	cfg := torrent.TestingConfig(t)
	cfg.DataDir = t.TempDir()
	cfg.DisableTrackers = true
	cfg.DisableUTP = true
	cfg.DisableIPv6 = true
	peer, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { peer.Close() })
	download, _, err := peer.AddTorrentSpec(torrent.TorrentSpecFromMetaInfo(fixture.MetaInfo))
	if err != nil {
		t.Fatal(err)
	}
	download.AddPeers([]torrent.PeerInfo{{Addr: seeder.ListenAddrs()[0]}})
	download.DownloadAll()
	select {
	case <-download.Complete().On():
	case <-time.After(10 * time.Second):
		t.Fatal("loopback peer did not complete")
	}
}

func TestBTRestoreSeedAcrossFiles(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"first": btPayload(1234, "first"), "nested/second": btPayload(20000, "second")}, 0)
	f := btDownloadFetcher(t, nil)
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: t.TempDir()}
	btStart(t, f)
	btAwaitDone(t, f)
	checkpoint := btStore(t, f)
	btCloseForRestart(t, f)
	restored := btRestore(t, checkpoint)
	if err := restored.Upload(); err != nil {
		t.Fatal(err)
	}
	downloadFromSeed(t, fixture, client)
}

func TestBTPauseAndResume(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"": btPayload(512*1024, "pause")}, 64*1024)
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitPartial(t, f)
	btPause(t, f)
	resolvedTorrent := f.torrent
	fixture.Limiter.SetLimit(rate.Inf)
	// Once cancelled requests have settled, no more data should arrive.
	stats := f.torrent.Stats()
	readWhilePaused := stats.BytesReadData.Int64()
	time.Sleep(200 * time.Millisecond)
	stats = f.torrent.Stats()
	if stats.BytesReadData.Int64() != readWhilePaused || f.isDone() {
		t.Fatal("data download continued while paused")
	}
	btStart(t, f)
	if f.torrent != resolvedTorrent {
		t.Fatal("resume replaced the resolved torrent")
	}
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
}

type btFetcherCheckpoint struct {
	Meta *fetcher.FetcherMeta `json:"meta"`
	Data json.RawMessage      `json:"data"`
}

func btStore(t *testing.T, f *btDownloadHarness) []byte {
	t.Helper()
	data, err := new(FetcherManager).Store(f.Fetcher)
	if err != nil {
		t.Fatal(err)
	}
	encodedData, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(btFetcherCheckpoint{Meta: f.Meta(), Data: encodedData})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func btRestore(t *testing.T, encoded []byte) *btDownloadHarness {
	t.Helper()
	var checkpoint btFetcherCheckpoint
	if err := json.Unmarshal(encoded, &checkpoint); err != nil {
		t.Fatal(err)
	}
	data, restore := new(FetcherManager).Restore()
	if err := json.Unmarshal(checkpoint.Data, data); err != nil {
		t.Fatal(err)
	}
	return btDownloadFetcher(t, restore(checkpoint.Meta, data))
}

func btCloseForRestart(t *testing.T, f *btDownloadHarness) {
	t.Helper()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := new(FetcherManager).Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBTColdStartResume(t *testing.T) {
	for _, kind := range []string{"v1", "hybrid"} {
		t.Run(kind, func(t *testing.T) {
			var fixture *btFixture
			if kind == "hybrid" {
				fixture = newBTHybridFixture(t, btPayload(512*1024, "restart-hybrid"))
				fixture.Limiter.SetLimit(64 * 1024)
			} else {
				fixture = newBTFixture(t, map[string][]byte{"": btPayload(512*1024, "restart")}, 64*1024)
			}
			f := btDownloadFetcher(t, nil)
			dir := t.TempDir()
			btResolve(t, f, fixture.Magnet)
			f.Meta().Opts = &base.Options{Path: dir}
			btStart(t, f)
			btAwaitPartial(t, f)
			btPause(t, f)
			checkpoint := btStore(t, f)
			hash := f.Meta().Res.Hash
			btCloseForRestart(t, f)
			seedStats := fixture.Torrent.Stats()
			sentBeforeRestart := seedStats.BytesWrittenData.Int64()
			restored := btRestore(t, checkpoint)
			if restored.Meta().Opts.Path != dir || restored.Meta().Res.Hash != hash {
				t.Fatal("download directory or hash was lost")
			}
			fixture.Limiter.SetLimit(rate.Inf)
			btStart(t, restored)
			btAwaitDone(t, restored)
			fixture.AssertFiles(t, dir)
			seedStats = fixture.Torrent.Stats()
			if sent := seedStats.BytesWrittenData.Int64() - sentBeforeRestart; sent >= 512*1024 {
				t.Fatalf("restart redownloaded the entire file: %d bytes", sent)
			}
		})
	}
}

func TestBTDownloadHybrid(t *testing.T) {
	fixture := newBTHybridFixture(t, btPayload(80*1024, "hybrid-v2"))
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
}

func TestBTRepairCorruptedExistingFile(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"": btPayload(128*1024, "repair")}, 0)
	dir := t.TempDir()
	damaged := append([]byte(nil), fixture.Files["payload.bin"]...)
	damaged[20000] ^= 0xff
	if err := os.WriteFile(filepath.Join(dir, "payload.bin"), damaged, 0600); err != nil {
		t.Fatal(err)
	}
	f := btDownloadFetcher(t, nil)
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
}

func TestBTDownloadExistingFinalAndPartConflictDoesNotReportDone(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"": btPayload(128*1024, "conflict")}, 0)
	dir := t.TempDir()
	finalPath := filepath.Join(dir, "payload.bin")
	partPath := finalPath + ".part"
	damaged := append([]byte(nil), fixture.Files["payload.bin"]...)
	damaged[20000] ^= 0xff
	if err := os.WriteFile(finalPath, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	stale := btPayload(len(damaged), "stale-part")
	if err := os.WriteFile(partPath, stale, 0600); err != nil {
		t.Fatal(err)
	}
	f := btDownloadFetcher(t, nil)
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	startErr := f.Start()
	if startErr == nil {
		done := make(chan error, 1)
		go func() { done <- f.Wait() }()
		select {
		case err := <-done:
			if err == nil && f.isDone() {
				t.Fatalf("conflicting final and .part reported done; final content correct=%v, part exists=%v", bytes.Equal(mustReadFile(t, finalPath), fixture.Files["payload.bin"]), fileExists(partPath))
			}
			t.Fatalf("Start succeeded and Wait returned %v; want final/.part conflict rejected", err)
		case <-time.After(10 * time.Second):
			t.Fatal("Start succeeded and Wait did not finish; want final/.part conflict rejected")
		}
	}
	if !errors.Is(startErr, os.ErrExist) {
		t.Fatalf("Start error = %v, want file-exists conflict", startErr)
	}
	if got := mustReadFile(t, finalPath); !bytes.Equal(got, damaged) {
		t.Fatal("existing final file was modified")
	}
	if got := mustReadFile(t, partPath); !bytes.Equal(got, stale) {
		t.Fatal("existing part file was modified")
	}
}

func TestBTDownloadConflictRetryRecovers(t *testing.T) {
	for _, tc := range []struct {
		name    string
		resolve func(t *testing.T, finalPath, partPath string, correct []byte)
	}{
		{
			name: "remove part and restore correct final",
			resolve: func(t *testing.T, finalPath, partPath string, correct []byte) {
				if err := os.Remove(partPath); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(finalPath, correct, 0600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "remove conflicting final and keep part",
			resolve: func(t *testing.T, finalPath, _ string, _ []byte) {
				if err := os.Remove(finalPath); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newBTFixture(t, map[string][]byte{"": btPayload(128*1024, "conflict-retry")}, 0)
			dir := t.TempDir()
			finalPath := filepath.Join(dir, "payload.bin")
			partPath := finalPath + ".part"
			damaged := append([]byte(nil), fixture.Files["payload.bin"]...)
			damaged[20000] ^= 0xff
			if err := os.WriteFile(finalPath, damaged, 0600); err != nil {
				t.Fatal(err)
			}
			stale := btPayload(len(damaged), "stale-part")
			if err := os.WriteFile(partPath, stale, 0600); err != nil {
				t.Fatal(err)
			}
			f := btDownloadFetcher(t, nil)
			btResolve(t, f, fixture.Magnet)
			f.Meta().Opts = &base.Options{Path: dir}
			if err := f.Start(); !errors.Is(err, os.ErrExist) {
				t.Fatalf("first Start error = %v, want file-exists conflict", err)
			}
			if err := f.Start(); !errors.Is(err, os.ErrExist) {
				t.Fatalf("retry before resolving conflict = %v, want file-exists conflict", err)
			}
			if got := mustReadFile(t, finalPath); !bytes.Equal(got, damaged) {
				t.Fatal("existing final file was modified")
			}
			if got := mustReadFile(t, partPath); !bytes.Equal(got, stale) {
				t.Fatal("existing part file was modified")
			}
			tc.resolve(t, finalPath, partPath, fixture.Files["payload.bin"])
			btStart(t, f)
			btAwaitDone(t, f)
			fixture.AssertFiles(t, dir)
			if fileExists(partPath) {
				t.Fatal("part file remains after retry completed")
			}
		})
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestBTPatchSelectionWhilePaused(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"a.bin": btPayload(256*1024, "patch-a"), "b.bin": btPayload(256*1024, "patch-b")}, 64*1024)
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir, SelectFiles: []int{0}}
	btStart(t, f)
	btAwaitPartial(t, f)
	btPause(t, f)
	if err := f.Patch(nil, &base.Options{SelectFiles: []int{1}}); err != nil {
		t.Fatal(err)
	}
	fixture.Limiter.SetLimit(rate.Inf)
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir, filepath.Join("bundle", "b.bin"))
	for _, suffix := range []string{"", ".part"} {
		if _, err := os.Stat(filepath.Join(dir, "bundle", "a.bin") + suffix); !os.IsNotExist(err) {
			t.Fatalf("unselected output remains: %v", err)
		}
	}
}

func TestBTDownloadMultiFileWithEmptyFile(t *testing.T) {
	fixture := newBTFixture(t, map[string][]byte{"empty.txt": {}, "nested/data.bin": btPayload(48*1024, "empty-file")}, 0)
	f := btDownloadFetcher(t, nil)
	dir := t.TempDir()
	btResolve(t, f, fixture.Magnet)
	f.Meta().Opts = &base.Options{Path: dir}
	btStart(t, f)
	btAwaitDone(t, f)
	fixture.AssertFiles(t, dir)
}

func TestBTRestoreSeedOnly(t *testing.T) {
	for _, mode := range []string{"missing", "missing directory", "edited", "replaced", "extended", "intact"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newBTFixture(t, map[string][]byte{"": btPayload(128*1024, "seed-only")}, 0)
			f := btDownloadFetcher(t, nil)
			dir := t.TempDir()
			btResolve(t, f, fixture.Magnet)
			f.Meta().Opts = &base.Options{Path: dir}
			btStart(t, f)
			btAwaitDone(t, f)
			checkpoint := btStore(t, f)
			btCloseForRestart(t, f)
			path := filepath.Join(dir, "payload.bin")
			data := mustReadFile(t, path)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "edited":
				data[20000] ^= 0xff
			case "replaced":
				data = []byte("my own file")
			case "extended":
				data = append(data, '!')
			}
			if mode == "missing directory" {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
			} else if mode != "missing" {
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			restored := btRestore(t, checkpoint)
			stats := fixture.Torrent.Stats()
			before := stats.BytesWrittenData.Int64()
			restored.ctl.GetConfig = func(any) {}
			restored.config.SeedTime = 1
			restored.config.SeedRatio = 0
			if err := restored.Upload(); err != nil {
				t.Fatal(err)
			}
			if mode == "intact" && !restored.isDone() {
				t.Fatal("intact seed not verified")
			}
			select {
			case <-restored.uploadDoneCh:
			case <-time.After(5 * time.Second):
				t.Fatal("seed limit did not stop restored upload")
			}
			stats = fixture.Torrent.Stats()
			if got := stats.BytesWrittenData.Int64() - before; got != 0 {
				t.Fatalf("downloaded %d bytes while seeding", got)
			}
			entries, err := os.ReadDir(dir)
			if mode == "missing directory" {
				if !os.IsNotExist(err) {
					t.Fatalf("expected missing directory, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "missing" {
				if len(entries) != 0 {
					t.Fatalf("recreated files: %v", entries)
				}
			} else if len(entries) != 1 || !bytes.Equal(mustReadFile(t, path), data) {
				t.Fatalf("modified seed files: %v", entries)
			}
		})
	}
}
