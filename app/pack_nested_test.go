package main

// Downloads from custom-song sites arrive in many shapes: a .zip holding one
// .con, a .sng renamed to .dat, a .7z wrapping an .rb3con. These tests cover the
// nested-pack fallback and the magic-byte sniffing that make them all load.

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stfsTestCon builds a minimal STFS package ("CON " header, one file table
// block, one data block) holding a single .mogg stream. A real .con is
// megabytes big, so the fixture is assembled at test time instead.
func stfsTestCon(t *testing.T, ogg []byte) []byte {
	t.Helper()
	const block = 0x1000
	const tableBlock = 0x2000
	const dataBlock = 2 // the data starts after the two-block file table

	// A .mogg wrapper: offset to the Ogg stream sits at bytes 4..8.
	mogg := make([]byte, 0x20+len(ogg))
	binary.LittleEndian.PutUint32(mogg[4:8], 0x20)
	copy(mogg[0x20:], ogg)

	blocks := (len(mogg) + block - 1) / block
	raw := make([]byte, tableBlock+2*block+blocks*block)
	copy(raw, "CON ")
	binary.BigEndian.PutUint32(raw[0x340:0x344], 0x400) // header size → base 0x2000
	binary.LittleEndian.PutUint16(raw[0x37C:0x37E], 1)  // one entry
	raw[0x37E] = 0                                      // file table in block 0

	e := raw[tableBlock : tableBlock+0x40]
	copy(e, "song.mogg")
	e[0x28] = 0 // regular file
	e[0x29] = byte(blocks)
	e[0x2A] = byte(blocks >> 8)
	e[0x2B] = byte(blocks >> 16)
	e[0x2F] = dataBlock
	binary.BigEndian.PutUint16(e[0x32:0x34], 0xFFFF) // parent: root
	binary.BigEndian.PutUint32(e[0x34:0x38], uint32(len(mogg)))

	copy(raw[tableBlock+2*block:], mogg)
	return raw
}

func tinyOgg(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "tiny.ogg"))
	if err != nil {
		t.Fatalf("reading the Ogg fixture: %v", err)
	}
	return data
}

