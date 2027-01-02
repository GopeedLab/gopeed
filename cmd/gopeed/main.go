package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/printer"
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
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr, printer.Builtins()))
}

func runCLI(args []string, stdout, stderr io.Writer, printers printer.Registry) int {
	cmd, out, parseErr := parse(args, printers, stderr)
	if errors.Is(parseErr, flag.ErrHelp) {
		return 0
	}
	if cmd.command == "host" {
		if parseErr != nil {
			fmt.Fprintln(stderr, parseErr)
			return 2
		}
		if err := runHost(cmd, os.Stdin, stdout, stderr); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	open, ok := printers[out.format]
	if !ok {
		fmt.Fprintf(stderr, "unknown format %q (available: %s)\n", out.format, printers.Names())
		return 2
	}
	p := open(printer.Options{Stdout: stdout, Stderr: stderr, Verbose: out.verbose})
	coreLogs := stderr
	if cmd.command == "download" && p.DownloadLog != nil {
		coreLogs = p.DownloadLog
	}

	// The printer drives the iterator synchronously. Breaking out during an
	// update unwinds execute and closes the downloader before Print returns.
	exitCode := 1
	started := false
	events := func(yield func(result.Event) bool) {
		if started {
			return
		}
		started = true
		if parseErr != nil {
			exitCode = 2
			yield(result.Final{Value: result.NewFailure(parseErr)})
			return
		}
		value, err := execute(cmd, func(p result.Progress) bool { return yield(p) }, coreLogs, stderr)
		if errors.Is(err, errStopPrinting) {
			return
		}
		if err != nil {
			value = result.NewFailure(err)
		} else {
			exitCode = 0
		}
		yield(result.Final{Value: value})
	}
	if err := p.Print(events); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return exitCode
}

func execute(cmd commandOptions, progress func(result.Progress) bool, coreLogs, extensionLogs io.Writer) (any, error) {
	d, err := newDownloader(cmd.webview, "", coreLogs, extensionLogs)
	if err != nil {
		return nil, err
	}
	defer d.Close()

	if cmd.proxy != nil {
		if err := d.InitServerConfig(&base.DownloaderStoreConfig{Proxy: cmd.proxy}, ""); err != nil {
			return nil, err
		}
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
