package main

// The little text files inside a pack that name the song and the artist.

import (
	"os"
	"regexp"
	"strings"
)

var dtaName = regexp.MustCompile(`(?s)'name'\s*\n?\s*"([^"]*)"`)

var dtaArtist = regexp.MustCompile(`(?s)'artist'\s*\n?\s*"([^"]*)"`)

var dtaSongName = regexp.MustCompile(`(?s)\(\s*'name'\s*\n?\s*"([^"]*)"`)

func parseDta(data []byte) (string, string) {
	text := string(data)
	name := ""
	if m := dtaSongName.FindStringSubmatch(text); m != nil {
		name = m[1]
	} else if m := dtaName.FindStringSubmatch(text); m != nil {
		name = m[1]
	}
	artist := ""
	if m := dtaArtist.FindStringSubmatch(text); m != nil {
		artist = m[1]
	}
	return strings.TrimSpace(name), strings.TrimSpace(artist)
}

// parseSongYml reads the simple song description from song.yml (YARG packs).
func parseSongYml(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "" || v == "" || strings.HasPrefix(k, " ") {
			continue
		}
		if i := strings.Index(v, " #"); i > 0 {
			v = strings.TrimSpace(v[:i])
		}
		v = strings.Trim(v, "\"'")
		if strings.HasPrefix(v, "{") || v == "[]" {
			continue
		}
		out[k] = v
	}
	return out
}

func parseIni(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}
	}
	return parseIniData(data)
}

func parseIniData(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:i]))
			val := strings.TrimSpace(line[i+1:])
			val = strings.Trim(val, `"`)
			out[key] = val
		}
	}
	return out
}
