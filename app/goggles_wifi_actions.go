package main

// The window's buttons for the cable-free way in: find the headset on the
// network, pair with the code it shows, connect, and forget it again.

import (
	"errors"
	"fmt"
	"strings"
)

// wifiFind looks around the local network for goggles that are ready to be
// reached without a cable.
func (a *App) wifiFind() ([]WifiHeadset, error) {
	adb := findAdb()
	if adb == "" {
		return nil, errors.New("the helper that talks to the goggles was not found on this PC")
	}
	return headsetsOnWifi(adb, runAdb)
}

// wifiConnect joins a headset whose address is already known — the usual case
// once the goggles and this PC have been paired before.
func (a *App) wifiConnect(addr string) (GogglesState, error) {
	full, err := normalizeHeadsetAddr(addr)
	if err != nil {
		return GogglesState{}, err
	}
	adb := findAdb()
	if adb == "" {
		return GogglesState{}, errors.New("the helper that talks to the goggles was not found on this PC")
	}
	if err := connectWifi(adb, runAdb, full); err != nil {
		return GogglesState{}, fmt.Errorf("could not reach the goggles at %s: %s", full, plainAdbError(err.Error()))
	}
	a.rememberWifi(full)
	return a.goggles(), nil
}

// wifiPair sends the code shown in the headset and then connects to the
// address the goggles announce for it.
func (a *App) wifiPair(pairAddr, code string) (GogglesState, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(pairAddr), "adb://"))
	if !strings.Contains(raw, ":") {
		return GogglesState{}, errors.New("use the pairing address shown on the goggles — it ends with a port number")
	}
	full, err := normalizeHeadsetAddr(raw)
	if err != nil {
		return GogglesState{}, err
	}
	adb := findAdb()
	if adb == "" {
		return GogglesState{}, errors.New("the helper that talks to the goggles was not found on this PC")
	}
	if _, err := pairWifi(adb, runAdb, full, code); err != nil {
		return GogglesState{}, fmt.Errorf("pairing failed: %s", plainAdbError(err.Error()))
	}
	connect, ok := wifiConnectAddr(adb, runAdb, full)
	if !ok {
		return GogglesState{}, errors.New("paired, but the goggles did not say where to connect — press Find, then Connect")
	}
	if err := connectWifi(adb, runAdb, connect); err != nil {
		return GogglesState{}, fmt.Errorf("paired, but the connection failed: %v", err)
	}
	a.rememberWifi(connect)
	return a.goggles(), nil
}

// wifiForget drops the saved address and closes the connection.
func (a *App) wifiForget() GogglesState {
	a.mu.Lock()
	addr := a.settings.HeadsetWifi
	a.settings.HeadsetWifi = ""
	settings := a.settings
	a.mu.Unlock()
	settings.save()
	if adb := findAdb(); adb != "" {
		disconnectWifi(adb, runAdb, addr)
	}
	forgetGoggles()
	return a.goggles()
}

// wifiEnableFromCable switches the headset's Wi-Fi link on over the cable,
// finds the address the goggles got from the network, and connects to it.
func (a *App) wifiEnableFromCable() (GogglesState, error) {
	adb := findAdb()
	if adb == "" {
		return GogglesState{}, errors.New("the helper that talks to the goggles was not found on this PC")
	}
	addr, err := wifiSwitchOn(adb, runAdb)
	if err != nil {
		return GogglesState{}, err
	}
	a.rememberWifi(addr)
	return a.goggles(), nil
}

// plainAdbError turns the helper's technical complaints into a sentence the
// owner can act on.
func plainAdbError(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "wrong password"), strings.Contains(low, "failed: wrong"):
		return "the code was not accepted — check the six digits shown on the goggles"
	case strings.Contains(low, "connection refused"), strings.Contains(low, "no route"),
		strings.Contains(low, "timed out"), strings.Contains(low, "timeout"):
		return "nothing answered at that address — check the goggles are awake and on the same Wi-Fi"
	case strings.Contains(low, "unauthorized"):
		return "the goggles asked to allow this computer — accept the notice in the headset"
	case strings.Contains(low, "failed to connect"), strings.Contains(low, "unable to connect"),
		strings.Contains(low, "cannot connect"):
		return "the goggles did not answer — open Wireless debugging on them and try again"
	}
	line := strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0]
	if line == "" {
		return "no answer from the goggles"
	}
	return line
}

// rememberWifi keeps the address for the next start of the program, so the
// owner does not have to type it again.
func (a *App) rememberWifi(addr string) {
	a.mu.Lock()
	a.settings.HeadsetWifi = addr
	settings := a.settings
	a.mu.Unlock()
	settings.save()
	forgetGoggles()
}
