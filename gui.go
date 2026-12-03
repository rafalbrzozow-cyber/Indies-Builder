package main

// Desktop window: a small WebView2 shell around the conversion core.
// All heavy work happens in Go; the page only draws and asks for actions.

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	webview "github.com/webview/webview_go"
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

// scanPacks lists every candidate pack inside the input folder.
// cleanLeftovers removes unfinished files left by interrupted writes, so the
// output folder does not collect rubbish.
func cleanLeftovers(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := strings.ToLower(e.Name())
		if strings.HasSuffix(name, ".part") || strings.HasSuffix(name, ".indies.tmp") {
			p := filepath.Join(dir, e.Name())
			if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > time.Minute {
				_ = os.Remove(p)
			}
		}
	}
}

func (a *App) scanPacks() []PackItem {
	trimLogs()
	cleanLeftovers(a.settings.OutputDir)
	dir := a.settings.InputDir
	entries, err := os.ReadDir(dir)
	if err != nil {
		a.mu.Lock()
		a.packs = nil
		a.mu.Unlock()
		a.addLog(fmt.Sprintf("Cannot open the packs folder: %v", err))
		return nil
	}
	var found []PackItem
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasSuffix(lower, ".indies") || strings.HasSuffix(lower, ".exe") ||
			strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		kind := "folder"
		if !e.IsDir() {
			kind = "package"
			switch strings.ToLower(filepath.Ext(lower)) {
			case ".zip":
				kind = "zip"
			case ".rar":
				kind = "rar"
			case ".7z":
				kind = "7z"
			case ".sng":
				kind = "sng"
			case ".con", ".rb3con", ".edat":
				kind = "console"
			}
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		item := PackItem{Path: full, Name: name, Kind: kind, State: "queued", Message: "ready to convert"}
		if a.memory != nil {
			if song := a.memory.songFile(full); song != "" {
				target := filepath.Join(a.settings.OutputDir, song)
				if st, err := os.Stat(target); err == nil && st.Size() > 0 {
					item.State = "done"
					item.Message = song
					item.Out = target
					item.Size = st.Size()
				}
			}
		}
		if item.State == "queued" {
			if note, ok := a.skipNote(full, packStamp(full)); ok {
				item.State = "skipped"
				item.Message = note
			}
		}
		found = append(found, item)
	}
	// Files dropped on the icon — also when the window was already open.
	a.mu.Lock()
	a.dropped = append(a.dropped, takeDropQueue()...)
	extra := append([]string(nil), a.dropped...)
	a.mu.Unlock()
	for _, path := range extra {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		dup := false
		for _, f := range found {
			if f.Path == path {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		found = append(found, PackItem{
			Path:    path,
			Name:    strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
			Kind:    packKind(path),
			State:   "queued",
			Message: "added by drag and drop",
		})
	}
	sort.Slice(found, func(i, j int) bool { return strings.ToLower(found[i].Name) < strings.ToLower(found[j].Name) })

	a.mu.Lock()
	// Keep the state of packs that already ran in this session.
	old := map[string]PackItem{}
	for _, p := range a.packs {
		old[p.Path] = p
	}
	for i := range found {
		prev, ok := old[found[i].Path]
		if !ok {
			continue
		}
		// A pack in the middle of converting stays as it is; a finished pack keeps
		// its details only while its song file is still there.
		if prev.State == "working" || (prev.State == "done" && found[i].State == "done") {
			found[i] = prev
		}
	}
	a.packs = found
	a.mu.Unlock()
	a.push()
	return found
}

// listDir powers the in-app folder browser. An empty path returns the drives.
func (a *App) listDir(path string) map[string]any {
	out := map[string]any{"path": path, "folders": []string{}, "places": []map[string]string{}}
	if strings.TrimSpace(path) == "" {
		var drives []map[string]string
		for c := 'A'; c <= 'Z'; c++ {
			root := string(c) + ":\\"
			if st, err := os.Stat(root); err == nil && st.IsDir() {
				drives = append(drives, map[string]string{"path": root, "name": string(c) + ":"})
			}
		}
		out["places"] = drives
		return out
	}
	clean := filepath.Clean(path)
	out["path"] = clean
	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}
	out["parent"] = parent
	entries, err := os.ReadDir(clean)
	if err != nil {
		out["error"] = "This folder cannot be opened."
		return out
	}
	var folders []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "$") {
			continue
		}
		folders = append(folders, e.Name())
	}
	sort.Slice(folders, func(i, j int) bool { return strings.ToLower(folders[i]) < strings.ToLower(folders[j]) })
	out["folders"] = folders
	return out
}

