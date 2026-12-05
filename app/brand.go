// App artwork, compiled straight into the program.
//
// icon.png is the source picture: the sidebar logo and the browser-tab
// favicon are drawn from it. icon.ico holds the same badge in every size
// Windows asks for — the window icon at run time and, through
// rsrc_windows_amd64.syso, the picture Explorer shows for the .exe file.
//
// Keep both files next to the sources; nothing else needs them at run time.

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"sync"

	_ "embed"
)

//go:embed icon.png
var brandPNG []byte

//go:embed icon.ico
var brandICO []byte

// brandMark returns the badge shrunk to the size the interface actually shows.
// The picture itself is 1024 px wide; pasting it into the page at full size
// made the page several megabytes, which the embedded browser refused to load.
var (
	markOnce sync.Once
	markPNG  []byte
)

func brandMark() []byte {
	markOnce.Do(func() {
		markPNG = shrinkPNG(brandPNG, 256)
	})
	if len(markPNG) == 0 {
		return brandPNG
	}
	return markPNG
}

// decodePicture reads whichever picture format the file happens to use —
// the provided icon.png is in fact a JPEG, so the format cannot be assumed.
func decodePicture(src []byte) (image.Image, error) {
	if len(src) > 3 && src[0] == 0xff && src[1] == 0xd8 {
		return jpeg.Decode(bytes.NewReader(src))
	}
	return png.Decode(bytes.NewReader(src))
}

// shrinkPNG averages every block of pixels down to a side x side picture.
func shrinkPNG(src []byte, side int) []byte {
	img, err := decodePicture(src)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	if b.Dx() <= side && b.Dy() <= side {
		return src
	}
	w, h := side, side
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := b.Min.Y + y*b.Dy()/h
		y1 := b.Min.Y + (y+1)*b.Dy()/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0 := b.Min.X + x*b.Dx()/w
			x1 := b.Min.X + (x+1)*b.Dx()/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sr, sg, sb, sa, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, bl, a := img.At(sx, sy).RGBA()
					sr, sg, sb, sa, n = sr+uint64(r), sg+uint64(g), sb+uint64(bl), sa+uint64(a), n+1
				}
			}
			if n == 0 {
				continue
			}
			avg := color.RGBA64{uint16(sr / n), uint16(sg / n), uint16(sb / n), uint16(sa / n)}
			dst.Set(x, y, color.NRGBAModel.Convert(avg))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}
