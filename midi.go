package main

// Reading notes from a MIDI file (the "PART DRUMS" track) and turning them into notes.chart.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type midiEvent struct {
	Tick int
	Kind string // tempo, text, timesig, on, off
	A    int
	B    int
	Text string
}

type midiTrack struct {
	Name   string
	Events []midiEvent
}

type midiFile struct {
	PerBeat int
	Tracks  []midiTrack
}

func readVLQ(d []byte, i int) (int, int, error) {
	v := 0
	for {
		if i >= len(d) {
			return 0, i, errors.New("the notes file is damaged")
		}
		b := d[i]
		i++
		v = (v << 7) | int(b&0x7F)
		if b&0x80 == 0 {
			return v, i, nil
		}
	}
}

func parseMidi(data []byte) (*midiFile, error) {
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil, errors.New("this is not a notes file")
	}
	hlen := int(binary.BigEndian.Uint32(data[4:8]))
	ntrk := int(binary.BigEndian.Uint16(data[10:12]))
	tpb := int(binary.BigEndian.Uint16(data[12:14]))
	pos := 8 + hlen
	mf := &midiFile{PerBeat: tpb}
	if mf.PerBeat == 0 {
		mf.PerBeat = 480
	}

	for t := 0; t < ntrk; t++ {
		if pos+8 > len(data) || string(data[pos:pos+4]) != "MTrk" {
			break
		}
		tlen := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
		pos += 8
		end := pos + tlen
		if end > len(data) {
			end = len(data)
		}
		tr := midiTrack{}
		tick := 0
		status := byte(0)
		for pos < end {
			delta, next, err := readVLQ(data, pos)
			if err != nil {
				break
			}
			pos = next
			tick += delta
			if pos >= end {
				break
			}
			b := data[pos]
			if b&0x80 != 0 {
				status = b
				pos++
			}
			switch {
			case status == 0xFF:
				if pos >= end {
					break
				}
				mtype := data[pos]
				pos++
				ln, next2, err := readVLQ(data, pos)
				if err != nil {
					break
				}
				pos = next2
				if pos+ln > end {
					ln = end - pos
				}
				payload := data[pos : pos+ln]
				pos += ln
				switch mtype {
				case 0x03:
					tr.Name = string(payload)
				case 0x51:
					if ln == 3 {
						micro := int(payload[0])<<16 | int(payload[1])<<8 | int(payload[2])
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "tempo", A: micro})
					}
				case 0x01:
					tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "text", Text: string(payload)})
				case 0x58:
					if ln >= 1 {
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "timesig", A: int(payload[0])})
					}
				}
				status = 0
			case status == 0xF0 || status == 0xF7:
				ln, next2, err := readVLQ(data, pos)
				if err != nil {
					break
				}
				pos = next2 + ln
				status = 0
			default:
				hi := status & 0xF0
				if hi == 0xC0 || hi == 0xD0 {
					pos++
				} else {
					if pos+1 >= end {
						pos = end
						break
					}
					d1 := int(data[pos])
					d2 := int(data[pos+1])
					pos += 2
					switch {
					case hi == 0x90 && d2 > 0:
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "on", A: d1, B: d2})
					case hi == 0x80 || (hi == 0x90 && d2 == 0):
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "off", A: d1})
					}
				}
			}
		}
		mf.Tracks = append(mf.Tracks, tr)
		pos = end
	}
	return mf, nil
}

// --- drum lane to in-game instrument mapping ---

var drumDiffRanges = []struct {
	Name      string
	Low, High int
}{
	{"EasyDrums", 60, 64},
	{"MediumDrums", 72, 76},
	{"HardDrums", 84, 88},
	{"ExpertDrums", 96, 100},
}

var cymbalLaneMarker = map[int]int{2: 66, 3: 67, 4: 68}
var laneAccent = map[int]int{0: 33, 1: 34, 2: 35, 3: 36, 4: 37}
var cymbalTomMarker = map[int]int{110: 66, 111: 67, 112: 68}

