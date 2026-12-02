package main

// Buduje gotowy plik .indies: nuty, tempo, sekcje, dzwiek, okladka, podkladka.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"indiesbuilder/audio"
)

type timingPoint struct {
	Beat  float64 `json:"beat"`
	Timer float64 `json:"timer"`
}

type phasePoint struct {
	Beat      float64 `json:"beat"`
	Phase     int     `json:"phase"`
	Power     float64 `json:"power"`
	PhaseName string  `json:"phaseName"`
}

type chartNote struct {
	Beat     float64 `json:"Beat"`
	Strength int     `json:"Strength"`
	Id       int     `json:"Id"`
}

type metaFile struct {
	NameArtist        string        `json:"NameArtist"`
	NameSong          string        `json:"NameSong"`
	NameCharter       string        `json:"NameCharter"`
	FilePath          string        `json:"FilePath"`
	SongOffsetSeconds float64       `json:"SongOffsetSeconds"`
	SongTiming        []timingPoint `json:"SongTiming"`
	SongPhases        []phasePoint  `json:"SongPhases"`
	ChartEasy         []chartNote   `json:"ChartEasy"`
	ChartNormal       []chartNote   `json:"ChartNormal"`
	ChartHard         []chartNote   `json:"ChartHard"`
	ChartExtreme      []chartNote   `json:"ChartExtreme"`
}

var phaseTable = map[string]struct {
	No    int
	Power float64
}{
	"intro":      {1, 0.6},
	"verse":      {2, 0.7},
	"pre-chorus": {3, 0.75},
	"chorus":     {4, 0.9},
	"bridge":     {5, 0.8},
	"solo":       {6, 0.85},
	"outro":      {7, 0.7},
}

var diffToField = map[string]*[]chartNote{}

func chartSections(text string) map[string][]string {
	out := map[string][]string{}
	cur := ""
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = line[1 : len(line)-1]
			out[cur] = []string{}
			continue
		}
		if line == "{" || line == "}" {
			continue
		}
		if cur != "" {
			out[cur] = append(out[cur], line)
		}
	}
	return out
}

func numberAfterEquals(line string) (string, string, bool) {
	i := strings.Index(line, "=")
	if i < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:i])
	val := strings.TrimSpace(line[i+1:])
	return key, val, true
}

func floatVal(s string) float64 {
	v, err := strconv.ParseFloat(strings.Trim(s, `"`), 64)
	if err != nil {
		return 0
	}
	return v
}

