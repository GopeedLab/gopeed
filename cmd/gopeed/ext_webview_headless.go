//go:build !webview || !cgo

package main

import "github.com/GopeedLab/gopeed/pkg/download/engine/webview"

func localWebViewProvider() webview.Provider { return webview.NewUnavailableProvider() }

func runExtensionCommand(args []string) int { return runExt(args) }
