package main

// Creating the window, writing the log and drawing the small pictures in the page.

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/webview/webview_go"
)

func runWindow(startPacks []string) {
	a := &App{settings: loadSettings(), memory: loadLedger(), media: startMediaServer(), skips: loadSkipStore()}
	os.MkdirAll(a.settings.InputDir, 0o755)
	os.MkdirAll(a.settings.OutputDir, 0o755)

	w := webview.New(false)
	a.w = w
	defer w.Destroy()
	w.SetTitle("Indies Builder")
	w.SetSize(1280, 840, webview.HintNone)
	w.SetSize(1024, 700, webview.HintMin)
	setWindowIcon(w.Window())

	// Bindings used by the page.
	must := func(name string, fn any) {
		if err := w.Bind(name, fn); err != nil {
			fmt.Fprintln(os.Stderr, "bind", name, err)
		}
	}
	must("goScan", a.scanPacks)
	must("goListDir", a.listDir)
	must("goUseFolder", a.useFolder)
	must("goSaveOptions", a.saveOptions)
	must("goConvertAll", a.convertAll)
	must("goConvertOne", a.convertOne)
	must("goStop", a.stop)
	must("goOpenPath", a.openPath)
	must("goOpenLink", a.openLink)
	must("goOpenSpotify", a.openSpotify)
	must("goLibrary", a.library)
	must("goCheckUpdates", a.checkUpdates)
	must("goApplyUpdate", a.applyUpdate)
	// The sidebar card: is the headset plugged in, and is the game on it ready.
	must("goGoggles", a.goggles)
	must("goGogglesNow", func() GogglesState {
		forgetGoggles()
		return a.goggles()
	})
	// The cable-free way in: find the goggles on the local network, pair with
	// the code they show, connect, and forget the address again.
	must("goWifiFind", a.wifiFind)
	must("goWifiConnect", a.wifiConnect)
	must("goWifiPair", a.wifiPair)
	must("goWifiForget", a.wifiForget)
	must("goWifiEnable", a.wifiEnableFromCable)
	// The headset view: what is on the goggles, copying songs across, and
	// looking around inside its memory.
	must("goHeadsetList", a.headsetList)
	must("goSendSong", a.sendSong)
	must("goHeadsetFiles", a.headsetFiles)
	must("goHeadsetDelete", a.headsetDelete)
	// The Sources view: search RhythmVerse and Chorus Encore, hear a sample,
	// pull the pack in.
	must("goChartSearch", searchAllCharts)
	must("goChartListen", a.chartListen)
	must("goChartDownload", a.startChartDownload)
	must("goChartDownloadInstall", a.startChartDownloadAndInstall)
	must("goDownloads", a.downloadList)
	must("goDownloadsStop", a.stopDownloads)
	must("goDownloadsClear", a.clearDownloads)
	must("goState", func() map[string]any {
		a.mu.Lock()
		defer a.mu.Unlock()
		return map[string]any{"packs": a.packs, "busy": a.busy, "logs": a.logs, "settings": a.settings}
	})

	page, err := buildPage()
	if err != nil {
		panic(err)
	}
	w.SetHtml(page)
	packs := a.scanPacks()
	saved := 0
	for _, p := range packs {
		if p.State == "done" {
			saved++
		}
	}
	if len(os.Args) > 1 {
		a.addLog("Started with: " + strings.Join(os.Args[1:], " · "))
	}
	a.addLog("Packs folder: " + a.settings.InputDir)
	a.addLog(fmt.Sprintf("Found %s, %d already done", odmiana(len(packs), "pack", "packs", "packs"), saved))

	// Packs passed at start (dropped on the icon) convert straight away.
	if len(startPacks) > 0 {
		var queue []string
		var extra []PackItem
		a.mu.Lock()
		a.dropped = append(a.dropped, startPacks...)
		a.mu.Unlock()
		for _, path := range startPacks {
			queue = append(queue, path)
			extra = append(extra, PackItem{
				Path:    path,
				Name:    strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
				Kind:    packKind(path),
				State:   "queued",
				Message: "ready to convert",
			})
		}
		a.mu.Lock()
		a.packs = append(extra, a.packs...)
		a.busy = true
		a.stopAsk = false
		a.mu.Unlock()
		a.push()
		a.addLog(fmt.Sprintf("Added %s — starting", odmiana(len(queue), "pack", "packs", "packs")))
		go a.run(queue)
	}
	// Files passed to a second copy of the program wait in the queue — we pick
	// them up straight away, so the list refreshes on its own, without clicking.
	go func() {
		for range time.Tick(2 * time.Second) {
			if _, err := os.Stat(dropQueuePath()); err == nil {
				a.scanPacks()
			}
		}
	}()

	w.Run()
}

