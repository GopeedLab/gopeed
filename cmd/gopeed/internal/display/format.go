// Package display renders command results and live download progress.
package display

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
)

const Default = "text"

// A Format opens a fresh renderer for each invocation. Progress and Write
// are called serially. Write receives the final command value or a Failure.
type Format func(stdout, stderr io.Writer) Renderer

type Renderer struct {
	Write       func(any) error
	Progress    func(result.Progress) error
	DownloadLog io.Writer
}

type Registry map[string]Format

func Formats() Registry {
	return Registry{
		"text": text,
		"json": Encoded(func(w io.Writer, v any) error { return json.NewEncoder(w).Encode(v) }),
	}
}

// Encoded adapts a format that only produces a final document.
func Encoded(write func(io.Writer, any) error) Format {
	return func(stdout, stderr io.Writer) Renderer {
		return Renderer{Write: func(v any) error { return write(stdout, v) }}
	}
}

func (f Format) Open(stdout, stderr io.Writer, verbose bool) Renderer {
	r := f(stdout, stderr)
	if r.DownloadLog == nil {
		r.DownloadLog = stderr
	}
	if verbose && r.Progress == nil {
		bar := &progressBar{out: stderr}
		r.Progress = bar.update
	}
	return r
}

func (r Registry) Names() string {
	return strings.Join(slices.Sorted(maps.Keys(r)), ", ")
}

type Failure struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

func (r Renderer) ReportError(stderr io.Writer, cause error) {
	if err := r.Write(Failure{Status: "failed", Error: cause.Error()}); err != nil {
		fmt.Fprintln(stderr, err)
	}
}
