package main

// Checking for a newer version and installing it.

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
