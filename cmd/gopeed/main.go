package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/display"
	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/dop251/goja_nodejs/console"
	"github.com/dop251/goja_nodejs/require"
)

func main() {
	logLine := func(s string) { log.Print(s) }
	require.RegisterCoreModule(console.ModuleName, console.RequireWithPrinter(&console.StdPrinter{
		StdoutPrint: logLine, StderrPrint: logLine,
	}))
	os.Exit(runMainThread(func() int { return runCLI(os.Args[1:], os.Stdout, os.Stderr, display.Formats()) }))
}

func runCLI(args []string, stdout, stderr io.Writer, formats display.Registry) int {
	cmd, out, err := parse(args, formats, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	format, ok := formats[out.format]
	if !ok {
		fmt.Fprintf(stderr, "unknown format %q (available: %s)\n", out.format, formats.Names())
		return 2
	}
	renderer := format.Open(stdout, stderr, out.verbose)
	if err != nil {
		renderer.ReportError(stderr, err)
		return 2
	}
	coreLogs := stderr
	if cmd.command == "download" {
		coreLogs = renderer.DownloadLog
	}
	value, err := execute(cmd, renderer.Progress, coreLogs, stderr)
	if err != nil {
		renderer.ReportError(stderr, err)
		return 1
	}
	if err := renderer.Write(value); err != nil {
		renderer.ReportError(stderr, err)
		return 1
	}
	return 0
}

func execute(cmd commandOptions, progress func(result.Progress) error, coreLogs, extensionLogs io.Writer) (any, error) {
	d, err := newDownloader(cmd.webview, coreLogs, extensionLogs)
	if err != nil {
		return nil, err
	}
	defer d.Close()

	if cmd.command == "eval" {
		return eval(d, cmd.script, cmd.input)
	}
	if cmd.extension != "" {
		if err := loadExtension(d, cmd.extension, cmd.settings); err != nil {
			return nil, err
		}
	}
	req := &base.Request{URL: cmd.input, Labels: cmd.labels}
	if cmd.command == "resolve" {
		return d.Resolve(req)
	}
	return runDownload(d, req, cmd, progress)
}
