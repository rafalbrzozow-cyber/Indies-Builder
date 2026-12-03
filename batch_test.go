package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A pack with a whole album: each song in its own folder, plus one .sng file
// and one .con — each of them must become a separate song.
func TestFindSongRoots(t *testing.T) {
	root := t.TempDir()
	mk := func(dir string, names ...string) {
		p := filepath.Join(root, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(p, n), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("Album/Song 1", "song.ini", "notes.mid", "guitar.ogg")
	mk("Album/Song 2", "song.ini", "notes.chart", "song.ogg")
	mk("Album", "cover.png", "README.txt")
	mk("Extra", "Tune.sng")
	mk("Extra", "Bundle.con")
	mk("Archive/__MACOSX", "._song.ini")

	got := findSongRoots(root)
	if len(got) != 4 {
		t.Fatalf("wanted 4 songs, got %d: %v", len(got), got)
	}
	want := map[string]bool{
		filepath.Join(root, "Album", "Song 1"):     false,
		filepath.Join(root, "Album", "Song 2"):     false,
		filepath.Join(root, "Extra", "Tune.sng"):   false,
		filepath.Join(root, "Extra", "Bundle.con"): false,
	}
	for _, p := range got {
		if _, ok := want[p]; !ok {
			t.Fatalf("unexpected song: %s", p)
		}
		want[p] = true
	}
}

// An empty folder must not pass for a pack with songs.
func TestFindSongRootsEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "cover.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findSongRoots(root); len(got) != 0 {
		t.Fatalf("empty folder gave songs: %v", got)
	}
}
