package main

// The Spotify button. A computer with Spotify installed should open Spotify
// itself, already searching for the song — the browser is only the fallback for
// a computer that has no Spotify.

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// spotifySite is where the button goes when Spotify is not installed.
const spotifySite = "https://open.spotify.com/search/"

// spotifyTarget works out where a "hear it on Spotify" click should go. The
// installed program takes the link in its own form (spotify:search:...), the
// website takes an ordinary web address; both carry the same words.
func spotifyTarget(query string, installed bool) string {
	q := strings.TrimSpace(query)
	if q == "" {
		return ""
	}
	words := strings.ReplaceAll(url.QueryEscape(q), "+", "%20")
	if installed {
		return "spotify:search:" + words
	}
	return spotifySite + words
}

// spotifyInstalled reports whether this computer has the Spotify program. Both
// ways of installing it leave an obvious file behind: the download from
// spotify.com keeps one in the user's roaming folder, the version from the
// Microsoft Store appears as a shortcut in Windows' own app folder.
func spotifyInstalled() bool {
	var candidates []string
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		candidates = append(candidates, filepath.Join(roaming, "Spotify", "Spotify.exe"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates,
			filepath.Join(local, "Spotify", "Spotify.exe"),
			filepath.Join(local, "Microsoft", "WindowsApps", "Spotify.exe"))
	}
	for _, path := range candidates {
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// startSpotify hands a spotify: link to Windows, which passes it on to the
// installed program. The error means nothing took the link.
func startSpotify(link string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Start()
}
