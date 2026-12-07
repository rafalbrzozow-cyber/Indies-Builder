package main

// Switching the headset's Wi-Fi link on the way Quest actually allows it: the
// goggles have no "wireless debugging" screen, so the helper must be told over
// the USB cable once ("tcpip 5555"). After that the cable can come out, and
// only a headset restart takes the link away again.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// wifiSwitchWait is how long the helper needs to restart inside the goggles
// after the switch; tests set it to zero.
var wifiSwitchWait = 1200 * time.Millisecond

// wifiIPFromAddr reads the address from "ip -f inet addr show wlan0".
func wifiIPFromAddr(out string) string {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "inet" {
			continue
		}
		addr := strings.SplitN(fields[1], "/", 2)[0]
		if isPrivateIPv4(addr) {
			return addr
		}
	}
	return ""
}

// wifiIPFromRoute reads the address from "ip route": the line for wlan0 ends
// with "... src 192.168.1.50".
func wifiIPFromRoute(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "wlan0") {
			continue
		}
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "src" && isPrivateIPv4(fields[i+1]) {
				return fields[i+1]
			}
		}
	}
	return ""
}

// isPrivateIPv4 keeps loopback and nonsense out of the address that will be
// dialled later.
func isPrivateIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	nums := make([]int, 4)
	for i, p := range parts {
		n := 0
		if p == "" || len(p) > 3 {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
			n = n*10 + int(c-'0')
		}
		if n > 255 {
			return false
		}
		nums[i] = n
	}
	if nums[0] == 127 || nums[0] == 0 {
		return false
	}
	return true
}

// wifiSwitchOn tells the headset to listen for the helper over Wi-Fi, using the
// USB cable that has to be plugged in for this one step.
func wifiSwitchOn(adb string, run adbRunner) (string, error) {
	devsOut, err := run(adb, "devices")
	if err != nil && strings.TrimSpace(devsOut) == "" {
		return "", errors.New("the helper did not answer")
	}
	var usb adbDevice
	found := false
	for _, d := range parseAdbDevices(devsOut) {
		if d.State == "device" && !strings.Contains(d.Serial, ":") {
			usb, found = d, true
			break
		}
	}
	if !found {
		return "", errors.New("plug the USB cable in for this one step — the goggles need it to switch Wi-Fi on")
	}

	out, err := run(adb, "-s", usb.Serial, "tcpip", "5555")
	if err != nil || !strings.Contains(strings.ToLower(out), "tcp") {
		return "", fmt.Errorf("the goggles refused to switch Wi-Fi on: %s", plainAdbError(out))
	}

	// The helper restarts inside the goggles and comes back a moment later.
	if wifiSwitchWait > 0 {
		time.Sleep(wifiSwitchWait)
	}
	for i := 0; i < 5; i++ {
		if now, _ := run(adb, "devices"); len(parseAdbDevices(now)) > 0 {
			break
		}
		if wifiSwitchWait > 0 {
			time.Sleep(400 * time.Millisecond)
		}
	}

	ip := ""
	if o, e := run(adb, "-s", usb.Serial, "shell", "ip", "-f", "inet", "addr", "show", "wlan0"); e == nil {
		ip = wifiIPFromAddr(o)
	}
	if ip == "" {
		if o, e := run(adb, "-s", usb.Serial, "shell", "ip", "route"); e == nil {
			ip = wifiIPFromRoute(o)
		}
	}
	if ip == "" {
		if o, _ := run(adb, "-s", usb.Serial, "shell", "getprop", "dhcp.wlan0.ipaddress"); true {
			if isPrivateIPv4(strings.TrimSpace(o)) {
				ip = strings.TrimSpace(o)
			}
		}
	}
	if ip == "" {
		return "", errors.New("the goggles are not joined to Wi-Fi — connect them to your home Wi-Fi in the headset settings, then try again")
	}

	addr := ip + ":5555"
	if err := connectWifi(adb, run, addr); err != nil {
		return "", fmt.Errorf("Wi-Fi is on, but the connection failed: %s", plainAdbError(err.Error()))
	}
	return addr, nil
}
