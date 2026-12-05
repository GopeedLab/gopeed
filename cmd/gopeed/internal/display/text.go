package display

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
	"github.com/GopeedLab/gopeed/pkg/download"
	"github.com/GopeedLab/gopeed/pkg/util"
)

func writeText(w io.Writer, value any) error {
	switch v := value.(type) {
	case result.Download:
		for _, file := range v.Files {
			if _, err := fmt.Fprintf(w, "Saved %s (%s)\n", file.Path, util.ByteFmt(file.Size)); err != nil {
				return err
			}
		}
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
	case Failure:
		_, err := fmt.Fprintf(w, "gopeed: %s\n", v.Error)
		return err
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

func Progress(w io.Writer) func(name string, downloaded, total, speed int64) {
	return func(name string, downloaded, total, speed int64) {
		if total > 0 {
			fmt.Fprintf(w, "Downloading %s  %.1f%%  %s/s\n", name, 100*float64(downloaded)/float64(total), util.ByteFmt(speed))
		} else {
			fmt.Fprintf(w, "Downloading %s  %s  %s/s\n", name, util.ByteFmt(downloaded), util.ByteFmt(speed))
		}
	}
}
