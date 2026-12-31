package main

import (
	"bytes"
	"context"
	"io"

	"github.com/GopeedLab/gopeed/pkg/download/engine/ffmpeg"
)

type input struct{ *bytes.Reader }

func (input) Close() error   { return nil }
func (input) Seekable() bool { return true }

func merge(video, audio *bytes.Reader, out io.Writer, format string) error {
	return ffmpeg.Run(context.Background(), input{video}, input{audio}, out, format, nil)
}
