package main

// Guard tests for chart files whose header hides behind a byte-order mark and
// whose clock is finer than ours. Both used to squeeze a song into 40% of its
// real length, which players heard as "the notes end after a minute".

import (
	"math"
	"strings"
	"testing"
)

func TestBuildMetaReadsResolutionBehindBOM(t *testing.T) {
	text := "\ufeff[Song]\r\n{\r\n  Name = \"T\"\r\n  Resolution = 192\r\n}\r\n" +
		"[SyncTrack]\r\n{\r\n  0 = B 120000\r\n}\r\n" +
		"[ExpertDrums]\r\n{\r\n  0 = N 0 0\r\n  768 = N 0 0\r\n  1536 = N 0 0\r\n}\r\n"
	meta, counts, err := buildMeta(text, "T", "A", "C")
	if err != nil {
		t.Fatalf("buildMeta: %v", err)
	}
	if counts["ExpertDrums"] != 3 {
		t.Fatalf("notes: got %d, want 3", counts["ExpertDrums"])
	}
	last := meta.ChartExtreme[len(meta.ChartExtreme)-1].Beat
	if math.Abs(last-8) > 1e-6 {
		t.Fatalf("last beat = %v, want 8 (1536 ticks at 192 per beat)", last)
	}
	if len(meta.SongTiming) == 0 || meta.SongTiming[0].Beat != 0 {
		t.Fatalf("timing not read: %+v", meta.SongTiming)
	}
}

func TestMidiToChartKeepsFileClock(t *testing.T) {
	// One drum hit at tick 384 in a file that counts 192 steps per beat
	// (= two beats in). The written chart must say 192, not 480, otherwise
	// the hit lands at 0.8 beats instead of 2.
	midi := midiWithOneHit(t, 192, 384)
	if dbg, err := parseMidi(midi); err != nil {
		t.Fatalf("parseMidi: %v", err)
	} else {
		for _, tr := range dbg.Tracks {
			t.Logf("track %q ppq=%d events=%+v", tr.Name, dbg.PerBeat, tr.Events)
		}
	}
	text, counts, err := midiToChart(midi, 480)
	if err != nil {
		t.Fatalf("midiToChart: %v", err)
	}
	if !strings.Contains(text, "Resolution = 192") {
		t.Fatalf("chart kept our clock instead of the file's:\n%s", text[:120])
	}
	if counts["ExpertDrums"] != 1 {
		t.Fatalf("notes: got %v", counts)
	}
	meta, _, err := buildMeta(text, "T", "A", "C")
	if err != nil {
		t.Fatalf("buildMeta: %v", err)
	}
	if got := meta.ChartExtreme[len(meta.ChartExtreme)-1].Beat; math.Abs(got-2) > 1e-6 {
		t.Fatalf("hit beat = %v, want 2", got)
	}
}

// TestFastCountInKeepsTiming guards the count-in of many packs: a few beats
// at a very high tempo that put the first bar exactly where the music starts.
// Capping that tempo used to push every note in the song half a second late,
// which players heard as "the notes are all over the place".
func TestFastCountInKeepsTiming(t *testing.T) {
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
	// The hit sits 4 count-in beats plus 4 normal beats into the song.
	want := 4*leadUs/1e6 + 4*0.5
	got := beatTime(meta.SongTiming, 8)
	if math.Abs(got-want) > 0.01 {
		t.Fatalf("hit at %.3f s, want %.3f s (timing %+v, chart:\n%s)", got, want, meta.SongTiming, text)
	}
}

// midiWithLeadIn builds a track named Part Drums with a count-in tempo, a
// second tempo at the given tick and one snare hit at hitTick.
func midiWithLeadIn(t *testing.T, perBeat, leadUs, changeTick, changeUs, hitTick int) []byte {
	t.Helper()
	vlq := func(v int) []byte {
		buf := []byte{byte(v & 0x7f)}
		for v >>= 7; v > 0; v >>= 7 {
			buf = append([]byte{byte(v&0x7f | 0x80)}, buf...)
		}
		return buf
	}
	tempo := func(us int) []byte {
		return []byte{0xFF, 0x51, 0x03, byte(us >> 16), byte(us >> 8), byte(us)}
	}
	track := []byte{}
	track = append(track, vlq(0)...)
	track = append(track, 0xFF, 0x03, 10, 'P', 'A', 'R', 'T', ' ', 'D', 'R', 'U', 'M', 'S')
	track = append(track, vlq(0)...)
	track = append(track, tempo(leadUs)...)
	track = append(track, vlq(changeTick)...)
	track = append(track, tempo(changeUs)...)
	track = append(track, vlq(hitTick-changeTick)...)
	track = append(track, 0x99, 96, 100)
	track = append(track, vlq(0)...)
	track = append(track, 0x89, 96, 0)
	track = append(track, vlq(0)...)
	track = append(track, 0xFF, 0x2F, 0)
	hdr := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 0, 0, 1, byte(perBeat >> 8), byte(perBeat)}
	hdr = append(hdr, 'M', 'T', 'r', 'k',
		byte(len(track)>>24), byte(len(track)>>16), byte(len(track)>>8), byte(len(track)))
	return append(hdr, track...)
}

// midiWithOneHit builds the smallest valid MIDI holding one Part Drums note.
func midiWithOneHit(t *testing.T, perBeat, tick int) []byte {
	t.Helper()
	vlq := func(v int) []byte {
		buf := []byte{byte(v & 0x7f)}
		for v >>= 7; v > 0; v >>= 7 {
			buf = append([]byte{byte(v&0x7f | 0x80)}, buf...)
		}
		return buf
	}
	track := []byte{}
	track = append(track, vlq(0)...)
	track = append(track, 0xFF, 0x03, 10, 'P', 'A', 'R', 'T', ' ', 'D', 'R', 'U', 'M', 'S')
	track = append(track, vlq(tick)...)
	track = append(track, 0x99, 96, 100) // expert snare on
	track = append(track, vlq(0)...)
	track = append(track, 0x89, 96, 0) // and off
	track = append(track, vlq(0)...)
	track = append(track, 0xFF, 0x2F, 0)
	hdr := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 0, 0, 1, byte(perBeat >> 8), byte(perBeat)}
	hdr = append(hdr, 'M', 'T', 'r', 'k',
		byte(len(track)>>24), byte(len(track)>>16), byte(len(track)>>8), byte(len(track)))
	return append(hdr, track...)
}
