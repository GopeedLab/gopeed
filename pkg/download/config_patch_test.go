package download

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	btProtocol "github.com/GopeedLab/gopeed/internal/protocol/bt"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

func TestPatchConfig(t *testing.T) {
	d := protocolConfigDownloader(t, nil, &btProtocol.FetcherManager{})
	seedBTState(t, d)
	state := protocolObject(t, d, "bt")["state"]
	for _, patch := range []string{
		`{"downloadDir":"old","maxRunning":7,"api":{"enable":true,"token":"old","mcpEnable":true},"extra":{"history":["a","b"],"nested":{"keep":true,"drop":true}}}`,
		`{"downloadDir":"","maxRunning":0,"api":{"enable":false,"token":""},"extra":{"history":[],"nested":{"drop":null}},"protocolConfig":{"bt":{"state":null,"listenPort":6881}}}`,
	} {
		if err := d.PatchConfig([]byte(patch)); err != nil {
			t.Fatal(err)
		}
	}
	cfg, _ := d.GetConfig()
	if cfg.DownloadDir != "" || cfg.MaxRunning != 0 || cfg.API.Enable || cfg.API.Token != "" || !cfg.API.MCPEnable {
		t.Fatal(cfg)
	}
	if !reflect.DeepEqual(cfg.Extra, map[string]any{"history": []any{}, "nested": map[string]any{"keep": true}}) {
		t.Fatal(cfg.Extra)
	}
	bt := protocolObject(t, d, "bt")
	if !reflect.DeepEqual(bt["state"], state) || bt["listenPort"] != float64(6881) {
		t.Fatal(bt)
	}
	var persisted base.DownloaderStoreConfig
	if ok, err := d.storage.Get(bucketConfig, "config", &persisted); err != nil || !ok || !reflect.DeepEqual(cfg, util.DeepClone(&persisted)) {
		t.Fatalf("persisted config mismatch: %v %+v", err, persisted)
	}
}

func TestPatchConfigAtomicFailure(t *testing.T) {
	d := protocolConfigDownloader(t, nil, &btProtocol.FetcherManager{})
	before, _ := d.GetConfig()
	reject := func(patch string) {
		t.Helper()
		if err := d.PatchConfig([]byte(patch)); err == nil {
			t.Fatalf("accepted %s", patch)
		}
		if got, _ := d.GetConfig(); !reflect.DeepEqual(got, before) {
			t.Fatalf("published %s", patch)
		}
	}
	for _, patch := range []string{
		`null`,
		`[]`,
		`{}{}`,
		`{"api":null}`,
		`{"downloadDir":"changed","maxRunning":"x"}`,
		`{"downloadDir":"changed","protocolConfig":{"bad":{}}}`,
		`{"downloadDir":"changed","protocolConfig":{"bt":{"listenPort":"bad"}}}`,
		`{"maxRunning":1,"httpHeaderRules":[{"pattern":"example.org","headers":{"X-Test":"bad\r\nvalue"}}]}`,
		`{"downloadDir":"changed","githubMirror":{"mirrors":[{"url":"invalid"}]}}`,
	} {
		reject(patch)
	}
	d.storage = &rejectedConfigStorage{Storage: d.storage}
	reject(`{"downloadDir":"changed","maxRunning":1}`)
}

func TestPatchConfigConcurrentWriters(t *testing.T) {
	d := protocolConfigDownloader(t, nil, &btProtocol.FetcherManager{})
	var wg sync.WaitGroup
	patches := []string{`{"api":{"enable":true,"token":"secret","mcpEnable":true}}`, `{"extra":{"windowState":{"width":1024}}}`, `{"extra":{"windowState":{"height":768}}}`}
	for i := 0; i < 20; i++ {
		patches = append(patches, fmt.Sprintf(`{"extra":{"key%d":true}}`, i))
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := d.persistDefaultPath("/chosen"); err != nil {
			t.Error(err)
		}
	}()
	for _, patch := range patches {
		wg.Add(1)
		go func(patch string) {
			defer wg.Done()
			if err := d.PatchConfig([]byte(patch)); err != nil {
				t.Error(err)
			}
		}(patch)
	}
	wg.Wait()
	cfg, _ := d.GetConfig()
	if cfg.DownloadDir != "/chosen" || !cfg.API.Enable || !cfg.API.MCPEnable || cfg.API.Token != "secret" || len(cfg.Extra) != 21 || !reflect.DeepEqual(cfg.Extra["windowState"], map[string]any{"width": float64(1024), "height": float64(768)}) {
		t.Fatalf("lost update: %+v %+v", cfg.API, cfg.Extra)
	}
}

func TestInitServerConfigDoesNotReplaceLaterWrites(t *testing.T) {
	d := protocolConfigDownloader(t, nil, &btProtocol.FetcherManager{})
	d.cfg.FirstLoad = true
	defaults := &base.DownloaderStoreConfig{MaxRunning: 12}
	if err := d.InitServerConfig(defaults, "/fallback"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := d.GetConfig()
	if cfg.DownloadDir != "/fallback" || len(cfg.Categories) == 0 || cfg.MaxRunning != 12 || defaults.DownloadDir != "" {
		t.Fatal(cfg)
	}
	if err := d.PatchConfig([]byte(`{"downloadDir":"/chosen","api":{"token":"new"},"maxRunning":3}`)); err != nil {
		t.Fatal(err)
	}
	if err := d.InitServerConfig(defaults, "/fallback"); err != nil {
		t.Fatal(err)
	}
	cfg, _ = d.GetConfig()
	if cfg.DownloadDir != "/chosen" || cfg.API.Token != "new" || cfg.MaxRunning != 3 {
		t.Fatal(cfg)
	}
}
