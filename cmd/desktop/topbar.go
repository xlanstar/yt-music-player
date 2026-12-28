package main

import (
	"math"
	"yt-music-player/internal/theme"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

func (a *app) topBar(c *ui.Context, width, panelShown float32) {
	// The window controls sit over the top bar's corners unless the
	// sidebar or the panel (as it slides in) covers them.
	layout := &th.Layout
	var left, right float32
	if layout.SidebarSide != theme.Left {
		left = a.titleBarRoom(c, theme.Left, panelShown*boolToFloat(layout.PanelSide == theme.Left))
	}
	if layout.SidebarSide != theme.Right {
		right = a.titleBarRoom(c, theme.Right, panelShown*boolToFloat(layout.PanelSide == theme.Right))
	}
	bar := ui.Row(c).Height(layout.Header).Shrink(0).Padding(0, th.Space(5)+right, 0, th.Space(5)+left).
		Gap(th.Space(2)).AlignItems(ui.Center).DragWindow()
	bar.Children(func() {
		ui.Row(c).Gap(th.Space(2)).AlignItems(ui.Center).FocusGroup(ui.Horizontal).Children(func() {
			history := iconOpts{bg: th.Color.Shadow.Alpha(0.25), isDisabled: !a.router.CanGoBack(), keys: hints.back}
			if iconButton(c, "back", icChevronLeft, locales.NavBack(), btnBar, history).Clicked() {
				a.router.Back()
			}
			history.isDisabled, history.keys = !a.router.CanGoForward(), hints.forward
			if iconButton(c, "forward", icChevronRight, locales.NavForward(), btnBar, history).Clicked() {
				a.router.Forward()
			}
		})
		ui.Box(c).Width(th.Space(2))
		a.searchBox(c, width > 560)
		ui.Spacer(c)
		if iconButton(c, "appearance", icPalette, locales.Appearance(), btnChrome, iconOpts{keys: hints.appearance}).Clicked() {
			a.openLook()
		}
		a.accountButton(c)
	})
}

func (a *app) searchBox(c *ui.Context, roomy bool) {
	box := ui.Row(c).Height(40).Width(440).Shrink(1).MinWidth(110).Padding(0, th.Space(1.5), 0, th.Space(4)).
		Gap(th.Space(2.5)).Radius(th.Radius.Pill).AlignItems(ui.Center).Cursor(ui.CursorText)
	focused := a.search.field.Focused(c)
	var suggestions []string
	if focused {
		suggestions = a.loader.Suggestions()
	} else {
		a.suggest("")
	}
	switch {
	case focused:
		// The input draws no focus ring, so the box does; the padding
		// shrinks by the wider border.
		box.Background(th.Color.Hover).Border(2, th.Color.Focus).Padding(0, th.Space(1.5)-1, 0, th.Space(4)-1)
	case box.Hovered():
		box.Background(th.Color.Hover).Border(1, th.Color.Line)
	default:
		box.Background(th.Color.Field).Border(1, th.Color.Line)
	}
	placeholder := locales.NavSearch()
	if roomy {
		placeholder = locales.SearchPlaceholder()
	}
	box.Children(func() {
		ui.Icon(c, icSearch).Size(16, 16).TextColor(th.Color.Muted)
		input := ui.TextInputBase(c.Key("search"), &a.search.query).Grow(1).FontSize(th.Type.Title).
			Placeholder(placeholder).Label(locales.NavSearch()).Description(hints.search).FocusRing(false).Bind(&a.search.field).
			OnChange(a.actions.search).
			Role(ui.RoleComboBox).AutoComplete(ui.AutoCompleteList)
		if a.search.isTaken {
			input.SetTextSelection(math.MaxInt, math.MaxInt)
			a.search.isTaken = false
		}
		if input.Shortcut(0, ui.KeyEscape) {
			if len(suggestions) > 0 {
				a.suggest("")
				suggestions = nil
			} else {
				a.search.query = ""
				a.leaveSearch()
			}
		}
		if input.Submitted() {
			a.submitSearch(suggestions)
			suggestions = nil
		}
		input.Expanded(len(suggestions) > 0)
		if len(suggestions) > 0 {
			a.suggestionList(c, box, input, suggestions)
		}
		if a.search.query != "" {
			if iconButton(c, "clear", icClose, locales.ClearSearch(), btnSmall, iconOpts{}).Clicked() {
				a.search.query = ""
				a.leaveSearch()
				a.search.field.Focus(c)
			}
			return
		}
		if !roomy {
			return
		}
		ui.Text(c, hints.search).FontSize(th.Type.Caption).FontWeight(600).TextColor(th.Color.Faint).
			Padding(th.Space(0.75), th.Space(1.75)).MarginRight(th.Space(1.5)).
			Radius(th.Radius.Thumb).Border(1, th.Color.Line)
	})
}
