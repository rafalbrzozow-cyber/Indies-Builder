package main

import (
	"errors"
	"strings"
	"testing"
)

// The row that ends an install run must never leave the owner guessing: each
// ending names the goggles — on them, or why not — and the songs always stay
// converted in the output folder.

func TestInstallNoteSongsOnGoggles(t *testing.T) {
	results := []*ConvertResult{{OutPath: `C:\out\Song One.indies`}}
	note, sent := installNote(results, GogglesState{Ready: true}, nil)
	if !sent {
		t.Fatal("songs did go across, the row must say so")
	}
	if !strings.Contains(note, "Song One.indies") || !strings.Contains(note, "goggles") {
		t.Fatalf("note must name the song and the goggles, got %q", note)
	}
}

func TestInstallNoteSeveralSongs(t *testing.T) {
	results := []*ConvertResult{{OutPath: `C:\out\A.indies`}, {OutPath: `C:\out\B.indies`}}
	note, sent := installNote(results, GogglesState{Ready: true}, nil)
	if !sent || !strings.Contains(note, "2 songs") {
		t.Fatalf("a pack that holds two songs must count them, got %q (sent=%v)", note, sent)
	}
}

func TestInstallNoteNoGogglesKeepsConversion(t *testing.T) {
	state := GogglesState{State: "off", Detail: "Connect the headset with the USB cable."}
	note, sent := installNote([]*ConvertResult{{OutPath: `C:\out\Song.indies`}}, state, nil)
	if sent {
		t.Fatal("nothing reached the goggles, sent must be false")
	}
	if !strings.Contains(note, "nothing sent") || !strings.Contains(note, "output folder") {
		t.Fatalf("note must say the songs stayed converted, got %q", note)
	}
	if !strings.Contains(note, state.Detail) {
		t.Fatalf("note must repeat the headset page's reason %q, got %q", state.Detail, note)
	}
}

func TestInstallNoteEmptyDetailStillExplains(t *testing.T) {
	note, sent := installNote([]*ConvertResult{{OutPath: `C:\out\Song.indies`}}, GogglesState{State: "waiting"}, nil)
	if sent || !strings.Contains(note, "not ready") {
		t.Fatalf("a missing reason must not leave a blank ending, got %q (sent=%v)", note, sent)
	}
}

func TestInstallNoteSendFails(t *testing.T) {
	note, sent := installNote([]*ConvertResult{{OutPath: `C:\out\Song.indies`}}, GogglesState{Ready: true},
		errors.New("the headset did not answer"))
	if sent || !strings.Contains(note, "nothing sent") || !strings.Contains(note, "did not answer") {
		t.Fatalf("a failed copy must say nothing was sent and why, got %q (sent=%v)", note, sent)
	}
}
