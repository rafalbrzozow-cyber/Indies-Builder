package main

// The short preview sound and the fallback cover picture.

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"indiesbuilder/audio"
	"math"
)

// How many seconds of music go into the short player preview.
// The game wants a short mono preview: 12 seconds at 22050 samples per second.
const (
	previewSeconds = 12.0
	previewRate    = 22050
)

// Turns samples into a WAV file (a short preview for the player in the menu).
func previewWAV(t *audio.Track, seconds float64) []byte {
	if t.Frames <= 0 || t.Rate <= 0 {
		return nil
	}
	if seconds <= 0 || seconds > previewSeconds {
		seconds = previewSeconds
	}
	outFrames := int(seconds * previewRate)
	srcFrames := int(seconds * float64(t.Rate))
	if srcFrames > t.Frames {
		srcFrames = t.Frames
	}
	if srcFrames <= 0 || outFrames <= 0 {
		return nil
	}
	var buf bytes.Buffer
	dataLen := outFrames * 2
	buf.WriteString("RIFF")
	writeU32(&buf, uint32(36+dataLen))
	buf.WriteString("WAVEfmt ")
	writeU32(&buf, 16)
	writeU16(&buf, 1)
	writeU16(&buf, 1)
	writeU32(&buf, previewRate)
	writeU32(&buf, previewRate*2)
	writeU16(&buf, 2)
	writeU16(&buf, 16)
	buf.WriteString("data")
	writeU32(&buf, uint32(dataLen))
	ratio := float64(t.Rate) / previewRate
	for i := 0; i < outFrames; i++ {
		pos := float64(i) * ratio
		j := int(pos)
		if j >= srcFrames-1 {
			j = srcFrames - 1
		}
		frac := float32(pos - float64(j))
		sample := func(idx int) float32 {
			var v float32
			for c := 0; c < t.Channels; c++ {
				v += t.Samples[idx*t.Channels+c]
			}
			return v / float32(t.Channels)
		}
		v := sample(j)
		if j+1 < srcFrames {
			v = v*(1-frac) + sample(j+1)*frac
		}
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

// Draws a cover when the pack has none: the Smash Drums badge on a warm
// glow, so a missing cover still looks like part of the game.
func fallbackCover(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		t := float64(y) / float64(size-1)
		r := 26 - 15*t
		g := 13 - 7*t
		b := 10 - 5*t
		for x := 0; x < size; x++ {
			dx := (float64(x) - float64(size)*0.5) / (float64(size) * 0.62)
			dy := (float64(y) - float64(size)*0.62) / (float64(size) * 0.62)
			glow := 1 - math.Sqrt(dx*dx+dy*dy)
			if glow < 0 {
				glow = 0
			}
			glow *= glow
			img.Set(x, y, color.RGBA{
				R: clamp8(r + 210*glow),
				G: clamp8(g + 96*glow),
				B: clamp8(b + 18*glow),
				A: 255,
			})
		}
	}
	drawLogo(img, brandLogoPNG(), 0.66, 0.0)
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// Draws the badge onto an image: share is the fraction of the width, dy is
// the shift down as a fraction of the height. With no badge file it does nothing.
func drawLogo(dst *image.RGBA, data []byte, share, dy float64) {
	if len(data) == 0 {
		return
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		src2, _, err2 := image.Decode(bytes.NewReader(data))
		if err2 != nil {
			return
		}
		src = src2
	}
	sb := src.Bounds()
	if sb.Dx() == 0 || sb.Dy() == 0 {
		return
	}
	db := dst.Bounds()
	w := int(float64(db.Dx()) * share)
	h := w * sb.Dy() / sb.Dx()
	if h > db.Dy()*9/10 {
		h = db.Dy() * 9 / 10
		w = h * sb.Dx() / sb.Dy()
	}
	offX := (db.Dx() - w) / 2
	offY := (db.Dy()-h)/2 + int(float64(db.Dy())*dy)
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + y*sb.Dy()/h
		for x := 0; x < w; x++ {
			sx := sb.Min.X + x*sb.Dx()/w
			sr, sg, sbl, sa := src.At(sx, sy).RGBA()
			if sa == 0 {
				continue
			}
			px := offX + x
			py := offY + y
			if !(image.Point{X: px, Y: py}).In(db) {
				continue
			}
			a := float64(sa) / 65535
			dr, dg, dbl, _ := dst.At(px, py).RGBA()
			dst.Set(px, py, color.RGBA{
				R: clamp8(float64(sr>>8)*a + float64(dr>>8)*(1-a)),
				G: clamp8(float64(sg>>8)*a + float64(dg>>8)*(1-a)),
				B: clamp8(float64(sbl>>8)*a + float64(dbl>>8)*(1-a)),
				A: 255,
			})
		}
	}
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
