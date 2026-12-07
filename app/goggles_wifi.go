package main

// Finding the headset on the local network and connecting to it without a
// cable. Android on the goggles listens for the same helper (adb) over Wi-Fi
// once wireless debugging is switched on in the headset settings; from then on
// songs travel the same way as over the cable.

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

// WifiHeadset is one way in found on the network: where to connect, and where
// to pair when the goggles ask for a code first.
type WifiHeadset struct {
	Kind string `json:"kind"` // "connect" or "pair"
	Addr string `json:"addr"` // 192.168.1.50:5555
	Name string `json:"name"` // the service name, as the goggles announce it
}

// normalizeHeadsetAddr turns what a person types into what the helper wants:
// "192.168.1.50" becomes "192.168.1.50:5555", and spaces or a pasted
// "adb://" prefix do no harm.
func normalizeHeadsetAddr(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "adb://")
	s = strings.TrimSuffix(s, "/")
	if s == "" {
		return "", errors.New("type the address shown on the goggles")
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host, port = s, strconv.Itoa(adbWifiPort)
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return "", errors.New("that address is missing the number before the colon")
	}
	n, err := strconv.Atoi(strings.TrimSpace(port))
	if err != nil || n <= 0 || n > 65535 {
		return "", errors.New("the part after the colon must be a port number")
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

// adbWifiPort is the port Android usually listens on for a plain "adb tcpip"
// setup; wireless debugging with a pairing code uses a different one, which is
// why the address is typed or found rather than guessed.
const adbWifiPort = 5555

// parseMdns reads the list the helper prints for services announced on the
// local network. Each useful line ends with an address and starts with the
// service type; anything else is ignored.
func parseMdns(out string) []WifiHeadset {
	var found []WifiHeadset
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of discovered") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		addr := fields[len(fields)-1]
		kind := ""
		switch {
		case strings.Contains(name, "_adb-tls-connect._tcp"):
			kind = "connect"
		case strings.Contains(name, "_adb-tls-pairing._tcp"):
			kind = "pair"
		default:
			continue
		}
		if _, _, err := net.SplitHostPort(addr); err != nil {
			continue
		}
		found = append(found, WifiHeadset{Kind: kind, Addr: addr, Name: name})
	}
	return found
}

// connectOK tells a real connection from the helper's complaints.
func connectOK(out string) bool {
	low := strings.ToLower(out)
	if strings.Contains(low, "failed to connect") || strings.Contains(low, "unable to connect") ||
		strings.Contains(low, "cannot connect") || strings.Contains(low, "connection refused") {
		return false
	}
	return strings.Contains(low, "connected to") || strings.Contains(low, "already connected")
}

// pairOK tells whether the code was accepted.
func pairOK(out string) bool {
	return strings.Contains(strings.ToLower(out), "successfully paired")
}

// headsetsOnWifi asks the network which goggles announce themselves. Wireless
// debugging on the headset publishes a connect address, and a pairing address
// while a code is on screen.
func headsetsOnWifi(adb string, run adbRunner) ([]WifiHeadset, error) {
	out, err := run(adb, "mdns", "services")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, errors.New("this PC's helper is too old to look for headsets on Wi-Fi — update it or type the address shown on the goggles")
	}
	list := parseMdns(out)
	// Anything already connected counts too, even when the helper cannot
	// announce services on this PC.
	if devs, derr := run(adb, "devices"); derr == nil {
		for _, d := range parseAdbDevices(devs) {
			if strings.Contains(d.Serial, ":") && d.State == "device" {
				dup := false
				for _, h := range list {
					if h.Addr == d.Serial {
						dup = true
					}
				}
				if !dup {
					list = append(list, WifiHeadset{Kind: "connect", Addr: d.Serial, Name: d.Model})
				}
			}
		}
	}
	return list, nil
}

// pickWifi picks the address worth offering first: a connect address, and
// among them the one whose name looks most like goggles.
func pickWifi(list []WifiHeadset) (WifiHeadset, bool) {
	for _, h := range list {
		if h.Kind == "connect" {
			return h, true
		}
	}
	return WifiHeadset{}, false
}

// pairWifi sends the code shown in the headset, which lets this PC in.
func pairWifi(adb string, run adbRunner, addr, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", errors.New("type the code shown on the goggles — it is six digits")
	}
	out, err := run(adb, "pair", addr, code)
	if err != nil || !pairOK(out) {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = "the goggles did not answer"
		}
		return out, errors.New(strings.SplitN(msg, "\n", 2)[0])
	}
	return out, nil
}

// connectWifi opens the connection the songs travel over.
func connectWifi(adb string, run adbRunner, addr string) error {
	out, err := run(adb, "connect", addr)
	if err != nil || !connectOK(out) {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = "no answer from that address"
		}
		return errors.New(strings.SplitN(msg, "\n", 2)[0])
	}
	return nil
}

// disconnectWifi lets the connection go, so the goggles stop showing the
// debugging notice.
func disconnectWifi(adb string, run adbRunner, addr string) {
	if addr == "" {
		return
	}
	run(adb, "disconnect", addr)
}

// wifiConnectAddr finds the address to connect to after pairing: the goggles
// replace their pairing announcement with a connect one.
func wifiConnectAddr(adb string, run adbRunner, pairedAddr string) (string, bool) {
	list, err := headsetsOnWifi(adb, run)
	if err != nil {
		return "", false
	}
	host, _, _ := net.SplitHostPort(pairedAddr)
	for _, h := range list {
		if h.Kind != "connect" {
			continue
		}
		if hHost, _, err := net.SplitHostPort(h.Addr); err == nil && host != "" && hHost == host {
			return h.Addr, true
		}
	}
	if h, ok := pickWifi(list); ok {
		return h.Addr, true
	}
	return "", false
}
