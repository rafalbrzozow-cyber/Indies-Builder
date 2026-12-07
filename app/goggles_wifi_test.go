package main

// The cable-free way in: addresses typed by hand, the helper's network list,
// and picking the headset the owner chose over Wi-Fi.

import (
	"strings"
	"testing"
)

func TestNormalizeHeadsetAddr(t *testing.T) {
	good := map[string]string{
		"192.168.1.50":             "192.168.1.50:5555",
		"192.168.1.50:5555":        "192.168.1.50:5555",
		" 192.168.1.50:37001 ":     "192.168.1.50:37001",
		"adb://192.168.1.50:5555/": "192.168.1.50:5555",
		"quest.local":              "quest.local:5555",
	}
	for raw, want := range good {
		got, err := normalizeHeadsetAddr(raw)
		if err != nil || got != want {
			t.Errorf("normalize(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "   ", ":5555", "192.168.1.50:abc", "192.168.1.50:0", "192.168.1.50:70000"} {
		if _, err := normalizeHeadsetAddr(raw); err == nil {
			t.Errorf("normalize(%q) should have failed", raw)
		}
	}
}

func TestParseMdnsServices(t *testing.T) {
	out := "List of discovered mdns services\n" +
		"adb-4C2B0F1A-abcdef._adb-tls-connect._tcp.   192.168.1.50:37001\n" +
		"adb-4C2B0F1A-abcdef._adb-tls-pairing._tcp.   192.168.1.50:37003\n" +
		"printer._ipp._tcp.                           192.168.1.9:631\n" +
		"\n"
	got := parseMdns(out)
	if len(got) != 2 {
		t.Fatalf("want 2 services, got %+v", got)
	}
	if got[0].Kind != "connect" || got[0].Addr != "192.168.1.50:37001" {
		t.Errorf("connect entry wrong: %+v", got[0])
	}
	if got[1].Kind != "pair" || got[1].Addr != "192.168.1.50:37003" {
		t.Errorf("pair entry wrong: %+v", got[1])
	}
}

func TestConnectAndPairAnswers(t *testing.T) {
	if !connectOK("connected to 192.168.1.50:5555") {
		t.Error("a good connection was not recognised")
	}
	if !connectOK("already connected to 192.168.1.50:5555") {
		t.Error("an existing connection was not recognised")
	}
	for _, bad := range []string{"failed to connect to '192.168.1.50:5555': Connection refused", "unable to connect", "cannot connect to 1.2.3.4"} {
		if connectOK(bad) {
			t.Errorf("failure %q counted as a connection", bad)
		}
	}
	if !pairOK("Successfully paired to 192.168.1.50:37003 [guid=adb-4C2B0F1A]") {
		t.Error("a good pairing was not recognised")
	}
	if pairOK("Failed: Wrong password") {
		t.Error("a failed pairing counted as success")
	}
}

func TestPickDevicePreferWifi(t *testing.T) {
	devs := []adbDevice{
		{Serial: "2G0YC5ZH6R00TF", State: "device"},
		{Serial: "192.168.1.50:5555", State: "device"},
	}
	if d := pickDevicePrefer(devs, "192.168.1.50:5555"); d.Serial != "192.168.1.50:5555" {
		t.Fatalf("the chosen Wi-Fi headset was not picked: %+v", d)
	}
	if d := pickDevicePrefer(devs, ""); d.Serial != "2G0YC5ZH6R00TF" {
		t.Fatalf("without a choice the first allowed device should win: %+v", d)
	}
	if d := pickDevicePrefer(devs, "10.0.0.9:5555"); d.Serial != "2G0YC5ZH6R00TF" {
		t.Fatalf("an absent address must fall back: %+v", d)
	}
}

func TestReadGogglesOverWifi(t *testing.T) {
	devices := "List of devices attached\n" +
		"2G0YC5ZH6R00TF         device product:eureka model:Quest_3 device:eureka transport_id:1\n" +
		"192.168.1.50:5555      device product:eureka model:Quest_3 device:eureka transport_id:2\n"
	props := "[ro.product.model]: [Quest 3]\n[ro.product.manufacturer]: [Oculus]\n[ro.product.device]: [eureka]\n"
	run := fakeAdb(map[string]string{
		"devices -l":                         devices,
		"-s 192.168.1.50:5555 shell getprop": props,
		"-s 192.168.1.50:5555 shell ls -d " + smashFolder + " 2>/dev/null": smashFolder,
		"-s 192.168.1.50:5555 shell ls " + smashFolder:                     "a.indies\nb.indies\n",
	}, nil)
	s := readGogglesPrefer(func() string { return "adb" }, run, "192.168.1.50:5555")
	if s.Source != "wifi" || s.Serial != "192.168.1.50:5555" {
		t.Fatalf("the Wi-Fi headset was not used: %+v", s)
	}
	if !s.Ready || s.Songs != 2 {
		t.Fatalf("state should be ready with 2 songs: %+v", s)
	}
	if !strings.Contains(s.Detail, "via Wi-Fi") {
		t.Errorf("detail should say the link is Wi-Fi: %q", s.Detail)
	}

	// With nothing on the network the answer must say so, not pretend a cable
	// is missing.
	off := readGogglesPrefer(func() string { return "adb" }, fakeAdb(map[string]string{
		"devices -l": "List of devices attached\n\n",
	}, nil), "192.168.1.50:5555")
	if off.State != "off" || !strings.Contains(off.Detail, "192.168.1.50:5555") {
		t.Fatalf("an empty Wi-Fi answer is wrong: %+v", off)
	}
}

func TestPlainAdbErrorSaysSomethingUseful(t *testing.T) {
	cases := map[string]string{
		"failed to connect to '10.9.9.9:5555': Connection refused": "nothing answered at that address",
		"Failed: Wrong password":                                   "the code was not accepted",
		"error: device unauthorized":                               "accept the notice in the headset",
		"unable to connect to 1.2.3.4:5555":                        "the goggles did not answer",
	}
	for raw, want := range cases {
		if got := plainAdbError(raw); !strings.Contains(got, want) {
			t.Errorf("plainAdbError(%q) = %q, want it to mention %q", raw, got, want)
		}
	}
}
