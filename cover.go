package main

// Keeps artwork in PNG form, because the game only reads PNG.
// It also downloads album art online when the pack has none.

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	_ "image/jpeg"
)

func normalizeCover(data []byte) ([]byte, bool) {
	if len(data) < 8 {
		return nil, false
	}
	if bytes.HasPrefix(data, []byte("\x89PNG")) {
		return data, true
	}
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err == nil {
			return buf.Bytes(), true
		}
	}
	return nil, false
}

type itunesAnswer struct {
	Results []struct {
		TrackName string `json:"trackName"`
		Artwork   string `json:"artworkUrl100"`
	} `json:"results"`
}

// coverForGame turns any artwork into what the game expects: a square PNG that
// is exactly 500x500 pixels. The game only reads PNG, so a JPEG saved as
// cover.png makes the song freeze while loading.
func coverForGame(data []byte) ([]byte, bool) {
	data, ok := normalizeCover(data)
	if !ok {
		return nil, false
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	if b := img.Bounds(); b.Dx() == coverSize && b.Dy() == coverSize {
		return data, true
	}
	out := resizeCover(img, coverSize)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

const coverSize = 500

// resizeCover centre-crops to a square and scales it down by averaging blocks.
func resizeCover(src image.Image, size int) *image.RGBA {
	b := src.Bounds()
	side := b.Dx()
	if b.Dy() < side {
		side = b.Dy()
	}
	offX := b.Min.X + (b.Dx()-side)/2
	offY := b.Min.Y + (b.Dy()-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		y0 := offY + y*side/size
		y1 := offY + (y+1)*side/size
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < size; x++ {
			x0 := offX + x*side/size
			x1 := offX + (x+1)*side/size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bb, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					pr, pg, pb, pa := src.At(sx, sy).RGBA()
					r += uint64(pr)
					g += uint64(pg)
					bb += uint64(pb)
					a += uint64(pa)
					n++
				}
			}
			if n == 0 {
				continue
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(r / n >> 8),
				G: uint8(g / n >> 8),
				B: uint8(bb / n >> 8),
				A: uint8(a / n >> 8),
			})
		}
	}
	return dst
}

// fetchCover looks the album art up online and returns it as PNG.
func fetchCover(artist, title string) []byte {
	if artist == "" || title == "" || strings.EqualFold(artist, "unknown") {
		return nil
	}
	client := &http.Client{Timeout: 12 * time.Second}
	q := url.QueryEscape(artist + " " + title)
	resp, err := client.Get("https://itunes.apple.com/search?term=" + q + "&entity=song&limit=8")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil
	}
	var ans itunesAnswer
	if err := json.Unmarshal(body, &ans); err != nil {
		return nil
	}
	lowerTitle := strings.ToLower(strings.TrimSpace(title))
	for pass := 0; pass < 2; pass++ {
		for _, item := range ans.Results {
			got := strings.ToLower(strings.TrimSpace(item.TrackName))
			ok := got == lowerTitle
			if pass == 1 {
				ok = titleMatches(lowerTitle, got)
			}
			if item.Artwork == "" || !ok {
				continue
			}
			big := strings.ReplaceAll(item.Artwork, "100x100bb", "1200x1200bb")
			big = strings.ReplaceAll(big, "100x100", "1200x1200")
			r2, err := client.Get(big)
			if err != nil {
				continue
			}
			payload, err := io.ReadAll(io.LimitReader(r2.Body, 8<<20))
			r2.Body.Close()
			if err != nil || len(payload) < 5000 {
				continue
			}
			img, err := jpeg.Decode(bytes.NewReader(payload))
			if err != nil {
				img2, _, err2 := image.Decode(bytes.NewReader(payload))
				if err2 != nil {
					continue
				}
				img = img2
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, img); err != nil {
				continue
			}
			return buf.Bytes()
		}
	}
	return nil
}

func titleMatches(want, got string) bool {
	want = strings.TrimSpace(want)
	if want == "" || got == "" {
		return false
	}
	if strings.Contains(got, want) {
		return true
	}
	if len(want) > 12 {
		return strings.Contains(got, want[:12])
	}
	return false
}

// ---- end of file ----
