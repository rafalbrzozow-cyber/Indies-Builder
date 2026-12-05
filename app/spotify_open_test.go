package main

import (
	"testing"
)

// The button carries the song into the Spotify program; only a computer without
// Spotify sends the same words to the website.
func TestSpotifyTarget(t *testing.T) {
	cases := []struct {
		name      string
		query     string
		installed bool
		want      string
	}{
		{"program on the computer", "Avatar - Hail the Apocalypse", true,
			"spotify:search:Avatar%20-%20Hail%20the%20Apocalypse"},
		{"no program, the website", "Avatar - Hail the Apocalypse", false,
			"https://open.spotify.com/search/Avatar%20-%20Hail%20the%20Apocalypse"},
		{"spaces around are dropped", "  Avatar  ", true, "spotify:search:Avatar"},
		{"nothing to search", "   ", true, ""},
		{"letters outside English", "Mägo de Oz", true, "spotify:search:M%C3%A4go%20de%20Oz"},
		{"characters that mean something in a link", "AC/DC & co", false,
			"https://open.spotify.com/search/AC%2FDC%20%26%20co"},
	}
	for _, c := range cases {
		if got := spotifyTarget(c.query, c.installed); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// The check for an installed Spotify must answer without crashing, whatever is
// on the computer.
func TestSpotifyInstalledAnswers(t *testing.T) {
	_ = spotifyInstalled()
}

// Live: the link really lands in the Spotify program (it needs the internet and
// a signed-in Spotify, so it runs only when asked for):
//
//	INDIESBUILDER_LIVE=1 go test -run LiveSpotify -v
func TestLiveSpotifyOpens(t *testing.T) {
	liveOn(t)
	if !spotifyInstalled() {
		t.Skip("this computer has no Spotify")
	}
	if err := startSpotify(spotifyTarget("Indies Builder", true)); err != nil {
		t.Fatalf("Spotify did not take the link: %v", err)
	}
}