func phaseNameFromEvent(text string) string {
	t := strings.Trim(strings.TrimSpace(text), "[]")
	t = strings.ReplaceAll(t, "prc_", "")
	t = strings.ReplaceAll(t, "_", " ")
	t = strings.TrimSpace(strings.ToLower(t))
	if t == "" || strings.Contains(t, "crowd") || strings.HasPrefix(t, "music ") || strings.HasPrefix(t, "end") {
		return ""
	}
	switch {
	case strings.Contains(t, "pre chorus"), strings.Contains(t, "prechorus"):
		return "Pre-Chorus"
	case strings.Contains(t, "post chorus"), strings.Contains(t, "postchorus"):
		return "Chorus"
	case strings.Contains(t, "chorus"):
		return "Chorus"
	case strings.Contains(t, "verse"):
		return "Verse"
	case strings.Contains(t, "intro"):
		return "Intro"
	case strings.Contains(t, "breakdown"), strings.Contains(t, "bridge"):
		return "Bridge"
	case strings.Contains(t, "solo"):
		return "Solo"
	case strings.Contains(t, "outro"):
		return "Outro"
	}
	return ""
}

// pickUpperLaneIDs splits lanes 2/3/4 into different instruments when they hit together.
func pickUpperLaneIDs(present []int, isCymbal map[int]bool) map[int]int {
	want := map[int]int{}
	for _, lane := range present {
		if lane == 2 {
			if isCymbal[lane] {
				want[lane] = 4
			} else {
				want[lane] = 3
			}
		} else {
			if isCymbal[lane] {
				want[lane] = 2
			} else {
				want[lane] = 3
			}
		}
	}
	assigned := map[int]int{}
	used := map[int]bool{}

	order := append([]int{}, present...)
	sort.SliceStable(order, func(i, j int) bool {
		ci, cj := isCymbal[order[i]], isCymbal[order[j]]
		if ci != cj {
			return !ci
		}
		return order[i] < order[j]
	})
	for _, lane := range order {
		w := want[lane]
		if !used[w] {
			assigned[lane] = w
			used[w] = true
		}
	}
	for _, lane := range present {
		if _, ok := assigned[lane]; ok {
			continue
		}
		for _, cand := range []int{3, 2, 4} {
			if !used[cand] {
				assigned[lane] = cand
				used[cand] = true
				break
			}
		}
	}
	return assigned
}

type chartHit struct {
	Tick int
	Lane int
	Vel  int
}

type cymbalSpan struct {
	Start, End, Marker int
}

