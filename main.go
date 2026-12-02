package main

// Program "Indies Builder" - zamienia paczki piosenek na gotowe pliki dla gry.
// Uzytkownik nie musi instalowac zadnych dodatkowych programow.

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"indiesbuilder/audio"
)

var inputFolder = "DO_ZROBIENIA"
var outputFolder = "GOTOWE"

func main() {
	start := time.Now()
	args := os.Args[1:]

	exeDir := "."
	if p, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(p)
	}

	var targets []string
	outDir := filepath.Join(exeDir, outputFolder)

	if len(args) == 0 {
		inDir := filepath.Join(exeDir, inputFolder)
		os.MkdirAll(inDir, 0o755)
		os.MkdirAll(outDir, 0o755)
		entries, err := os.ReadDir(inDir)
		if err != nil {
			fmt.Println("Nie moge otworzyc folderu z paczkami:", err)
			pause()
			return
		}
		for _, e := range entries {
			targets = append(targets, filepath.Join(inDir, e.Name()))
		}
		if len(targets) == 0 {
			fmt.Println("Utworzylem obok siebie dwa foldery:")
			fmt.Println("  " + inputFolder + " - tutaj wrzuc paczki piosenek")
			fmt.Println("  " + outputFolder + " - tutaj pojawia sie gotowe pliki")
			fmt.Println("Potem uruchom program jeszcze raz.")
			pause()
			return
		}
	} else {
		for _, a := range args {
			targets = append(targets, a)
		}
		if len(args) == 1 {
			st, err := os.Stat(args[0])
			if err == nil && !st.IsDir() {
				outDir = filepath.Dir(args[0])
			}
		}
	}

	ok, failed := 0, 0
	for _, t := range targets {
		name := filepath.Base(t)
		fmt.Println()
		fmt.Println("=== " + name + " ===")
		if err := convertOne(t, outDir); err != nil {
			fmt.Println("   POMINIETE:", err)
			failed++
			continue
		}
		ok++
	}

	fmt.Println()
	fmt.Printf("Gotowe: %d, pominiete: %d, czas %.1f s\n", ok, failed, time.Since(start).Seconds())
	fmt.Println("Pliki sa w:", outDir)

	if len(args) == 0 {
		pause()
	}
}

