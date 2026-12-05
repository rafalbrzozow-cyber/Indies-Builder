package audio

// Shared entry point for every audio format found in rhythm-game packs:
// Ogg Vorbis, Opus, WAV, MP3 and FLAC.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/hajimehoshi/go-mp3"
	"github.com/mewkiz/flac"
)

// DecodeFile recognises the format by the file contents, not by the
// extension, because packs are often downloaded with mangled names.
func DecodeFile(path string) (*Track, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return DecodeBytes(data, path)
}

// DecodeBytes is DecodeFile for data already in memory. The path is only used
// by decoders that need a file name (Ogg Vorbis is decoded through cgo).
func DecodeBytes(data []byte, path string) (*Track, error) {
	if len(data) < 16 {
		return nil, errors.New("audio file is empty")
	}
	switch {
	case bytes.HasPrefix(data, []byte("OggS")):
		if isOpus(data) {
			return DecodeOpus(data)
		}
		return DecodeOgg(path)
	case bytes.HasPrefix(data, []byte("RIFF")):
		return DecodeWAV(data)
	case bytes.HasPrefix(data, []byte("fLaC")):
		return DecodeFLAC(data)
	case IsMP3(data):
		tr, err := DecodeMP3(data)
		if err == nil {
			return tr, nil
		}
		// Some FLAC files carry an ID3 tag in front, which looks like MP3.
		if alt, ferr := DecodeFLAC(data); ferr == nil {
			return alt, nil
		}
		return nil, err
	}
	return nil, errors.New("unknown audio format")
}

// IsMP3 reports whether data starts with an ID3 tag or an MPEG audio frame
// header (0xFF followed by 0xE? or 0xF?).
func IsMP3(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	if string(data[:3]) == "ID3" {
		return true
	}
	return IsMP3Frame(data)
}

// IsMP3Frame checks for an MPEG audio frame sync. The layer bits must be
// non-zero, which keeps AAC/ADTS streams (0xFF 0xF1) from being mistaken for
// MP3.
func IsMP3Frame(data []byte) bool {
	if len(data) < 4 || data[0] != 0xFF {
		return false
	}
	if data[1]&0xE0 != 0xE0 {
		return false
	}
	return (data[1]>>1)&0x03 != 0
}

// mpeg25 reports whether the first MPEG frame is the unofficial MPEG 2.5
// profile (8-12 kHz), which the pure-Go decoder does not handle.
func mpeg25(data []byte) bool {
	off := 0
	if len(data) >= 10 && string(data[:3]) == "ID3" {
		size := int(data[6])<<21 | int(data[7])<<14 | int(data[8])<<7 | int(data[9])
		off = 10 + size
	}
	for off+4 <= len(data) && !IsMP3Frame(data[off:]) {
		off++
	}
	if off+4 > len(data) {
		return false
	}
	return (data[off+1]>>3)&0x03 == 0
}

// DecodeMP3 decodes MPEG audio (mono or stereo, any common bitrate and sample
// rate) with a pure-Go decoder. The library always produces 16-bit stereo, so
// mono files come back with both channels carrying the same signal.
func DecodeMP3(data []byte) (*Track, error) {
	dec, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		if mpeg25(data) {
			return nil, errors.New("this MP3 uses the MPEG 2.5 profile (8-12 kHz), which the built-in decoder cannot read — re-encode it at 44.1 kHz")
		}
		return nil, fmt.Errorf("not a valid MP3 file: %w", err)
	}
	rate := dec.SampleRate()
	if rate < 1000 || rate > 192000 {
		return nil, fmt.Errorf("MP3 file has an unsupported sample rate (%d Hz)", rate)
	}
	pcm, readErr := io.ReadAll(dec)
	if len(pcm) < 4 {
		if readErr != nil {
			return nil, fmt.Errorf("not a valid MP3 file: %w", readErr)
		}
		return nil, errors.New("MP3 file contains no audio")
	}
	const channels = 2 // go-mp3 always decodes to interleaved stereo
	frames := len(pcm) / (2 * channels)
	samples := make([]float32, frames*channels)
	for i := 0; i < frames*channels; i++ {
		v := int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		samples[i] = float32(v) / 32768
	}
	return &Track{Samples: samples, Channels: channels, Rate: rate, Frames: frames}, nil
}

