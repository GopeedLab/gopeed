// Command media generates fixtures and checks packets outside the timed runs.
// Both FFmpeg and FFprobe come from the same dependency as Gopeed.
package main

import (
	"context"
	"log"
	"os"

	ffembed "codeberg.org/gruf/go-ffmpreg/embed"
	"codeberg.org/gruf/go-ffmpreg/wasm"
	"github.com/tetratelabs/wazero"
)

func main() {
	if len(os.Args) < 2 || (os.Args[1] != "ffmpeg" && os.Args[1] != "ffprobe") {
		log.Fatal("usage: media ffmpeg|ffprobe [flags]")
	}
	ctx := context.Background()
	rt, err := wasm.NewRuntime(ctx, wazero.NewRuntimeConfig())
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close(ctx)
	module, err := rt.CompileModule(ctx, ffembed.B())
	if err != nil {
		log.Fatal(err)
	}
	ffembed.Free()
	status, err := wasm.Run(ctx, rt, module, wasm.Args{
		Name: os.Args[1], Args: os.Args[2:], Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
	})
	if err != nil || status != 0 {
		log.Fatalf("%s status %d: %v", os.Args[1], status, err)
	}
}
