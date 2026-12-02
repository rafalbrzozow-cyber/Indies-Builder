package main

import (
	"strings"
	"testing"
)

func TestReadVLQ(t *testing.T) {
	cases := []struct {
		in   []byte
		want int
		next int
		bad  bool
	}{
		{[]byte{0x00}, 0, 1, false},
		{[]byte{0x7F}, 127, 1, false},
		{[]byte{0x81, 0x00}, 128, 2, false},
		{[]byte{0xFF, 0xFF, 0x7F}, 2097151, 3, false},
		{[]byte{0x81}, 0, 0, true},
	}
	for _, c := range cases {
		got, next, err := readVLQ(c.in, 0)
		if c.bad {
			if err == nil {
				t.Fatalf("readVLQ(%v) powinno zglosic blad", c.in)
			}
			continue
		}
		if err != nil || got != c.want || next != c.next {
			t.Fatalf("readVLQ(%v) = %d, %d, %v; chcialem %d, %d", c.in, got, next, err, c.want, c.next)
		}
	}
}

func TestParseDta(t *testing.T) {
	data := []byte("(song\n   'name' \"Red Flag\"\n   'artist' \"Billy Talent\"\n)\n")
	name, artist := parseDta(data)
	if name != "Red Flag" || artist != "Billy Talent" {
		t.Fatalf("parseDta = %q, %q", name, artist)
	}
	if n, a := parseDta([]byte("cokolwiek")); n != "" || a != "" {
		t.Fatalf("parseDta bez danych = %q, %q", n, a)
	}
}

func TestChartSections(t *testing.T) {
	text := "[Song]\r\n{\r\n  Name = Red Flag\r\n}\r\n[ExpertSingle]\r\n{\r\n  0 = N 0 0\r\n  120 = N 1 0\r\n}\r\n"
	sec := chartSections(text)
	if len(sec["Song"]) != 1 || sec["Song"][0] != "Name = Red Flag" {
		t.Fatalf("sekcja Song = %v", sec["Song"])
	}
	if len(sec["ExpertSingle"]) != 2 {
		t.Fatalf("sekcja ExpertSingle = %v", sec["ExpertSingle"])
	}
}

func TestNumberAndFloat(t *testing.T) {
	key, val, ok := numberAfterEquals("  Name = Red Flag ")
	if !ok || key != "Name" || val != "Red Flag" {
		t.Fatalf("numberAfterEquals = %q, %q, %v", key, val, ok)
	}
	if _, _, ok := numberAfterEquals("bez znaku rownosci"); ok {
		t.Fatal("numberAfterEquals powinno zwrocic false")
	}
	if got := floatVal(`"120.5"`); got != 120.5 {
		t.Fatalf("floatVal = %v", got)
	}
	if got := floatVal("nie-liczba"); got != 0 {
		t.Fatalf("floatVal dla smieci = %v", got)
	}
}

func TestSafeFileName(t *testing.T) {
	if got := safeFileName(`A/B:C*?"<>|D`); got != "ABCD" {
		t.Fatalf("safeFileName = %q", got)
	}
	if got := safeFileName("   "); got != "utwor" {
		t.Fatalf("safeFileName pustej nazwy = %q", got)
	}
}

func TestTitleMatches(t *testing.T) {
	if !titleMatches("Red Flag", "Billy Talent - Red Flag") {
		t.Fatal("titleMatches powinno dopasowac tytul")
	}
	if titleMatches("", "cokolwiek") {
		t.Fatal("titleMatches pustego tytulu powinno byc falszywe")
	}
}

func TestOggFromMogg(t *testing.T) {
	if _, err := oggFromMogg([]byte("krotkie")); err == nil {
		t.Fatal("uszkodzony plik powinien dac blad")
	}

	plain := make([]byte, 20)
	offset := 12
	plain[4] = byte(offset)
	copy(plain[offset:], "OggS")
	got, err := oggFromMogg(plain)
	if err != nil || string(got[:4]) != "OggS" {
		t.Fatalf("oggFromMogg = %q, %v", got, err)
	}

	locked := make([]byte, 32)
	locked[0] = 13
	if _, err := oggFromMogg(locked); err == nil || !strings.Contains(err.Error(), "zabezpieczony") {
		t.Fatalf("paczka z zabezpieczonym dzwiekiem powinna dac czytelny blad, dostalem %v", err)
	}

	broken := make([]byte, 32)
	broken[0] = 5
	if _, err := oggFromMogg(broken); err == nil {
		t.Fatal("nieznany format powinien dac blad")
	}
}
