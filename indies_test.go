package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadVLQ(t *testing.T) {
	cases := []struct {
		in   []byte
		want int
		next int
		bad  bool
	}{
		{[]byte{0x00}, 0, 1, false},
		{[]byte{0x7F}, 127, 1, false},
		{[]byte{0x81, 0x00}, 128, 2, false},
		{[]byte{0xFF, 0xFF, 0x7F}, 2097151, 3, false},
		{[]byte{0x81}, 0, 0, true},
	}
	for _, c := range cases {
		got, next, err := readVLQ(c.in, 0)
		if c.bad {
			if err == nil {
				t.Fatalf("readVLQ(%v) should fail", c.in)
			}
			continue
		}
		if err != nil || got != c.want || next != c.next {
			t.Fatalf("readVLQ(%v) = %d, %d, %v; wanted %d, %d", c.in, got, next, err, c.want, c.next)
		}
	}
}

func TestParseDta(t *testing.T) {
	data := []byte("(song\n   'name' \"Red Flag\"\n   'artist' \"Billy Talent\"\n)\n")
	name, artist := parseDta(data)
	if name != "Red Flag" || artist != "Billy Talent" {
		t.Fatalf("parseDta = %q, %q", name, artist)
	}
	if n, a := parseDta([]byte("anything")); n != "" || a != "" {
		t.Fatalf("parseDta without a song block = %q, %q", n, a)
	}
}

func TestChartSections(t *testing.T) {
	text := "[Song]\r\n{\r\n  Name = Red Flag\r\n}\r\n[ExpertSingle]\r\n{\r\n  0 = N 0 0\r\n  120 = N 1 0\r\n}\r\n"
	sec := chartSections(text)
	if len(sec["Song"]) != 1 || sec["Song"][0] != "Name = Red Flag" {
		t.Fatalf("Song section = %v", sec["Song"])
	}
	if len(sec["ExpertSingle"]) != 2 {
		t.Fatalf("ExpertSingle section = %v", sec["ExpertSingle"])
	}
}

func TestNumberAndFloat(t *testing.T) {
	key, val, ok := numberAfterEquals("  Name = Red Flag ")
	if !ok || key != "Name" || val != "Red Flag" {
		t.Fatalf("numberAfterEquals = %q, %q, %v", key, val, ok)
	}
	if _, _, ok := numberAfterEquals("no equals sign"); ok {
		t.Fatal("numberAfterEquals should return false")
	}
	if got := floatVal(`"120.5"`); got != 120.5 {
		t.Fatalf("floatVal = %v", got)
	}
	if got := floatVal("not-a-number"); got != 0 {
		t.Fatalf("floatVal of junk = %v", got)
	}
}

func TestSafeFileName(t *testing.T) {
	if got := safeFileName(`A/B:C*?"<>|D`); got != "ABCD" {
		t.Fatalf("safeFileName = %q", got)
	}
	if got := safeFileName("   "); got != "song" {
		t.Fatalf("safeFileName of an empty name = %q", got)
	}
}

func TestTitleMatches(t *testing.T) {
	if !titleMatches("Red Flag", "Billy Talent - Red Flag") {
		t.Fatal("titleMatches should match the title")
	}
	if titleMatches("", "anything") {
		t.Fatal("titleMatches with an empty title should be false")
	}
}

func TestOggFromMogg(t *testing.T) {
	if _, err := oggFromMogg([]byte("krotkie")); err == nil {
		t.Fatal("a damaged file should return an error")
	}

	plain := make([]byte, 20)
	offset := 12
	plain[4] = byte(offset)
	copy(plain[offset:], "OggS")
	got, err := oggFromMogg(plain)
	if err != nil || string(got[:4]) != "OggS" {
		t.Fatalf("oggFromMogg = %q, %v", got, err)
	}

	locked := make([]byte, 32)
	locked[0] = 13
	if _, err := oggFromMogg(locked); err == nil || !strings.Contains(err.Error(), "protected") {
		t.Fatalf("a pack with locked audio should give a clear error, got %v", err)
	}

	broken := make([]byte, 32)
	broken[0] = 5
	if _, err := oggFromMogg(broken); err == nil {
		t.Fatal("an unknown format should return an error")
	}
}

// Converting the same pack again must overwrite the finished file, not create
// a "(2)" copy. A different song with the same name still gets its own file.
func TestUniquePathKeepsOneFilePerSong(t *testing.T) {
	dir := t.TempDir()
	first := &metaFile{NameArtist: "Rammstein", NameSong: "Sonne", NameCharter: "Someone"}
	path := filepath.Join(dir, "Rammstein - Sonne.indies")
	if got := uniquePath(path, first); got != path {
		t.Fatalf("first write: %s", got)
	}
	write := func(p string, m *metaFile) {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		w, _ := zw.Create("meta.json")
		b, _ := json.Marshal(m)
		w.Write(b)
		zw.Close()
		f.Close()
	}
	write(path, first)
	if got := uniquePath(path, first); got != path {
		t.Fatalf("the same song should overwrite the file, got: %s", got)
	}
	other := &metaFile{NameArtist: "Rammstein", NameSong: "Sonne", NameCharter: "Other"}
	if got := uniquePath(path, other); got == path {
		t.Fatalf("a different song must not overwrite the file")
	}
}

func TestEnsureChartsFillsEveryDifficulty(t *testing.T) {
	// A pack with one chart only: every difficulty has to come out playable,
	// because the game reads all four and an empty one stalls the load.
	src := []chartNote{{Beat: 1, Id: 0}, {Beat: 2, Id: 1}, {Beat: 3, Id: 0}, {Beat: 4, Id: 1}}
	charts := map[string][]chartNote{"ChartExtreme": src}
	ensureCharts(charts)
	for _, k := range []string{"ChartEasy", "ChartNormal", "ChartHard", "ChartExtreme"} {
		if len(charts[k]) == 0 {
			t.Errorf("%s is empty after ensureCharts", k)
		}
	}
	if len(charts["ChartEasy"]) > len(charts["ChartNormal"]) {
		t.Errorf("easy chart (%d) is denser than normal (%d)", len(charts["ChartEasy"]), len(charts["ChartNormal"]))
	}
}
