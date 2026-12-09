package main

import (
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// Cover view's lines are spaced by their font size, so their heights, and
// the cover's room above them, are known before layout (coverSide).
const coverLineHeight = 1.3

// coverView shows the song playing: its cover as large as the window
// allows, the player bar's controls under it, and the panel on the right
// whatever the layout's side, while the window has room for it.
func (a *app) coverView(c *ui.Context) {
	w, h := c.Size()
	hasPanel := coverHasPanel(w)
	ui.Column(c).Grow(1).MinWidth(0).Children(func() {
		a.collapseBar(c, locales.CloseCoverView())
		a.coverStage(c, coverSide(w, h, hasPanel))
	})
	if hasPanel {
		a.nowPlaying(c, 0)
	}
}

// coverHasPanel reports whether a window w wide fits the panel beside
// Cover view's column, whose controls need the panel's width.
func coverHasPanel(w float32) bool { return coverWidth(w, true) >= th.Layout.Panel }

// coverWidth is the room across Cover view's column in a window w wide.
func coverWidth(w float32, hasPanel bool) float32 {
	l := &th.Layout
	width := w - 2*l.Gutter - 2*coverPad()
	if hasPanel {
		width -= l.Panel + l.Gutter
	}
	return width
}

func coverPad() float32 { return th.Space(10) }

// coverGap is between the cover and its controls.
func coverGap() float32 { return th.Space(8) }

// coverSide is the cover's side in a window w by h: as wide as its column,
// and as tall as the window leaves above its controls.
func coverSide(w, h float32, hasPanel bool) float32 {
	l := &th.Layout
	height := h - 2*l.Gutter - l.Header - coverPad() - coverGap() - coverControlsHeight()
	return max(0, min(coverWidth(w, hasPanel), height))
}

// coverControlsHeight is the height of what coverStage shows under the
// cover.
func coverControlsHeight() float32 {
	song := max(btnChrome.box, (th.Type.Section+th.Type.Lead)*coverLineHeight+th.Space(1.25))
	return song + seekHeight + btnPlay.box + btnChrome.box + 3*th.Space(3)
}

// coverStage shows the cover side wide over the song's title, seek bar,
// transport and volume. Clicking the cover leaves the view, as the
// collapse button does, which is what the keys and screen readers reach.
func (a *app) coverStage(c *ui.Context, side float32) {
	s := a.currentSong()
	stage := ui.Column(c).Grow(1).MinHeight(0).Justify(ui.Center).AlignItems(ui.Center).
		Padding(0, coverPad(), coverPad()).Gap(coverGap())
	stage.Children(func() {
		art := ui.ButtonBase(c.Key("cover")).Radius(th.Radius.Large).Cursor(ui.CursorPointer).KeepFocus().
			TabStop(false).AccessHidden(true)
		art.Children(func() { heroArt(c, s.Art, side) })
		if art.Clicked() {
			a.full.leave()
		}
		controls := ui.Column(c).Width(max(side, th.Layout.Panel)).Gap(th.Space(3))
		controls.Children(func() {
			ui.Row(c).Gap(th.Space(2)).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(1.25)).Children(func() {
					heading(c, s.Title, th.Type.Section, 1).LineHeight(coverLineHeight).SingleLine()
					ui.Text(c, s.Artist).FontSize(th.Type.Lead).LineHeight(coverLineHeight).TextColor(th.Color.Muted).
						SingleLine()
				})
				a.likeButton(c, s.ID, btnChrome)
			})
			a.seekRow(c, s)
			ui.Row(c).Justify(ui.Center).Children(func() { a.transport(c) })
			ui.Row(c).Gap(th.Space(1)).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				a.muteButton(c)
				a.volumeSlider(c)
			})
		})
	})
}
