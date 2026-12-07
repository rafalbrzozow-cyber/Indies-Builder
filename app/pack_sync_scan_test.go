package main

// Watching the timing check work on real packs: what it measured, whether it
// judged, and what it moved.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPackSync(t *testing.T) {
	dir := os.Getenv("PACK_SYNC_DIR")
	if dir == "" {
		t.Skip("no PACK_SYNC_DIR")
	}
	out := t.TempDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		lines := []string{}
		res, err := convertPack(p, out, ConvertOptions{Quality: 60}, func(s string) { lines = append(lines, s) })
		if err != nil {
			t.Logf("%s: cannot convert (%v)", e.Name(), err)
			continue
		}
		verdict := "left"
		for _, l := range lines {
			if len(l) > 13 && l[:13] == "Timing check:" {
				verdict = l
			}
		}
		t.Logf("%s: checked=%v sure=%v shift=%.3f s | %s", e.Name(), res.SyncChecked, res.SyncSure, res.SyncShift, verdict)
	}
}
