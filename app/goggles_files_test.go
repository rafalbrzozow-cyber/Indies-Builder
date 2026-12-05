package main

import "testing"

// The listing of a headset folder: folders first, links left out, names with
// spaces kept whole.
func TestParseFileTable(t *testing.T) {
	out := `total 12
drwxrwx--- 2 root sdcard_rw 4096 2026-12-02 19:59 Indies
-rw-r--r-- 1 shell ext_data_rw 13605633 2026-12-02 19:59 Rammstein - Sonne.indies
lrwxrwxrwx 1 root root 21 2009-01-01 01:00 /sdcard -> /storage/self/primary
`
	got := parseFileTable(out)
	if len(got) != 2 {
		t.Fatalf("want 2 entries (a link left out), got %d: %+v", len(got), got)
	}
	if !got[0].Dir || got[0].Name != "Indies" {
		t.Fatalf("first entry should be the folder Indies, got %+v", got[0])
	}
	if got[1].Dir || got[1].Name != "Rammstein - Sonne.indies" || got[1].Size != 13605633 {
		t.Fatalf("second entry should be the song file, got %+v", got[1])
	}
}
