package tui

import (
	"slices"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"

	tea "charm.land/bubbletea/v2"
)

var jaySearches = []string{
	"周杰倫", "周杰倫精選", "周杰伦", "周杰倫演唱會", "周杰倫合輯", "周杰倫 太陽之子",
}

var jaySongs = catalog.Results{Songs: []catalog.Song{
	{ID: "qing-tian", Title: "晴天", Artist: "周杰倫", Album: "葉惠美", Seconds: 269},
	{ID: "dao-xiang", Title: "稻香", Artist: "周杰倫", Album: "魔杰座", Seconds: 223},
}}

// suggestedHarness has 周杰 typed in the search's input, jaySongs found and
// jaySearches suggested.
func suggestedHarness(t *testing.T) (catalogtest.Source, *harness) {
	t.Helper()
	src := catalogtest.New(t)
	h := newHarness(t, src)
	h.press("/")
	h.send(tea.PasteMsg{Content: "周杰"})
	calls := src.Take(t, nil, "search 周杰", "suggestions 周杰")
	calls["search 周杰"].Reply <- catalogtest.Reply{Results: jaySongs}
	calls["suggestions 周杰"].Reply <- catalogtest.Reply{Suggestions: jaySearches}
	h.loaded()
	return src, h
}

// wantSuggested wants the suggestions listed to be want, none if empty,
// and the one picked.
func (h *harness) wantSuggested(picked string, want ...string) {
	h.t.Helper()
	if got := h.m.suggestions(); !slices.Equal(got, want) {
		h.t.Fatalf("suggested %q, want %q", got, want)
	}
	if got := h.m.suggested.picked; got != picked {
		h.t.Fatalf("picked %q, want %q", got, picked)
	}
	if picked != "" && !strings.Contains(h.selectedLine(), picked) {
		h.t.Fatalf("%q picked does not show:\n%s", picked, h.screen())
	}
}

func TestSuggestionsScreens(t *testing.T) {
	_, h := suggestedHarness(t)
	h.golden("suggestions")
	h.press("down", "down", "down")
	goldenText(t, "suggestions-picked", h.screens([2]int{80, 24}, [2]int{24, 14}, [2]int{12, 9}, [2]int{80, 7}))
}

func TestSuggestionPickedByKeys(t *testing.T) {
	src, h := suggestedHarness(t)
	h.wantSuggested("", jaySearches...)
	for _, step := range []struct{ key, want string }{
		{"down", "周杰倫"}, {"up", ""}, {"up", ""}, {"down", "周杰倫"}, {"down", "周杰倫精選"},
	} {
		h.press(step.key)
		h.wantSuggested(step.want, jaySearches...)
	}
	// Taken, it is searched for without the debounce, and the keys browse
	// what it finds.
	h.m.loader.Debounce = time.Hour
	h.press("enter")
	h.wantSuggested("")
	if h.m.query != "周杰倫精選" || h.m.isTyping {
		t.Errorf("query %q, typing %t", h.m.query, h.m.isTyping)
	}
	src.Next(t, nil, "search", "周杰倫精選").Reply <- catalogtest.Reply{Results: jaySongs}
	h.loaded()
	h.press("down", "enter")
	h.wantCalls("enter on a result", "Play dao-xiang 0")
	src.None(t, nil, 20*time.Millisecond)
}

func TestSuggestionClicked(t *testing.T) {
	src, h := suggestedHarness(t)
	h.m.loader.Debounce = time.Hour
	// The second click of a double click plays nothing under it.
	x, y := h.find("周杰倫 太陽之子")
	h.click(x, y)
	h.click(x, y)
	if h.m.query != "周杰倫 太陽之子" || h.m.isTyping {
		t.Errorf("query %q, typing %t", h.m.query, h.m.isTyping)
	}
	h.wantSuggested("")
	src.Next(t, nil, "search", "周杰倫 太陽之子")
	h.wantCalls("a click on a suggestion")
}

// Enter with none picked closes the list and ends typing, as without one;
// esc closes it alone first.
func TestSuggestionsClose(t *testing.T) {
	src, h := suggestedHarness(t)
	h.press("enter")
	h.wantSuggested("")
	if h.m.query != "周杰" || h.m.isTyping {
		t.Errorf("enter left query %q, typing %t", h.m.query, h.m.isTyping)
	}
	src.None(t, nil, 20*time.Millisecond)

	_, h = suggestedHarness(t)
	h.press("down", "esc")
	h.wantSuggested("")
	if h.m.query != "周杰" || !h.m.isTyping {
		t.Errorf("esc left query %q, typing %t", h.m.query, h.m.isTyping)
	}
	h.press("esc")
	if h.m.isTyping {
		t.Error("a second esc left it typing")
	}

	// Nor do the keys act on a list a short screen has no row for.
	_, h = suggestedHarness(t)
	h.resize(80, tabsRows+barRows+1)
	h.press("down")
	h.wantSuggested("")
	h.press("esc")
	if h.m.isTyping {
		t.Error("esc closed a list not shown")
	}

	// Another tab, clicked, shows none, and its rows their own cursor.
	_, h = suggestedHarness(t)
	h.press("down")
	h.clickOn("Queue")
	if s := h.m.suggestions(); len(s) > 0 || h.selectedLine() == "" {
		t.Errorf("the queue shows %q:\n%s", s, h.screen())
	}
}

// Typed on, the last suggestions show until the new ones come, none of
// them picked; a late answer never shows, nor does a failure.
func TestSuggestionsFollowTyping(t *testing.T) {
	src, h := suggestedHarness(t)
	h.press("down")
	h.typeText("倫")
	h.wantSuggested("", jaySearches...)
	late := src.Take(t, nil, "search 周杰倫", "suggestions 周杰倫")["suggestions 周杰倫"]
	h.typeText("x")
	late.Reply <- catalogtest.Reply{Suggestions: []string{"late"}}
	calls := src.Take(t, nil, "search 周杰倫x", "suggestions 周杰倫x")
	calls["search 周杰倫x"].Reply <- catalogtest.Reply{Results: jaySongs}
	calls["suggestions 周杰倫x"].Reply <- catalogtest.Reply{Err: catalog.ErrNotFound}
	h.loaded()
	h.wantSuggested("")
	h.screenHas("晴天")
	h.press("ctrl+u")
	src.None(t, nil, 20*time.Millisecond)
}
