package main

import (
	"strings"
	"testing"
)

// The window is one self-contained page: every picture inside it, no files
// beside the program. If a placeholder survives, the window shows the raw
// token instead of a picture, which looks broken.
func TestPageHasNoLeftoverPlaceholders(t *testing.T) {
	page, err := buildPage()
	if err != nil {
		t.Fatalf("building the page: %v", err)
	}
	for _, token := range []string{"__CSS__", "__JS__", "__HERO__", "__ICON__", "__VERSION__",
		"__ART_GOGGLES__", "__ART_PICO4__", "__ART_QUEST2__", "__ART_QUEST3__",
		"__ART_QUEST3S__", "__ART_QUESTPRO__"} {
		if strings.Contains(page, token) {
			t.Errorf("%s was left in the page", token)
		}
	}
}

// Each headset we recognise needs its own picture inside the page. One
// missing file would mean a headset appears with no picture at all.
func TestPageCarriesAPictureForEveryHeadset(t *testing.T) {
	page, err := buildPage()
	if err != nil {
		t.Fatalf("building the page: %v", err)
	}
	if got := strings.Count(page, "data:image/png;base64,"); got < 6 {
		t.Fatalf("the page carries %d pictures, expected at least 6 (the icon and five headsets)", got)
	}
	// The pictures are chosen by name, so those names have to be in the page.
	for _, key := range []string{"quest3s", "quest3", "quest2", "questpro", "pico4"} {
		if !strings.Contains(page, key+": \"data:image/png;base64,") {
			t.Errorf("no picture is wired up for %s", key)
		}
	}
}
