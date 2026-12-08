package printer

import (
	"encoding/json"
	"iter"

	"github.com/GopeedLab/gopeed/cmd/gopeed/internal/result"
)

func jsonPrinter(opts Options) Printer {
	return Printer{Print: func(events iter.Seq[result.Event]) error {
		bar := progressBar{out: opts.Stderr}
		for event := range events {
			switch e := event.(type) {
			case result.Progress:
				if opts.Verbose {
					if err := bar.update(e); err != nil {
						return err
					}
				}
			case result.Final:
				// Marshal before writing so an unrepresentable eval value can
				// still produce a single, valid failure document.
				data, err := json.Marshal(e.Value)
				if err != nil {
					if writeErr := json.NewEncoder(opts.Stdout).Encode(result.NewFailure(err)); writeErr != nil {
						return writeErr
					}
					return err
				}
				_, err = opts.Stdout.Write(append(data, '\n'))
				return err
			}
		}
		return nil
	}}
}
