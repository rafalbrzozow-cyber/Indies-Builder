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
	State   string `json:"state"` // downloading, done, error
	Message string `json:"message"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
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
		if it.ID == hit.FileID && it.State == "downloading" {
			down.mu.Unlock()
			return ""
		}
	}
	item := DownloadItem{ID: hit.FileID, Artist: hit.Artist, Title: hit.Title, Name: chartFileName(hit), State: "downloading"}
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
		// the network or the disk.
		down.slots <- struct{}{}
		defer func() { <-down.slots }()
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
		down.mu.Lock()
		for i := range down.items {
			if down.items[i].ID != hit.FileID {
				continue
			}
			if err != nil {
				down.items[i].State = "error"
				down.items[i].Message = msg
			} else {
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
		if err == nil {
			a.addLog("Downloaded " + hit.Artist + " — " + hit.Title)
			// scanPacks takes the app lock itself and refreshes the list, so
			// the new pack shows up without the lock being held here.
			a.scanPacks()
		} else {
			a.addLog("Download failed for " + hit.Artist + " — " + hit.Title + ": " + msg)
		}
		a.pushDownloads()
	}()
	return ""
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
// that is still running stays, because it is still doing something.
func (a *App) clearDownloads() bool {
	down.mu.Lock()
	kept := make([]DownloadItem, 0, len(down.items))
	removed := 0
	for _, it := range down.items {
		if it.State == "downloading" {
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
