package main

import (
	"slices"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// suggestionsMinWidth is the list's least, wider than a narrow window's
// search field.
const suggestionsMinWidth = 240

// suggest has the searches that complete text suggested; "" closes the list.
func (a *app) suggest(text string) {
	a.search.picked = ""
	a.loader.Suggest(text)
}

// suggestionList shows suggestions under box, the search field around
// input, which keeps the focus and takes the list's keys.
func (a *app) suggestionList(c *ui.Context, box, input ui.Element, suggestions []string) {
	at, last := slices.Index(suggestions, a.search.picked), len(suggestions)-1
	switch {
	case input.Shortcut(0, ui.KeyDown):
		at = min(at+1, last)
	case input.Shortcut(0, ui.KeyUp):
		at = max(at-1, -1)
	}
	a.search.picked = ""
	if at >= 0 {
		a.search.picked = suggestions[at]
	}
	col := &th.Color
	ui.Overlay(c, func() {
		list := ui.Column(c.Key("suggestions")).AttachTo(box, ui.AnchorBottomStart, ui.AnchorTopStart).
			Width(max(box.Bounds().W, suggestionsMinWidth)).Margin(th.Space(1.5), 0, 0).Padding(th.Space(1.5)).
			Radius(th.Radius.Card).Background(col.Raised).Border(1, col.Line).Shadow(0, 8, 24, 0, col.Shadow.Alpha(0.4)).
			KeepFocus().Role(ui.RoleListBox).Label(locales.SearchSuggestions()).
			Children(func() {
				for i, s := range suggestions {
					row := ui.Row(c.Key(s)).Gap(th.Space(2.5)).Padding(th.Space(2), th.Space(2.5)).Radius(th.Radius.Control).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).KeepFocus().
						Role(ui.RoleOption).Label(s).Checked(i == at).PositionInSet(i+1, len(suggestions))
					switch {
					case i == at:
						row.Background(col.Pressed)
						input.ActiveDescendant(row)
					case row.Hovered():
						row.Background(col.Hover)
					}
					row.Children(func() {
						ui.Icon(c, icSearch).Size(14, 14).TextColor(col.Muted)
						ui.Text(c, s).FontSize(th.Type.Label).SingleLine()
					})
					if row.Clicked() {
						a.takeSuggestion(s)
					}
				}
			})
		// Most controls leave the focus in the field.
		if list.PressedOutside() {
			a.suggest("")
		}
	})
}

// submitSearch takes the suggestion picked, if any: else the text typed is
// searched for already, and no list may still come over its results.
func (a *app) submitSearch(suggestions []string) {
	if slices.Contains(suggestions, a.search.picked) {
		a.takeSuggestion(a.search.picked)
		return
	}
	a.suggest("")
}

// takeSuggestion puts s in the search field and searches for it at once.
func (a *app) takeSuggestion(s string) {
	a.search.query, a.search.isTaken = s, true
	a.searchFor(s)
	a.loader.SearchNow(s)
	a.suggest("")
}
