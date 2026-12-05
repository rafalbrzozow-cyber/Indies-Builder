package main

// The thirty-second listen: finding a sample and remembering what was found.

import (
	"strings"
	"sync"
)

type ListenInfo struct {
	OK     bool   `json:"ok"`
	URL    string `json:"url"`    // the thirty seconds to play
	Art    string `json:"art"`
	Store  string `json:"store"`
	Match  string `json:"match"`
	Source string `json:"source"` // the catalogue or site that answered
	Length int    `json:"length"` // length of the whole song, in seconds
	Error  string `json:"error"`
}

type listenCache struct {
	mu   sync.Mutex
	seen map[string]ListenInfo
}

var listens = listenCache{seen: map[string]ListenInfo{}}

// chartListen finds a 30-second sample of the song, so a chart can be heard
// before the pack is pulled down. The sample comes from the music catalogues,
// which need no account and answer in plain JSON.
func (a *App) chartListen(artist, title string) ListenInfo {
	key := strings.ToLower(strings.TrimSpace(artist + "|" + title))
	if key == "|" {
		return ListenInfo{Error: "This row has no song name."}
	}
	listens.mu.Lock()
	cached, seen := listens.seen[key]
	listens.mu.Unlock()
	if seen {
		return cached
	}

	info := sampleSong(artist, title)
	listens.mu.Lock()
	listens.seen[key] = info
	listens.mu.Unlock()
	return info
}

// sampleSong asks the catalogues for half a minute of this song.
func sampleSong(artist, title string) ListenInfo {
	hit, source, ok := findSample(artist, title)
	if !ok {
		return ListenInfo{Error: "No 30-second sample for this song — try Spotify or the chart clip."}
	}
	return ListenInfo{
		OK:     true,
		URL:    hit.Preview,
		Art:    hit.Art,
		Store:  hit.Store,
		Match:  strings.TrimSpace(hit.Artist + " — " + hit.Track),
		Source: source,
		Length: hit.Length,
	}
}

// sameName compares two names while ignoring case, punctuation and spacing —
// "Don't Go In The Forest" and "dont go in the forest" are the same song.

func sameName(a, b string) bool {
	flat := func(s string) string {
		var out strings.Builder
		for _, r := range strings.ToLower(s) {
			if f, ok := lookAlike[r]; ok {
				r = f
			}
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
				out.WriteRune(r)
			}
		}
		return out.String()
	}
	return flat(a) != "" && flat(a) == flat(b)
}

// lookAlike folds the letters bands like to swap for Latin ones, so the
// catalogue's "KoЯn" is the chart's "Korn".
var lookAlike = map[rune]rune{
	'я': 'r', 'ł': 'l', 'ø': 'o', 'đ': 'd', 'ð': 'd',
	'ß': 's', 'ı': 'i', 'є': 'e', 'ѕ': 's', 'а': 'a', 'е': 'e', 'о': 'o',
}

// sampleHit is one answer from a music catalogue.
type sampleHit struct {
	Artist  string
	Track   string
	Preview string
	Art     string
	Store   string
	Length  int // whole song, in seconds
}

// pickSample chooses the sample that really is this song. Asked for "Korn
// Cold" the catalogue answers with Static-X "Cold" first, and hearing another
// band is worse than hearing nothing — so a candidate must be the same band.
// A title that only carries a suffix such as "Cold (Remastered 2011)" is fine.

func pickSample(hits []sampleHit, artist, title string) int {
	best := -1
	for i, h := range hits {
		if h.Preview == "" || !bandMatches(h.Artist, artist) {
			continue
		}
		if sameName(h.Track, title) {
			return i
		}
		if best < 0 && titleWithSuffix(h.Track, title) {
			best = i
		}
	}
	return best
}

// bandMatches reads "Korn feat. X" as Korn, but keeps Static-X away from Korn.
func bandMatches(got, want string) bool {
	trim := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		for _, sep := range []string{" feat", " ft.", " ft ", " & ", " and ", " with ", " vs. ", " vs "} {
			if i := strings.Index(s, sep); i > 0 {
				s = s[:i]
			}
		}
		return s
	}
	g, w := trim(got), trim(want)
	return g != "" && sameName(g, w)
}

// titleWithSuffix accepts "Cold (Live)" or "Cold - Remastered" for "Cold".
func titleWithSuffix(got, want string) bool {
	g, w := strings.ToLower(strings.TrimSpace(got)), strings.ToLower(strings.TrimSpace(want))
	if len([]rune(w)) < 3 || !strings.HasPrefix(g, w) {
		return false
	}
	rest := strings.TrimLeft(g[len(w):], " 	")
	for _, sep := range []string{"(", "[", "-", "–", "—"} {
		if strings.HasPrefix(rest, sep) {
			return true
		}
	}
	return false
}

/* ---------- downloading into the packs folder ---------- */
