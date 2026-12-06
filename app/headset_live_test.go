package main

// A live check of the headset browser against a headset plugged into the
// computer. It is skipped unless REAL_HEADSET=1, because it needs real
// hardware: run it with the goggles connected to see what the window would
// show for each of the three buttons.

import (
	"os"
	"testing"
)

func TestHeadsetFoldersLive(t *testing.T) {
	if os.Getenv("REAL_HEADSET") != "1" {
		t.Skip("no REAL_HEADSET=1")
	}
	a := &App{}
	for _, where := range []string{"", "/storage/emulated/0", "/"} {
		f := a.headsetFiles(where)
		names := make([]string, 0, 4)
		for _, e := range f.Entries {
			names = append(names, e.Name)
			if len(names) == 5 {
				break
			}
		}
		t.Logf("%-22q path=%-28q entries=%d free=%q note=%q first=%v",
			where, f.Path, len(f.Entries), f.Free, f.Problem, names)
		if f.Problem != "" {
			t.Fatalf("%s: %s", where, f.Problem)
		}
		if len(f.Entries) == 0 {
			t.Fatalf("%s: empty", where)
		}
	}
}
