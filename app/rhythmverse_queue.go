package main

// The queue behind the Downloads list: one slot per song, progress, stop.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type DownloadItem struct {
	ID      string `json:"id"`
	Artist  string `json:"artist"`
	Title   string `json:"title"`
	Name    string `json:"name"`
	State   string `json:"state"` // downloading, converting, done, error
	Message string `json:"message"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	// Set by "Download and install": the row went on to convert the pack and
	// Sent tells whether the songs actually reached the goggles.
	Install bool `json:"install"`
	Sent    bool `json:"sent"`
}

/* ---------- searching ---------- */

type downloadSlot struct {
	mu    sync.Mutex
	items []DownloadItem
	stop  map[string]context.CancelFunc
	slots chan struct{}
	once  sync.Once
}

var down = downloadSlot{stop: map[string]context.CancelFunc{}}

func (d *downloadSlot) init() {
	d.once.Do(func() { d.slots = make(chan struct{}, 2) })
}

// startChartDownload saves one chart into the packs folder and reports
// progress while it runs. An empty answer means the transfer started.
func (a *App) startChartDownload(payload string) string {
	return a.startDownload(payload, false)
}

// startChartDownloadAndInstall is the one-click path from the search list: the
// same download, and once the pack is saved it is converted and every song in
// it is copied onto the goggles.
func (a *App) startChartDownloadAndInstall(payload string) string {
	return a.startDownload(payload, true)
}

func (a *App) startDownload(payload string, install bool) string {
	var hit ChartHit
	if err := json.Unmarshal([]byte(payload), &hit); err != nil || hit.FileID == "" {
		return "This row carries no file to fetch."
	}
	dir := strings.TrimSpace(a.settings.InputDir)
	if dir == "" {
		return "Choose the packs folder first."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "The packs folder cannot be opened."
	}
	kind, target, why := planDownload(hit.Link)
	if kind == "" {
		return why
	}

	down.init()
	down.mu.Lock()
	for _, it := range down.items {
		if it.ID == hit.FileID && (it.State == "downloading" || it.State == "converting") {
			down.mu.Unlock()
			return ""
		}
	}
	item := DownloadItem{ID: hit.FileID, Artist: hit.Artist, Title: hit.Title, Name: chartFileName(hit), State: "downloading", Install: install}
	down.items = append([]DownloadItem{item}, down.items...)
	if len(down.items) > 40 {
		down.items = down.items[:40]
	}
	ctx, cancel := context.WithCancel(context.Background())
	down.stop[hit.FileID] = cancel
	down.mu.Unlock()

	a.pushDownloads()
	go func() {
		defer cancel()
		// At most two transfers at a time, so a click-happy hand cannot flood
		// the network or the disk. The slot is handed back the moment the file
		// is on disk: converting is work for the disk, not for the network.
		down.slots <- struct{}{}
		report := func(done, total int64) {
			down.mu.Lock()
			for i := range down.items {
				if down.items[i].ID == hit.FileID {
					down.items[i].Done, down.items[i].Total = done, total
				}
			}
			down.mu.Unlock()
			a.pushDownloads()
		}
		var msg string
		var err error
		if kind == "drivefolder" {
			msg, err = fetchChartFolder(ctx, dir, hit, target, report)
		} else {
			msg, err = fetchChart(ctx, dir, hit, kind, target, report)
		}
		<-down.slots

		down.mu.Lock()
		for i := range down.items {
			if down.items[i].ID != hit.FileID {
				continue
			}
			switch {
			case err != nil:
				down.items[i].State = "error"
				down.items[i].Message = msg
			case install:
				// The row is not finished: converting and copying to the
				// goggles come next and write their own ending here.
				down.items[i].Name = filepath.Base(msg)
				down.items[i].State = "converting"
				down.items[i].Message = "Converting for the goggles…"
			default:
				down.items[i].State = "done"
				down.items[i].Name = filepath.Base(msg)
				down.items[i].Message = "Saved into the packs folder — ready to convert."
				if kind == "drivefolder" {
					down.items[i].Message = "The whole folder is in the packs folder — ready to convert."
				}
			}
		}
		delete(down.stop, hit.FileID)
		down.mu.Unlock()
		if err != nil {
			a.addLog("Download failed for " + hit.Artist + " — " + hit.Title + ": " + msg)
			a.pushDownloads()
			return
		}
		a.addLog("Downloaded " + hit.Artist + " — " + hit.Title)
		// scanPacks takes the app lock itself and refreshes the list, so
		// the new pack shows up without the lock being held here.
		a.scanPacks()
		a.pushDownloads()
		if install {
			a.installDownloaded(hit, msg)
		}
	}()
	return ""
}

// setDownload writes the state and the sentence the Downloads row shows. Sent
// marks a run that ended with the songs on the goggles, so the row can say
// "on the goggles" instead of "converted".
func (a *App) setDownload(id, state, msg string, sent bool) {
	down.mu.Lock()
	for i := range down.items {
		if down.items[i].ID == id {
			down.items[i].State = state
			down.items[i].Message = msg
			down.items[i].Sent = sent
		}
	}
	down.mu.Unlock()
	a.pushDownloads()
}

func (a *App) pushDownloads() {
	if a.w == nil {
		return
	}
	down.mu.Lock()
	list := make([]DownloadItem, len(down.items))
	copy(list, down.items)
	down.mu.Unlock()
	data, err := json.Marshal(list)
	if err != nil {
		return
	}
	js := "window.__dl && window.__dl(" + string(data) + ")"
	a.w.Dispatch(func() { a.w.Eval(js) })
}

func (a *App) downloadList() []DownloadItem {
	down.mu.Lock()
	defer down.mu.Unlock()
	list := make([]DownloadItem, len(down.items))
	copy(list, down.items)
	return list
}

// stopDownloads cancels every transfer that is still running.

func (a *App) stopDownloads() bool {
	down.mu.Lock()
	n := 0
	for id, cancel := range down.stop {
		cancel()
		delete(down.stop, id)
		n++
	}
	down.mu.Unlock()
	return n > 0
}

// clearDownloads wipes the finished rows out of the Downloads list. A transfer
// that is still running stays, because it is still doing something — and so
// does a row that is converting for the goggles, which has not said its ending yet.
func (a *App) clearDownloads() bool {
	down.mu.Lock()
	kept := make([]DownloadItem, 0, len(down.items))
	removed := 0
	for _, it := range down.items {
		if it.State == "downloading" || it.State == "converting" {
			kept = append(kept, it)
			continue
		}
		removed++
	}
	down.items = kept
	down.mu.Unlock()
	if removed > 0 {
		a.pushDownloads()
	}
	return removed > 0
}

// fetchChart writes one chart into dir and returns the saved path.
