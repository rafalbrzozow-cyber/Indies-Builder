package main

// Turning drum hits into a chart in the game's own text format.

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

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
	// The ticks we copy out are counted in the MIDI file's own clock. If the
	// file uses a finer clock than ours (192 steps per beat instead of 480),
	// writing our number next to its ticks squeezes the whole song into 40% of
	// its real length. So we keep the file's own clock.
	if mf.PerBeat > 0 {
		res = mf.PerBeat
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
					// Many packs start with a few "count-in" beats at a huge
					// tempo so the song begins exactly where the first bar
					// does. Capping those at 300 BPM stretched the count-in
					// from a fraction of a second to most of one and pushed
					// every note in the song late by the same amount.
					if bpm > 10000000 {
						bpm = 10000000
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