// DecodeFLAC decodes a native FLAC stream (8/16/24-bit, mono or stereo) into
// float samples in the -1..1 range.
func DecodeFLAC(data []byte) (*Track, error) {
	stream, err := flac.New(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("not a valid FLAC file: %w", err)
	}
	info := stream.Info
	channels := int(info.NChannels)
	rate := int(info.SampleRate)
	bits := int(info.BitsPerSample)
	if channels < 1 || channels > 8 {
		return nil, fmt.Errorf("FLAC file has an unsupported channel count (%d)", channels)
	}
	if rate < 1000 || rate > 384000 {
		return nil, fmt.Errorf("FLAC file has an unsupported sample rate (%d Hz)", rate)
	}
	if bits < 4 || bits > 32 {
		return nil, fmt.Errorf("FLAC file has an unsupported bit depth (%d)", bits)
	}

	capacity := 0
	if info.NSamples > 0 && info.NSamples < 1<<28 {
		capacity = int(info.NSamples) * channels
	}
	samples := make([]float32, 0, capacity)
	frames := 0
	for {
		frame, err := stream.ParseNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			if frames > 0 {
				// Keep what was decoded so far instead of losing the song.
				break
			}
			return nil, fmt.Errorf("damaged FLAC stream: %w", err)
		}
		frameBits := int(frame.BitsPerSample)
		if frameBits == 0 {
			frameBits = bits // the frame header may defer to the stream info
		}
		n := len(frame.Subframes)
		if n == 0 {
			continue
		}
		sub := frame.Subframes[0]
		count := sub.NSamples
		if count > len(sub.Samples) {
			count = len(sub.Samples)
		}
		for i := 0; i < count; i++ {
			for c := 0; c < channels; c++ {
				if c >= n || i >= len(frame.Subframes[c].Samples) {
					samples = append(samples, 0)
					continue
				}
				samples = append(samples, intToFloat(frame.Subframes[c].Samples[i], frameBits))
			}
		}
		frames += count
	}
	if frames == 0 {
		return nil, errors.New("FLAC file contains no audio")
	}
	return &Track{Samples: samples, Channels: channels, Rate: rate, Frames: frames}, nil
}

// intToFloat converts a signed PCM sample of the given bit depth to the
// -1..1 range.
func intToFloat(v int32, bits int) float32 {
	if bits <= 0 || bits > 32 {
		return 0
	}
	scale := float64(int64(1) << uint(bits-1))
	return float32(float64(v) / scale)
}

// DecodeWAV reads uncompressed WAV audio (8, 16, 24 or 32 bits, including
// floating point samples).
func DecodeWAV(data []byte) (*Track, error) {
	if len(data) < 44 || string(data[8:12]) != "WAVE" {
		return nil, errors.New("this is not a valid WAV file")
	}
	var (
		channels, rate, bits, format int
		pcm                          []byte
	)
	for pos := 12; pos+8 <= len(data); {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		body := pos + 8
		if size < 0 || body+size > len(data) {
			size = len(data) - body
		}
		switch id {
		case "fmt ":
			if size >= 16 {
				format = int(binary.LittleEndian.Uint16(data[body : body+2]))
				channels = int(binary.LittleEndian.Uint16(data[body+2 : body+4]))
				rate = int(binary.LittleEndian.Uint32(data[body+4 : body+8]))
				bits = int(binary.LittleEndian.Uint16(data[body+14 : body+16]))
				if format == 0xFFFE && size >= 40 {
					// Extended header: the real format sits further in.
					format = int(binary.LittleEndian.Uint16(data[body+24 : body+26]))
				}
			}
		case "data":
			pcm = data[body : body+size]
		}
		pos = body + size
		if size%2 == 1 {
			pos++
		}
	}
	if channels < 1 || channels > 8 || rate < 1000 || rate > 384000 || len(pcm) == 0 {
		return nil, errors.New("WAV file has unsupported parameters")
	}
	bytesPer := bits / 8
	if bytesPer == 0 {
		return nil, errors.New("WAV file has an unsupported bit depth")
	}
	frames := len(pcm) / (bytesPer * channels)
	samples := make([]float32, frames*channels)
	for i := 0; i < frames*channels; i++ {
		off := i * bytesPer
		var v float64
		switch {
		case format == 3 && bits == 32:
			v = float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[off : off+4])))
		case format == 3 && bits == 64:
			v = math.Float64frombits(binary.LittleEndian.Uint64(pcm[off : off+8]))
		case bits == 8:
			v = (float64(pcm[off]) - 128) / 128
		case bits == 16:
			v = float64(int16(binary.LittleEndian.Uint16(pcm[off:off+2]))) / 32768
		case bits == 24:
			b := pcm[off : off+3]
			raw := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
			if raw&0x800000 != 0 {
				raw |= ^0xFFFFFF
			}
			v = float64(raw) / 8388608
		case bits == 32:
			v = float64(int32(binary.LittleEndian.Uint32(pcm[off:off+4]))) / 2147483648
		default:
			return nil, fmt.Errorf("WAV file has an unsupported bit depth (%d)", bits)
		}
		samples[i] = float32(v)
	}
	return &Track{Samples: samples, Channels: channels, Rate: rate, Frames: frames}, nil
}

