//go:build !webview || !cgo

package main

import "github.com/GopeedLab/gopeed/pkg/download/engine/webview"

func localWebViewProvider() webview.Provider { return webview.NewUnavailableProvider() }

func runMainThread(run func() int) int { return run() }
