package main

// Pilnuje, zeby okladka byla zawsze w formacie PNG (gra czyta tylko PNG)
// oraz probuje pobrac okladke plyty z internetu, gdy paczka jej nie ma.

import (
	"bytes"
	"encoding/json"
	"image"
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

// Szuka okladki plyty w internecie i zwraca ja jako PNG.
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

// ---- koniec pliku ----
