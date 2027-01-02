package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/printer"
	"github.com/GopeedLab/gopeed/pkg/base"
)

type commandOptions struct {
	command, input              string
	dir, checksum, checksumAlgo string
	connections                 int
	extension                   string
	labels, settings            kvFlag
	webview                     webViewConfig
	proxy                       *base.DownloaderProxyConfig
}

type outputOptions struct {
	format  string
	verbose bool
}

type kvFlag map[string]string

func (l *kvFlag) String() string { return fmt.Sprint(map[string]string(*l)) }

func (l *kvFlag) Set(pair string) error {
	key, value, ok := strings.Cut(pair, "=")
	if !ok || key == "" {
		return fmt.Errorf("expected key=value, got %q", pair)
	}
	if *l == nil {
		*l = make(kvFlag)
	}
	(*l)[key] = value
	return nil
}

const usage = `Usage:
  gopeed [flags] <url>
  gopeed resolve [flags] <url>
  gopeed host [flags]    Serve ordered JSON-line API requests over stdin and stdout
`

func parse(args []string, printers printer.Registry, help io.Writer) (cmd commandOptions, out outputOptions, err error) {
	cmd.command = "download"
	out.format = printer.Default
	if len(args) > 0 {
		switch args[0] {
		case "resolve", "host":
			cmd.command, args = args[0], args[1:]
		}
	}
	fs := flag.NewFlagSet(cmd.command, flag.ContinueOnError)
	// The caller reports errors once, in the selected format.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	if cmd.command == "host" {
		fs.StringVar(&cmd.dir, "D", "", "Default download directory (temporary if omitted)")
	} else {
		fs.StringVar(&out.format, "format", printer.Default, "Output format ("+printers.Names()+")")
	}
	var proxyURL string
	fs.StringVar(&proxyURL, "proxy", "", "Upstream proxy URL (http, https, socks5 or socks5h)")
	fs.StringVar(&cmd.webview.provider, "webview-provider", "", "Use rpc to connect an external WebView")
	fs.StringVar(&cmd.webview.network, "webview-network", "", "WebView RPC network (unix or tcp)")
	fs.StringVar(&cmd.webview.address, "webview-address", "", "WebView RPC address")
	fs.StringVar(&cmd.webview.token, "webview-token", "", "WebView RPC bearer token")
	if cmd.command == "download" {
		fs.IntVar(&cmd.connections, "C", 16, "Concurrent HTTP connections")
		dir, err := os.Getwd()
		if err != nil {
			return cmd, out, err
		}
		fs.StringVar(&cmd.dir, "D", dir, "Download directory")
		fs.StringVar(&cmd.checksum, "checksum", "", "Expected HTTP checksum (hex)")
		fs.StringVar(&cmd.checksumAlgo, "checksum-algo", "md5", "Checksum algorithm (md5, sha1 or sha256)")
		fs.BoolVar(&out.verbose, "verbose", false, "Show terminal progress on stderr with JSON output")
	}
	fs.StringVar(&cmd.extension, "extension", "", "Load a local extension from this directory")
	fs.Var(&cmd.settings, "setting", "Local extension setting (key=value, repeatable, JSON array for multiple selections)")
	if cmd.command != "host" {
		fs.Var(&cmd.labels, "label", "Request label (key=value, repeatable)")
	}

	positionals, err := parseInterspersed(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(help, usage)
		fs.SetOutput(help)
		fs.PrintDefaults()
	}
	if err != nil {
		return cmd, out, err
	}
	if proxyURL != "" {
		cmd.proxy, err = parseProxy(proxyURL)
		if err != nil {
			return cmd, out, err
		}
	}
	if len(cmd.settings) > 0 && cmd.extension == "" {
		return cmd, out, errors.New("--setting requires --extension")
	}
	if cmd.command == "host" {
		if len(positionals) != 0 {
			return cmd, out, errors.New("gopeed host takes no positional arguments")
		}
		return cmd, out, nil
	}
	if len(positionals) != 1 {
		return cmd, out, errors.New("expected one URL (see gopeed --help)")
	}
	cmd.input = positionals[0]
	return cmd, out, nil
}

// Let flag.FlagSet consume option values while allowing options after a URL.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			return append(positional, args...), nil
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			positional = append(positional, arg)
			continue
		}
		option := []string{arg}
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if f := fs.Lookup(name); f != nil && !hasValue && len(args) > 0 {
			b, ok := f.Value.(interface{ IsBoolFlag() bool })
			if !ok || !b.IsBoolFlag() {
				option = append(option, args[0])
				args = args[1:]
			}
		}
		if err := fs.Parse(option); err != nil {
			return nil, err
		}
	}
	return positional, nil
}
