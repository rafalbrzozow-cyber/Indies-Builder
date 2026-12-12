package main

// Looking songs up on RhythmVerse, and reading what the site answers.

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	rvSite   = "https://rhythmverse.co"
	rvSearch = rvSite + "/api/all/songfiles/search/live"
	rvAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"
)

var rvHTTP = &http.Client{Timeout: 40 * time.Second}

// ChartHit is one row in the search results.

type ChartHit struct {
	Artist    string `json:"artist"`
	Title     string `json:"title"`
	Album     string `json:"album"`
	Genre     string `json:"genre"`
	Author    string `json:"author"` // the charter's name, when the site knows it
	Year      int    `json:"year"`
	Length    int    `json:"length"`
	Format    string `json:"format"` // friendly name, e.g. "Clone Hero"
	Source    string `json:"source"` // the site the row came from
	Size      int64  `json:"size"`
	Downloads int    `json:"downloads"`
	Cover     string `json:"cover"`
	Video     string `json:"video"` // the site's own preview clip, may be empty
	Page      string `json:"page"`  // the page to open in a browser
	Link      string `json:"link"`  // raw hosting link, used to plan a download
	FileID    string `json:"fileId"`
	Name      string `json:"name"` // the file name the site suggests
	CanGet    bool   `json:"canGet"`
	Why       string `json:"why"` // why it cannot be fetched here, in plain words
}

type ChartSearch struct {
	OK    bool       `json:"ok"`
	Error string     `json:"error"`
	Note  string     `json:"note"` // a site that stayed quiet, said plainly
	Page  int        `json:"page"`
	Total int        `json:"total"`
	More  bool       `json:"more"`
	Hits  []ChartHit `json:"hits"`
}

func searchRhythmVerse(text string, page int) ChartSearch {
	out := ChartSearch{Page: page}
	text = strings.TrimSpace(text)
	if text == "" {
		out.Error = "Type an artist or a song name first."
		return out
	}
	if page < 1 {
		page = 1
	}
	form := url.Values{}
	form.Set("instrument", "drums")
	form.Set("sort[0][sort_by]", "update_date")
	form.Set("sort[0][sort_order]", "DESC")
	form.Set("data_type", "full")
	form.Set("text", text)
	form.Set("page", strconv.Itoa(page))
	form.Set("records", "25")

	req, err := http.NewRequest(http.MethodPost, rvSearch, strings.NewReader(form.Encode()))
	if err != nil {
		out.Error = "Could not prepare the search."
		return out
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("Accept-Language", "pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7")
	req.Header.Set("Origin", rvSite)
	req.Header.Set("Referer", rvSite+"/songfiles/game")
	req.Header.Set("User-Agent", rvAgent)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := rvHTTP.Do(req)
	if err != nil {
		out.Error = "RhythmVerse did not answer. Check the internet connection."
		return out
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		out.Error = "RhythmVerse answered with a problem (code " + strconv.Itoa(resp.StatusCode) + ")."
		return out
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 24<<20))
	if err != nil {
		out.Error = "The answer from RhythmVerse was cut off."
		return out
	}
	hits, total, err := parseRhythmVerse(body)
	if err != nil {
		out.Error = "RhythmVerse sent something this program does not understand."
		return out
	}
	out.OK = true
	out.Hits = hits
	out.Total = total
	out.More = len(hits) > 0 && page*25 < total
	return out
}

// parseRhythmVerse turns the site's answer into rows. The JSON mixes numbers
// and strings for the same field, so every value is read defensively.

