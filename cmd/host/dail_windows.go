package main

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"
)

func Dial(ctx context.Context) (net.Conn, error) {
	return winio.DialPipeContext(ctx, `\\.\pipe\gopeed_host`)
}
