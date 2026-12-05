package audio

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata files were generated once with ffmpeg and are a few kilobytes each:
//
//	ffmpeg -f lavfi -i "sine=frequency=440:sample_rate=22050:duration=0.12" \
//	  -ac 1 -c:a libmp3lame -b:a 32k mono-id3.mp3
//	ffmpeg -f lavfi -i "sine=frequency=660:sample_rate=44100:duration=0.08" \
//	  -ac 2 -c:a libmp3lame -b:a 96k -id3v2_version 0 -write_id3v2 0 stereo-raw.mp3
//	ffmpeg -f lavfi -i "sine=frequency=440:sample_rate=8000:duration=0.12" \
//	  -ac 2 -c:a flac -sample_fmt s16 s16-stereo.flac
//	ffmpeg -f lavfi -i "sine=frequency=440:sample_rate=8000:duration=0.12" \
//	  -ac 1 -c:a flac -sample_fmt s32 s24-mono.flac

func checkTrack(t *testing.T, tr *Track, wantChannels, wantRate int) {
	t.Helper()
	if tr == nil {
		t.Fatal("decoder returned no track")
	}
	if tr.Channels != wantChannels {
		t.Fatalf("channels = %d, want %d", tr.Channels, wantChannels)
	}
	if tr.Rate != wantRate {
		t.Fatalf("rate = %d, want %d", tr.Rate, wantRate)
	}
	if tr.Frames <= 0 {
		t.Fatalf("frames = %d, want > 0", tr.Frames)
	}
	if len(tr.Samples) != tr.Frames*tr.Channels {
		t.Fatalf("len(samples) = %d, want frames*channels = %d", len(tr.Samples), tr.Frames*tr.Channels)
	}
	peak := 0.0
	for _, s := range tr.Samples {
		if math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) {
			t.Fatalf("sample is not finite: %v", s)
		}
		if s < -1 || s > 1 {
			t.Fatalf("sample %v outside -1..1", s)
		}
		if a := math.Abs(float64(s)); a > peak {
			peak = a
		}
	}
	if peak < 0.05 {
		t.Fatalf("decoded audio is silent (peak %v)", peak)
	}
}

func TestDecodeMP3WithID3(t *testing.T) {
	tr, err := DecodeFile(filepath.Join("testdata", "mono-id3.mp3"))
	if err != nil {
		t.Fatalf("DecodeFile: %v", err)
	}
	// Mono MP3 comes back as duplicated stereo, which is what the encoder wants.
	checkTrack(t, tr, 2, 22050)
	if tr.Frames < 2000 {
		t.Fatalf("frames = %d, expected roughly 0.12s at 22kHz", tr.Frames)
	}
}

func TestDecodeMP3RawFrames(t *testing.T) {
	tr, err := DecodeFile(filepath.Join("testdata", "stereo-raw.mp3"))
	if err != nil {
		t.Fatalf("DecodeFile: %v", err)
	}
	checkTrack(t, tr, 2, 44100)
}

func TestDecodeFLAC16Stereo(t *testing.T) {
	tr, err := DecodeFile(filepath.Join("testdata", "s16-stereo.flac"))
	if err != nil {
		t.Fatalf("DecodeFile: %v", err)
	}
	checkTrack(t, tr, 2, 8000)
	if tr.Frames < 800 || tr.Frames > 1100 {
		t.Fatalf("frames = %d, expected about 960", tr.Frames)
	}
}

func TestDecodeFLAC24Mono(t *testing.T) {
	tr, err := DecodeFile(filepath.Join("testdata", "s24-mono.flac"))
	if err != nil {
		t.Fatalf("DecodeFile: %v", err)
	}
	checkTrack(t, tr, 1, 8000)
}

func TestDecodeFLACFromBytes(t *testing.T) {
	data := readTestFile(t, "s16-stereo.flac")
	tr, err := DecodeBytes(data, "song.flac")
	if err != nil {
		t.Fatalf("DecodeBytes: %v", err)
	}
	checkTrack(t, tr, 2, 8000)
}

func TestIntToFloatBitDepths(t *testing.T) {
	cases := []struct {
		in   int32
		bits int
		want float32
	}{
		{127, 8, 127.0 / 128},
		{-128, 8, -1},
		{32767, 16, 32767.0 / 32768},
		{32768, 16, 1},
		{8388607, 24, 8388607.0 / 8388608},
		{0, 16, 0},
	}
	for _, c := range cases {
		if got := intToFloat(c.in, c.bits); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("intToFloat(%d, %d) = %v, want %v", c.in, c.bits, got, c.want)
		}
	}
}

func TestIsMP3Frame(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"mpeg1 layer3", []byte{0xFF, 0xFB, 0x90, 0x64}, true},
		{"mpeg2 layer3", []byte{0xFF, 0xF3, 0x80, 0x64}, true},
		{"aac adts", []byte{0xFF, 0xF1, 0x50, 0x80}, false},
		{"not a frame", []byte{0x00, 0xFB, 0x90, 0x64}, false},
		{"short", []byte{0xFF}, false},
	}
	for _, c := range cases {
		if got := IsMP3Frame(c.data); got != c.want {
			t.Errorf("%s: IsMP3Frame = %v, want %v", c.name, got, c.want)
		}
	}
}

// MPEG 2.5 (8-12 kHz) is outside the pure-Go decoder — say why, not "invalid".
func TestMPEG25GivesClearError(t *testing.T) {
	// 0xFF 0xE3 = frame sync, version bits 00 (MPEG 2.5), layer III.
	data := make([]byte, 512)
	data[0], data[1] = 0xFF, 0xE3
	if !IsMP3(data) {
		t.Fatal("IsMP3 should still recognise the frame")
	}
	_, err := DecodeBytes(data, "low.mp3")
	if err == nil || !strings.Contains(err.Error(), "MPEG 2.5") {
		t.Fatalf("want an explanation about MPEG 2.5, got: %v", err)
	}
}

func readTestFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return data
}

func TestMixTracksKeepsSongLoudness(t *testing.T) {
	// A steady guitar plus a drum with sharp peaks: after mixing, the loudness
	// has to sit around -14 dBFS instead of dropping far below the rest of the
	// library, and nothing may clip.
	const rate, frames = 44100, 44100
	guitar := &Track{Samples: make([]float32, frames*2), Channels: 2, Rate: rate, Frames: frames}
	drums := &Track{Samples: make([]float32, frames*2), Channels: 2, Rate: rate, Frames: frames}
	for i := 0; i < frames; i++ {
		g := float32(0.08 * math.Sin(2*math.Pi*220*float64(i)/rate))
		d := float32(0)
		if i%4410 < 40 { // a short loud hit four times a second
			d = 0.9
		}
		guitar.Samples[i*2], guitar.Samples[i*2+1] = g, g
		drums.Samples[i*2], drums.Samples[i*2+1] = d, d
	}
	mix := MixTracks([]*Track{guitar, drums})
	var sumsq float64
	peak := 0.0
	for _, v := range mix.Samples {
		sumsq += float64(v) * float64(v)
		if a := math.Abs(float64(v)); a > peak {
			peak = a
		}
	}
	rms := math.Sqrt(sumsq / float64(len(mix.Samples)))
	if db := 20 * math.Log10(rms); db < -17 || db > -11 {
		t.Errorf("mix loudness %.1f dBFS, want around -14", db)
	}
	if peak > 0.99 {
		t.Errorf("mix peak %.2f clips", peak)
	}
}
