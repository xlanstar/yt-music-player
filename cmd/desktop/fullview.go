package main

import (
	"yt-music-player/internal/theme"

	"github.com/egoist/mygo/ui"
)

// fullView is what fills the window: the pages, with the sidebar, top bar
// and player bar around them, or a view of the song playing that hides
// them all.
type fullView uint8

const (
	fullPages fullView = iota
	fullCover
	fullLyrics
	fullViewCount
)

// fullViews is the view shown, and by view the one it was entered from,
// which leaving it shows again.
type fullViews struct {
	back  [fullViewCount]fullView
	shown fullView
	// hadFocus tells that the keyboard focus was in the view shown, as the
	// last build left it: leaving, it goes back to the opener of the view
	// entered from the one shown again.
	hadFocus bool
	// loc is the pages' location as the view shown was entered.
	loc string
	// openers are, by view, the control that enters it.
	openers [fullViewCount]ui.Handle
	// root is the view shown's, collapse its collapseBar's button.
	root, collapse ui.Handle
	// lyrics is Lyrics view's, centered apart from the Lyrics tab's.
	lyrics lyricsState
}

// enterFull shows view to over the pages where they are; isFocused tells
// that the control entering it had the keyboard focus, which goes on to
// to's collapse button.
func (a *app) enterFull(to fullView, isFocused bool) {
	if !a.full.isFull() {
		a.full.loc = a.router.Location()
	}
	a.full.enter(to, isFocused)
}

func (v *fullViews) enter(to fullView, isFocused bool) {
	if to == v.shown {
		return
	}
	// Entered already, to shows again rather than loop back to itself.
	for at := v.back[v.shown]; at != fullPages; at = v.back[at] {
		if at == to {
			v.show(to)
			return
		}
	}
	v.back[to], v.shown = v.shown, to
	if isFocused {
		v.collapse.Focus()
	}
}

// leave shows the view the one shown was entered from.
func (v *fullViews) leave() { v.show(v.back[v.shown]) }

// close shows the pages, from any view.
func (v *fullViews) close() { v.show(fullPages) }

func (v *fullViews) show(to fullView) {
	if v.shown == fullPages {
		return
	}
	entered := v.shown
	for v.back[entered] != to {
		entered = v.back[entered]
	}
	v.shown = to
	if v.hadFocus {
		v.openers[entered].Focus()
	}
}

// isFull reports whether a view of the song playing hides the pages.
func (v *fullViews) isFull() bool { return v.shown != fullPages }

// syncFull leaves the full views once nothing plays, as they show the
// song, or once the pages move, as by Back's keys, to show where.
func (a *app) syncFull() {
	if !a.full.isFull() {
		return
	}
	switch {
	case a.currentID() == "":
		// The openers are disabled: one asked to take the focus would wait
		// for the next song, and take it from wherever it went.
		a.full.hadFocus = false
		a.full.close()
	case a.router.Location() != a.full.loc:
		a.full.close()
	}
}

// fullScreen builds the full view shown over the window's base, tinted by
// the song's cover (fullTint).
func (a *app) fullScreen(c *ui.Context) {
	l := &th.Layout
	root := ui.Row(c).Fill().AlignItems(ui.Stretch).Padding(l.Gutter).Background(th.Color.Base).Bind(&a.full.root)
	a.fullTint(root)
	a.full.hadFocus = a.full.root.FocusWithin(c)
	// Escape leaves from the view's controls too, before their tooltips
	// take it; from nowhere, the window's shortcut does (shortcuts).
	root.OnShortcut(0, ui.KeyEscape, a.actions.leaveFull)
	root.Children(func() {
		switch a.full.shown {
		case fullCover:
			a.coverView(c)
		case fullLyrics:
			a.lyricsView(c)
		}
	})
}

// fullTint paints e with the cover's main color fading down into the
// base, as the panel's tint does: computed once per song (coverOf), eased
// as songs change, then still.
func (a *app) fullTint(e ui.Element) {
	pt := &a.paints
	pt.full = e.AnimateColor("full-tint", coverOf(a.currentSong().Art).from, ui.Smooth)
	if pt.fullFn == nil {
		pt.fullFn = func(p *ui.Painter, r ui.Rect) {
			fade := ui.LinearGradient{From: pt.full.Alpha(0.45), To: pt.full.Alpha(0), Angle: 180, End: 0.8, Oklab: true}
			p.FillGradient(r, fade, 0)
		}
	}
	e.Draw(pt.fullFn)
}

// collapseBar heads a full view with the button that leaves it, label
// saying what it leaves, in the window's top-left corner beside the
// window controls. The bar drags the window.
func (a *app) collapseBar(c *ui.Context, label string) {
	left := th.Space(4) + a.titleBarRoom(c, theme.Left, 0)
	bar := ui.Row(c).Height(th.Layout.Header).Shrink(0).Padding(0, th.Space(4), 0, left).AlignItems(ui.Center).
		DragWindow()
	bar.Children(func() {
		collapse := iconButton(c, "collapse", icChevronDown, label, btnChrome, iconOpts{keys: hints.escape})
		if collapse.Bind(&a.full.collapse).Clicked() {
			a.full.leave()
		}
	})
}
