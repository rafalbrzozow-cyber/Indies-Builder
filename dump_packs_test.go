package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDumpPacks(t *testing.T) {
	dst := os.Getenv("DUMP_DIR")
	if dst == "" {
		t.Skip("no DUMP_DIR")
	}
	dir := os.Getenv("DUMP_PACKS")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		src, err := loadPack(p)
		if err != nil {
			t.Logf("%s: %v", e.Name(), err)
			continue
		}
		base := filepath.Join(dst, e.Name())
		os.MkdirAll(base, 0o755)
		os.WriteFile(filepath.Join(base, "audio.ogg"), src.Audio, 0o644)
		if len(src.Midi) > 0 {
			os.WriteFile(filepath.Join(base, "notes.mid"), src.Midi, 0o644)
		}
		if len(src.Chart) > 0 {
			os.WriteFile(filepath.Join(base, "notes.chart"), src.Chart, 0o644)
		}
		t.Logf("%s: audio %d bytes, midi %d, chart %d", e.Name(), len(src.Audio), len(src.Midi), len(src.Chart))
	}
}
