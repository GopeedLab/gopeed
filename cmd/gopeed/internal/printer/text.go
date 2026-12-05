package printer

import (
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"path/filepath"
	"strings"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/util"
)

func textPrinter(opts Options) Printer {
	return Printer{
		DownloadLog: opts.Stdout,
		Print: func(events iter.Seq[result.Event]) error {
			bar := progressBar{out: opts.Stdout}
			for event := range events {
				switch e := event.(type) {
				case result.Progress:
					if err := bar.update(e); err != nil {
						return err
					}
				case result.Final:
					if failure, ok := e.Value.(result.Failure); ok {
						if bar.started {
							_, err := fmt.Fprintf(opts.Stdout, "reason: %s", failure.Error)
							return err
						}
						_, err := fmt.Fprintf(opts.Stderr, "gopeed: %s\n", failure.Error)
						return err
					}
					return writeText(opts.Stdout, e.Value)
				}
			}
			return nil
		},
	}
}

func writeText(w io.Writer, value any) error {
	switch v := value.(type) {
	case result.Download:
		_, err := fmt.Fprintf(w, "saving path: %s", v.Directory)
		return err
	case *download.ResolveResult:
		for _, file := range v.Res.Files {
			name := filepath.Join(v.Res.Name, file.Path, file.Name)
			size := "size unknown"
			if file.Size > 0 {
				size = util.ByteFmt(file.Size)
			}
			if _, err := fmt.Fprintf(w, "%s\t%s\n", name, size); err != nil {
				return err
			}
		}
	case string:
		_, err := fmt.Fprintln(w, v)
		return err
	default:
		// Structured eval values remain readable in a terminal.
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	return nil
}

type progressBar struct {
	out     io.Writer
	started bool
	lineLen int
}

func (b *progressBar) update(p result.Progress) error {
	const width = 20
	b.started = true
	title := "downloading..."
	switch p.State {
	case result.Completed:
		title = "complete"
	case result.Failed:
		title = "fail"
	}
	if p.TaskCount > 1 {
		title += " " + p.Name
	}
	var rate float64
	if p.Total > 0 {
		rate = float64(p.Downloaded) / float64(p.Total)
	}
	filled := min(width, max(0, int(width*rate)))
	line := fmt.Sprintf("\r%s [%s%s] %.1f%%    %s/s    %s", title,
		strings.Repeat("■", filled), strings.Repeat("□", width-filled),
		rate*100, util.ByteFmt(p.Speed), util.ByteFmt(p.Total))
	if len(line) < b.lineLen {
		line += strings.Repeat(" ", b.lineLen-len(line))
	}
	b.lineLen = len(line)
	if p.State != result.Running {
		line += "\n"
		b.lineLen = 0
	}
	_, err := io.WriteString(b.out, line)
	return err
}
