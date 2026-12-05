//go:build webview && cgo

package main

import (
	"github.com/GopeedLab/gopeed/internal/webview/goprovider"
	"github.com/GopeedLab/gopeed/pkg/download/engine/webview"
)

func localWebViewProvider() webview.Provider { return goprovider.New() }

func runExtensionCommand(args []string) int {
	return goprovider.RunMainThreadLoop(func() int { return runExt(args) })
}