func parseRhythmVerse(body []byte) ([]ChartHit, int, error) {
	var env struct {
		Status string `json:"status"`
		Data   struct {
			Records struct {
				Total int `json:"total_filtered"`
			} `json:"records"`
			Songs []struct {
				Data map[string]json.RawMessage `json:"data"`
				File map[string]json.RawMessage `json:"file"`
			} `json:"songs"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, 0, err
	}
	if env.Status != "" && env.Status != "success" {
		return nil, 0, errors.New("site reported " + env.Status)
	}
	hits := make([]ChartHit, 0, len(env.Data.Songs))
	for _, s := range env.Data.Songs {
		d, f := s.Data, s.File
		h := ChartHit{
			Artist:    jstr(d, "artist"),
			Title:     jstr(d, "title"),
			Album:     jstr(d, "album"),
			Genre:     jstr(d, "genre"),
			Author:    jname(f, "author"),
			Year:      jint(d, "year"),
			Length:    jint(d, "song_length"),
			Cover:     rvAbsolute(jstr(d, "album_art")),
			Page:      rvAbsolute(jstr(f, "download_page_url_full")),
			Link:      jstr(f, "download_url"),
			FileID:    jstr(f, "file_id"),
			Name:      jstr(f, "file_name"),
			Size:      int64(jint(f, "size")),
			Downloads: jint(f, "downloads"),
			Format:    gameFormatName(jstr(f, "gameformat")),
			Source:    rvSource,
		}
		if h.Page == "" {
			h.Page = rvAbsolute(jstr(f, "download_page_url"))
		}
		h.Video = rvVideo(jstr(f, "file_preview"))
		if h.Video == "" {
			h.Video = rvVideo(jstr(d, "song_preview"))
		}
		if h.Artist == "" && h.Title == "" {
			continue
		}
		kind, _, why := planDownload(h.Link)
		h.CanGet = kind != ""
		h.Why = why
		if h.CanGet && h.FileID == "" {
			h.CanGet = false
			h.Why = "This row has no file attached on the site."
		}
		hits = append(hits, h)
	}
	return hits, env.Data.Records.Total, nil
}

func jstr(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

// jname reads the name out of a field the site sends as a small object, like
// the charter of a file: {"id": 12, "name": "Someone"}.
func jname(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var obj struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.Name)
	}
	return ""
}

func jint(m map[string]json.RawMessage, key string) int {
	raw, ok := m[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(s))
	}
	return n
}

func rvAbsolute(link string) string {
	link = strings.TrimSpace(link)
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	if strings.HasPrefix(link, "//") {
		return "https:" + link
	}
	return rvSite + "/" + strings.TrimPrefix(link, "/")
}

// rvRequestURL makes a link ready to be requested: names on the site often
// hold spaces and apostrophes, which have to be escaped first.

func rvRequestURL(raw string) string {
	u, err := url.Parse(rvAbsolute(raw))
	if err != nil {
		return rvAbsolute(raw)
	}
	return u.String()
}

// rvVideo turns the site's embedded clip into an ordinary link, which opens in
// the browser instead of loading a player inside the page.

func rvVideo(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.Index(raw, "/embed/"); i >= 0 {
		id := raw[i+len("/embed/"):]
		if j := strings.IndexAny(id, "?&#"); j >= 0 {
			id = id[:j]
		}
		if id != "" {
			return "https://www.youtube.com/watch?v=" + id
		}
	}
	if strings.HasPrefix(raw, "http") {
		return raw
	}
	return ""
}

func gameFormatName(f string) string {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "ch":
		return "Clone Hero"
	case "rb3xbox":
		return "Rock Band 3 · Xbox"
	case "rb3ps3":
		return "Rock Band 3 · PlayStation"
	case "rb2xbox":
		return "Rock Band 2 · Xbox"
	case "rb1xbox":
		return "Rock Band · Xbox"
	case "rbn":
		return "Rock Band Network"
	case "ps":
		return "Phase Shift"
	case "gh":
		return "Guitar Hero"
	case "":
		return "unknown"
	}
	return strings.ToUpper(f)
}

/* ---------- deciding how a chart can be fetched ---------- */

// planDownload says where a chart's file really lives: the site itself, a
// single file on Google Drive, or somewhere this program cannot reach alone.
