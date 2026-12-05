package main

// The 30-second listen: finding a sample and remembering what was found.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

type ListenInfo struct {
	OK    bool   `json:"ok"`
	URL   string `json:"url"`
	Art   string `json:"art"`
	Store string `json:"store"`
	Match string `json:"match"`
	Error string `json:"error"`
}

type listenCache struct {
	mu   sync.Mutex
	seen map[string]ListenInfo
}

var listens = listenCache{seen: map[string]ListenInfo{}}

// chartListen finds a 30-second sample of the song, so a chart can be heard
// before it is pulled down. The sample comes from the Apple store catalogue,
// which needs no account and answers in plain JSON.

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

	q := url.Values{}
	q.Set("term", strings.TrimSpace(artist+" "+title))
	q.Set("entity", "song")
	q.Set("limit", "8")
	q.Set("country", "US")
	req, err := http.NewRequest(http.MethodGet, "https://itunes.apple.com/search?"+q.Encode(), nil)
	if err != nil {
		return ListenInfo{Error: "Could not prepare the sample lookup."}
	}
	req.Header.Set("User-Agent", rvAgent)

	resp, err := rvHTTP.Do(req)
	if err != nil {
		return ListenInfo{Error: "No sample found — the music catalogue did not answer."}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ListenInfo{Error: "No sample found — the music catalogue refused the question."}
	}
	var found struct {
		Results []struct {
			Artist  string `json:"artistName"`
			Track   string `json:"trackName"`
			Preview string `json:"previewUrl"`
			Art     string `json:"artworkUrl100"`
			Store   string `json:"trackViewUrl"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&found); err != nil {
		return ListenInfo{Error: "The music catalogue sent something unreadable."}
	}

	pick := -1
	for i, r := range found.Results {
		if r.Preview == "" {
			continue
		}
		if pick < 0 {
			pick = i
		}
		if sameName(r.Artist, artist) && sameName(r.Track, title) {
			pick = i
			break
		}
	}
	if pick < 0 {
		info := ListenInfo{Error: "No 30-second sample for this song — try Spotify or the chart clip."}
		listens.mu.Lock()
		listens.seen[key] = info
		listens.mu.Unlock()
		return info
	}
	r := found.Results[pick]
	info := ListenInfo{
		OK:    true,
		URL:   r.Preview,
		Art:   strings.Replace(r.Art, "100x100", "300x300", 1),
		Store: r.Store,
		Match: strings.TrimSpace(r.Artist + " — " + r.Track),
	}
	listens.mu.Lock()
	listens.seen[key] = info
	listens.mu.Unlock()
	return info
}

// sameName compares two names while ignoring case, punctuation and spacing —
// "Don't Go In The Forest" and "dont go in the forest" are the same song.

func sameName(a, b string) bool {
	flat := func(s string) string {
		var out strings.Builder
		for _, r := range strings.ToLower(s) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
				out.WriteRune(r)
			}
		}
		return out.String()
	}
	return flat(a) != "" && flat(a) == flat(b)
}

/* ---------- downloading into the packs folder ---------- */
