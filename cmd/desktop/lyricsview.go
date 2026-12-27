package main

import (
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// Lyrics view's words are a lyricsViewRows-th of the window's height or a
// lyricsViewColumns-th of its width, whichever is smaller, from Feature to
// Display, and its lines at most lyricsMeasure words' sizes wide.
const (
	lyricsViewRows    = 24
	lyricsViewColumns = 40
	lyricsMeasure     = 24
)

// lyricsView shows the song playing's lyrics alone, scaled to the window:
// the line sung in its middle, as the collapse bar's height pads the
// viewport's bottom too. The bar shows as the scroll bar does, while the
// pointer is over the view, or while its button has the keyboard focus.
func (a *app) lyricsView(c *ui.Context) {
	w, h := c.Size()
	view := ui.Column(c).Grow(1).MinWidth(0).Padding(0, 0, th.Layout.Header)
	view.Children(func() {
		hide := 1 - boolToFloat(view.Hovered() || a.full.collapse.Focused(c))
		a.collapseBar(c, locales.CloseLyricsView()).AnimatePose(ui.Pose{Fade: hide}, liftMotion)
		a.lyricsViewport(c, &a.lyrics.view, "lyrics-view", lyricsViewLook(w, h))
	})
}

// lyricsViewLook is Lyrics view's in a window w by h.
func lyricsViewLook(w, h float32) lyricsLook {
	l, ty := &th.Layout, &th.Type
	size := min(max(min(w/lyricsViewColumns, h/lyricsViewRows), ty.Feature), ty.Display)
	height := max(0, h-2*l.Gutter-2*l.Header)
	look := lyricsLook{size: size, height: height, isNoteCentered: true}
	look.inset = max(look.space(6), (w-2*l.Gutter-lyricsMeasure*size)/2)
	return look
}

// lyricsViewButton enters Lyrics view, but while nothing plays; label
// names it, which the tooltip says plainly.
func (a *app) lyricsViewButton(c *ui.Context, key any, icon *ui.SVG, label string) {
	opts := iconOpts{isDisabled: a.currentID() == "", tip: locales.ShowLyricsView()}
	a.opensFull(iconButton(c, key, icon, label, btnChrome, opts), fullLyrics)
}
