package tui

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"

	tea "charm.land/bubbletea/v2"
)

// singing shows the lyrics of the placeholder's first song, playing.
func singing(h *harness) {
	h.mirror.state.Playing = true
	h.press("L")
	h.loaded()
}

// singAt moves the song to seconds, as a State of the daemon's.
func (h *harness) singAt(seconds float64) {
	h.t.Helper()
	h.mirror.state.Position = seconds
	h.mirror.gen++
	h.send(postedMsg{})
}

// markedLine is the line with the cursor's mark, which the line sung has
// too.
func (h *harness) markedLine() string {
	h.t.Helper()
	marked := ""
	for line := range strings.Lines(h.screen()) {
		if text, ok := strings.CutPrefix(strings.TrimSpace(line), cursorMark); ok {
			marked = strings.TrimSpace(text)
		}
	}
	return marked
}

// showLyrics shows lyrics as the current song's.
func showLyrics(t *testing.T, lyrics catalog.Lyrics) *harness {
	t.Helper()
	h := newHarness(t, catalog.NewPlaceholderSource(0))
	h.press("L")
	h.loaded()
	h.m.cat.AddLyrics(h.mirror.state.Current, lyrics)
	h.send(postedMsg{})
	return h
}

func TestLyricsFollowTheSong(t *testing.T) {
	h := placeholderHarness(t)
	singing(h)
	h.golden("lyrics")
	for _, tc := range []struct {
		at   float64
		want string
	}{
		{0, "♪"},
		{44.1, "Of a midnight arcade"},
		{44.2, "Where nobody grows old"},
		{185, "Where nobody grows old"},
	} {
		h.singAt(tc.at)
		if got := h.markedLine(); got != tc.want {
			t.Errorf("at %g s marked %q, want %q", tc.at, got, tc.want)
		}
	}
	h.golden("lyrics-end")
	h.screenHas("Source: Placeholder")
	h.singAt(41)
	h.resize(24, 14)
	h.golden("lyrics-narrow")
}

// The lyrics tick as each line starts, in a terminal without focus too,
// and only while they show.
func TestLyricsTicks(t *testing.T) {
	h := placeholderHarness(t)
	singing(h)
	h.singAt(41.9)
	if wait, _ := h.m.untilTick(); wait > 200*time.Millisecond {
		t.Errorf("focused, ticks in %v, want at the next second", wait)
	}
	h.singAt(44.05)
	if wait, _ := h.m.untilTick(); wait > 200*time.Millisecond {
		t.Errorf("ticks in %v, want as the next line starts", wait)
	}
	h.send(tea.BlurMsg{})
	h.send(tickMsg{h.m.tickAt})
	h.singAt(45)
	if wait, ok := h.m.untilTick(); !ok || wait < 4*time.Second || wait > 5*time.Second {
		t.Errorf("blurred, ticks in %v, %t, want as the next line starts", wait, ok)
	}

	// A sooner tick takes over the one pending.
	h.send(tickMsg{h.m.tickAt})
	late := h.m.tickAt
	h.send(tea.FocusMsg{})
	if !h.m.tickAt.Before(late) {
		t.Errorf("focused again, still ticks at %v", h.m.tickAt)
	}
	due := h.m.tickAt
	if cmd := h.send(tickMsg{late}); cmd != nil || !h.m.tickAt.Equal(due) {
		t.Error("the tick taken over ticks on")
	}

	h.send(tea.BlurMsg{})
	h.singAt(185)
	if _, ok := h.m.untilTick(); ok {
		t.Error("blurred, ticks after the last line")
	}
	h.singAt(45)
	h.press("?")
	if _, ok := h.m.untilTick(); ok {
		t.Error("blurred, ticks under the help")
	}
	h.press("?", "tab")
	if _, ok := h.m.untilTick(); ok {
		t.Error("blurred, ticks for lyrics not shown")
	}
}

