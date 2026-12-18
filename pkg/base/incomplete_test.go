package base

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIncompleteConfig_Defaults(t *testing.T) {
	cfg := (&DownloaderStoreConfig{}).Init()
	if cfg.Incomplete == nil {
		t.Fatal("Init must seed the incomplete config")
	}
	if cfg.Incomplete.Enabled {
		t.Fatal("incomplete staging must be disabled by default")
	}
	if cfg.Incomplete.Extension != IncompleteExtensionDefault {
		t.Fatalf("default extension = %q, want %q", cfg.Incomplete.Extension, IncompleteExtensionDefault)
	}
	if got := cfg.Incomplete.EffectiveExtension(); got != ".part" {
		t.Fatalf("effective extension = %q, want .part", got)
	}
}

func TestIncompleteConfig_JSONRoundTrip(t *testing.T) {
	cfg := (&DownloaderStoreConfig{
		Incomplete: &IncompleteConfig{Enabled: true, Dir: "/cache/incomplete", Extension: ".download"},
	}).Init()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"incomplete":`, `"enabled":true`, `"dir":"/cache/incomplete"`, `"extension":".download"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("json %s misses %s", data, want)
		}
	}
	var decoded DownloaderStoreConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	decoded.Init()
	if decoded.Incomplete == nil || !decoded.Incomplete.Enabled || decoded.Incomplete.Dir != "/cache/incomplete" ||
		decoded.Incomplete.Extension != ".download" {
		t.Fatalf("decoded incomplete = %+v", decoded.Incomplete)
	}
}

func TestIncompleteConfig_EmptyExtensionDefaults(t *testing.T) {
	for _, cfg := range []*IncompleteConfig{nil, {}, {Enabled: true, Dir: "/tmp/inc"}} {
		if got := cfg.EffectiveExtension(); got != ".part" {
			t.Fatalf("EffectiveExtension() = %q, want .part", got)
		}
	}
	if got := (&IncompleteConfig{Extension: "tmp"}).EffectiveExtension(); got != ".tmp" {
		t.Fatalf("EffectiveExtension() = %q, want .tmp", got)
	}
}

func TestIncompleteConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *IncompleteConfig
		wantErr bool
	}{
		{"nil disabled", nil, false},
		{"disabled ignores empty dir", &IncompleteConfig{Enabled: false}, false},
		{"enabled requires dir", &IncompleteConfig{Enabled: true, Dir: " "}, true},
		{"enabled valid with default extension", &IncompleteConfig{Enabled: true, Dir: "/cache/inc"}, false},
		{"enabled valid with custom extension", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: ".tmp"}, false},
		{"extension without dot", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: "part"}, false},
		{"extension with path separator", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: ".p/art"}, true},
		{"extension dot only", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: "."}, true},
		{"extension dot dot", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: ".."}, true},
		{"extension with space", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: ".p art"}, true},
		{"extension too long", &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: "." + strings.Repeat("a", 40)}, true},
		{"dir with nul", &IncompleteConfig{Enabled: true, Dir: "/cache\x00/inc"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestDownloaderStoreConfig_MergeIncomplete(t *testing.T) {
	before := &DownloaderStoreConfig{
		Incomplete: &IncompleteConfig{Enabled: true, Dir: "/cache/inc", Extension: ".part"},
	}
	got := (&DownloaderStoreConfig{}).Merge(before)
	if got.Incomplete != before.Incomplete {
		t.Fatal("nil incomplete config must inherit the previous value")
	}
	override := &IncompleteConfig{Enabled: false}
	got = (&DownloaderStoreConfig{Incomplete: override}).Merge(before)
	if got.Incomplete != override {
		t.Fatal("explicit incomplete config must win over the previous value")
	}
}