// AudioExt reports whether the file extension is one the decoder understands.
func AudioExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".ogg", ".opus", ".wav", ".mogg", ".mp3", ".flac":
		return true
	}
	return false
}

// MixTracks merges separate stems (guitar, bass, drums, vocals) into one
// track, brought to the loudness of a finished song. A plain sum of stems has
// tall drum peaks, so scaling by the peak alone left such songs several times
// quieter than the rest of the library; the loudness is set first and the few
// peaks that stick out are rounded off softly.
func MixTracks(tracks []*Track) *Track {
	if len(tracks) == 0 {
		return nil
	}
	if len(tracks) == 1 {
		return tracks[0]
	}
	rate := tracks[0].Rate
	channels := 2
	for _, t := range tracks {
		if t.Channels != channels {
			channels = 2
		}
		if t.Rate != rate {
			// Mixed sample rates happen in old packs — keep the first track.
			return tracks[0]
		}
	}
	frames := 0
	for _, t := range tracks {
		if t.Frames > frames {
			frames = t.Frames
		}
	}
	out := make([]float32, frames*channels)
	for _, t := range tracks {
		for i := 0; i < t.Frames; i++ {
			if t.Channels == channels {
				for c := 0; c < channels; c++ {
					out[i*channels+c] += t.Samples[i*t.Channels+c]
				}
				continue
			}
			// Spread mono evenly over both speakers.
			v := t.Samples[i*t.Channels]
			for c := 0; c < channels; c++ {
				out[i*channels+c] += v
			}
		}
	}
	// A sum of stems is not a finished mix: its drum peaks tower over the rest,
	// so trimming by the peak alone made such songs far quieter than the rest of
	// the library. Set the overall loudness to that of a mastered song instead,
	// then round off the few peaks that stay above the range.
	const targetRMS = 0.20 // about -14 dBFS, the level of the other finished songs
	var sumsq float64
	for _, v := range out {
		sumsq += float64(v) * float64(v)
	}
	gain := 1.0
	if rms := math.Sqrt(sumsq / float64(len(out))); rms > 0 {
		gain = targetRMS / rms
	}
	if gain > 4 { // nearly silent stems: do not lift the noise floor
		gain = 4
	}
	for i, v := range out {
		out[i] = softClip(float32(float64(v) * gain))
	}
	return &Track{Samples: out, Channels: channels, Rate: rate, Frames: frames}
}

// softClip leaves quiet passages untouched and eases the loudest peaks below
// 0.98, so a mix never clips the way a hard cut would.
func softClip(v float32) float32 {
	const knee, ceiling = 0.85, 0.13
	a := float32(math.Abs(float64(v)))
	if a <= knee {
		return v
	}
	y := knee + ceiling*float32(math.Tanh(float64((a-knee)/ceiling)))
	if v < 0 {
		return -y
	}
	return y
}
