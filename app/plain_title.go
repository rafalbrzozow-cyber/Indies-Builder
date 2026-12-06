package main

import (
	"regexp"
	"strings"
)

// Some packs colour their song title the way the old console did:
// "<color=#FF00A2>Drama</color>". The game only understands plain words, and a
// name like that reaches the output file as "color=#FF00A2Dramacolor" once the
// angle brackets are dropped. These two shapes strip the colour and keep the
// title.
var colourTag = regexp.MustCompile(`(?i)<\s*/?\s*color(\s*=\s*#[0-9a-f]{3,8})?\s*>`)

// plainTitle returns the title without colour markup. A name that never had
// markup comes back untouched.
func plainTitle(s string) string {
	if s == "" {
		return s
	}
	if stripped := colourTag.ReplaceAllString(s, ""); stripped != s {
		return strings.TrimSpace(stripped)
	}
	out, cut := cutColourMarkers(s)
	if !cut {
		return s
	}
	return strings.TrimSpace(out)
}

// cutColourMarkers removes the wreckage a name keeps when its angle brackets
// were dropped earlier: "color=#FF00A2" in front, a bare "color" behind.
func cutColourMarkers(s string) (string, bool) {
	cut := false
	for {
		lower := strings.ToLower(s)
		i := strings.Index(lower, "color=")
		if i < 0 || i+6 >= len(s) || s[i+6] != '#' {
			break
		}
		// six hex digits make a colour; anything shorter is text
		j := i + 7
		for j < len(s) && j-(i+7) < 8 && isHex(s[j]) {
			j++
		}
		n := j - (i + 7)
		switch {
		case n >= 6:
			j = i + 7 + 6
		case n >= 3:
			j = i + 7 + 3
		default:
			return s, cut
		}
		s = s[:i] + s[j:]
		cut = true
	}
	// the closing tag leaves a bare "color" glued to the title
	if cut {
		for strings.HasSuffix(strings.ToLower(s), "color") && len(s) > 5 && s[len(s)-6] != ' ' {
			s = s[:len(s)-5]
		}
	}
	return s, cut
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
