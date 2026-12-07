package main

// A quick look at how many packs in a folder carry a timing offset.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPackDelays(t *testing.T) {
	dir := os.Getenv("PACK_DELAY_DIR")
	if dir == "" {
		t.Skip("no PACK_DELAY_DIR")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		src, err := loadPack(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Logf("%s: cannot read (%v)", e.Name(), err)
			continue
		}
		if src.DelaySeconds != 0 {
			t.Logf("%s: delay %.3f s", e.Name(), src.DelaySeconds)
		}
	}
}
