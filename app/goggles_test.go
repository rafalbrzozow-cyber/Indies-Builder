package main

// Checks that the sidebar can tell a plugged-in headset from an unplugged one,
// and that it says the right thing in each case, without any real cable.

import (
	"errors"
	"strings"
	"testing"
)

const devicesQuest = `* daemon not running; starting now at tcp:5037
* daemon started successfully
List of devices attached
2G0YC5ZH6R00TF         device product:eureka model:Quest_3 device:eureka transport_id:1
`

func TestParseAdbDevicesReadsQuest(t *testing.T) {
	devs := parseAdbDevices(devicesQuest)
	if len(devs) != 1 {
		t.Fatalf("want 1 device, got %d", len(devs))
	}
	d := devs[0]
	if d.Serial != "2G0YC5ZH6R00TF" || d.State != "device" {
		t.Fatalf("bad device: %+v", d)
	}
	if d.Model != "Quest 3" {
		t.Fatalf("want model Quest 3, got %q", d.Model)
	}
}

func TestParseAdbDevicesNothing(t *testing.T) {
	if devs := parseAdbDevices("List of devices attached\n\n"); len(devs) != 0 {
		t.Fatalf("want no devices, got %+v", devs)
	}
}

func TestPickDevicePrefersAllowed(t *testing.T) {
	devs := []adbDevice{{Serial: "a", State: "unauthorized"}, {Serial: "b", State: "device"}}
	if d := pickDevice(devs); d.Serial != "b" {
		t.Fatalf("want the allowed device, got %+v", d)
	}
}

func TestPrettyHeadset(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Quest_3", "Quest 3"},
		{"Quest_2", "Quest 2"},
		{"OCULUS_Quest_2", "Oculus Quest 2"},
		{"Pico_4", "Pico 4"},
		{"", ""},
	} {
		if got := prettyHeadset(c.in); got != c.want {
			t.Errorf("prettyHeadset(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCountSongs(t *testing.T) {
	out := "song one.indies\nsong two.indies\nnotes.txt\n\n"
	if got := countSongs(out); got != 2 {
		t.Fatalf("want 2 songs, got %d", got)
	}
	if got := countSongs(""); got != 0 {
		t.Fatalf("want 0 songs, got %d", got)
	}
}

func TestFolderReady(t *testing.T) {
	if !folderReady(smashFolder+"\r\n", nil) {
		t.Fatal("folder should count as there")
	}
	if folderReady("ls: "+smashFolder+": No such file or directory", errors.New("exit 1")) {
		t.Fatal("missing folder must not count as there")
	}
	if folderReady("ls: "+smashFolder+": No such file or directory", nil) {
		t.Fatal("an older helper answering 0 must not count as there either")
	}
	if folderReady("", errors.New("exit 1")) {
		t.Fatal("empty answer must not count as there")
	}
}

// fakeAdb answers like the helper would, from a table of canned replies.
func fakeAdb(replies map[string]string, failures map[string]bool) adbRunner {
	return func(adb string, args ...string) (string, error) {
		key := strings.Join(args, " ")
		out := replies[key]
		if failures[key] && out == "" {
			return "", errors.New("exit 1")
		}
		return out, nil
	}
}

func TestReadGogglesNoHelper(t *testing.T) {
	s := readGoggles(func() string { return "" }, fakeAdb(nil, nil))
	if s.State != "nohelper" || s.Title == "" || s.Detail == "" {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestReadGogglesUnplugged(t *testing.T) {
	s := readGoggles(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": "List of devices attached\n\n",
	}, nil))
	if s.State != "off" {
		t.Fatalf("want off, got %+v", s)
	}
}

func TestReadGogglesNeedsAllowTap(t *testing.T) {
	s := readGoggles(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": "List of devices attached\n2G0Y unauthorized\n",
	}, nil))
	if s.State != "waiting" {
		t.Fatalf("want waiting, got %+v", s)
	}
}

func TestReadGogglesReadyCountsSongs(t *testing.T) {
	serial := "2G0YC5ZH6R00TF"
	s := readGoggles(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": devicesQuest,
		"-s " + serial + " shell ls -d " + smashFolder + " 2>/dev/null": smashFolder + "\n",
		"-s " + serial + " shell ls " + smashFolder:                     "a.indies\nb.indies\n",
	}, nil))
	if s.State != "ready" || !s.Ready || s.Songs != 2 {
		t.Fatalf("want ready with 2 songs, got %+v", s)
	}
	if s.Model != "Quest 3" {
		t.Fatalf("want the headset named, got %q", s.Model)
	}
	if !strings.Contains(s.Detail, "2") {
		t.Fatalf("detail should mention the songs: %q", s.Detail)
	}
}

func TestReadGogglesGameMissing(t *testing.T) {
	serial := "2G0YC5ZH6R00TF"
	s := readGoggles(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": devicesQuest,
		"-s " + serial + " shell ls -d " + smashFolder + " 2>/dev/null": "ls: No such file or directory\n",
		"-s " + serial + " shell pm list packages " + smashPackage:      "package:nothing.else\n",
	}, nil))
	if s.State != "noapp" {
		t.Fatalf("want noapp, got %+v", s)
	}
}

func TestReadGogglesFolderNotMadeYet(t *testing.T) {
	serial := "2G0YC5ZH6R00TF"
	s := readGoggles(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": devicesQuest,
		"-s " + serial + " shell ls -d " + smashFolder + " 2>/dev/null": "ls: No such file or directory\n",
		"-s " + serial + " shell pm list packages " + smashPackage:      "package:" + smashPackage + "\n",
	}, nil))
	if s.State != "nofolder" {
		t.Fatalf("want nofolder, got %+v", s)
	}
}

func TestReadGogglesHelperSilent(t *testing.T) {
	s := readGoggles(func() string { return "adb" }, fakeAdb(nil, map[string]bool{"devices -l": true}))
	if s.State != "error" {
		t.Fatalf("want error, got %+v", s)
	}
}
