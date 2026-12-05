package main

// Reading a MIDI file down to its tracks and its drum hits.

import (
	"encoding/binary"
	"errors"
	"strings"
)

type midiEvent struct {
	Tick int
	Kind string // tempo, text, timesig, on, off
	A    int
	B    int
	Text string
}

type midiTrack struct {
	Name   string
	Events []midiEvent
}

type midiFile struct {
	PerBeat int
	Tracks  []midiTrack
}

func readVLQ(d []byte, i int) (int, int, error) {
	v := 0
	for {
		if i >= len(d) {
			return 0, i, errors.New("the notes file is damaged")
		}
		b := d[i]
		i++
		v = (v << 7) | int(b&0x7F)
		if b&0x80 == 0 {
			return v, i, nil
		}
	}
}

func parseMidi(data []byte) (*midiFile, error) {
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil, errors.New("this is not a notes file")
	}
	hlen := int(binary.BigEndian.Uint32(data[4:8]))
	ntrk := int(binary.BigEndian.Uint16(data[10:12]))
	tpb := int(binary.BigEndian.Uint16(data[12:14]))
	pos := 8 + hlen
	mf := &midiFile{PerBeat: tpb}
	if mf.PerBeat == 0 {
		mf.PerBeat = 480
	}

	for t := 0; t < ntrk; t++ {
		if pos+8 > len(data) || string(data[pos:pos+4]) != "MTrk" {
			break
		}
		tlen := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
		pos += 8
		end := pos + tlen
		if end > len(data) {
			end = len(data)
		}
		tr := midiTrack{}
		tick := 0
		status := byte(0)
		for pos < end {
			delta, next, err := readVLQ(data, pos)
			if err != nil {
				break
			}
			pos = next
			tick += delta
			if pos >= end {
				break
			}
			b := data[pos]
			if b&0x80 != 0 {
				status = b
				pos++
			}
			switch {
			case status == 0xFF:
				if pos >= end {
					break
				}
				mtype := data[pos]
				pos++
				ln, next2, err := readVLQ(data, pos)
				if err != nil {
					break
				}
				pos = next2
				if pos+ln > end {
					ln = end - pos
				}
				payload := data[pos : pos+ln]
				pos += ln
				switch mtype {
				case 0x03:
					tr.Name = string(payload)
				case 0x51:
					if ln == 3 {
						micro := int(payload[0])<<16 | int(payload[1])<<8 | int(payload[2])
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "tempo", A: micro})
					}
				case 0x01:
					tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "text", Text: string(payload)})
				case 0x58:
					if ln >= 1 {
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "timesig", A: int(payload[0])})
					}
				}
				status = 0
			case status == 0xF0 || status == 0xF7:
				ln, next2, err := readVLQ(data, pos)
				if err != nil {
					break
				}
				pos = next2 + ln
				status = 0
			default:
				hi := status & 0xF0
				if hi == 0xC0 || hi == 0xD0 {
					pos++
				} else {
					if pos+1 >= end {
						pos = end
						break
					}
					d1 := int(data[pos])
					d2 := int(data[pos+1])
					pos += 2
					switch {
					case hi == 0x90 && d2 > 0:
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "on", A: d1, B: d2})
					case hi == 0x80 || (hi == 0x90 && d2 == 0):
						tr.Events = append(tr.Events, midiEvent{Tick: tick, Kind: "off", A: d1})
					}
				}
			}
		}
		mf.Tracks = append(mf.Tracks, tr)
		pos = end
	}
	return mf, nil
}

// --- drum lane to in-game instrument mapping ---

var drumDiffRanges = []struct {
	Name      string
	Low, High int
}{
	{"EasyDrums", 60, 64},
	{"MediumDrums", 72, 76},
	{"HardDrums", 84, 88},
	{"ExpertDrums", 96, 100},
}

var cymbalLaneMarker = map[int]int{2: 66, 3: 67, 4: 68}

var laneAccent = map[int]int{0: 33, 1: 34, 2: 35, 3: 36, 4: 37}

var cymbalTomMarker = map[int]int{110: 66, 111: 67, 112: 68}

func phaseNameFromEvent(text string) string {
	t := strings.Trim(strings.TrimSpace(text), "[]")
	t = strings.ReplaceAll(t, "prc_", "")
	t = strings.ReplaceAll(t, "_", " ")
	t = strings.TrimSpace(strings.ToLower(t))
	if t == "" || strings.Contains(t, "crowd") || strings.HasPrefix(t, "music ") || strings.HasPrefix(t, "end") {
		return ""
	}
	switch {
	case strings.Contains(t, "pre chorus"), strings.Contains(t, "prechorus"):
		return "Pre-Chorus"
	case strings.Contains(t, "post chorus"), strings.Contains(t, "postchorus"):
		return "Chorus"
	case strings.Contains(t, "chorus"):
		return "Chorus"
	case strings.Contains(t, "verse"):
		return "Verse"
	case strings.Contains(t, "intro"):
		return "Intro"
	case strings.Contains(t, "breakdown"), strings.Contains(t, "bridge"):
		return "Bridge"
	case strings.Contains(t, "solo"):
		return "Solo"
	case strings.Contains(t, "outro"):
		return "Outro"
	}
	return ""
}
