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
	script                      string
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
  gopeed ext eval [flags] -e <script>
  gopeed ext eval [flags] <script-file>
  gopeed ext host --stdio [flags]
`

func parse(args []string, printers printer.Registry, help io.Writer) (cmd commandOptions, out outputOptions, err error) {
	cmd.command = "download"
	out.format = printer.Default
	if len(args) > 0 {
		switch args[0] {
		case "resolve":
			cmd.command, args = "resolve", args[1:]
		case "ext":
			if len(args) == 2 && (args[1] == "-h" || args[1] == "--help") {
				fmt.Fprint(help, usage)
				return cmd, out, flag.ErrHelp
			}
			if len(args) < 2 || (args[1] != "eval" && args[1] != "host") {
				return cmd, out, errors.New("expected gopeed ext eval or gopeed ext host (see gopeed --help)")
			}
			cmd.command, args = args[1], args[2:]
		}
	}
	fs := flag.NewFlagSet(cmd.command, flag.ContinueOnError)
	// The caller reports errors once, in the selected format.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	var stdio bool
	if cmd.command == "host" {
		fs.BoolVar(&stdio, "stdio", false, "Serve API requests as JSON lines on stdin and stdout")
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
	if cmd.command == "eval" {
		fs.StringVar(&cmd.script, "e", "", "Inline JavaScript")
		fs.StringVar(&cmd.script, "eval", "", "Inline JavaScript")
	} else {
		fs.StringVar(&cmd.extension, "extension", "", "Load a local extension from this directory")
		if cmd.command != "host" {
			fs.Var(&cmd.labels, "label", "Request label (key=value, repeatable)")
		}
		fs.Var(&cmd.settings, "setting", "Local extension setting (key=value, repeatable, JSON array for multiple selections)")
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
		if !stdio || len(positionals) != 0 {
			return cmd, out, errors.New("expected gopeed ext host --stdio with no positional arguments")
		}
		return cmd, out, nil
	}
	if cmd.command == "eval" && cmd.script != "" {
		if len(positionals) != 0 {
			return cmd, out, errors.New("provide either an inline script or a file")
		}
	} else if len(positionals) == 1 {
		cmd.input = positionals[0]
	} else if cmd.command == "eval" {
		return cmd, out, errors.New("eval requires -e <script> or a script file")
	} else {
		return cmd, out, errors.New("expected one URL (see gopeed --help)")
	}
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
