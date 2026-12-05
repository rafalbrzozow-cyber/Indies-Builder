package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"indiesbuilder/audio"
)

// rbmoggScratch returns a temporary directory (preferably inside the tools'
// working directory, so nothing litters the repository).
func rbmoggScratch(t *testing.T) string {
	t.Helper()
	base := filepath.Join(os.Getenv("HOME"), "AppData", "Local", "hermes", "cache", "scratch")
	if st, err := os.Stat(base); err == nil && st.IsDir() {
		if dir, err := os.MkdirTemp(base, "rbmogg-test-"); err == nil {
			t.Cleanup(func() { os.RemoveAll(dir) })
			return dir
		}
	}
	return t.TempDir()
}

func rbmoggLargestMogg(p *stfsPack) *stfsFile {
	var best *stfsFile
	for i := range p.files {
		f := &p.files[i]
		if f.IsDir || !strings.HasSuffix(strings.ToLower(f.Name), ".mogg") {
			continue
		}
		if best == nil || f.Size > best.Size {
			best = f
		}
	}
	return best
}

// rbmoggSampleDecrypt pulls the largest .mogg file out of the pack and decrypts it.
func rbmoggSampleDecrypt(t *testing.T, path string) ([]byte, *stfsFile) {
	t.Helper()
	pack, err := openStfs(path)
	if err != nil {
		t.Fatalf("opening %s: %v", path, err)
	}
	f := rbmoggLargestMogg(pack)
	if f == nil {
		t.Fatalf("no .mogg file in %s", path)
	}
	for layout := 0; layout < 2; layout++ {
		pack.layout = layout
		payload := pack.read(*f)
		if len(payload) < 20 || payload[0] < 11 {
			continue
		}
		if dec, err := rbmoggDecrypt(payload); err == nil {
			t.Logf("%s: .mogg %s, version %d, block layout %d, %d bytes",
				filepath.Base(path), f.Name, payload[0], layout, len(payload))
			return dec, f
		}
	}
	t.Fatalf("could not decrypt .mogg from %s", path)
	return nil, nil
}

func TestRBMoggDecryptRealPacks(t *testing.T) {
	samples := []string{
		filepath.Join("..", "PACKS", "RLCHZ_EAGLEHASLANDED2XBP"),
		filepath.Join("..", "PACKS", "SheepQueen_Deutschland_rb3con"),
		filepath.Join("..", "PACKS", "Soen_Monarch_v41x_rb3con"),
	}
	for _, path := range samples {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			if _, err := os.Stat(path); err != nil {
				t.Skip("no sample pack:", path)
			}
			dec, _ := rbmoggSampleDecrypt(t, path)
			ogg, err := oggFromMogg(dec)
			if err != nil {
				t.Fatalf("the decrypted .mogg does not yield an Ogg stream: %v", err)
			}
			if !bytes.HasPrefix(ogg, []byte("OggS")) {
				t.Fatalf("the decrypted stream does not start with OggS")
			}
			dir := rbmoggScratch(t)
			sound := filepath.Join(dir, "audio.ogg")
			if err := os.WriteFile(sound, ogg, 0o644); err != nil {
				t.Fatalf("writing the sample: %v", err)
			}
			track, err := audio.DecodeOgg(sound)
			if err != nil {
				t.Fatalf("reading the decrypted audio: %v", err)
			}
			sec := float64(track.Frames) / float64(track.Rate)
			if sec < 3 {
				t.Fatalf("the audio is too short: %.2f s", sec)
			}
			peak := 0.0
			for _, v := range track.Samples {
				peak = math.Max(peak, math.Abs(float64(v)))
			}
			if peak < 0.01 {
				t.Fatalf("the audio is silence (peak %.4f)", peak)
			}
			t.Logf("%s: %.1f s, %d channels, peak %.2f", filepath.Base(path), sec, track.Channels, peak)
		})
	}
}

func TestRBMoggDecryptRejectsBadInput(t *testing.T) {
	if dec, err := rbmoggDecrypt([]byte{10, 0, 0, 0}); err != nil || len(dec) != 4 || dec[0] != 10 {
		t.Fatalf("version 10 should pass through unchanged: %v", err)
	}

	cases := map[string][]byte{
		"too short":         {13, 0, 0},
		"bad version":       append([]byte{99}, make([]byte, 200)...),
		"random headers 13": make([]byte, 4096),
		"truncated":         make([]byte, 30),
	}
	cases["random headers 13"][0] = 13
	cases["random headers 13"][4] = 0x00
	cases["random headers 13"][5] = 0x04 // Ogg stream below 1024
	cases["random headers 13"][16] = 1   // one header entry
	for i := 8; i < len(cases["random headers 13"]); i++ {
		cases["random headers 13"][i] = byte(i * 7)
	}

	for name, data := range cases {
		if dec, err := rbmoggDecrypt(data); err == nil {
			t.Fatalf("%s: expected an error, got %d bytes", name, len(dec))
		}
	}
}
