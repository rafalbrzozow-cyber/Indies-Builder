package main

// Where the sample comes from: Deezer first, Apple as the fallback.
//
// Apple's catalogue does not carry a lot of the rock and metal the charts are
// full of — asked for Korn "Cold" it answers with Static-X "Cold" — while
// Deezer has the real thing. Both hand out a free half-minute sample and need
// no account, so the first one that knows the song wins.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// findSample looks for a sample of exactly this song and reports which
// catalogue answered.
func findSample(artist, title string) (sampleHit, string, bool) {
	if h, ok := deezerSample(artist, title); ok {
		return h, "Deezer", true
	}
	if h, ok := appleSample(artist, title); ok {
		return h, "Apple Music", true
	}
	return sampleHit{}, "", false
}

func deezerSample(artist, title string) (sampleHit, bool) {
	terms := []string{
		`artist:"` + artist + `" track:"` + title + `"`,
		strings.TrimSpace(artist + " " + title),
	}
	for _, term := range terms {
		hits, ok := deezerSearch(term)
		if !ok {
			continue
		}
		if i := pickSample(hits, artist, title); i >= 0 {
			return hits[i], true
		}
	}
	return sampleHit{}, false
}

func deezerSearch(term string) ([]sampleHit, bool) {
	if strings.TrimSpace(term) == "" {
		return nil, false
	}
	q := url.Values{}
	q.Set("q", term)
	q.Set("limit", "15")
	req, err := http.NewRequest(http.MethodGet, "https://api.deezer.com/search?"+q.Encode(), nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", rvAgent)

	resp, err := rvHTTP.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	var answer struct {
		Data []struct {
			Title  string `json:"title"`
			Artist struct {
				Name string `json:"name"`
			} `json:"artist"`
			Album struct {
				CoverXL  string `json:"cover_xl"`
				CoverBig string `json:"cover_big"`
			} `json:"album"`
			Preview  string `json:"preview"`
			Link     string `json:"link"`
			Duration int    `json:"duration"`
		} `json:"data"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&answer); err != nil {
		return nil, false
	}
	hits := make([]sampleHit, 0, len(answer.Data))
	for _, d := range answer.Data {
		art := d.Album.CoverXL
		if art == "" {
			art = d.Album.CoverBig
		}
		hits = append(hits, sampleHit{
			Artist:  d.Artist.Name,
			Track:   d.Title,
			Preview: d.Preview,
			Art:     art,
			Store:   d.Link,
			Length:  d.Duration,
		})
	}
	return hits, len(hits) > 0
}

func appleSample(artist, title string) (sampleHit, bool) {
	q := url.Values{}
	q.Set("term", strings.TrimSpace(artist+" "+title))
	q.Set("entity", "song")
	q.Set("limit", "25")
	q.Set("country", "US")
	req, err := http.NewRequest(http.MethodGet, "https://itunes.apple.com/search?"+q.Encode(), nil)
	if err != nil {
		return sampleHit{}, false
	}
	req.Header.Set("User-Agent", rvAgent)

	resp, err := rvHTTP.Do(req)
	if err != nil {
		return sampleHit{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sampleHit{}, false
	}
	var found struct {
		Results []struct {
			Artist         string `json:"artistName"`
			Track          string `json:"trackName"`
			Preview        string `json:"previewUrl"`
			Art            string `json:"artworkUrl100"`
			Store          string `json:"trackViewUrl"`
			TrackTimeMilli int    `json:"trackTimeMillis"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&found); err != nil {
		return sampleHit{}, false
	}
	hits := make([]sampleHit, 0, len(found.Results))
	for _, r := range found.Results {
		hits = append(hits, sampleHit{
			Artist:  r.Artist,
			Track:   r.Track,
			Preview: r.Preview,
			Art:     strings.Replace(r.Art, "100x100", "300x300", 1),
			Store:   r.Store,
			Length:  r.TrackTimeMilli / 1000,
		})
	}
	if i := pickSample(hits, artist, title); i >= 0 {
		return hits[i], true
	}
	return sampleHit{}, false
}