// Zamienia notes.chart na zawartosc meta.json.
func buildMeta(chartText, name, artist, charter string) (*metaFile, map[string]int, error) {
	sections := chartSections(chartText)

	res := 480
	for _, line := range sections["Song"] {
		if key, val, ok := numberAfterEquals(line); ok {
			switch key {
			case "Name":
				if v := strings.Trim(val, `"`); v != "" {
					name = v
				}
			case "Artist":
				if v := strings.Trim(val, `"`); v != "" {
					artist = v
				}
			case "Charter":
				if v := strings.Trim(val, `"`); v != "" {
					charter = v
				}
			case "Resolution":
				if r := int(floatVal(val)); r > 0 {
					res = r
				}
			}
		}
	}

	// mapa tempa
	type tempo struct {
		tick int
		bpm  float64
	}
	var tempos []tempo
	for _, line := range sections["SyncTrack"] {
		parts := strings.Fields(line)
		if len(parts) >= 4 && parts[1] == "=" && parts[2] == "B" {
			tick, err := strconv.Atoi(parts[0])
			if err != nil {
				continue
			}
			bpm := floatVal(parts[3]) / 1000.0
			if bpm > 0 {
				tempos = append(tempos, tempo{tick, bpm})
			}
		}
	}
	for i := 1; i < len(tempos); i++ {
		for j := i; j > 0 && tempos[j].tick < tempos[j-1].tick; j-- {
			tempos[j], tempos[j-1] = tempos[j-1], tempos[j]
		}
	}
	if len(tempos) == 0 || tempos[0].tick != 0 {
		tempos = append([]tempo{{0, 120}}, tempos...)
	}

	timing := []timingPoint{{Beat: 0, Timer: 0}}
	timer := 0.0
	prevTick, prevBPM := tempos[0].tick, tempos[0].bpm
	for i, t := range tempos {
		if i > 0 {
			timer += float64(t.tick-prevTick) / float64(res) * (60.0 / prevBPM)
		}
		beat := float64(t.tick) / float64(res)
		switch {
		case i == 0:
			timing = append(timing, timingPoint{Beat: 1, Timer: 60.0 / t.bpm})
		case i < len(tempos)-1:
			timing = append(timing, timingPoint{Beat: beat, Timer: timer})
			timing = append(timing, timingPoint{Beat: beat + 1, Timer: timer + 60.0/t.bpm})
		default:
			timing = append(timing, timingPoint{Beat: beat, Timer: timer})
		}
		prevTick, prevBPM = t.tick, t.bpm
	}

	// sekcje
	phases := []phasePoint{}
	for _, line := range sections["Events"] {
		if !strings.Contains(line, `= E "section `) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		tick, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		idx := strings.Index(line, `"section `)
		nm := strings.Trim(strings.TrimSpace(line[idx+len(`"section `):]), `"`)
		info, ok := phaseTable[strings.ToLower(nm)]
		if !ok {
			info.No, info.Power = 2, 0.7
		}
		phases = append(phases, phasePoint{
			Beat:      math.Round(float64(tick)/float64(res)*10000) / 10000,
			Phase:     info.No,
			Power:     info.Power,
			PhaseName: nm,
		})
	}

	// nuty
	charts := map[string][]chartNote{}
	diffs := map[string]string{
		"EasyDrums":   "ChartEasy",
		"MediumDrums": "ChartNormal",
		"HardDrums":   "ChartHard",
		"ExpertDrums": "ChartExtreme",
	}
	for diff, field := range diffs {
		perTick := map[int]map[int]int{}
		for _, line := range sections[diff] {
			parts := strings.Fields(line)
			if len(parts) < 5 || parts[2] != "N" {
				continue
			}
			tick, err1 := strconv.Atoi(parts[0])
			lane, err2 := strconv.Atoi(parts[3])
			if err1 != nil || err2 != nil {
				continue
			}
			if perTick[tick] == nil {
				perTick[tick] = map[int]int{}
			}
			perTick[tick][lane]++
		}
		ticks := make([]int, 0, len(perTick))
		for t := range perTick {
			ticks = append(ticks, t)
		}
		sortInts(ticks)

		for _, tick := range ticks {
			lanes := perTick[tick]
			var upper []int
			for _, l := range []int{2, 3, 4} {
				if _, ok := lanes[l]; ok {
					upper = append(upper, l)
				}
			}
			isCym := map[int]bool{}
			for _, l := range upper {
				isCym[l] = (l == 2 && hasLane(lanes, 66)) || (l == 3 && hasLane(lanes, 67)) || (l == 4 && hasLane(lanes, 68))
			}
			assigned := pickUpperLaneIDs(upper, isCym)
			beat := float64(tick) / float64(res)

			for _, lane := range []int{0, 1} {
				if !hasLane(lanes, lane) {
					continue
				}
				strength := 0
				if hasLane(lanes, laneAccent[lane]) {
					strength = 1
				}
				charts[field] = append(charts[field], chartNote{Beat: beat, Strength: strength, Id: lane})
			}
			for _, lane := range upper {
				inst, ok := assigned[lane]
				if !ok {
					continue
				}
				strength := 0
				if hasLane(lanes, laneAccent[lane]) {
					strength = 1
				}
				charts[field] = append(charts[field], chartNote{Beat: beat, Strength: strength, Id: inst})
			}
		}
	}

	lastBeat := 0.0
	for _, arr := range charts {
		for _, n := range arr {
			if n.Beat > lastBeat {
				lastBeat = n.Beat
			}
		}
	}
	if lastBeat > timing[len(timing)-1].Beat {
		bpmLast := tempos[len(tempos)-1].bpm
		end := math.Ceil(lastBeat)
		extra := end - timing[len(timing)-1].Beat
		timing = append(timing, timingPoint{Beat: end, Timer: timing[len(timing)-1].Timer + extra*(60.0/bpmLast)})
	}

	meta := &metaFile{
		NameArtist:   artist,
		NameSong:     name,
		NameCharter:  charter,
		SongTiming:   timing,
		SongPhases:   phases,
		ChartEasy:    charts["ChartEasy"],
		ChartNormal:  charts["ChartNormal"],
		ChartHard:    charts["ChartHard"],
		ChartExtreme: charts["ChartExtreme"],
	}
	counts := map[string]int{}
	for f, arr := range charts {
		counts[f] = len(arr)
	}
	return meta, counts, nil
}

