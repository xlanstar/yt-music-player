package ytmusic

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"yt-music-player/internal/catalog"
)

func TestLyricsTimed(t *testing.T) {
	lyrics, err := fixtureClient(t).Lyrics(t.Context(), timedLyricsID)
	if err != nil {
		t.Fatal(err)
	}
	if !lyrics.IsTimed || lyrics.Source != "Source: LyricFind" || len(lyrics.Lines) != fixtureLyricLines {
		t.Fatalf("lyrics: timed %v, source %q, %d lines", lyrics.IsTimed, lyrics.Source, len(lyrics.Lines))
	}
	want := []catalog.LyricLine{
		{Text: "♪", Start: 0, End: 8.53},
		{Text: "Now he's thinkin' 'bout me every night, oh", Start: 8.53, End: 12.17},
		{Text: "Is it that sweet? I guess so", Start: 12.27, End: 14.3},
	}
	if got := lyrics.Lines[:len(want)]; !reflect.DeepEqual(got, want) {
		t.Errorf("first lines %+v, want %+v", got, want)
	}
}

// Signed in, the timed lyrics are still fetched signed out: InnerTube
// refuses the Android app the web app's sign-in.
func TestLyricsSignedIn(t *testing.T) {
	c, _ := signedIn(t, nil)
	lyrics, err := c.Lyrics(t.Context(), timedLyricsID)
	if err != nil || !lyrics.IsTimed || len(lyrics.Lines) != fixtureLyricLines {
		t.Fatalf("Lyrics = timed %v, %d lines, %v", lyrics.IsTimed, len(lyrics.Lines), err)
	}
}

// Cues out of order leave the lines untimed: the line sung is found by
// searching their starts.
func TestLyricsOutOfOrder(t *testing.T) {
	var timed timedLyrics
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(json.Unmarshal([]byte(`{"timedLyricsData": [
		{"lyricLine": "Second", "cueRange": {"startTimeMilliseconds": "5000", "endTimeMilliseconds": "9000"}},
		{"lyricLine": "First", "cueRange": {"startTimeMilliseconds": "1000", "endTimeMilliseconds": "5000"}}
	]}`), &timed))
	lyrics := timed.lyrics()
	if lyrics.IsTimed || lyrics.Lines[0] != (catalog.LyricLine{Text: "Second"}) {
		t.Errorf("out of order: %+v", lyrics)
	}
}

// A music video's lyrics come in the timed model without cues.
func TestLyricsUntimed(t *testing.T) {
	lyrics, err := fixtureClient(t).Lyrics(t.Context(), staticLyricsID)
	if err != nil {
		t.Fatal(err)
	}
	if lyrics.IsTimed || lyrics.Source != "Source: Musixmatch" || len(lyrics.Lines) != fixtureLyricLines {
		t.Fatalf("lyrics: timed %v, source %q, %d lines", lyrics.IsTimed, lyrics.Source, len(lyrics.Lines))
	}
	if first := lyrics.Lines[0]; first != (catalog.LyricLine{Text: "We're no strangers to love"}) {
		t.Errorf("first line %+v", first)
	}
}

// A song whose Lyrics tab is disabled has none, without browsing for them.
func TestLyricsNone(t *testing.T) {
	lyrics, err := fixtureClient(t).Lyrics(t.Context(), noLyricsID)
	if err != nil || !reflect.DeepEqual(lyrics, catalog.Lyrics{}) {
		t.Errorf("Lyrics = %+v, %v; want none", lyrics, err)
	}
}

// A lyrics page that is gone reads as none; other failures, a request
// refused too, stay errors.
func TestLyricsPageGone(t *testing.T) {
	next, err := os.ReadFile(filepath.Join("testdata", "lyrics_next_timed.json"))
	if err != nil {
		t.Fatal(err)
	}
	for status, wantErr := range map[int]bool{
		http.StatusNotFound: false, http.StatusBadRequest: true, http.StatusInternalServerError: true,
	} {
		c := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
			if endpoint, _ := readRequest(t, r); endpoint == "next" {
				_, _ = w.Write(next)
				return
			}
			w.WriteHeader(status)
		})
		lyrics, err := c.Lyrics(t.Context(), timedLyricsID)
		// The loader records ErrNotFound as none.
		if (err != nil) != wantErr || errors.Is(err, catalog.ErrNotFound) || len(lyrics.Lines) != 0 {
			t.Errorf("%d: Lyrics = %+v, %v", status, lyrics, err)
		}
	}
}

// The web client's lyrics page, which the parser falls back to, is
// untimed text with the source below it.
func TestLyricsDescription(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", lyricsDescriptionFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	resp, err := decode(f)
	if err != nil {
		t.Fatal(err)
	}
	lyrics := lyricsPage(resp)
	if lyrics.IsTimed || lyrics.Source != "Source: Musixmatch" || len(lyrics.Lines) != fixtureLyricLines {
		t.Fatalf("lyrics: timed %v, source %q, %d lines", lyrics.IsTimed, lyrics.Source, len(lyrics.Lines))
	}
	if first, verse := lyrics.Lines[0].Text, lyrics.Lines[4].Text; first != "We're no strangers to love" || verse != "" {
		t.Errorf("first line %q, fifth %q; want a blank line between verses", first, verse)
	}
}
