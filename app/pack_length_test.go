package main

import "testing"

// The pack's own number is the only witness that a sound file was cut short.
func TestDeclaredSeconds(t *testing.T) {
	cases := []struct {
		name string
		ini  map[string]string
		want float64
	}{
		{"milliseconds, the usual unit", map[string]string{"song_length": "241998"}, 241.998},
		{"already seconds", map[string]string{"song_length": "242"}, 242},
		{"another name for it", map[string]string{"songlength": "185000"}, 185},
		{"nothing to read", map[string]string{"name": "Avatar"}, 0},
		{"nonsense", map[string]string{"song_length": "long"}, 0},
		{"zero means unknown", map[string]string{"song_length": "0"}, 0},
		{"empty", map[string]string{}, 0},
	}
	for _, c := range cases {
		if got := declaredSeconds(c.ini); got != c.want {
			t.Errorf("%s: got %.0f, want %.0f", c.name, got, c.want)
		}
	}
}

// A cut-short sound is refused; a whole one, and a chart that simply ends before
// its music, are left alone.
func TestShortAudio(t *testing.T) {
	cases := []struct {
		name            string
		audio, declared float64
		want            bool
	}{
		{"half the song", 121, 242, true},
		{"the whole song", 243, 242, false},
		{"a missing tail", 225, 242, false},
		{"the pack does not say", 121, 0, false},
		{"no sound at all", 0, 242, false},
	}
	for _, c := range cases {
		if got := shortAudio(c.audio, c.declared); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
