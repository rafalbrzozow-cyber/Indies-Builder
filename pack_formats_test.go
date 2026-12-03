package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A real RAR5 archive (solid) — checks that packs inside a RAR are
// recognised and unpacked just like a ZIP.
func TestUnrarRealArchive(t *testing.T) {
	dst := t.TempDir()
	if err := extractArchive("rar", filepath.Join("testdata", "rar5-solid.rar"), dst); err != nil {
		t.Fatalf("unpacking the RAR: %v", err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("wanted 2 files, got %d", len(entries))
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != 2048 {
			t.Fatalf("%s: wrong size %d", e.Name(), info.Size())
		}
	}
}

// A song without drum notes must not pass for finished — the game would have
// nothing to play.
func TestChartWithoutDrumsIsRejected(t *testing.T) {
	dir := t.TempDir()
	chart := `[Song]
{
  Name = "Guitar only"
  Artist = "Test"
  Resolution = 192
}
[SyncTrack]
{
  0 = B 120000
}
[ExpertSingle]
{
  0 = N 0 0
  192 = N 1 0
}
`
	if err := os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(chart), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "song.ogg"), []byte("not really audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := convertPack(dir, t.TempDir(), ConvertOptions{Quality: 70}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "drum notes") {
		t.Fatalf("wanted a refusal for missing drums, got: %v", err)
	}
}
