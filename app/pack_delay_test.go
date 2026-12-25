package main

// Reading the offset a pack asks for, and moving the chart or the sound by it.

import (
	"testing"

	"indiesbuilder/audio"
)

func TestIniDelayReadsWholeMilliseconds(t *testing.T) {
	cases := []struct {
		raw  string
		want float64
	}{
		{"2000", 2},
		{"2000.0", 2},
		{"1500", 1.5},
		{"-12.7", -0.012}, // only the digits before the point count
		{"0.1", 0},        // zero means the pack asks for nothing
		{".5", 0},
		{"", 0},
		{"abc", 0},
		{"  250 ", 0.25},
	}
	for _, c := range cases {
		got := iniDelaySeconds(map[string]string{"delay": c.raw})
		if got != c.want {
			t.Errorf("delay %q: got %v, want %v", c.raw, got, c.want)
		}
	}
	if got := iniDelaySeconds(map[string]string{}); got != 0 {
		t.Errorf("no delay line: got %v, want 0", got)
	}
}

func TestWholeNumberKeepsSign(t *testing.T) {
	cases := map[string]int{
		"2000": 2000, "2000.9": 2000, "-12.7": -12, "+30": 30,
		"1e3": 1, "0.5": 0, "-0": 0, ".": 0, "": 0, "x": 0,
	}
	for raw, want := range cases {
		if got := wholeNumber(raw); got != want {
			t.Errorf("wholeNumber(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestChartOffsetReadsSongSection(t *testing.T) {
	chart := "[Song]\n{\n  Name = \"Some Song\"\n  Offset = 0.35\n  Resolution = 192\n}\n[SyncTrack]\n{\n  0 = B 120000\n}\n"
	if got := chartOffsetSeconds(chart); got != 0.35 {
		t.Errorf("offset: got %v, want 0.35", got)
	}
	zero := "[Song]\n{\n  Offset = 0\n}\n"
	if got := chartOffsetSeconds(zero); got != 0 {
		t.Errorf("zero offset: got %v, want 0", got)
	}
	quoted := "[Song]\n{\n  Offset = \"0.5\"\n}\n"
	if got := chartOffsetSeconds(quoted); got != 0.5 {
		t.Errorf("quoted offset: got %v, want 0.5", got)
	}
	if got := chartOffsetSeconds("[Song]\n{\n  Name = x\n}\n"); got != 0 {
		t.Errorf("missing offset: got %v, want 0", got)
	}
	if got := chartOffsetSeconds(""); got != 0 {
		t.Errorf("empty chart: got %v, want 0", got)
	}
}

func TestShiftTimingMovesEveryMoment(t *testing.T) {
	in := []timingPoint{{Beat: 0, Timer: 0}, {Beat: 1, Timer: 0.435}, {Beat: 657, Timer: 285.652}}
	out := shiftTiming(in, 2)
	if len(out) != len(in) {
		t.Fatalf("length changed: %d -> %d", len(in), len(out))
	}
	for i, p := range out {
		if p.Beat != in[i].Beat {
			t.Errorf("beat %d changed: %v -> %v", i, in[i].Beat, p.Beat)
		}
	}
	if out[0].Timer != 2 || out[1].Timer != 2.435 || out[2].Timer != 287.652 {
		t.Errorf("timers wrong: %+v", out)
	}
	if got := shiftTiming(nil, 2); len(got) != 0 {
		t.Errorf("nil points gave %d points", len(got))
	}
	if out = shiftTiming([]timingPoint{{Beat: 0, Timer: 0.0004}}, 0); out[0].Timer != 0 {
		t.Errorf("rounding: got %v, want 0", out[0].Timer)
	}
}

func TestPadHeadAddsQuietOpening(t *testing.T) {
	tr := &audio.Track{Samples: []float32{1, 2, 3, 4}, Channels: 2, Rate: 1000, Frames: 2}
	padded := padHead(tr, 2)
	if padded.Frames != 2002 {
		t.Fatalf("frames: got %d, want 2002", padded.Frames)
	}
	if len(padded.Samples) != 2002*2 {
		t.Fatalf("samples: got %d, want %d", len(padded.Samples), 2002*2)
	}
	for i := 0; i < 2000*2; i++ {
		if padded.Samples[i] != 0 {
			t.Fatalf("opening not silent at %d: %v", i, padded.Samples[i])
		}
	}
	if padded.Samples[4000] != 1 || padded.Samples[4001] != 2 || padded.Samples[4002] != 3 || padded.Samples[4003] != 4 {
		t.Errorf("old sound not kept after the silence: %v", padded.Samples[4000:])
	}
	if tr.Frames != 2 || tr.Samples[0] != 1 {
		t.Error("padded track was changed in place")
	}
	if padHead(tr, 0) != tr {
		t.Error("zero pad changed the track")
	}
	if padHead(tr, -1) != tr {
		t.Error("negative pad changed the track")
	}
	if padHead(nil, 1) != nil {
		t.Error("nil track changed")
	}
}
