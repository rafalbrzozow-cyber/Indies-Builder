package main

import "testing"

// The helper prints a table with a total line, files of every kind and names
// that contain spaces — only the finished songs count.
func TestParseSongTable(t *testing.T) {
	out := "total 302100\n" +
		"-rw-r--r-- 1 shell   ext_data_rw 13605633 2026-12-02 19:59 10,000 Days (Wings Pt 2).indies\n" +
		"-rw-r--r-- 1 shell   ext_data_rw  5166430 2026-12-02 19:57 Back In The Game.indies\n" +
		"-rw-r--r-- 1 shell   ext_data_rw      512 2026-12-02 19:57 notes.txt\n" +
		"drwxrwx--x 2 shell   ext_data_rw     4096 2026-12-02 19:57 covers\n" +
		"short line\n"
	songs := parseSongTable(out)
	if len(songs) != 2 {
		t.Fatalf("expected 2 songs, got %d: %+v", len(songs), songs)
	}
	if songs[0].Name != "10,000 Days (Wings Pt 2).indies" {
		t.Errorf("name with spaces was cut: %q", songs[0].Name)
	}
	if songs[0].Size != 13605633 {
		t.Errorf("size read wrong: %d", songs[0].Size)
	}
	if songs[0].When != "2026-12-02 19:59" {
		t.Errorf("date read wrong: %q", songs[0].When)
	}
	if songs[1].Name != "Back In The Game.indies" {
		t.Errorf("second song wrong: %q", songs[1].Name)
	}
}

// Sending twice must not duplicate: what is already there is skipped, and the
// comparison ignores upper and lower case.
func TestMissingSongsSkipsWhatIsThere(t *testing.T) {
	local := []HeadsetSong{
		{Name: "Green Day - Basket Case.indies"},
		{Name: "Nirvana - Breed.indies"},
		{Name: "Metallica - One.indies"},
	}
	onHeadset := []HeadsetSong{
		{Name: "Green Day - Basket Case.indies"},
		{Name: "nirvana - breed.INDIES"},
	}
	missing := missingSongs(local, onHeadset)
	if len(missing) != 1 || missing[0].Name != "Metallica - One.indies" {
		t.Fatalf("expected only Metallica to be missing, got %+v", missing)
	}
}

// Nothing on the headset = everything from the output folder is waiting.
func TestMissingSongsEmptyHeadset(t *testing.T) {
	local := []HeadsetSong{{Name: "a.indies"}, {Name: "b.indies"}}
	if got := missingSongs(local, nil); len(got) != 2 {
		t.Fatalf("expected 2 waiting, got %d", len(got))
	}
}

// Only a plain song name from the output folder may travel over the cable.
func TestSafeSongName(t *testing.T) {
	good := []string{"Song.indies", "10,000 Days (Wings Pt 2).indies", "a b.indies"}
	for _, name := range good {
		if !safeSongName(name) {
			t.Errorf("%q should be allowed", name)
		}
	}
	bad := []string{"", "..\\Song.indies", "C:/Songs/Song.indies", "Song.txt", "folder/Song.indies"}
	for _, name := range bad {
		if safeSongName(name) {
			t.Errorf("%q should be refused", name)
		}
	}
}
