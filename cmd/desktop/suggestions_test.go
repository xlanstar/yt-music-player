package main

import (
	"errors"
	"slices"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/loader"

	"github.com/egoist/mygo/ui"
)

var jaySearches = []string{"周杰倫", "周杰倫精選", "周杰倫 太陽之子"}

// suggestedApp has 周杰 typed in the search field and jaySearches suggested
// under it, its search answered with nothing.
func suggestedApp(t *testing.T) (catalogtest.Source, *app, posts, *ui.Tester) {
	t.Helper()
	src, a, q := scriptedApp(t)
	tt := newTester(a)
	a.loader.Debounce = 0
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Type("周杰")
	search, suggestions := typedFor(t, tt, src, "周杰")
	answer(t, tt, q, search, reply{})
	wantSuggested(t, tt)
	answer(t, tt, q, suggestions, reply{Suggestions: jaySearches})
	wantSuggested(t, tt, jaySearches...)
	return src, a, q, tt
}

// wantSuggested wants the list to name want, as screen readers read it, or
// no list.
func wantSuggested(t *testing.T, tt *ui.Tester, want ...string) {
	t.Helper()
	var got []string
	for _, e := range tt.AccessAll() {
		if e.Role == ui.RoleOption {
			got = append(got, e.Name)
			if e.PosInSet != len(got) || e.SetSize != len(want) {
				t.Errorf("%q is %d of %d", e.Name, e.PosInSet, e.SetSize)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("suggested %q, want %q", got, want)
	}
	_, isListed := tt.AccessByRole(ui.RoleListBox, "Search suggestions")
	field, _ := tt.AccessByRole(ui.RoleComboBox, "Search")
	if isOpen := len(want) > 0; isListed != isOpen || field.Expanded != isOpen {
		t.Fatalf("list %t, field expanded %t, want %t", isListed, field.Expanded, isOpen)
	}
}

// wantPicked wants screen readers told of the option s, "" none.
func wantPicked(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	got := ""
	for _, e := range tt.AccessAll() {
		if e.Role == ui.RoleOption && e.Selected {
			got = e.Name
			if !e.Focused {
				t.Errorf("%q is picked, not told", e.Name)
			}
		}
	}
	if got != s {
		t.Fatalf("picked %q, want %q", got, s)
	}
}

func TestSuggestionPickedByKeys(t *testing.T) {
	src, a, q, tt := suggestedApp(t)
	wantPicked(t, tt, "")
	for _, step := range []struct {
		key  ui.Key
		want string
	}{
		{ui.KeyDown, jaySearches[0]},
		{ui.KeyUp, ""},
		{ui.KeyDown, jaySearches[0]},
		{ui.KeyDown, jaySearches[1]},
		{ui.KeyDown, jaySearches[2]},
		{ui.KeyDown, jaySearches[2]},
		{ui.KeyUp, jaySearches[1]},
	} {
		tt.Key(0, step.key)
		wantPicked(t, tt, step.want)
	}
	if a.search.query != "周杰" {
		t.Errorf("the arrows typed %q", a.search.query)
	}
	// Taken, it is searched for without the debounce.
	a.loader.Debounce = time.Hour
	tt.Key(0, ui.KeyEnter)
	wantPath(t, a, searchPath(jaySearches[1]))
	answer(t, tt, q, src.Next(t, tt.Frame, "search", jaySearches[1]), reply{Results: catalog.Results{Songs: remoteTracks}})
	if a.search.query != jaySearches[1] || !tt.HasText("Carrier Wave") {
		t.Errorf("query %q, texts %q", a.search.query, tt.Texts())
	}
	wantSuggested(t, tt)
	// The caret is after it, to type on.
	tt.Type("x")
	if a.search.query != jaySearches[1]+"x" {
		t.Errorf("typed on, %q", a.search.query)
	}
}

func TestSuggestionClicked(t *testing.T) {
	src, a, q, tt := suggestedApp(t)
	a.loader.Debounce = time.Hour
	click(t, tt, jaySearches[2])
	answer(t, tt, q, src.Next(t, tt.Frame, "search", jaySearches[2]), reply{})
	wantPath(t, a, searchPath(jaySearches[2]))
	wantSuggested(t, tt)
	if !tt.HasText("No results for “"+jaySearches[2]+"”") || a.search.query != jaySearches[2] {
		t.Errorf("query %q, texts %q", a.search.query, tt.Texts())
	}
}

// Enter with none picked closes the list on the text typed, searched for
// already; Esc closes it alone, then clears the field.
func TestSuggestionsClose(t *testing.T) {
	src, a, _, tt := suggestedApp(t)
	tt.Key(0, ui.KeyEnter)
	wantSuggested(t, tt)
	wantPath(t, a, searchPath("周杰"))
	src.None(t, tt.Frame, 20*time.Millisecond)

	// Nor does one still asked for come after Enter.
	tt.Type("倫")
	_, late := typedFor(t, tt, src, "周杰倫")
	tt.Key(0, ui.KeyEnter)
	if !canceled(late) {
		t.Error("Enter left the suggestions coming")
	}

	_, a, _, tt = suggestedApp(t)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEscape)
	wantSuggested(t, tt)
	if a.search.query != "周杰" || !tt.Focused("Search") {
		t.Errorf("Esc left query %q", a.search.query)
	}
	tt.Key(0, ui.KeyEscape)
	wantPath(t, a, pathHome)

	// Out of focus none show; another page drops them.
	_, a, _, tt = suggestedApp(t)
	a.router.Push(pathExplore)
	frames(tt, 2)
	wantSuggested(t, tt)
	if s := a.loader.Suggestions(); len(s) > 0 {
		t.Errorf("kept %q on another page", s)
	}
}

// Pressing a control that leaves the focus in the field closes the list, as
// Tab leaving it does; pressing the field does not.
func TestSuggestionsCloseOnPressOutside(t *testing.T) {
	_, _, _, tt := suggestedApp(t)
	click(t, tt, "Search")
	wantSuggested(t, tt, jaySearches...)
	enterCover(t, tt)
	wantSuggested(t, tt)

	_, _, _, tt = suggestedApp(t)
	tt.Key(0, ui.KeyTab)
	wantSuggested(t, tt)
	tt.Key(ui.Cmd, ui.KeyK)
	wantSuggested(t, tt)
}

// Typed on, the last suggestions show until the new ones come, none of
// them picked; late ones, and a failure's, never show.
func TestSuggestionsFollowTyping(t *testing.T) {
	src, a, q, tt := suggestedApp(t)
	tt.Key(0, ui.KeyDown)
	tt.Type("伦")
	wantPicked(t, tt, "")
	wantSuggested(t, tt, jaySearches...)
	_, late := typedFor(t, tt, src, "周杰伦")
	late.Reply <- reply{Suggestions: []string{"late"}}
	finish := heldPost(t, q)
	tt.Type("x")
	finish()
	wantSuggested(t, tt, jaySearches...)
	search, suggestions := typedFor(t, tt, src, "周杰伦x")
	answer(t, tt, q, suggestions, reply{Err: errors.New("rate limited")})
	wantSuggested(t, tt)
	answer(t, tt, q, search, reply{Results: catalog.Results{Songs: remoteTracks}})
	if !tt.HasText("Carrier Wave") || tt.HasText(ytmdFailed) {
		t.Errorf("texts %q", tt.Texts())
	}
	if a.loader.Debounce = loader.SearchDebounce; busy(a) {
		t.Error("still busy")
	}
}

// In a narrow window, the list is wider than the field, and inside.
func TestSuggestionsInNarrowWindow(t *testing.T) {
	_, _, _, tt := suggestedApp(t)
	const width = 640
	tt.SetSize(width, 600)
	frames(tt, 3)
	field, _ := tt.AccessByRole(ui.RoleComboBox, "Search")
	list, _ := tt.AccessByRole(ui.RoleListBox, "Search suggestions")
	b := list.Bounds
	if b.W < suggestionsMinWidth || b.X < 0 || b.X+b.W > width || b.Y < field.Bounds.Y+field.Bounds.H {
		t.Errorf("list at %+v, field at %+v", b, field.Bounds)
	}
}
