package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/GopeedLab/gopeed/internal/webview/rpcprovider"
	"github.com/GopeedLab/gopeed/pkg/download"
	enginewebview "github.com/GopeedLab/gopeed/pkg/download/engine/webview"
	"github.com/rs/zerolog"
)

type webViewConfig struct {
	provider, network, address, token string
}

func newDownloader(cfg webViewConfig, coreLogs, extensionLogs io.Writer) (*download.Downloader, error) {
	provider, err := newExtensionWebViewProvider(cfg)
	if err != nil {
		return nil, err
	}
	d := download.NewDownloader(&download.DownloaderConfig{WebViewProvider: provider})
	writer := zerolog.ConsoleWriter{Out: coreLogs, TimeFormat: "2006-01-02 15:04:05", NoColor: true}
	d.Logger.Logger = d.Logger.Output(writer)
	writer.Out = extensionLogs
	d.ExtensionLogger.Logger = d.ExtensionLogger.Output(writer)
	if err := d.Setup(); err != nil {
		return nil, err
	}
	return d, nil
}

func loadExtension(d *download.Downloader, dir string, overrides kvFlag) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	ext, err := d.InstallExtensionByFolder(dir, true)
	if err != nil {
		return err
	}
	if len(overrides) == 0 {
		return nil
	}
	settings := make(map[string]any, len(overrides))
	for key, value := range overrides {
		settings[key] = value
	}
	return d.UpdateExtensionSettings(ext.Identity, settings)
}

func eval(d *download.Downloader, script, file string) (any, error) {
	runtime, err := d.NewExtensionEngine(&download.Extension{
		Name: "eval", Author: "gopeed", Title: "Gopeed CLI", Version: "0.0.0", DevMode: true,
	}, nil)
	if err != nil {
		return nil, err
	}
	defer runtime.Close()
	if file != "" {
		return runtime.EvalFile(file)
	}
	return runtime.Eval(script)
}

func newExtensionWebViewProvider(cfg webViewConfig) (enginewebview.Provider, error) {
	switch cfg.provider {
	case "":
		return enginewebview.NewUnavailableProvider(), nil
	case "rpc":
		rpcCfg, err := resolveRPCConfig(cfg)
		if err != nil {
			return nil, err
		}
		return rpcprovider.New(rpcCfg), nil
	default:
		return nil, fmt.Errorf("unsupported webview provider %q", cfg.provider)
	}
}

func resolveRPCConfig(cfg webViewConfig) (enginewebview.RPCConfig, error) {
	network := cfg.network
	address := cfg.address
	if network == "" && address == "" {
		defaultAddress, err := defaultWebViewRPCUnixSocket()
		if err != nil {
			return enginewebview.RPCConfig{}, err
		}
		network = "unix"
		address = defaultAddress
	}
	if network == "" || address == "" {
		return enginewebview.RPCConfig{}, fmt.Errorf("webview rpc requires both network and address")
	}
	return enginewebview.RPCConfig{
		Network: network,
		Address: address,
		Token:   cfg.token,
	}, nil
}

func defaultWebViewRPCUnixSocket() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, "gopeed_webview.sock"), nil
}