func TestLyricsCursor(t *testing.T) {
	h := placeholderHarness(t)
	singing(h)
	h.press("down", "down")
	if got := h.markedLine(); got != "♪" {
		t.Fatalf("down twice selected %q, want the line two after the one sung", got)
	}
	h.golden("lyrics-selected")

	// The next line sung leaves the cursor, until the user rests.
	h.singAt(45)
	if got := h.markedLine(); got != "♪" {
		t.Errorf("the next line moved the cursor to %q", got)
	}
	h.press("up", "up", "up", "enter")
	if got, want := h.ctl.take(), []string{"Seek 36.9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("enter sent %q, want %q", got, want)
	}
	// It shows there before the daemon answers.
	if got := h.markedLine(); got != "Stay till the city hums the sound" {
		t.Errorf("enter shows %q", got)
	}

	h.singAt(41)
	h.press("up")
	h.press("esc")
	if got := h.markedLine(); got != "Of a midnight arcade" {
		t.Errorf("esc went back to %q", got)
	}
	h.press("up")
	h.clock = h.clock.Add(lyricsResume)
	h.singAt(36)
	if got := h.markedLine(); got != "Of a midnight arcade" {
		t.Errorf("rested, the cursor is on %q", got)
	}

	// Paused, it stays; a narrower screen keeps its line.
	h.mirror.state.Playing = false
	h.press("down")
	h.clock = h.clock.Add(time.Hour)
	h.resize(40, 14)
	if got := h.markedLine(); got != "Where nobody grows old" {
		t.Errorf("paused, the cursor is on %q", got)
	}
	h.press("l")
	if len(h.daemon.calls) != 1 || !strings.HasPrefix(h.daemon.calls[0], "Like midnight-arcade") {
		t.Errorf("l asked %q, want the current song's like", h.daemon.calls)
	}
}

func TestLyricsMouse(t *testing.T) {
	h := placeholderHarness(t)
	singing(h)
	h.clickOn("Every game over")
	if got, want := h.ctl.take(), []string{"Seek 27.8"}; !reflect.DeepEqual(got, want) {
		t.Errorf("a click sent %q, want %q", got, want)
	}
	h.singAt(41)
	h.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if got := h.markedLine(); got != "Pixels in the rain, we were brave in the glow" {
		t.Errorf("the wheel selected %q", got)
	}
}

func TestLyricsWrap(t *testing.T) {
	const long = "君の声が聞こえる夜の街角で、ずっと待っていたんだ"
	h := showLyrics(t, catalog.Lyrics{IsTimed: true, Lines: []catalog.LyricLine{
		{Text: "one", End: 5},
		{Text: "", Start: 5, End: 10},
		{Text: long, Start: 10, End: 50},
		{Text: "two", Start: 50, End: 60},
	}})
	h.resize(30, 14)
	h.golden("lyrics-wrapped")
	// Over the line's second row and the verses' break.
	h.press("down", "up", "up", "enter", "end", "enter")
	if got, want := h.ctl.take(), []string{"Seek 0", "Seek 50"}; !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
	for w := range 12 {
		h.resize(w, 14)
	}
}

// Untimed lyrics scroll, with nothing sung, selected or played from.
func TestLyricsUntimed(t *testing.T) {
	lines := make([]catalog.LyricLine, 40)
	for i := range lines {
		lines[i].Text = "line " + string(rune('A'+i%26))
	}
	h := showLyrics(t, catalog.Lyrics{Lines: lines, Source: "Source: LyricFind"})
	h.golden("lyrics-untimed")
	h.press("down", "enter")
	h.clickOn("line C")
	if got := h.ctl.take(); len(got) > 0 {
		t.Errorf("sent %q", got)
	}
	if s := h.screen(); strings.Contains(s, "line A") || strings.Contains(s, cursorMark) {
		t.Errorf("down did not scroll a line:\n%s", s)
	}
	h.press("end")
	h.screenHas("Source: LyricFind")
	h.press("up")
	if s := h.screen(); strings.Contains(s, "Source:") {
		t.Errorf("up did not scroll back:\n%s", s)
	}
}

// Only the lyrics shown are fetched, and what came of it shows.
func TestLyricsFetch(t *testing.T) {
	src := catalogtest.New(t)
	h := newHarness(t, src)
	songs := h.mirror.queue
	answer := func(id string, r catalogtest.Reply) {
		t.Helper()
		select {
		case call := <-src.Calls:
			if call.Kind != "lyrics" || call.ID != id {
				t.Fatalf("asked for %s %s, want lyrics %s", call.Kind, call.ID, id)
			}
			call.Reply <- r
		case <-time.After(5 * time.Second):
			t.Fatalf("never asked for the lyrics of %s", id)
		}
		h.loaded()
	}
	if len(src.Calls) > 0 || h.m.loader.IsBusy() {
		t.Fatal("fetched before the lyrics show")
	}
	h.press("L")
	h.screenHas("Loading")
	answer(songs[0], catalogtest.Reply{Err: errors.New("no route")})
	h.screenHas("Couldn’t load the lyrics", "no route", "enter Retry")
	h.press("enter")
	answer(songs[0], catalogtest.Reply{Lyrics: catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "la la"}}}})
	h.screenHas("la la")

	h.mirror.state.Current = songs[1]
	h.send(postedMsg{})
	answer(songs[1], catalogtest.Reply{})
	h.screenHas("Lyrics aren't available for this song")

	h.mirror.setQueue(nil)
	h.send(postedMsg{})
	h.screenHas("Nothing playing")
	h.press("down", "enter", "L")
}
