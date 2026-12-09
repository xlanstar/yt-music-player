package catalog

import "testing"

func TestLyricsLineAt(t *testing.T) {
	timed := Lyrics{IsTimed: true, Lines: []LyricLine{
		{Text: "♪", Start: 0, End: 4},
		{Text: "one", Start: 4, End: 6},
		{Text: "two", Start: 8, End: 10},
	}}
	for seconds, want := range map[float64]int{-1: -1, 0: 0, 3.99: 0, 4: 1, 7: 1, 8: 2, 300: 2} {
		if got := timed.LineAt(seconds); got != want {
			t.Errorf("LineAt(%v) = %d, want %d", seconds, got, want)
		}
	}
	untimed := Lyrics{Lines: []LyricLine{{Text: "one"}, {Text: "two"}}}
	if got := untimed.LineAt(5); got != -1 {
		t.Errorf("untimed LineAt = %d, want -1", got)
	}
	var none Lyrics
	if got := none.LineAt(5); got != -1 {
		t.Errorf("none's LineAt = %d, want -1", got)
	}
}

func TestAddLyrics(t *testing.T) {
	c := New(nil, nil, nil)
	if got := c.Lyrics("a"); len(got.Lines) != 0 {
		t.Fatalf("lyrics before any were added: %+v", got)
	}
	gen := c.Gen()
	c.AddLyrics("a", Lyrics{Lines: []LyricLine{{Text: "first"}}, Source: "Source: Here"})
	if c.Gen() != gen {
		t.Error("AddLyrics changed the gen")
	}
	c.AddLyrics("a", Lyrics{Lines: []LyricLine{{Text: "again"}}})
	if got := c.Lyrics("a"); len(got.Lines) != 1 || got.Lines[0].Text != "again" || got.Source != "" {
		t.Errorf("lyrics %+v, want the last added", got)
	}
	if got := c.Lyrics("b"); len(got.Lines) != 0 {
		t.Errorf("another song has %+v", got)
	}
	c.DropLyrics("a")
	if got := c.Lyrics("a"); len(got.Lines) != 0 {
		t.Errorf("dropped, lyrics %+v", got)
	}
}

// The placeholder's lyrics are timed in order, within their song.
func TestPlaceholderLyrics(t *testing.T) {
	cat := Placeholder()
	for id, lyrics := range placeholderLyrics() {
		song, ok := cat.Song(id)
		if !ok || !lyrics.IsTimed || len(lyrics.Lines) == 0 {
			t.Fatalf("%s: song known %v, lyrics %+v", id, ok, lyrics)
		}
		end := 0.0
		for i, line := range lyrics.Lines {
			if line.Text == "" || line.Start < end || line.End <= line.Start || line.End > float64(song.Seconds) {
				t.Errorf("%s: line %d %+v after %v, in %d s", id, i, line, end, song.Seconds)
			}
			end = line.End
		}
	}
}
