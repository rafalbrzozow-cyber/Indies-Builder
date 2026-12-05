package main

// A live look at the real cable: it runs only when a headset is actually
// plugged in and allowed, so a machine without goggles simply skips it.

import "testing"

func TestLiveGoggles(t *testing.T) {
	adb := findAdb()
	if adb == "" {
		t.Skip("no helper for talking to Android was found on this PC")
	}
	out, _ := runAdb(adb, "devices", "-l")
	if len(parseAdbDevices(out)) == 0 {
		t.Skip("no headset plugged in")
	}
	s := readGoggles(findAdb, runAdb)
	if s.State == "error" || s.State == "nohelper" {
		t.Fatalf("the headset is there but the check failed: %+v", s)
	}
	if s.Ready && s.Model == "" {
		t.Fatalf("ready, but the headset has no name: %+v", s)
	}
	t.Logf("state=%s model=%q detail=%q songs=%d", s.State, s.Model, s.Detail, s.Songs)
}
