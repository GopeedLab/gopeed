//go:build webview && cgo

package main

import (
	"github.com/GopeedLab/gopeed/internal/webview/goprovider"
	"github.com/GopeedLab/gopeed/pkg/download/engine/webview"
)

func localWebViewProvider() webview.Provider { return goprovider.New() }

func runMainThread(run func() int) int {
	return goprovider.RunMainThreadLoop(run)
}
