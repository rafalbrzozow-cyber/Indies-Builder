package main

// Deleting finished songs from the library: the .indies files in the output
// folder. Songs already copied to the headset are left alone.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// deleteSongs removes the named .indies files from the output folder and
// returns how many really went. Names are checked again here: the page can be
// old, and a name that is a path must never reach the disk.
func (a *App) deleteSongs(names []string) (int, error) {
	out := strings.TrimSpace(a.settings.OutputDir)
	if out == "" {
		return 0, errors.New("no output folder is chosen")
	}
	if len(names) == 0 {
		return 0, errors.New("nothing is ticked")
	}
	deleted := 0
	var failed []string
	for _, name := range names {
		if !safeSongName(name) {
			failed = append(failed, name)
			continue
		}
		full := filepath.Join(out, name)
		if err := os.Remove(full); err != nil {
			failed = append(failed, name)
			continue
		}
		deleted++
		if a.memory != nil {
			a.memory.forgetOut(name)
		}
		a.addLog("Deleted from the library: " + name)
	}
	if len(failed) > 0 {
		return deleted, fmt.Errorf("could not delete %d of %d files", len(failed), len(names))
	}
	return deleted, nil
}