func pause() {
	fmt.Print("Nacisnij Enter, aby zamknac...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func convertOne(path, outDir string) error {
	src, err := loadPack(path)
	if err != nil {
		return err
	}
	fmt.Printf("   Utwor: %s - %s\n", src.Artist, src.Name)

	// --- nuty ---
	var chartText string
	if len(src.Midi) > 0 {
		text, counts, err := midiToChart(src.Midi, 480)
		if err != nil {
			return err
		}
		chartText = text
		fmt.Printf("   Nuty: %s\n", countsText(counts))
	} else if len(src.Chart) > 0 {
		chartText = string(src.Chart)
		fmt.Println("   Nuty: z pliku w paczce")
	} else {
		return errNoChart
	}

	meta, counts, err := buildMeta(chartText, src.Name, src.Artist, src.Charter)
	if err != nil {
		return err
	}
	if len(src.Midi) == 0 {
		fmt.Printf("   Nuty: %s\n", countsText(counts))
	}
	if src.Name != "" {
		meta.NameSong = src.Name
	}
	if src.Artist != "" {
		meta.NameArtist = src.Artist
	}

	// --- dzwiek ---
	tmpDir, err := os.MkdirTemp("", "indies-audio-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	srcPath := filepath.Join(tmpDir, "src.ogg")
	if err := os.WriteFile(srcPath, src.Audio, 0o644); err != nil {
		return err
	}

	track, err := audio.DecodeOgg(srcPath)
	if err != nil {
		return err
	}
	fmt.Printf("   Dzwiek: %d kanalow, %.0f s\n", track.Channels, float64(track.Frames)/float64(track.Rate))

	mixed := mixForGame(track)
	fmt.Printf("   Dzwiek gotowy: %.0f s, %.0f Hz\n", float64(mixed.Frames)/float64(mixed.Rate), float64(mixed.Rate))

	outOggPath := filepath.Join(tmpDir, "song.ogg")
	if err := mixed.EncodeOgg(outOggPath, 0.6); err != nil {
		return err
	}
	ogg, err := os.ReadFile(outOggPath)
	if err != nil {
		return err
	}

	preview := previewWAV(mixed, 6)

	cover := src.Cover
	if len(cover) == 0 {
		cover = fetchCover(src.Artist, src.Name)
		if len(cover) > 0 {
			fmt.Println("   Okladka: pobrana z internetu")
		}
	}
	if len(cover) == 0 {
		cover = fallbackCover(1024)
		fmt.Println("   Okladka: narysowalem wlasna")
	}

	display := strings.TrimSpace(src.Artist + " - " + src.Name)
	if src.Artist == "" || src.Artist == "Unknown" {
		display = src.Name
	}

	out, err := writeIndies(outDir, meta, ogg, cover, preview, display)
	if err != nil {
		return err
	}
	st, _ := os.Stat(out)
	fmt.Printf("   ZAPISANE: %s (%.1f MB)\n", filepath.Base(out), float64(st.Size())/1024/1024)
	return nil
}

// Wybiera najlepszy sposob zlozenia dzwieku w stereo.
func mixForGame(t *audio.Track) *audio.Track {
	if t.Channels <= 2 {
		return t
	}
	level := channelLevels(t)
	var loud []int
	for ch, db := range level {
		if db > -55 {
			loud = append(loud, ch)
		}
	}
	sort.Ints(loud)

	if len(loud) == 2 && loud[0]%2 == 0 {
		fmt.Printf("   Dzwiek: uzywam kanalow %d i %d\n", loud[0], loud[1])
		return t.MixStereo([][2]int{{loud[0], loud[1]}}, 1.0)
	}

	var pairs [][2]int
	for _, ch := range loud {
		if ch%2 == 0 && hasInt(loud, ch+1) {
			pairs = append(pairs, [2]int{ch, ch + 1})
		}
	}
	if len(pairs) > 0 {
		fmt.Printf("   Dzwiek: suma %d par kanalow\n", len(pairs))
		return t.MixStereo(pairs, 0.45)
	}
	if len(loud) >= 2 {
		return t.MixStereo([][2]int{{loud[0], loud[1]}}, 1.0)
	}
	var all [][2]int
	for i := 0; i+1 < t.Channels; i += 2 {
		all = append(all, [2]int{i, i + 1})
	}
	return t.MixStereo(all, 0.45)
}

func hasInt(arr []int, v int) bool {
	for _, x := range arr {
		if x == v {
			return true
		}
	}
	return false
}

// Mierzy glosnosc kazdego kanalu (w decybelach).
func channelLevels(t *audio.Track) []float64 {
	sums := make([]float64, t.Channels)
	counts := make([]int, t.Channels)
	step := 7
	for i := 0; i < t.Frames; i += step {
		for c := 0; c < t.Channels; c++ {
			v := float64(t.Samples[i*t.Channels+c])
			sums[c] += v * v
			counts[c]++
		}
	}
	out := make([]float64, t.Channels)
	for c := range sums {
		if counts[c] == 0 {
			out[c] = -999
			continue
		}
		rms := math.Sqrt(sums[c] / float64(counts[c]))
		if rms <= 0.000001 {
			out[c] = -999
			continue
		}
		out[c] = 20 * math.Log10(rms)
	}
	return out
}

func countsText(counts map[string]int) string {
	names := map[string]string{
		"EasyDrums":   "latwy",
		"MediumDrums": "sredni",
		"HardDrums":   "trudny",
		"ExpertDrums": "ekspert",
	}
	var parts []string
	for _, key := range []string{"EasyDrums", "MediumDrums", "HardDrums", "ExpertDrums"} {
		if n, ok := counts[key]; ok && n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", names[key], n))
		}
	}
	if len(parts) == 0 {
		return "brak"
	}
	return strings.Join(parts, ", ")
}
