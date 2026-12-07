package main

// Switching the Wi-Fi link on over the cable: the one step Quest really offers.

import (
	"strings"
	"testing"
	"time"
)

func TestWifiIPFromAddr(t *testing.T) {
	out := "1: lo: <LOOPBACK,UP> mtu 65536\n    inet 127.0.0.1/8 scope host lo\n" +
		"2: wlan0: <BROADCAST,MULTICAST,UP> mtu 1500\n    inet 192.168.50.7/24 brd 192.168.50.255 scope global wlan0\n"
	if got := wifiIPFromAddr(out); got != "192.168.50.7" {
		t.Fatalf("got %q", got)
	}
	if got := wifiIPFromAddr("1: lo: inet 127.0.0.1/8"); got != "" {
		t.Fatalf("loopback must not count: %q", got)
	}
}

func TestWifiIPFromRoute(t *testing.T) {
	out := "192.168.50.0/24 dev wlan0 proto kernel scope link src 192.168.50.7\n" +
		"default via 192.168.50.1 dev wlan0\n"
	if got := wifiIPFromRoute(out); got != "192.168.50.7" {
		t.Fatalf("got %q", got)
	}
	if got := wifiIPFromRoute("10.0.0.0/8 dev rmnet_data0 src 10.1.2.3"); got != "" {
		t.Fatalf("a mobile link must not count: %q", got)
	}
}

func TestIsPrivateIPv4(t *testing.T) {
	good := []string{"192.168.50.7", "10.1.2.3", "172.16.0.9"}
	bad := []string{"", "127.0.0.1", "0.0.0.0", "192.168.50", "192.168.50.7.9", "a.b.c.d", "999.1.1.1"}
	for _, s := range good {
		if !isPrivateIPv4(s) {
			t.Errorf("%q should pass", s)
		}
	}
	for _, s := range bad {
		if isPrivateIPv4(s) {
			t.Errorf("%q should fail", s)
		}
	}
}

func TestWifiSwitchOnOverCable(t *testing.T) {
	old := wifiSwitchWait
	wifiSwitchWait = 0
	defer func() { wifiSwitchWait = old }()

	devices := "List of devices attached\nSTUBUSB01     device product:eureka model:Quest_3 device:eureka transport_id:1\n"
	run := fakeAdb(map[string]string{
		"devices":                 devices,
		"-s STUBUSB01 tcpip 5555": "restarting in TCP mode port: 5555\n",
		"-s STUBUSB01 shell ip -f inet addr show wlan0": "2: wlan0: <UP>\n    inet 192.168.50.7/24 brd 192.168.50.255 scope global wlan0\n",
		"connect 192.168.50.7:5555":                     "connected to 192.168.50.7:5555\n",
	}, nil)
	addr, err := wifiSwitchOn("adb", run)
	if err != nil {
		t.Fatal(err)
	}
	if addr != "192.168.50.7:5555" {
		t.Fatalf("got %q", addr)
	}
}

func TestWifiSwitchOnNeedsCable(t *testing.T) {
	old := wifiSwitchWait
	wifiSwitchWait = 0
	defer func() { wifiSwitchWait = old }()
	_, err := wifiSwitchOn("adb", fakeAdb(map[string]string{
		"devices": "List of devices attached\n192.168.50.7:5555 device model:Quest_3\n",
	}, nil))
	if err == nil || !strings.Contains(err.Error(), "cable") {
		t.Fatalf("wanted a cable message, got %v", err)
	}
}

func TestWifiSwitchOnNoNetwork(t *testing.T) {
	old := wifiSwitchWait
	wifiSwitchWait = 0
	defer func() { wifiSwitchWait = old }()
	_, err := wifiSwitchOn("adb", fakeAdb(map[string]string{
		"devices":                 "List of devices attached\nSTUBUSB01 device model:Quest_3\n",
		"-s STUBUSB01 tcpip 5555": "restarting in TCP mode port: 5555\n",
		"-s STUBUSB01 shell ip -f inet addr show wlan0":   "",
		"-s STUBUSB01 shell ip route":                     "default via 192.168.50.1 dev wlan0\n",
		"-s STUBUSB01 shell getprop dhcp.wlan0.ipaddress": "",
	}, nil))
	if err == nil || !strings.Contains(err.Error(), "Wi-Fi") {
		t.Fatalf("wanted a Wi-Fi message, got %v", err)
	}
}

func TestWifiSwitchWaitIsUsed(t *testing.T) {
	old := wifiSwitchWait
	wifiSwitchWait = time.Millisecond
	defer func() { wifiSwitchWait = old }()
	if _, err := wifiSwitchOn("adb", fakeAdb(map[string]string{
		"devices":                 "List of devices attached\nSTUBUSB01 device model:Quest_3\n",
		"-s STUBUSB01 tcpip 5555": "restarting in TCP mode port: 5555\n",
	}, nil)); err == nil {
		t.Fatal("expected an error when no address is found")
	}
}
