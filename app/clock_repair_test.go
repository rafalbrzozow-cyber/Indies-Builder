package main

// The beat map of a song must agree with the pack's own notes file. These
// tests take a song built the normal way, break its map the way the old
// count-in bug did, and check that the program puts it back on its own.

import (
	"math"
	"testing"
)

// songWithCountIn builds a finished meta from the pack whose count-in runs at
// a very high tempo, then returns that meta and the raw notes file.
func songWithCountIn(t *testing.T) (*metaFile, []byte, float64) {
	t.Helper()
	const perBeat = 480
	const leadUs = 88135 // 680.7 BPM count-in
	midi := midiWithLeadIn(t, perBeat, leadUs, 4*perBeat, 500000, 8*perBeat)
	text, _, err := midiToChart(midi, 480)
	if err != nil {
		t.Fatalf("midiToChart: %v", err)
	}
	meta, _, err := buildMeta(text, "T", "A", "C")
	if err != nil {
		t.Fatalf("buildMeta: %v", err)
	}
	want := 4*leadUs/1e6 + 4*0.5
	return meta, midi, want
}

func TestRepairLeavesAGoodMapAlone(t *testing.T) {
	meta, midi, want := songWithCountIn(t)
	before := append([]timingPoint{}, meta.SongTiming...)
	fixed, gap, changed := repairTiming(meta.SongTiming, midi, lastChartBeat(meta))
	if changed {
		t.Fatalf("a map matching the notes file was rebuilt (gap %.4f s)", gap)
	}
	if len(fixed) != len(before) {
		t.Fatalf("timing replaced although nothing was wrong: %v -> %v", before, fixed)
	}
	if got := beatTime(fixed, 8); math.Abs(got-want) > 0.01 {
		t.Fatalf("hit at %.3f s, want %.3f s", got, want)
	}
}

func TestRepairRebuildsALateMap(t *testing.T) {
	meta, midi, want := songWithCountIn(t)
	// Put every beat 0.45 s late, the way the capped count-in used to.
	meta.SongTiming = shiftTiming(meta.SongTiming, 0.45)
	fixed, gap, changed := repairTiming(meta.SongTiming, midi, lastChartBeat(meta))
	if !changed {
		t.Fatal("a map half a second off the notes file was left alone")
	}
	if math.Abs(gap+0.45) > 0.01 {
		t.Fatalf("gap reported %.3f s, want about -0.45 s (notes came out late)", gap)
	}
	if got := beatTime(fixed, 8); math.Abs(got-want) > 0.01 {
		t.Fatalf("after repair the hit is at %.3f s, want %.3f s", got, want)
	}
}

// A map whose tempo was squeezed — the whole song running at the wrong speed,
// not merely shifted — is rebuilt too, and lands exactly on the music.
func TestRepairRebuildsASqueezedMap(t *testing.T) {
	meta, midi, want := songWithCountIn(t)
	// What the chart reader used to produce when the count-in was capped at
	// 300 BPM: the lead-in stretches to 0.8 s and every later beat drags.
	meta.SongTiming = []timingPoint{
		{Beat: 0, Timer: 0},
		{Beat: 1, Timer: 0.2},
		{Beat: 4, Timer: 0.8},
		{Beat: 8, Timer: 2.8},
		{Beat: 12, Timer: 4.8},
	}
	fixed, gap, changed := repairTiming(meta.SongTiming, midi, lastChartBeat(meta))
	if !changed {
		t.Fatal("a squeezed map was left alone")
	}
	if math.Abs(gap+0.45) > 0.02 {
		t.Fatalf("gap reported %.3f s, want about -0.45 s", gap)
	}
	if got := beatTime(fixed, 8); math.Abs(got-want) > 0.01 {
		t.Fatalf("after repair the hit is at %.3f s, want %.3f s", got, want)
	}
}

// The pack's clock is read from every track of the notes file, not only the
// first one, so a file that keeps its tempo in a separate track is timed by it.
func TestPackClockReadsEveryTrack(t *testing.T) {
	midi := midiWithTempoInOwnTrack(t, 480, 1000000, 8) // 60 BPM, hit at beat 8
	steps := packClock(midi)
	if len(steps) == 0 {
		t.Fatal("no clock read from a file whose tempo sits in its own track")
	}
	if got := clockSeconds(steps, 8); math.Abs(got-8) > 0.01 {
		t.Fatalf("beat 8 sounds at %.3f s, want 8.000 s", got)
	}
	truth, ok := packTiming(midi, 8)
	if !ok {
		t.Fatal("no beat map built from the notes file")
	}
	if got := beatTime(truth, 8); math.Abs(got-8) > 0.01 {
		t.Fatalf("map puts beat 8 at %.3f s, want 8.000 s", got)
	}
}

// midiWithTempoInOwnTrack builds a two-track file: an unnamed tempo track with
// one tempo of us microseconds per beat, and a Part Drums track with a single
// snare hit at hitTick.
func midiWithTempoInOwnTrack(t *testing.T, perBeat, us, hitTick int) []byte {
	t.Helper()
	part := func(b []byte) []byte {
		hdr := []byte{'M', 'T', 'r', 'k', byte(len(b) >> 24), byte(len(b) >> 16), byte(len(b) >> 8), byte(len(b))}
		return append(hdr, b...)
	}
	tempoTrack := []byte{0x00, 0xFF, 0x51, 0x03, byte(us >> 16), byte(us >> 8), byte(us), 0x00, 0xFF, 0x2F, 0x00}
	drumTrack := []byte{0x00, 0xFF, 0x03, 10, 'P', 'A', 'R', 'T', ' ', 'D', 'R', 'U', 'M', 'S'}
	drumTrack = append(drumTrack, byte((hitTick>>7)|0x80), byte(hitTick&0x7f), 0x99, 96, 100)
	drumTrack = append(drumTrack, 0x00, 0x89, 96, 0, 0x00, 0xFF, 0x2F, 0x00)
	out := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 1, 0, 2, byte(perBeat >> 8), byte(perBeat)}
	out = append(out, part(tempoTrack)...)
	out = append(out, part(drumTrack)...)
	return out
}
