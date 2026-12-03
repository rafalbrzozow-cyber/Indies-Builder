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
