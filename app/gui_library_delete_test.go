package main

// Deleting built songs from the library must be narrow: only .indies files
// that really sit in the output folder, and the memory must forget them.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newLibraryApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"Song One.indies", "Song Two.indies"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("zip"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{settings: Settings{OutputDir: dir}}
	a.memory = &ledger{byPack: map[string]string{
		"pack1": "Song One.indies",
		"pack2": "Song Two.indies",
		"pack3": "notes.txt",
	}}
	return a, dir
}

func TestDeleteSongsRemovesChosen(t *testing.T) {
	a, dir := newLibraryApp(t)
	n, err := a.deleteSongs([]string{"Song One.indies"})
	if err != nil || n != 1 {
		t.Fatalf("delete: n=%d err=%v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Song One.indies")); !os.IsNotExist(err) {
		t.Fatal("the file is still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "Song Two.indies")); err != nil {
		t.Fatal("the other file was touched")
	}
	if _, ok := a.memory.byPack["pack1"]; ok {
		t.Error("the memory still calls the deleted song finished")
	}
	if _, ok := a.memory.byPack["pack2"]; !ok {
		t.Error("the memory forgot an untouched song")
	}
	if _, ok := a.memory.byPack["pack3"]; !ok {
		t.Error("the memory forgot an unrelated file")
	}
}

func TestDeleteSongsRefusesPathsAndOtherFiles(t *testing.T) {
	a, dir := newLibraryApp(t)
	outside := filepath.Join(filepath.Dir(dir), "outside.indies")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := a.deleteSongs([]string{"../outside.indies", "notes.txt", "C:\\windows\\thing.indies"})
	if n != 0 || err == nil {
		t.Fatalf("narrow names: n=%d err=%v", n, err)
	}
	if _, statErr := os.Stat(outside); statErr != nil {
		t.Fatal("a file outside the output folder was deleted")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "notes.txt")); statErr != nil {
		t.Fatal("a text file in the output folder was deleted")
	}
}

func TestDeleteSongsMissingAndEmpty(t *testing.T) {
	a, _ := newLibraryApp(t)
	if n, err := a.deleteSongs([]string{"Gone.indies"}); n != 0 || err == nil {
		t.Fatalf("missing file: n=%d err=%v", n, err)
	}
	if _, err := a.deleteSongs(nil); err == nil {
		t.Fatal("empty list should be refused")
	}
	a.settings.OutputDir = ""
	if _, err := a.deleteSongs([]string{"Song One.indies"}); err == nil || !strings.Contains(err.Error(), "output folder") {
		t.Fatalf("no output folder: %v", err)
	}
}
