package main

import "testing"

// The catalogue answers a Korn request with Static-X "Cold" first; the sample
// must never come from another band.

func TestPickSampleRefusesAnotherBand(t *testing.T) {
	hits := []sampleHit{
		{Artist: "Static-X", Track: "Cold (Radio Mix a.k.a. Deep Freeze Mix)", Preview: "https://x/staticx.m4a"},
		{Artist: "Korn", Track: "Cold", Preview: "https://x/korn.m4a"},
	}
	if got := pickSample(hits, "Korn", "Cold"); got != 1 {
		t.Fatalf("pick = %d, want the Korn row (1)", got)
	}

	only := []sampleHit{{Artist: "Static-X", Track: "Cold", Preview: "https://x/staticx.m4a"}}
	if got := pickSample(only, "Korn", "Cold"); got != -1 {
		t.Fatalf("pick = %d, want -1 when only another band is offered", got)
	}
}

func TestPickSampleAllowsTitleSuffix(t *testing.T) {
	hits := []sampleHit{
		{Artist: "Static-X", Track: "Cold", Preview: "https://x/a.m4a"},
		{Artist: "Korn", Track: "Cold (Remastered 2011)", Preview: "https://x/b.m4a"},
	}
	if got := pickSample(hits, "Korn", "Cold"); got != 1 {
		t.Fatalf("pick = %d, want the Korn remaster (1)", got)
	}
}

func TestPickSampleNeedsPreview(t *testing.T) {
	hits := []sampleHit{{Artist: "Korn", Track: "Cold", Preview: ""}}
	if got := pickSample(hits, "Korn", "Cold"); got != -1 {
		t.Fatalf("pick = %d, want -1 without an audio link", got)
	}
}

func TestBandMatches(t *testing.T) {
	yes := [][2]string{
		{"Korn", "Korn"},
		{"Korn feat. Amy Lee", "Korn"},
		{"KORN", "korn"},
	}
	for _, p := range yes {
		if !bandMatches(p[0], p[1]) {
			t.Fatalf("bandMatches(%q, %q) = false, want true", p[0], p[1])
		}
	}
	no := [][2]string{
		{"Static-X", "Korn"},
		{"Korn", "Static-X"},
		{"", "Korn"},
		{"Kornfield", "Korn"},
	}
	for _, p := range no {
		if bandMatches(p[0], p[1]) {
			t.Fatalf("bandMatches(%q, %q) = true, want false", p[0], p[1])
		}
	}
}