// odmiana picks the word form that matches the number: 1 pack, 2 packs, 5 packs.
func odmiana(n int, jeden, kilka, wiele string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, jeden)
	}
	if n%100 >= 12 && n%100 <= 14 {
		return fmt.Sprintf("%d %s", n, wiele)
	}
	switch n % 10 {
	case 2, 3, 4:
		return fmt.Sprintf("%d %s", n, kilka)
	}
	return fmt.Sprintf("%d %s", n, wiele)
}

// logDir is where the program log lives: %APPDATA%\IndiesBuilder.
func logDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "IndiesBuilder")
}

// writeLogLine appends one line to today's log. A write error does not stop
// the program — the log is only a helper.
func writeLogLine(line string) {
	dir := logDir()
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	name := "log-" + time.Now().Format("2006-01-02") + ".txt"
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	fmt.Fprintln(f, line)
	f.Close()
}

// trimLogs removes logs older than two weeks, so the folder does not grow without end.
func trimLogs() {
	dir := logDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "log-") {
			continue
		}
		if st, err := e.Info(); err == nil && time.Since(st.ModTime()) > 14*24*time.Hour {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// buildPage inlines the stylesheet and the script so the window needs no
// local server and no files next to the executable.
func buildPage() (string, error) {
	html, err := uiFiles.ReadFile("ui/index.html")
	if err != nil {
		return "", err
	}
	css, err := uiFiles.ReadFile("ui/app.css")
	if err != nil {
		return "", err
	}
	js, err := uiFiles.ReadFile("ui/app.js")
	if err != nil {
		return "", err
	}
	page := string(html)
	page = strings.Replace(page, "/*__CSS__*/", string(css), 1)
	page = strings.Replace(page, "//__JS__", string(js), 1)
	page = strings.ReplaceAll(page, "__HERO__", dataURI("ui/assets/hero.jpg", "image/jpeg"))
	page = strings.ReplaceAll(page, "__ICON__", bytesURI(brandMark(), "image/png"))
	// The goggles, drawn once and pasted in: one picture per model, so the
	// window can show what is plugged in without any files beside the program.
	for token, picture := range map[string]string{
		"__ART_QUEST3S__":  "ui/assets/goggles-quest3s.png",
		"__ART_QUEST3__":   "ui/assets/goggles-quest3.png",
		"__ART_QUEST2__":   "ui/assets/goggles-quest2.png",
		"__ART_QUESTPRO__": "ui/assets/goggles-questpro.png",
		"__ART_PICO4__":    "ui/assets/goggles-pico4.png",
		// No picture for a headset we do not know: an empty address hides the
		// image, which is better than showing somebody else's goggles.
		"__ART_GOGGLES__": "",
	} {
		page = strings.ReplaceAll(page, token, dataURI(picture, "image/png"))
	}
	page = strings.ReplaceAll(page, "__VERSION__", AppVersion)
	return page, nil
}

// bytesURI pastes an image straight into the page, so the window needs no
// server and no files next to the program.
func bytesURI(raw []byte, mime string) string {
	if len(raw) == 0 {
		return ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// dataURI is bytesURI for a picture kept inside the interface folder.
// A missing file = an empty link and the page still opens.
func dataURI(name, mime string) string {
	raw, err := uiFiles.ReadFile(name)
	if err != nil {
		return ""
	}
	return bytesURI(raw, mime)
}

// brandLogoPNG returns the Smash Drums badge as PNG bytes — used as the
// cover when neither the pack nor the internet has any artwork.
func brandLogoPNG() []byte {
	return brandPNG
}
