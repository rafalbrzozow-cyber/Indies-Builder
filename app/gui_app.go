package main

// The App object behind the window: settings, log lines and the pack list it shows.

import (
	"embed"
	"encoding/json"
	"sync"
	"time"

	"github.com/webview/webview_go"
)

//go:embed ui/index.html ui/app.css ui/app.js ui/assets/*
var uiFiles embed.FS

type PackItem struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	State   string `json:"state"`
	Message string `json:"message"`
	Out     string `json:"out"`
	Size    int64  `json:"size"`
	Notes   string `json:"notes"`
	Seconds string `json:"seconds"`
}

type App struct {
	w        webview.WebView
	settings Settings
	memory   *ledger
	media    *mediaServer
	skips    map[string]skipVerdict
	dropped  []string

	mu      sync.Mutex
	packs   []PackItem
	logs    []string
	busy    bool
	stopAsk bool

	// How far the current build has come: songs finished out of the songs this
	// build was asked to do. The page shows "Building 3 of 12" from these, not
	// from the count of songs currently converting (always one).
	runDone  int
	runTotal int

	// One conversion at a time, whichever button started it: a pack converted
	// twice at once would fight over the output folder.
	convMu sync.Mutex

	// What the last update check found, so the banner button can install it
	// without the page ever handling the download address itself.
	updateMu sync.Mutex
	update   UpdateInfo
}

// skipNote tells whether this exact pack already failed before, so the list can
// show it right away instead of only after the next run.
func (a *App) skipNote(path string, stamp int64) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.skips == nil || stamp == 0 {
		return "", false
	}
	v, ok := a.skips[path]
	if !ok || v.Mod != stamp || v.App != AppVersion {
		return "", false
	}
	return v.Reason, true
}

func (a *App) setSkip(path, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.skips == nil {
		a.skips = map[string]skipVerdict{}
	}
	a.skips[path] = skipVerdict{Reason: reason, Mod: packStamp(path), App: AppVersion}
}

func (a *App) clearSkip(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.skips, path)
}

func (a *App) push() {
	a.mu.Lock()
	state := map[string]any{
		"packs":    a.packs,
		"busy":     a.busy,
		"runDone":  a.runDone,
		"runTotal": a.runTotal,
		"logs":     a.logs,
		"settings": a.settings,
	}
	a.mu.Unlock()
	if a.w == nil {
		return
	}
	data, err := json.Marshal(state)
	if err != nil {
		return
	}
	js := "window.__state(" + string(data) + ")"
	a.w.Dispatch(func() { a.w.Eval(js) })
}

func (a *App) addLog(line string) {
	stamp := time.Now().Format("15:04:05")
	// The same line goes into the log file, so afterwards it is possible to check what happened.
	writeLogLine(stamp + "  " + line)
	a.mu.Lock()
	a.logs = append(a.logs, stamp+"  "+line)
	if len(a.logs) > 400 {
		a.logs = a.logs[len(a.logs)-400:]
	}
	a.mu.Unlock()
	a.push()
}

func (a *App) setPack(path, state, msg string) {
	a.mu.Lock()
	for i := range a.packs {
		if a.packs[i].Path == path {
			a.packs[i].State = state
			if msg != "" {
				a.packs[i].Message = msg
			}
		}
	}
	a.mu.Unlock()
	a.push()
}
