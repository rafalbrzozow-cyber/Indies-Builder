package audio

// Reading Opus audio — this is how Clone Hero, YARG and newer
// Rock Band packs store music.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/pion/opus"
)

// DecodeOpus reads an Opus stream wrapped in an Ogg file.
func DecodeOpus(data []byte) (*Track, error) {
	head, packets, err := opusPackets(data)
	if err != nil {
		return nil, err
	}
	channels := int(head[9])
	if channels < 1 || channels > 2 {
		return nil, fmt.Errorf("this file has an unsupported channel count (%d)", channels)
	}
	preskip := int(binary.LittleEndian.Uint16(head[10:12]))

	dec := opus.NewDecoder()
	if err := dec.Init(48000, channels); err != nil {
		return nil, err
	}

	// Opus decodes at most 120 ms of audio in one packet.
	const maxFrames = 5760
	buf := make([]float32, maxFrames*channels)
	out := make([]float32, 0, 48000*channels*2)
	var skip = preskip
	for _, p := range packets {
		n, err := dec.DecodeToFloat32(p, buf)
		if err != nil {
			// A single damaged packet must not spoil the whole track.
			continue
		}
		if n <= 0 {
			continue
		}
		chunk := buf[:n]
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
	frames := len(out) / channels
	return &Track{Samples: out, Channels: channels, Rate: 48000, Frames: frames}, nil
}

// opusPackets pulls the OpusHead header and the following audio packets out of the Ogg file.
func opusPackets(data []byte) ([]byte, [][]byte, error) {
	var head []byte
	var packets [][]byte
	var pending []byte
	seenAudio := false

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
		return nil, nil, errors.New("this is not an Opus file (no header)")
	}
	if len(head) < 12 {
		return nil, nil, errors.New("the Opus file header is damaged")
	}
	return head, packets, nil
}

// isOpus reports whether the data starts with an Opus stream.
func isOpus(data []byte) bool {
	limit := len(data)
	if limit > 4096 {
		limit = 4096
	}
	return bytes.Contains(data[:limit], []byte("OpusHead"))
}
