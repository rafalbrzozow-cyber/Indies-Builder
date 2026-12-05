package main

// The real catalogues, checked only when the environment allows it:
// INDIESBUILDER_LIVE=1 go test -run LiveSample -v

import (
	"testing"
)

func TestLiveSampleKornCold(t *testing.T) {
	liveOn(t)
	got := (&App{}).chartListen("Korn", "Cold")
	if !got.OK {
		t.Fatalf("no sample: %s", got.Error)
	}
	if !bandMatches(extractBand(got.Match), "Korn") {
		t.Fatalf("matched another band: %q", got.Match)
	}
	t.Logf("sample from %s: %s (song %ds) %s", got.Source, got.Match, got.Length, got.URL)
}

func TestLiveSampleUnknownBand(t *testing.T) {
	liveOn(t)
	got := (&App{}).chartListen("Zzzqqq No Such Band", "Nothing At All")
	if got.OK {
		t.Fatalf("played something anyway: %q", got.Match)
	}
	t.Logf("refused, as it should: %s", got.Error)
}

// extractBand takes the band out of a "Band — Song" label.
func extractBand(label string) string {
	for i, r := range label {
		if r == '—' {
			return label[:i]
		}
	}
	return label
}
