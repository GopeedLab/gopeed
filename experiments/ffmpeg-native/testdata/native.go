//go:build cgo && ffmpeg

package ffmpeg

/*
#include <stdint.h>
#include <stdlib.h>
#include <libavutil/error.h>
#include <libavformat/avio.h>
int remux(uintptr_t video, uintptr_t audio, uintptr_t output, int vs, int as, const char *format, const char *title);
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/cgo"
	"slices"
	"strings"
	"unsafe"
)

const available = true

type endpoint struct {
	context.Context
	in  Input
	out io.Writer
	err error
}

//export goMediaRead
func goMediaRead(key C.uintptr_t, data *C.uint8_t, size C.int) C.int {
	e := cgo.Handle(key).Value().(*endpoint)
	if e.Err() != nil {
		return C.AVERROR_EXIT
	}
	n, err := e.in.Read(unsafe.Slice((*byte)(unsafe.Pointer(data)), int(size)))
	if err != nil && !errors.Is(err, io.EOF) {
		e.err = err
		return -1
	}
	if n == 0 {
		return C.AVERROR_EOF
	}
	return C.int(n)
}

//export goMediaSeek
func goMediaSeek(key C.uintptr_t, offset C.int64_t, whence C.int) C.int64_t {
	e := cgo.Handle(key).Value().(*endpoint)
	if whence == C.AVSEEK_SIZE {
		return C.int64_t(e.in.Size())
	}
	pos, err := e.in.Seek(int64(offset), int(whence&^C.AVSEEK_FORCE))
	if err != nil {
		return -1
	}
	return C.int64_t(pos)
}

//export goMediaWrite
func goMediaWrite(key C.uintptr_t, data *C.uint8_t, size C.int) C.int {
	e := cgo.Handle(key).Value().(*endpoint)
	if e.Err() != nil {
		return C.AVERROR_EXIT
	}
	n, err := e.out.Write(unsafe.Slice((*byte)(unsafe.Pointer(data)), int(size)))
	if err == nil && n != int(size) {
		err = io.ErrShortWrite
	}
	if err != nil {
		e.err = err
		return -1
	}
	return C.int(n)
}

func runMedia(ctx context.Context, inputs map[string]Input, args []string, out io.Writer) error {
	format := args[len(args)-2]
	var extra []string
	var title *C.char
	if i := slices.Index(args, "-metadata"); i >= 0 && i+1 < len(args) {
		if value, ok := strings.CutPrefix(args[i+1], "title="); ok && !strings.ContainsRune(value, 0) {
			extra = args[i : i+2]
			title = C.CString(value)
			defer C.free(unsafe.Pointer(title))
		}
	}
	standard, err := Arguments(format, extra)
	if err != nil || !slices.Equal(args, standard) || len(inputs) != 2 {
		return errors.New("experiment supports default two-track stream copy only")
	}
	video := &endpoint{Context: ctx, in: inputs["video"]}
	audio := &endpoint{Context: ctx, in: inputs["audio"]}
	dest := &endpoint{Context: ctx, out: out}
	v, a, d := cgo.NewHandle(video), cgo.NewHandle(audio), cgo.NewHandle(dest)
	defer v.Delete()
	defer a.Delete()
	defer d.Delete()
	seekable := func(input Input) C.int {
		if input.Seekable() {
			return 1
		}
		return 0
	}
	name := C.CString(format)
	defer C.free(unsafe.Pointer(name))
	result := C.remux(C.uintptr_t(v), C.uintptr_t(a), C.uintptr_t(d), seekable(video.in), seekable(audio.in), name, title)
	if err := errors.Join(ctx.Err(), video.err, audio.err, dest.err); err != nil {
		return err
	}
	if result < 0 {
		var message [128]C.char
		C.av_strerror(result, &message[0], C.size_t(len(message)))
		return fmt.Errorf("ffmpeg: %s", C.GoString(&message[0]))
	}
	return nil
}
