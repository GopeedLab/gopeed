//go:build !windows
// +build !windows

package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
)

func Dial(ctx context.Context) (net.Conn, error) {
	// Get binary path
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(filepath.Dir(exe), "gopeed_host.sock"))
}