// zipBytes builds an archive in memory.
func zipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// writeZip stores the given files (name → content) in a new archive.
func writeZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	if err := os.WriteFile(path, zipBytes(t, files), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A .zip that only wraps a single .con (in a subfolder, as sites ship it).
func TestZipWithSingleConLoads(t *testing.T) {
	dir := t.TempDir()
	con := stfsTestCon(t, tinyOgg(t))
	zipPath := filepath.Join(dir, "Bundle.zip")
	writeZip(t, zipPath, map[string][]byte{"My Song/notes.con": con})

	src, err := loadPack(zipPath)
	if err != nil {
		t.Fatalf("loadPack: %v", err)
	}
	if src.Source != "Bundle" {
		t.Fatalf("source = %q, want the archive name %q", src.Source, "Bundle")
	}
	if !bytes.HasPrefix(src.Audio, []byte("OggS")) {
		t.Fatalf("audio does not start with an Ogg stream (%d bytes)", len(src.Audio))
	}
}

// The same archive content, but the inner package is a .sng.
func TestZipWithSingleSngLoads(t *testing.T) {
	dir := t.TempDir()
	sng := sngBuild(t, map[string]string{"name": "Inner", "artist": "Tester"}, []packFile{
		{Name: "notes.chart", Data: []byte("[Song]\n{\n  Name = \"Inner\"\n}\n")},
		{Name: "song.ogg", Data: tinyOgg(t)},
	})
	zipPath := filepath.Join(dir, "Inner Song.zip")
	writeZip(t, zipPath, map[string][]byte{"inner/Inner.sng": sng})

	src, err := loadPack(zipPath)
	if err != nil {
		t.Fatalf("loadPack: %v", err)
	}
	if src.Source != "Inner Song" {
		t.Fatalf("source = %q, want %q", src.Source, "Inner Song")
	}
	if len(src.Audio) == 0 || src.Chart == nil {
		t.Fatalf("inner .sng was not unpacked (audio %d bytes, chart %v)", len(src.Audio), src.Chart != nil)
	}
}

// Upload sites hand out a .zip holding another .zip holding the .con.
func TestZipWithDoubleNestedZipLoads(t *testing.T) {
	dir := t.TempDir()
	inner := zipBytes(t, map[string][]byte{"Song.con": stfsTestCon(t, tinyOgg(t))})
	zipPath := filepath.Join(dir, "Song.zip")
	writeZip(t, zipPath, map[string][]byte{"downloads/Song.zip": inner})

	src, err := loadPack(zipPath)
	if err != nil {
		t.Fatalf("loadPack: %v", err)
	}
	if src.Source != "Song" {
		t.Fatalf("source = %q, want %q", src.Source, "Song")
	}
	if !bytes.HasPrefix(src.Audio, []byte("OggS")) {
		t.Fatalf("no Ogg stream came out of the double zipped .con")
	}
}

// Browsers save ".sng" as ".dat" or ".bin" all the time.
func TestMisnamedSngLoads(t *testing.T) {
	dir := t.TempDir()
	sng := sngBuild(t, map[string]string{"name": "Renamed", "artist": "Tester"}, []packFile{
		{Name: "notes.chart", Data: []byte("[Song]\n{\n  Name = \"Renamed\"\n}\n")},
		{Name: "song.ogg", Data: tinyOgg(t)},
	})
	path := filepath.Join(dir, "download (3).bin")
	if err := os.WriteFile(path, sng, 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := loadPack(path)
	if err != nil {
		t.Fatalf("loadPack: %v", err)
	}
	if src.Name != "Renamed" {
		t.Fatalf("name = %q, want %q", src.Name, "Renamed")
	}
	if len(src.Audio) == 0 {
		t.Fatal("no audio was read from the renamed .sng")
	}
}

// A console package renamed to something meaningless still has to open.
func TestMisnamedConLoads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.part")
	if err := os.WriteFile(path, stfsTestCon(t, tinyOgg(t)), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := loadPack(path)
	if err != nil {
		t.Fatalf("loadPack: %v", err)
	}
	if !bytes.HasPrefix(src.Audio, []byte("OggS")) {
		t.Fatalf("no Ogg stream came out of the renamed .con (%d bytes)", len(src.Audio))
	}
}

// A folder that mixes two packs cannot be guessed — say so instead of picking.
func TestFolderWithTwoPacksIsRejected(t *testing.T) {
	dir := t.TempDir()
	con := stfsTestCon(t, tinyOgg(t))
	for _, name := range []string{"one.con", "two.rb3con"} {
		if err := os.WriteFile(filepath.Join(dir, name), con, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := loadPack(dir)
	if err == nil || !strings.Contains(err.Error(), "2 song packs") {
		t.Fatalf("wanted an explanation about two packs, got: %v", err)
	}
}

// A real pack whose audio is an MP3 or a FLAC must convert all the way through.
func TestConvertPackWithMP3Audio(t *testing.T) {
	convertAudioPack(t, "mp3", filepath.Join("..", "audio", "testdata", "mono-id3.mp3"))
}

func TestConvertPackWithFLACAudio(t *testing.T) {
	convertAudioPack(t, "flac", filepath.Join("..", "audio", "testdata", "s16-stereo.flac"))
}

func convertAudioPack(t *testing.T, ext, fixture string) {
	t.Helper()
	dir := t.TempDir()
	chart := `[Song]
{
  Name = "MP3 Song"
  Artist = "Tester"
  Resolution = 192
}
[SyncTrack]
{
  0 = B 120000
}
[ExpertDrums]
{
  0 = N 0 0
  192 = N 0 0
}
`
	audio, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("%s fixture: %v", ext, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.chart"), []byte(chart), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "song."+ext), audio, 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := convertPack(dir, out, ConvertOptions{Quality: 70}, func(string) {}); err != nil {
		t.Fatalf("converting a %s pack: %v", ext, err)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("conversion produced no files")
	}
}

// MP3 and FLAC count as pack audio just like Ogg and WAV.
func TestBuildSongInputAcceptsMP3AndFLAC(t *testing.T) {
	chart := []byte("[Song]\n{\n  Name = \"Modern\"\n  Artist = \"Tester\"\n}\n")
	cases := []struct {
		name string
		file string
		want []byte
	}{
		{"mp3", "mono-id3.mp3", []byte("ID3")},
		{"flac", "s16-stereo.flac", []byte("fLaC")},
	}
	for _, c := range cases {
		data, err := os.ReadFile(filepath.Join("..", "audio", "testdata", c.file))
		if err != nil {
			t.Fatalf("%s fixture: %v", c.name, err)
		}
		files := []packFile{
			{Name: "notes.chart", Data: chart},
			{Name: "song." + c.name, Data: data},
		}
		src, err := buildSongInput(files, "Modern", nil)
		if err != nil {
			t.Fatalf("%s: buildSongInput: %v", c.name, err)
		}
		if !bytes.HasPrefix(src.Audio, c.want) {
			t.Fatalf("%s: audio was not taken from the %s file", c.name, c.name)
		}
	}
}