// Builds the notes.chart text from a MIDI file.
func midiToChart(data []byte, res int) (string, map[string]int, error) {
	mf, err := parseMidi(data)
	if err != nil {
		return "", nil, err
	}

	syncLines := []string{}
	sectionLines := []string{}
	hits := map[string][]chartHit{}
	for _, d := range drumDiffRanges {
		hits[d.Name] = nil
	}
	var spans []cymbalSpan

	hasTS, hasBPM := false, false
	if len(mf.Tracks) > 0 {
		for _, ev := range mf.Tracks[0].Events {
			switch ev.Kind {
			case "tempo":
				if ev.A > 0 {
					bpm := int(float64(60000000) / float64(ev.A) * 1000)
					if bpm < 30000 {
						bpm = 30000
					}
					if bpm > 300000 {
						bpm = 300000
					}
					syncLines = append(syncLines, fmt.Sprintf("  %d = B %d", ev.Tick, bpm))
					if ev.Tick == 0 {
						hasBPM = true
					}
				}
			case "timesig":
				syncLines = append(syncLines, fmt.Sprintf("  %d = TS %d", ev.Tick, ev.A))
				if ev.Tick == 0 {
					hasTS = true
				}
			}
		}
	}
	if !hasTS {
		syncLines = append([]string{"  0 = TS 4"}, syncLines...)
	}
	if !hasBPM {
		syncLines = append([]string{"  0 = B 120000"}, syncLines...)
	}

	for _, tr := range mf.Tracks {
		name := strings.ToUpper(strings.TrimSpace(tr.Name))
		if strings.Contains(name, "EVENTS") {
			for _, ev := range tr.Events {
				if ev.Kind == "text" {
					if ph := phaseNameFromEvent(ev.Text); ph != "" {
						sectionLines = append(sectionLines, fmt.Sprintf("  %d = E \"section %s\"", ev.Tick, ph))
					}
				}
			}
		}
		if name != "PART DRUMS" {
			continue
		}
		open := map[int]midiEvent{}
		for _, ev := range tr.Events {
			switch ev.Kind {
			case "on":
				open[ev.A] = ev
			case "off":
				start, ok := open[ev.A]
				if !ok {
					continue
				}
				delete(open, ev.A)
				if marker, ok := cymbalTomMarker[ev.A]; ok {
					spans = append(spans, cymbalSpan{Start: start.Tick, End: ev.Tick, Marker: marker})
					continue
				}
				if ev.A == 116 {
					continue
				}
				for _, d := range drumDiffRanges {
					if ev.A >= d.Low && ev.A <= d.High {
						hits[d.Name] = append(hits[d.Name], chartHit{Tick: start.Tick, Lane: ev.A - d.Low, Vel: start.B})
						break
					}
				}
			}
		}
	}

	isCymbalLane := func(tick, lane int) bool {
		marker, ok := cymbalLaneMarker[lane]
		if !ok {
			return false
		}
		for _, s := range spans {
			if tick >= s.Start && tick < s.End && s.Marker == marker {
				return true
			}
		}
		return false
	}

	var b strings.Builder
	b.WriteString("[Song]\n{\n")
	fmt.Fprintf(&b, "  Resolution = %d\n", res)
	b.WriteString("  Player2 = bass\n  Difficulty = 0\n  PreviewStart = 0\n  PreviewEnd = 0\n")
	b.WriteString("  MusicStream = \"song.ogg\"\n}\n")
	b.WriteString("[SyncTrack]\n{\n")
	sort.SliceStable(syncLines, func(i, j int) bool { return tickOf(syncLines[i]) < tickOf(syncLines[j]) })
	for _, l := range syncLines {
		b.WriteString(l + "\n")
	}
	b.WriteString("}\n[Events]\n{\n")
	sort.SliceStable(sectionLines, func(i, j int) bool { return tickOf(sectionLines[i]) < tickOf(sectionLines[j]) })
	for _, l := range sectionLines {
		b.WriteString(l + "\n")
	}
	b.WriteString("}\n")

	counts := map[string]int{}
	for _, d := range drumDiffRanges {
		diffHits := hits[d.Name]
		if len(diffHits) == 0 {
			continue
		}
		byTick := map[int]map[int]int{}
		for _, h := range diffHits {
			if byTick[h.Tick] == nil {
				byTick[h.Tick] = map[int]int{}
			}
			if cur, ok := byTick[h.Tick][h.Lane]; !ok || h.Vel > cur {
				byTick[h.Tick][h.Lane] = h.Vel
			}
		}
		ticks := make([]int, 0, len(byTick))
		for t := range byTick {
			ticks = append(ticks, t)
		}
		sort.Ints(ticks)

		fmt.Fprintf(&b, "[%s]\n{\n", d.Name)
		for _, tick := range ticks {
			lanes := byTick[tick]
			var upper []int
			for _, l := range []int{2, 3, 4} {
				if _, ok := lanes[l]; ok {
					upper = append(upper, l)
				}
			}
			isCym := map[int]bool{}
			for _, l := range upper {
				isCym[l] = isCymbalLane(tick, l)
			}
			assigned := pickUpperLaneIDs(upper, isCym)

			for _, lane := range []int{0, 1} {
				vel, ok := lanes[lane]
				if !ok {
					continue
				}
				fmt.Fprintf(&b, "  %d = N %d 0\n", tick, lane)
				if vel >= 127 {
					fmt.Fprintf(&b, "  %d = N %d 0\n", tick, laneAccent[lane])
				}
			}
			for _, lane := range upper {
				inst, ok := assigned[lane]
				if !ok {
					continue
				}
				fmt.Fprintf(&b, "  %d = N %d 0\n", tick, lane)
				if inst == 2 || inst == 4 {
					fmt.Fprintf(&b, "  %d = N %d 0\n", tick, cymbalLaneMarker[lane])
				}
				if lanes[lane] >= 127 {
					fmt.Fprintf(&b, "  %d = N %d 0\n", tick, laneAccent[lane])
				}
			}
		}
		b.WriteString("}\n")
		counts[d.Name] = len(diffHits)
	}

	total := 0
	for _, n := range counts {
		total += n
	}
	if total == 0 {
		return "", nil, errors.New("the pack has no drum notes")
	}
	return b.String(), counts, nil
}

func tickOf(line string) int {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0
	}
	v := 0
	for _, c := range fields[0] {
		if c < '0' || c > '9' {
			return v
		}
		v = v*10 + int(c-'0')
	}
	return v
}