// useFolder stores the folder the user picked in the browser.
func (a *App) useFolder(kind, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return false
	}
	switch kind {
	case "input":
		a.settings.InputDir = path
		a.settings.save()
		a.scanPacks()
	case "output":
		a.settings.OutputDir = path
		a.settings.save()
		a.recheckOutput()
		a.push()
	default:
		return false
	}
	return true
}

// recheckOutput keeps the list honest after the save folder changes: a song
// only counts as ready if its file really sits in the folder in use now.
func (a *App) recheckOutput() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.packs {
		p := &a.packs[i]
		if p.State != "done" {
			continue
		}
		base := filepath.Base(p.Out)
		if base == "." || base == "" {
			p.State = "queued"
			p.Message = "ready to convert"
			p.Out = ""
			continue
		}
		target := filepath.Join(a.settings.OutputDir, base)
		if st, err := os.Stat(target); err == nil && st.Size() > 0 {
			p.Out = target
			continue
		}
		p.State = "queued"
		p.Message = "ready to convert"
		p.Out = ""
	}
}

func (a *App) saveOptions(payload string) {
	var opt struct {
		FetchCovers bool `json:"fetchCovers"`
		KeepPreview bool `json:"keepPreview"`
		Quality     int  `json:"quality"`
	}
	if err := json.Unmarshal([]byte(payload), &opt); err != nil {
		return
	}
	a.settings.FetchCovers = opt.FetchCovers
	a.settings.KeepPreview = opt.KeepPreview
	if opt.Quality >= 10 && opt.Quality <= 100 {
		a.settings.Quality = opt.Quality
	}
	a.settings.save()
	a.push()
}

func (a *App) openPath(path string) {
	if path == "" {
		return
	}
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		path = filepath.Dir(path)
	}
	openFolder(path)
}

// checkUpdates asks GitHub and remembers the answer for the install button.
// Runs when the page loads and when the user asks in Settings.
func (a *App) checkUpdates() UpdateInfo {
	info := CheckForUpdates()
	a.updateMu.Lock()
	a.update = info
	a.updateMu.Unlock()
	if info.Available {
		a.addLog("Update ready: version " + info.Version)
	}
	return info
}

// applyUpdate installs the release found by the last check. An empty answer
// means the program is restarting; anything else is shown to the user.
func (a *App) applyUpdate() string {
	a.updateMu.Lock()
	info := a.update
	a.updateMu.Unlock()
	if info.url == "" {
		return "There is no update to install yet."
	}
	a.addLog("Installing version " + info.Version + "…")
	if err := PerformSelfUpdate(info.url, info.archive); err != nil {
		a.addLog("Update failed: " + err.Error())
		return err.Error()
	}
	return ""
}

// openLink opens an external link in the default browser or mail app.
func (a *App) openLink(url string) {
	openExternal(url)
}

func (a *App) convertAll() {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	var queue []string
	for _, p := range a.packs {
		if p.State != "done" {
			queue = append(queue, p.Path)
		}
	}
	a.busy = true
	a.stopAsk = false
	a.mu.Unlock()
	a.push()
	go a.run(queue)
}

func (a *App) convertOne(path string) {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return
	}
	a.busy = true
	a.stopAsk = false
	a.mu.Unlock()
	a.push()
	go a.run([]string{path})
}

func (a *App) stop() {
	a.mu.Lock()
	a.stopAsk = true
	a.mu.Unlock()
	a.addLog("Stopping after the current song…")
}