func hasLane(m map[int]int, lane int) bool {
	_, ok := m[lane]
	return ok
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

// Zamienia probki na plik WAV (krotka podkladka do odtwarzacza).
func previewWAV(t *audio.Track, seconds float64) []byte {
	frames := int(seconds * float64(t.Rate))
	if frames > t.Frames {
		frames = t.Frames
	}
	if frames <= 0 {
		return nil
	}
	var buf bytes.Buffer
	dataLen := frames * 2
	buf.WriteString("RIFF")
	writeU32(&buf, uint32(36+dataLen))
	buf.WriteString("WAVEfmt ")
	writeU32(&buf, 16)
	writeU16(&buf, 1)
	writeU16(&buf, 1)
	writeU32(&buf, uint32(t.Rate))
	writeU32(&buf, uint32(t.Rate*2))
	writeU16(&buf, 2)
	writeU16(&buf, 16)
	buf.WriteString("data")
	writeU32(&buf, uint32(dataLen))
	for i := 0; i < frames; i++ {
		var v float32
		for c := 0; c < t.Channels; c++ {
			v += t.Samples[i*t.Channels+c]
		}
		v /= float32(t.Channels)
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		writeU16(&buf, uint16(int16(v*32767)))
	}
	return buf.Bytes()
}

func writeU32(b *bytes.Buffer, v uint32) {
	b.Write([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}

func writeU16(b *bytes.Buffer, v uint16) {
	b.Write([]byte{byte(v), byte(v >> 8)})
}

// Rysuje okladke, gdy paczka jej nie ma.
func fallbackCover(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		t := float64(y) / float64(size-1)
		r := float64(22 + 46*t)
		g := float64(24 + 34*t)
		bl := float64(34 + 62*t)
		for x := 0; x < size; x++ {
			dx := (float64(x) - float64(size)*0.3) / (float64(size) * 0.75)
			dy := (float64(y) - float64(size)*0.25) / (float64(size) * 0.75)
			glow := 1 - math.Sqrt(dx*dx+dy*dy)
			if glow < 0 {
				glow = 0
			}
			glow *= glow
			img.Set(x, y, color.RGBA{
				R: clamp8(r + 120*glow),
				G: clamp8(g + 30*glow),
				B: clamp8(bl + 90*glow),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func clamp8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func safeFileName(s string) string {
	bad := `\/:*?"<>|`
	out := strings.Map(func(r rune) rune {
		if strings.ContainsRune(bad, r) {
			return -1
		}
		return r
	}, s)
	out = strings.TrimSpace(out)
	if out == "" {
		out = "utwor"
	}
	return out
}

// Sklada plik .indies.
func writeIndies(outDir string, meta *metaFile, ogg []byte, cover []byte, preview []byte, display string) (string, error) {
	os.MkdirAll(outDir, 0o755)
	target := filepath.Join(outDir, safeFileName(display)+".indies")
	tmp := target + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)

	add := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	metaJSON, err := json.MarshalIndent(meta, "", "    ")
	if err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := add("meta.json", metaJSON); err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := add("audio.ogg", ogg); err != nil {
		zw.Close()
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if len(cover) > 0 {
		add("cover.png", cover)
	}
	if len(preview) > 0 {
		add("preview.wav", preview)
	}
	if err := zw.Close(); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	f.Close()
	if err := os.Rename(tmp, target); err != nil {
		return "", err
	}
	return target, nil
}

var errNoChart = errors.New("w paczce nie ma nut")
var _ = fmt.Sprintf
