package audio

// Reading Opus audio — this is how Clone Hero, YARG and newer
// Rock Band packs store music.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// DecodeOpus reads an Opus stream wrapped in an Ogg file.
//
// The decoding itself is done by the Opus library (see opus_cgo.go): one Opus
// packet can hold several blocks of sound, and a reader that takes only the
// first block makes the song come out half as long and twice as fast. Once the
// whole stream is read, the result is checked against the length the file
// itself declares, so a half-read song is reported as a problem instead of
// being converted.
func DecodeOpus(data []byte) (*Track, error) {
	head, packets, declared, err := opusPackets(data)
	if err != nil {
		return nil, err
	}
	channels := int(head[9])
	if channels < 1 || channels > 2 {
		return nil, fmt.Errorf("this file has an unsupported channel count (%d)", channels)
	}
	preskip := int(binary.LittleEndian.Uint16(head[10:12]))

	dec, err := openOpus(channels)
	if err != nil {
		return nil, err
	}
	defer dec.close()

	// Opus holds at most 120 ms of sound in one packet.
	const maxFrames = 5760
	buf := make([]float32, maxFrames*channels)
	out := make([]float32, 0, 48000*channels*2)
	skip := preskip
	damaged := 0
	for _, p := range packets {
		n, err := dec.decodeOne(p, buf, maxFrames)
		if err != nil || n <= 0 {
			// A single damaged packet must not spoil the whole track, but a
			// stream full of them is a broken file.
			damaged++
			continue
		}
		chunk := buf[:n*channels]
		if skip > 0 {
			drop := skip * channels
			if drop >= len(chunk) {
				skip -= len(chunk) / channels
				continue
			}
			chunk = chunk[drop:]
			skip = 0
		}
		out = append(out, chunk...)
	}
	if len(out) == 0 {
		return nil, errors.New("could not read the audio from the Opus file")
	}
	if len(packets) > 20 && damaged*50 > len(packets) {
		return nil, fmt.Errorf("%d of %d pieces of the music could not be read — the file is damaged", damaged, len(packets))
	}
	frames := len(out) / channels

	// The Ogg pages carry the exact length of the sound the encoder put in.
	// Anything far shorter means part of the stream was skipped.
	if declared > 0 {
		want := declared - preskip
		if want > 0 && float64(frames) < 0.98*float64(want) {
			return nil, fmt.Errorf("only %s of %s of the music could be read — the file is damaged or uses an unusual encoding",
				secondsText(frames), secondsText(want))
		}
	}
	return &Track{Samples: out, Channels: channels, Rate: 48000, Frames: frames}, nil
}

// secondsText writes a length of sound the way a person reads it, e.g. "2:03".
func secondsText(frames int) string {
	secs := frames / 48000
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

// opusPackets pulls the OpusHead header and the following audio packets out of
// the Ogg file. The returned length is what the last page declares, counted in
// samples per channel, so the caller can tell whether the whole file was read.
func opusPackets(data []byte) ([]byte, [][]byte, int, error) {
	var head []byte
	var packets [][]byte
	var pending []byte
	seenAudio := false
	declared := 0

	for pos := 0; pos+27 <= len(data); {
		if string(data[pos:pos+4]) != "OggS" {
			// Skip to the next page when garbage turns up in the middle.
			next := bytes.Index(data[pos:], []byte("OggS"))
			if next < 0 {
				break
			}
			pos += next
			continue
		}
		flags := data[pos+5]
		if granule := int(binary.LittleEndian.Uint64(data[pos+6 : pos+14])); granule > declared {
			declared = granule
		}
		segCount := int(data[pos+26])
		if pos+27+segCount > len(data) {
			break
		}
		segTable := data[pos+27 : pos+27+segCount]
		body := pos + 27 + segCount
		bodyLen := 0
		for _, s := range segTable {
			bodyLen += int(s)
		}
		if body+bodyLen > len(data) {
			break
		}

		if flags&0x01 == 0 && len(pending) > 0 {
			pending = nil
		}

		off := body
		for _, s := range segTable {
			pending = append(pending, data[off:off+int(s)]...)
			off += int(s)
			if s < 255 {
				pkt := pending
				pending = nil
				switch {
				case bytes.HasPrefix(pkt, []byte("OpusHead")):
					if head == nil {
						head = append([]byte(nil), pkt...)
					}
				case bytes.HasPrefix(pkt, []byte("OpusTags")):
					// track description — not needed for the audio
				case len(head) > 0:
					packets = append(packets, pkt)
					seenAudio = true
				}
			}
		}

		pos = body + bodyLen
		if flags&0x04 != 0 && seenAudio {
			// end of stream
			if pos >= len(data) {
				break
			}
		}
	}
	if head == nil {
		return nil, nil, 0, errors.New("this is not an Opus file (no header)")
	}
	if len(head) < 12 {
		return nil, nil, 0, errors.New("the Opus file header is damaged")
	}
	return head, packets, declared, nil
}

// isOpus reports whether the data starts with an Opus stream.
func isOpus(data []byte) bool {
	limit := len(data)
	if limit > 4096 {
		limit = 4096
	}
	return bytes.Contains(data[:limit], []byte("OpusHead"))
}
