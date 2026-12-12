package main

// Looking songs up on Chorus Encore — the other big library of drum charts —
// and putting its rows next to the RhythmVerse ones, so one search covers both
// sites and every row says where it comes from.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	encoreSite   = "https://www.enchor.us"
	encoreAPI    = "https://api.enchor.us/search"
	encoreFiles  = "https://files.enchor.us/"
	encoreSource = "Chorus Encore"
	rvSource     = "RhythmVerse"
)

var encoreHTTP = &http.Client{Timeout: 40 * time.Second}

// encoreQuery is the body the site itself sends when a name is typed in.
// The drum instrument is asked for, because only those charts can be played in
// Smash Drums, and unreviewed drum charts are welcome too.
type encoreQuery struct {
	Search     string `json:"search"`
	Page       int    `json:"page"`
	Instrument string `json:"instrument"`
	Difficulty any    `json:"difficulty"`
	DrumType   any    `json:"drumType"`
	Reviewed   bool   `json:"drumsReviewed"`
	Source     string `json:"source"`
}

func searchEncore(text string, page int) ChartSearch {
	out := ChartSearch{Page: page}
	text = strings.TrimSpace(text)
	if text == "" {
		out.Error = "Type an artist or a song name first."
		return out
	}
	if page < 1 {
		page = 1
	}
	body, err := json.Marshal(encoreQuery{Search: text, Page: page, Instrument: "drums", Source: "website"})
	if err != nil {
		out.Error = "Could not prepare the search."
		return out
	}
	req, err := http.NewRequest(http.MethodPost, encoreAPI, bytes.NewReader(body))
	if err != nil {
		out.Error = "Could not prepare the search."
		return out
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Origin", encoreSite)
	req.Header.Set("Referer", encoreSite+"/")
	req.Header.Set("User-Agent", rvAgent)

	resp, err := encoreHTTP.Do(req)
	if err != nil {
		out.Error = "did not answer. Check the internet connection."
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		out.Error = "answered with a problem (code " + strconv.Itoa(resp.StatusCode) + ")."
		return out
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		out.Error = "the answer was cut off."
		return out
	}
	hits, found, err := parseEncore(raw)
	if err != nil {
		out.Error = "sent something this program does not understand."
		return out
	}
	out.OK = true
	out.Hits = hits
	out.Total = found
	const perPage = 10 // the site sends ten rows at a time
	out.More = len(hits) > 0 && page*perPage < found
	return out
}

// parseEncore turns the site's answer into rows. Every value is read
// defensively: the site mixes numbers and strings for the same field.
func parseEncore(body []byte) ([]ChartHit, int, error) {
	var env struct {
		Found int                          `json:"found"`
		Page  int                          `json:"page"`
		Data  []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, 0, err
	}
	hits := make([]ChartHit, 0, len(env.Data))
	for _, d := range env.Data {
		md5 := jstr(d, "md5")
		h := ChartHit{
			Artist: jstr(d, "artist"),
			Title:  jstr(d, "name"),
			Album:  firstNonEmpty(jstr(d, "chartAlbum"), jstr(d, "album")),
			Genre:  firstNonEmpty(jstr(d, "chartGenre"), jstr(d, "genre")),
			Author: jstr(d, "charter"),
			Year:   jint(d, "year"),
			Length: jint(d, "song_length") / 1000,
			Format: "Encore (.sng)",
			Source: encoreSource,
			FileID: md5,
			Name:   strings.TrimSpace(jstr(d, "artist") + " - " + jstr(d, "name") + ".sng"),
			Page:   encoreSite + "/chart/" + md5,
		}
		if art := jstr(d, "albumArtMd5"); art != "" {
			h.Cover = encoreFiles + art + ".jpg"
		}
		if md5 == "" {
			h.Why = "This row carries no file on the site."
			continue
		}
		// Charts with a video background also come as a lighter file without
		// it; the video would only make the download bigger, because Smash
		// Drums does not play background videos.
		switch jbool(d, "hasVideoBackground") {
		case true:
			h.Link = encoreFiles + md5 + "_novideo.sng"
		default:
			h.Link = encoreFiles + md5 + ".sng"
		}
		h.CanGet = true
		if h.Artist == "" && h.Title == "" {
			continue
		}
		hits = append(hits, h)
	}
	return hits, env.Found, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func jbool(m map[string]json.RawMessage, key string) bool {
	raw, ok := m[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s == "true" || s == "1"
	}
	return false
}

// searchAllCharts asks both sites at the same time and gives back one list.
// When one site stays quiet the other still fills the window, and the row
// count in the message only speaks about what really arrived.
func searchAllCharts(text string, page int) ChartSearch {
	var rv, encore ChartSearch
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		rv = searchRhythmVerse(text, page)
	}()
	go func() {
		defer wg.Done()
		encore = searchEncore(text, page)
	}()
	wg.Wait()

	out := ChartSearch{Page: page}
	if rv.OK {
		out.Hits = append(out.Hits, rv.Hits...)
		out.Total += rv.Total
	}
	if encore.OK {
		out.Hits = append(out.Hits, encore.Hits...)
		out.Total += encore.Total
	}
	out.More = rv.More || encore.More
	if !rv.OK && !encore.OK {
		out.Error = "Neither RhythmVerse nor Chorus Encore answered. Check the internet connection."
		return out
	}
	out.OK = true
	var notes []string
	if !rv.OK {
		notes = append(notes, "RhythmVerse: "+rv.Error)
	}
	if !encore.OK {
		notes = append(notes, "Chorus Encore: "+encore.Error)
	}
	out.Note = strings.Join(notes, " · ")
	return out
}
