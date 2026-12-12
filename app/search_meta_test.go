package main

// The search rows carry the song's genre and the charter's name so the list can
// be filtered and sorted the way the sites themselves offer. Both sites send
// them under different names, and RhythmVerse nests the charter in an object.

import "testing"

func TestParseRhythmVerseKeepsGenreAndCharter(t *testing.T) {
	body := []byte(`{"status":"success","data":{"records":{"total_filtered":1},"songs":[
	  {"data":{"artist":"Avatar","title":"Hail the Apocalypse","album":"Hail","genre":"Metal",
	           "year":"2014","song_length":"250"},
	   "file":{"file_id":"abc","file_name":"a.zip","download_url":"https://example.test/a.zip",
	           "author":{"id":7,"name":"Charter X"},"gameformat":"rb3","size":"123"}}]}}`)
	hits, total, err := parseRhythmVerse(body)
	if err != nil || total != 1 || len(hits) != 1 {
		t.Fatalf("parse: hits=%d total=%d err=%v", len(hits), total, err)
	}
	h := hits[0]
	if h.Genre != "Metal" {
		t.Errorf("genre = %q, want Metal", h.Genre)
	}
	if h.Author != "Charter X" {
		t.Errorf("author = %q, want Charter X", h.Author)
	}
	if h.Year != 2014 || h.Length != 250 {
		t.Errorf("year/length = %d/%d, want 2014/250", h.Year, h.Length)
	}
}

func TestParseEncoreKeepsGenreAndCharter(t *testing.T) {
	body := []byte(`{"found":1,"data":[
	  {"md5":"abc","artist":"Avatar","name":"Hail the Apocalypse","album":"Hail","genre":"Metal",
	   "charter":"Charter Y","year":"2014","song_length":"250000","hasVideoBackground":false}]}`)
	hits, found, err := parseEncore(body)
	if err != nil || found != 1 || len(hits) != 1 {
		t.Fatalf("parse: hits=%d found=%d err=%v", len(hits), found, err)
	}
	h := hits[0]
	if h.Genre != "Metal" {
		t.Errorf("genre = %q, want Metal", h.Genre)
	}
	if h.Author != "Charter Y" {
		t.Errorf("author = %q, want Charter Y", h.Author)
	}
	if h.Year != 2014 || h.Length != 250 {
		t.Errorf("year/length = %d/%d, want 2014/250", h.Year, h.Length)
	}
}
