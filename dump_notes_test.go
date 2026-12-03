package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// TestDumpNotes writes raw drum note ticks (expert lanes 96..100) plus the
// tempo map and the chart's own note ticks, so we can compare them outside Go.
func TestDumpNotes(t *testing.T) {
	dst := os.Getenv("DUMP_DIR")
	if dst == "" {
		t.Skip("no DUMP_DIR")
	}
	dir := os.Getenv("DUMP_PACKS")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		src, err := loadPack(p)
		if err != nil {
			continue
		}
		if len(src.Midi) == 0 {
			continue
		}
		mf, err := parseMidi(src.Midi)
		if err != nil {
			t.Logf("%s: %v", e.Name(), err)
			continue
		}
		type out struct {
			PerBeat int
			Tempos  [][2]int
			Drums   []int
			Lanes   map[int][]int
		}
		o := out{PerBeat: mf.PerBeat, Lanes: map[int][]int{}}
		for _, tr := range mf.Tracks {
			nm := tr.Name
			for _, ev := range tr.Events {
				if ev.Kind == "tempo" {
					o.Tempos = append(o.Tempos, [2]int{ev.Tick, ev.A})
				}
			}
			if nm != "PART DRUMS" {
				continue
			}
			open := map[int]midiEvent{}
			for _, ev := range tr.Events {
				switch ev.Kind {
				case "on":
					open[ev.A] = ev
				case "off":
					st, ok := open[ev.A]
					if !ok {
						continue
					}
					delete(open, ev.A)
					if ev.A >= 96 && ev.A <= 100 {
						o.Drums = append(o.Drums, st.Tick)
						lane := ev.A - 96
						o.Lanes[lane] = append(o.Lanes[lane], st.Tick)
					}
				}
			}
		}
		sort.Ints(o.Drums)
		for k := range o.Lanes {
			sort.Ints(o.Lanes[k])
		}
		data, _ := json.Marshal(o)
		os.WriteFile(filepath.Join(dst, e.Name()+"_notes.json"), data, 0o644)
		fmt.Printf("%s: %d expert notes, %d tempo events\n", e.Name(), len(o.Drums), len(o.Tempos))
	}
}
