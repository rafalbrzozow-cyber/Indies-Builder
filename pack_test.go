package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveKind(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"a.zip": "PK\x03\x04rest of the file",
		"a.rar": "Rar!\x1a\x07\x00body",
		"a.7z":  "7z\xbc\xaf\x27\x1cbody",
		"a.con": "CON \x00\x00\x00",
	}
	for name, body := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		want := ""
		switch {
		case name == "a.zip":
			want = "zip"
		case name == "a.rar":
			want = "rar"
		case name == "a.7z":
			want = "7z"
		}
		if got := archiveKind(path); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestSafeTargetStaysInside(t *testing.T) {
	dst := filepath.Clean(t.TempDir())
	if _, ok := safeTarget(dst, "../../evil.txt"); ok {
		t.Fatal("path outside the folder was accepted")
	}
	if target, ok := safeTarget(dst, "song/song.ini"); !ok || target != filepath.Join(dst, "song", "song.ini") {
		t.Fatalf("normal path rejected: %q %v", target, ok)
	}
}

func TestParseSongYml(t *testing.T) {
	meta := parseSongYml([]byte("name: Café\nartist: \"Björk\"\ncharter: Zoë # comment\nalbum: \n"))
	if meta["name"] != "Café" || meta["artist"] != "Björk" || meta["charter"] != "Zoë" {
		t.Fatalf("bad song.yml parse: %v", meta)
	}
	if _, ok := meta["album"]; ok {
		t.Fatalf("an empty field must not end up in the metadata: %v", meta)
	}
}
