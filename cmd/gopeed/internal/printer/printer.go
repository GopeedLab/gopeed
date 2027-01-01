// Package printer provides stream consumers for CLI output.
package printer

import (
	"io"
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
)

const Default = "text"

type Options struct {
	Stdout, Stderr io.Writer
	Verbose        bool
}

// A Printer consumes a single-use stream of live events through the final
// result. DownloadLog optionally redirects core logs during downloads.
type Printer struct {
	Print       func(iter.Seq[result.Event]) error
	DownloadLog io.Writer
}

type Registry map[string]func(Options) Printer

func Builtins() Registry {
	return Registry{"text": textPrinter, "json": jsonPrinter, "jsonl": jsonlPrinter}
}

func (r Registry) Names() string {
	return strings.Join(slices.Sorted(maps.Keys(r)), ", ")
}
