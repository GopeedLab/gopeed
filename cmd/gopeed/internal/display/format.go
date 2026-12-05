// Package display renders CLI results after a command finishes.
package display

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

const Default = "text"

// Format binds a result encoder to its terminal behavior. Each encoder receives
// the same command value, including Failure when an operation fails.
type Format struct {
	Write          func(io.Writer, any) error
	ShowProgress   bool
	ErrorsToStderr bool
}

type Registry map[string]Format

func Formats() Registry {
	return Registry{
		"text": {Write: writeText, ShowProgress: true, ErrorsToStderr: true},
		"json": {Write: func(w io.Writer, v any) error { return json.NewEncoder(w).Encode(v) }},
	}
}

func (r Registry) Names() string {
	return strings.Join(slices.Sorted(maps.Keys(r)), ", ")
}

type Failure struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

func (f Format) ReportError(stdout, stderr io.Writer, cause error) {
	dest := stdout
	if f.ErrorsToStderr {
		dest = stderr
	}
	if err := f.Write(dest, Failure{Status: "failed", Error: cause.Error()}); err != nil {
		fmt.Fprintln(stderr, err)
	}
}
