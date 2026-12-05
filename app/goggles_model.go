package main

// Working out which goggles are plugged in. The headset answers a list of its
// own properties, and from them the window learns the maker, the model and the
// picture that belongs next to the connection status.

import (
	"strings"
)

// gogglesProps reads the headset's property list in one helper call. A line of
// the answer looks like:
//
//	[ro.product.device]: [eureka]
func gogglesProps(adb, serial string, run adbRunner) map[string]string {
	out, _ := run(adb, "-s", serial, "shell", "getprop")
	return parseGetprop(out)
}

// parseGetprop turns that answer into a table of names and values.
func parseGetprop(out string) map[string]string {
	props := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") {
			continue
		}
		cut := strings.Index(line, "]: [")
		if cut < 0 {
			continue
		}
		key := line[1:cut]
		value := strings.TrimSuffix(line[cut+4:], "]")
		props[key] = strings.TrimSpace(value)
	}
	return props
}

// gogglesName joins the maker and the model the way a shop would write them:
// "Meta" + "Quest 3" = "Meta Quest 3".
func gogglesName(maker, model string) string {
	maker = strings.TrimSpace(maker)
	model = strings.TrimSpace(model)
	switch strings.ToLower(maker) {
	case "oculus", "meta", "meta platforms", "meta platforms, inc.", "facebook":
		maker = "Meta"
	}
	if maker == "" {
		return nameOr(model, "Headset")
	}
	if model == "" {
		return maker
	}
	if strings.Contains(strings.ToLower(model), strings.ToLower(maker)) {
		return model
	}
	return maker + " " + model
}

// gogglesArtKey picks the picture that matches the headset. The model name is
// the surest sign; the internal code name is the fallback, because the
// property list is not always filled in.
func gogglesArtKey(model, device, maker string) string {
	text := strings.ToLower(model + " " + maker)
	switch {
	case strings.Contains(text, "quest 3s"), strings.Contains(text, "quest3s"):
		return "quest3s"
	case strings.Contains(text, "quest 3"), strings.Contains(text, "quest3"):
		return "quest3"
	case strings.Contains(text, "quest 2"), strings.Contains(text, "quest2"):
		return "quest2"
	case strings.Contains(text, "quest pro"), strings.Contains(text, "questpro"):
		return "questpro"
	case strings.Contains(text, "pico"):
		return "pico4"
	}
	switch strings.ToLower(strings.TrimSpace(device)) {
	case "panther":
		return "quest3s"
	case "eureka":
		return "quest3"
	case "hollywood":
		return "quest2"
	case "seacliff":
		return "questpro"
	}
	return ""
}
