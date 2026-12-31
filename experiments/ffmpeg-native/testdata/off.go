//go:build !ffmpeg || !cgo

package ffmpeg

import (
	"context"
	"errors"
	"io"
)

const available = false

func runMedia(context.Context, map[string]Input, []string, io.Writer) error {
	return errors.New("FFmpeg disabled")
}