func (a *App) run(queue []string) {
	opt := ConvertOptions{FetchCovers: a.settings.FetchCovers, KeepPreview: a.settings.KeepPreview, Quality: a.settings.Quality}
	if err := os.MkdirAll(a.settings.OutputDir, 0o755); err != nil {
		a.addLog(fmt.Sprintf("Cannot create the output folder: %v", err))
	}
	done, skipped := 0, 0
	total := len(queue)
	for _, path := range queue {
		a.mu.Lock()
		stop := a.stopAsk
		a.mu.Unlock()
		if stop {
			break
		}
		name := filepath.Base(path)
		a.setPack(path, "working", "converting…")
		a.addLog("Converting " + name)
		results, err := convertPackAll(path, a.settings.OutputDir, opt, func(line string) {
			a.addLog(name + ": " + line)
			a.setPack(path, "working", line)
		})
		if err != nil {
			skipped++
			msg := err.Error()
			a.setPack(path, "skipped", msg)
			a.addLog(name + ": skipped — " + msg)
			a.setSkip(path, msg)
			continue
		}
		done += len(results)
		res := results[0]
		var size int64
		var notes []string
		for _, r := range results {
			size += r.Size
			notes = append(notes, fmt.Sprintf("%s: %s", filepath.Base(r.OutPath), countsText(r.Notes)))
		}
		message := filepath.Base(res.OutPath)
		if len(results) > 1 {
			message = fmt.Sprintf("%d songs from one pack", len(results))
		}
		a.mu.Lock()
		for i := range a.packs {
			if a.packs[i].Path == path {
				a.packs[i].State = "done"
				a.packs[i].Message = message
				a.packs[i].Out = res.OutPath
				a.packs[i].Size = size
				a.packs[i].Notes = strings.Join(notes, " | ")
				a.packs[i].Seconds = fmt.Sprintf("%.0f s", res.Seconds)
			}
		}
		a.mu.Unlock()
		if a.memory != nil {
			for _, r := range results {
				a.memory.remember(path, filepath.Base(r.OutPath))
			}
		}
		a.clearSkip(path)
		a.push()
	}
	if a.skips != nil {
		saveSkipStore(a.skips)
	}
	a.mu.Lock()
	a.busy = false
	a.mu.Unlock()
	switch {
	case total == 0:
		a.addLog("Nothing to do — every song in the list is already done")
	case done == 0 && skipped > 0:
		a.addLog(fmt.Sprintf("Nothing was saved. Skipped: %s", odmiana(skipped, "song", "songs", "songs")))
	default:
		a.addLog(fmt.Sprintf("Done: %s, skipped: %s", odmiana(done, "song", "songs", "songs"), odmiana(skipped, "song", "songs", "songs")))
	}
	a.push()
}

func (a *App) library() []map[string]any {
	entries, err := os.ReadDir(a.settings.OutputDir)
	if err != nil {
		return nil
	}
	var out []map[string]any
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".indies") {
			continue
		}
		full := filepath.Join(a.settings.OutputDir, e.Name())
		info, err := e.Info()
		if err != nil {
			continue
		}
		id := ""
		if a.media != nil {
			id = a.media.add(full)
		}
		out = append(out, map[string]any{
			"name":    strings.TrimSuffix(e.Name(), ".indies"),
			"path":    full,
			"size":    info.Size(),
			"date":    info.ModTime().Format("2006-01-02 15:04"),
			"cover":   a.media.coverURL(id),
			"preview": a.media.previewURL(id),
			"audio":   a.media.audioURL(id),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
	return out
}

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
	must("goLibrary", a.library)
	must("goCheckUpdates", a.checkUpdates)
	must("goApplyUpdate", a.applyUpdate)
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

// packKind names the kind of pack the same way the list in the window does.
func packKind(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "folder"
	}
	if st.IsDir() {
		return "folder"
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		return "zip"
	case ".rar":
		return "rar"
	case ".7z":
		return "7z"
	case ".sng":
		return "sng"
	case ".con", ".rb3con", ".edat":
		return "console"
	}
	return "package"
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
