package main

import "testing"

func TestPlainTitleDropsColourMarkup(t *testing.T) {
	cases := map[string]string{
		"<color=#FF00A2>Drama</color>": "Drama",
		"<color=#ff00a2>Drama</color>": "Drama",
		"color=#FF00A2Dramacolor":      "Drama",
		"Drama":                        "Drama",
		"AC/DC - Thunderstruck":        "AC/DC - Thunderstruck",
		"<color=#00FF00>Intro</color> <color=#FF0000>Outro</color>": "Intro Outro",
	}
	for in, want := range cases {
		if got := plainTitle(in); got != want {
			t.Errorf("plainTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
