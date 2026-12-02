package main

// Test ryzyka: czy bez ffmpeg odczytamy i zapiszemy dzwiek.
import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"indiesbuilder/audio"
)

func main() {
	in := os.Args[1]
	out := os.Args[2]

	start := time.Now()
	tr, err := audio.DecodeOgg(in)
	if err != nil {
		fmt.Println("BLAD odczytu:", err)
		os.Exit(1)
	}
	dur := float64(tr.Frames) / float64(tr.Rate)
	fmt.Printf("odczytano: %d kanalow, %d Hz, %.1f s, czas %.2f s\n",
		tr.Channels, tr.Rate, dur, time.Since(start).Seconds())

	// Pare kanalow do sumowania (te same zasady co w obecnym skrypcie).
	var pairs [][2]int
	for i := 0; i+1 < tr.Channels; i += 2 {
		pairs = append(pairs, [2]int{i, i + 1})
	}
	var mixed *audio.Track
	if tr.Channels > 2 {
		mixed = tr.MixStereo(pairs, 0.45)
		fmt.Printf("zmiksowano %d par kanalow do stereo\n", len(pairs))
	} else {
		mixed = tr
	}

	start = time.Now()
	os.MkdirAll(filepath.Dir(out), 0o755)
	if err := mixed.EncodeOgg(out, 0.6); err != nil {
		fmt.Println("BLAD zapisu:", err)
		os.Exit(1)
	}
	st, _ := os.Stat(out)
	fmt.Printf("zapisano: %s (%.1f MB), czas %.2f s\n", out, float64(st.Size())/1024/1024, time.Since(start).Seconds())
}
