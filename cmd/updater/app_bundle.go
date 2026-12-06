package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func replaceAppBundle(source, target string) error {
	staging, err := os.MkdirTemp(filepath.Dir(target), ".gopeed-update-*")
	if err != nil {
		return fmt.Errorf("create update staging directory: %w", err)
	}
	removeStaging := true
	defer func() {
		if removeStaging {
			if err := os.RemoveAll(staging); err != nil {
				log.Printf("Could not remove update staging directory %s: %v", staging, err)
			}
		}
	}()

	incoming := filepath.Join(staging, "incoming.app")
	if output, err := exec.Command("cp", "-Rp", source, incoming).CombinedOutput(); err != nil {
		return fmt.Errorf("copy new app bundle: %w (%s)", err, output)
	}

	backup := filepath.Join(staging, "previous.app")
	backupErr := os.Rename(target, backup)
	if backupErr != nil && !errors.Is(backupErr, os.ErrNotExist) {
		return fmt.Errorf("move existing app bundle: %w", backupErr)
	}

	if err := os.Rename(incoming, target); err != nil {
		if backupErr == nil {
			if restoreErr := os.Rename(backup, target); restoreErr != nil {
				removeStaging = false
				return fmt.Errorf("replace app bundle: %w; restore previous bundle from %s: %w", err, backup, restoreErr)
			}
		}
		return fmt.Errorf("replace app bundle: %w", err)
	}
	return nil
}
