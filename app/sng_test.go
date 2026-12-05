package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sngBuild assembles a .sng file from the given files (test writer).
func sngBuild(t *testing.T, meta map[string]string, files []packFile) []byte {
	t.Helper()
	mask := make([]byte, 16)
	for i := range mask {
		mask[i] = byte(17*i + 3)
	}
	metaBlob := new(bytes.Buffer)
	for k, v := range meta {
		binary.Write(metaBlob, binary.LittleEndian, int32(len(k)))
		metaBlob.WriteString(k)
		binary.Write(metaBlob, binary.LittleEndian, int32(len(v)))
		metaBlob.WriteString(v)
	}
	entries := new(bytes.Buffer)
	data := new(bytes.Buffer)
	entryLen := 0
	for _, f := range files {
		entryLen += 1 + len(f.Name) + 16
	}
	dataStart := 42 + metaBlob.Len() + 8 + 8 + entryLen + 8
	for _, f := range files {
		masked := make([]byte, len(f.Data))
		for i, b := range f.Data {
			masked[i] = b ^ (mask[i%16] ^ byte(i&0xFF))
		}
		entries.WriteByte(byte(len(f.Name)))
		entries.WriteString(f.Name)
		binary.Write(entries, binary.LittleEndian, uint64(len(f.Data)))
		binary.Write(entries, binary.LittleEndian, uint64(dataStart+data.Len()))
		data.Write(masked)
	}
	out := new(bytes.Buffer)
	out.WriteString("SNGPKG")
	binary.Write(out, binary.LittleEndian, uint32(1))
	out.Write(mask)
	binary.Write(out, binary.LittleEndian, uint64(8+metaBlob.Len()))
	binary.Write(out, binary.LittleEndian, uint64(len(meta)))
	out.Write(metaBlob.Bytes())
	binary.Write(out, binary.LittleEndian, uint64(8+entryLen))
	binary.Write(out, binary.LittleEndian, uint64(len(files)))
	out.Write(entries.Bytes())
	binary.Write(out, binary.LittleEndian, uint64(data.Len()))
	out.Write(data.Bytes())
	return out.Bytes()
}

func TestSngRoundTrip(t *testing.T) {
	chart := []byte("[Song]\n{\n  Name = \"Sng\"\n}\n")
	audio := []byte("this is not real audio, but the same bytes must come back out of the .sng file")
	files := []packFile{
		{Name: "notes.chart", Data: chart},
		{Name: "song.opus", Data: audio},
	}
	meta := map[string]string{"name": "Sng Song", "artist": "Tester", "charter": "Hermes"}

	blob := sngBuild(t, meta, files)
	if !isSng(blob) {
		t.Fatal("the .sng header was not recognised")
	}
	gotMeta, gotFiles, err := parseSng(blob)
	if err != nil {
		t.Fatalf("reading .sng: %v", err)
	}
	if gotMeta["name"] != "Sng Song" || gotMeta["artist"] != "Tester" {
		t.Fatalf("wrong song metadata: %v", gotMeta)
	}
	if len(gotFiles) != 2 {
		t.Fatalf("expected 2 files, got %d", len(gotFiles))
	}
	for _, f := range gotFiles {
		want := chart
		if f.Name == "song.opus" {
			want = audio
		}
		if !bytes.Equal(f.Data, want) {
			t.Fatalf("%s: content differs from what was written", f.Name)
		}
	}
}

func TestSngBrokenFileIsRejected(t *testing.T) {
	if _, _, err := parseSng([]byte("SNGPKG")); err == nil {
		t.Fatal("a damaged .sng file was accepted")
	}
}

// TestMakeSngFromFolder builds a .sng from a real pack — used when checking
// whether the program copes with .sng files in practice.
func TestMakeSngFromFolder(t *testing.T) {
	dir := os.Getenv("SNG_PACK_DIR")
	out := os.Getenv("SNG_OUT")
	if dir == "" || out == "" {
		t.Skip("no paths set")
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := []packFile{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, packFile{Name: strings.ToLower(e.Name()), Data: data})
	}
	meta := parseIni(filepath.Join(dir, "song.ini"))
	blob := sngBuild(t, meta, files)
	if err := os.WriteFile(out, blob, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d files, %d bytes)", out, len(files), len(blob))
}
