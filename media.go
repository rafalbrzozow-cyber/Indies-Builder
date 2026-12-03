package main

// Preview media for the library.
//
// A finished .indies file is a zip: cover.png and preview.wav sit inside it.
// The page cannot read files from disk on its own, so this tiny server hands
// those two entries to the audio player and the cover tiles. It listens on a
// loopback port with a random token in the path, so nothing else on the
// machine — and nothing on the network — can reach it. No internet involved.

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mediaServer struct {
	base string
	addr string

	mu   sync.RWMutex
	ids  map[string]string // id -> absolute path of the .indies file
	rev  map[string]string // absolute path -> id
	next int

	// The song being listened to is kept in memory for a moment: the audio
	// element asks for it again whenever the listener drags the bar, and
	// unpacking a whole track each time would make seeking feel sticky.
	trackMu   sync.Mutex
	trackKey  string
	trackData []byte
	trackName string
	trackMime string
	trackTime time.Time
}

// startMediaServer returns nil when no loopback port can be opened; the
// library then simply shows drawn tiles and no player.
func startMediaServer() *mediaServer {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil
	}
	tokenRaw := make([]byte, 12)
	if _, err := rand.Read(tokenRaw); err != nil {
		ln.Close()
		return nil
	}
	token := hex.EncodeToString(tokenRaw)
	m := &mediaServer{
		addr: ln.Addr().String(),
		base: "http://" + ln.Addr().String() + "/" + token + "/",
		ids:  map[string]string{},
		rev:  map[string]string{},
		next: 0,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/"+token+"/cover/", m.serveZipEntry("cover.png", "image/png"))
	mux.HandleFunc("/"+token+"/preview/", m.serveZipEntry("preview.wav", "audio/wav"))
	mux.HandleFunc("/"+token+"/track/", m.serveTrack())
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go srv.Serve(ln)
	return m
}

// add registers a song file and returns the id used in its media links.
func (m *mediaServer) add(path string) string {
	if m == nil {
		return ""
	}
	path = filepath.Clean(path)
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.rev[path]; ok {
		return id
	}
	m.next++
	id := strconv.Itoa(m.next)
	m.ids[id] = path
	m.rev[path] = id
	return id
}

func (m *mediaServer) coverURL(id string) string {
	if m == nil || id == "" {
		return ""
	}
	return m.base + "cover/" + id
}

func (m *mediaServer) previewURL(id string) string {
	if m == nil || id == "" {
		return ""
	}
	return m.base + "preview/" + id
}

// audioURL points at the whole song, not the 12-second clip the game uses.
// Listening to a pack in the library should not stop in the middle.
func (m *mediaServer) audioURL(id string) string {
	if m == nil || id == "" {
		return ""
	}
	return m.base + "track/" + id
}

// trackEntries is what a full song may be called inside a pack, best first.
var trackEntries = []struct{ name, mime string }{
	{"audio.ogg", "audio/ogg"},
	{"audio.opus", "audio/ogg"},
	{"audio.oga", "audio/ogg"},
	{"audio.mp3", "audio/mpeg"},
	{"audio.m4a", "audio/mp4"},
	{"audio.wav", "audio/wav"},
	{"preview.wav", "audio/wav"}, // old packs: the short clip is all there is
}

// serveTrack sends the complete song so the player can be scrubbed from the
// first second to the last. Packs without a full song fall back to the clip.
func (m *mediaServer) serveTrack() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		m.mu.RLock()
		path, ok := m.ids[id]
		m.mu.RUnlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, name, mime, modTime, err := m.track(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, name, modTime, bytes.NewReader(data))
	}
}

// track unpacks the song once and remembers it until another one is asked
// for, so dragging the progress bar does not re-read the archive each time.
func (m *mediaServer) track(path string) ([]byte, string, string, time.Time, error) {
	m.trackMu.Lock()
	defer m.trackMu.Unlock()
	if m.trackKey == path && m.trackData != nil {
		return m.trackData, m.trackName, m.trackMime, m.trackTime, nil
	}
	for _, e := range trackEntries {
		data, modTime, err := readZipEntry(path, e.name)
		if err != nil || len(data) == 0 {
			continue
		}
		m.trackKey, m.trackData, m.trackName = path, data, e.name
		m.trackMime, m.trackTime = e.mime, modTime
		return data, e.name, e.mime, modTime, nil
	}
	return nil, "", "", time.Time{}, errNoEntry
}

// serveZipEntry answers one request with a single file taken out of the song
// archive. Reading the entry into memory lets the player jump around inside
// the preview (the browser asks for byte ranges when the user drags the bar).
func (m *mediaServer) serveZipEntry(entry, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		m.mu.RLock()
		path, ok := m.ids[id]
		m.mu.RUnlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, modTime, err := readZipEntry(path, entry)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, entry, modTime, bytes.NewReader(data))
	}
}

// readZipEntry pulls one entry out of an .indies archive.
func readZipEntry(zipPath, entry string) ([]byte, time.Time, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if !strings.EqualFold(filepath.Base(f.Name), entry) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, time.Time{}, err
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			return nil, time.Time{}, err
		}
		return data, f.Modified, nil
	}
	return nil, time.Time{}, errNoEntry
}

type zipErr string

func (e zipErr) Error() string { return string(e) }

const errNoEntry = zipErr("entry missing")
