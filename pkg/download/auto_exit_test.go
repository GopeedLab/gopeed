package download

import "testing"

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

	restored.AutoExitWhenAllDone = false
	if err := second.PutConfig(restored); err != nil {
		t.Fatal(err)
	}
	disabled, err := second.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if disabled.AutoExitWhenAllDone {
		t.Fatal("AutoExitWhenAllDone = true after disabling it")
	}
}
