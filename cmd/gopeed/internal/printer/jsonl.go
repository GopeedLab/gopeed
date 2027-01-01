package printer

import (
	"encoding/json"
	"io"
	"iter"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
)

const (
	jsonlEventStarted   = "started"
	jsonlEventProgress  = "progress"
	jsonlEventCompleted = "completed"
	jsonlEventFailed    = "failed"
	jsonlEventResult    = "result"
)

type jsonlProgressEvent struct {
	Event      string `json:"event"`
	TaskID     string `json:"taskId"`
	Name       string `json:"name"`
	TaskCount  int    `json:"taskCount"`
	State      string `json:"state"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
	Speed      int64  `json:"speed"`
	EtaSeconds *int64 `json:"etaSeconds,omitempty"`
}

type jsonlResultEvent struct {
	Event string `json:"event"`
	Value any    `json:"value"`
}

// jsonlPrinter writes one JSON object per stdout line. Task lifecycle events
// are streamed as they happen and a single result line ends the stream.
// Diagnostics stay on stderr so stdout remains machine-readable.
func jsonlPrinter(opts Options) Printer {
	return Printer{Print: func(events iter.Seq[result.Event]) error {
		var bar *progressBar
		if opts.Verbose {
			bar = &progressBar{out: opts.Stderr}
		}
		started := make(map[string]bool)
		for event := range events {
			switch e := event.(type) {
			case result.Progress:
				if err := writeJSONLProgress(opts.Stdout, e, started); err != nil {
					return err
				}
				if bar != nil {
					if err := bar.update(e); err != nil {
						return err
					}
				}
			case result.Final:
				return writeJSONLResult(opts.Stdout, e.Value)
			}
		}
		return nil
	}}
}

func writeJSONLProgress(w io.Writer, p result.Progress, started map[string]bool) error {
	event := jsonlEventProgress
	switch p.State {
	case result.Running:
		if !started[p.TaskID] {
			started[p.TaskID] = true
			event = jsonlEventStarted
		}
	case result.Completed:
		event = jsonlEventCompleted
	case result.Failed:
		event = jsonlEventFailed
	}
	line := jsonlProgressEvent{
		Event:      event,
		TaskID:     p.TaskID,
		Name:       p.Name,
		TaskCount:  p.TaskCount,
		State:      string(p.State),
		Downloaded: p.Downloaded,
		Total:      p.Total,
		Speed:      p.Speed,
	}
	if p.Total > p.Downloaded && p.Speed > 0 {
		eta := (p.Total - p.Downloaded + p.Speed - 1) / p.Speed
		line.EtaSeconds = &eta
	}
	return encodeJSONLine(w, line)
}

func writeJSONLResult(w io.Writer, value any) error {
	err := encodeJSONLine(w, jsonlResultEvent{Event: jsonlEventResult, Value: value})
	if err == nil {
		return nil
	}
	// Keep a single valid result line even when the final value cannot be marshaled.
	if fallbackErr := encodeJSONLine(w, jsonlResultEvent{Event: jsonlEventResult, Value: result.NewFailure(err)}); fallbackErr != nil {
		return fallbackErr
	}
	return err
}

func encodeJSONLine(w io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}
