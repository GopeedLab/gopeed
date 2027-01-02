//go:build web
// +build web

package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/GopeedLab/gopeed/cmd"
	"github.com/GopeedLab/gopeed/internal/webview/goprovider"
	"github.com/GopeedLab/gopeed/pkg/rest/model"
)

//go:embed dist/*
var dist embed.FS

func main() {
	os.Exit(goprovider.RunMainThreadLoop(run))
}

func run() int {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}

	args := parse()
	var webAuth *model.WebAuth
	if isNotBlank(args.Username) && isNotBlank(args.Password) {
		webAuth = &model.WebAuth{
			Username: *args.Username,
			Password: *args.Password,
		}
	}

	var storageDir string
	if args.StorageDir != nil && *args.StorageDir != "" {
		storageDir = *args.StorageDir
	} else {
		exe, err := os.Executable()
		if err != nil {
			panic(err)
		}
		storageDir = filepath.Join(filepath.Dir(exe), "storage")
	}

	tempDir := ""
	if args.TempDir != nil {
		tempDir = *args.TempDir
	}
	cfg := &model.StartConfig{
		Network:           "tcp",
		Address:           fmt.Sprintf("%s:%d", *args.Address, *args.Port),
		Storage:           model.StorageBolt,
		StorageDir:        storageDir,
		TempDir:           tempDir,
		WhiteDownloadDirs: args.WhiteDownloadDirs,
		ApiToken:          *args.ApiToken,
		MCPEnable:         args.MCPEnable,
		DownloadConfig:    args.DownloadConfig,
		ProductionMode:    true,
		WebEnable:         true,
		WebFS:             sub,
		WebFSImmutable:    true,
		WebAuth:           webAuth,
		WebViewProvider:   goprovider.New(),
	}
	if err := cmd.Start(cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func isNotBlank(str *string) bool {
	return str != nil && *str != ""
}
