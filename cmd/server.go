package cmd

import (
	_ "embed"
	"fmt"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/rest"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

//go:embed banner.txt
var banner string

func Start(cfg *model.StartConfig) error {
	srv, listener, err := rest.BuildServer(cfg)
	if err != nil {
		return err
	}
	fmt.Println(banner)
	if rest.Downloader.IsFirstLoad() {
		var fallback string
		if base.InDocker == "true" {
			fallback = filepath.Join(filepath.Dir(cfg.StorageDir), "Downloads")
		} else if home, err := os.UserHomeDir(); err == nil {
			fallback = filepath.Join(home, "Downloads")
		}
		if err := rest.Downloader.InitServerConfig(cfg.DownloadConfig, fallback); err != nil {
			listener.Close()
			return err
		}
	}
	watchExit()

	fmt.Printf("Server start success on http://%s\n", listener.Addr().String())
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func watchExit() {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigs
		fmt.Printf("Server is shutting down due to signal: %s\n", sig)
		rest.Downloader.Close()
		os.Exit(0)
	}()
}
