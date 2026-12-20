package main

import (
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/theme"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// nowPlaying's offset is a margin before it.
func (a *app) nowPlaying(c *ui.Context, offset float32) {
	cv := coverOf(a.currentSong().Art)
	panel := ui.Column(c).Width(th.Layout.Panel).Shrink(0).Radius(th.Layout.PanelRadius).Clip().
		Background(th.Color.Panel)
	if offset != 0 {
		panel.MarginLeft(offset)
	}
	a.paints.panel.draw(panel, "tint", cv.to)
	panel.Children(func() {
		left, right := th.Space(4), th.Space(3.5)
		if side := a.panelSide(); side == theme.Left {
			left += a.titleBarRoom(c, side, 0)
		} else {
			right += a.titleBarRoom(c, side, 0)
		}
		header := ui.Row(c).Height(th.Layout.Header).Shrink(0).Padding(0, right, 0, left).Gap(th.Space(2)).
			AlignItems(ui.Center).DragWindow()
		header.Children(func() {
			a.panelTabs(c)
			ui.Spacer(c)
			// A full view keeps its panel.
			if a.full.isFull() {
				return
			}
			if iconButton(c, "close-panel", icPanel, locales.HidePanel(), btnCompact, iconOpts{}).Clicked() {
				a.panel.isShown = false
			}
		})
		if a.panel.tab == tabLyrics {
			a.lyricsTab(c)
		} else {
			ui.Scroll(c.Key(tabQueue)).Grow(1).Children(func() { a.queueView(c) })
		}
	})
}

func (a *app) panelTabs(c *ui.Context) {
	tabs := ui.SegmentedBase(c.Key("panel-tabs"), &a.panel.tab, 2)
	tabs.Track.Padding(th.Space(0.75)).Radius(th.Radius.Pill).Background(th.Color.Shadow.Alpha(0.3)).Label(locales.Panel())
	tabs.Track.Children(func() {
		for i, name := range [...]string{locales.UpNext(), locales.Lyrics()} {
			seg := tabs.Segment(i).Height(30).Padding(0, th.Space(3.5)).Radius(th.Radius.Pill).Center().
				Cursor(ui.CursorPointer).KeepFocus()
			switch {
			case i == a.panel.tab:
				seg.Background(th.Color.Text).TextColor(th.Color.Base)
			case seg.Hovered():
				seg.TextColor(th.Color.Text)
			default:
				seg.TextColor(th.Color.Muted)
			}
			seg.Transition(colorFade)
			seg.Children(func() { ui.Text(c, name).FontSize(th.Type.Sub).FontWeight(600).SingleLine() })
		}
	})
}

func (a *app) queueView(c *ui.Context) {
	s := a.currentSong()
	ui.Column(c).Padding(th.Space(1), th.Space(5), th.Space(6)).Gap(th.Space(4.5)).Children(func() {
		// A full view shows the song itself.
		if !a.full.isFull() {
			a.panelSong(c, &s)
		}
		ui.Column(c).Gap(th.Space(1)).MarginTop(th.Space(1.5)).Children(func() {
			ui.Row(c).AlignItems(ui.Center).MarginBottom(th.Space(2)).Children(func() {
				eyebrow(c, locales.UpNext()).Grow(1)
				ui.Row(c).Gap(th.Space(1.5)).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icRadio).Size(13, 13).TextColor(th.Color.Faint)
					ui.Text(c, a.bar.fromAlbum(s.Album)).FontSize(th.Type.Small).TextColor(th.Color.Faint).SingleLine()
				})
			})
			ui.Column(c).Margin(0, -th.Space(2)).FocusGroup(ui.Vertical).Children(func() {
				for _, next := range a.upNext() {
					a.songRow(c, next, songRowOpts{art: 42, isCompact: true})
				}
			})
		})
	})
}

// panelSong is the Up next tab's head: the song playing, s.
func (a *app) panelSong(c *ui.Context, s *catalog.Song) {
	artSize := th.Layout.Panel - 2*th.Space(5)
	heroArt(c, s.Art, artSize)
	ui.Row(c).Gap(th.Space(2)).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(1.25)).Children(func() {
			heading(c, s.Title, th.Type.Section, 2).MaxLines(2)
			ui.Text(c, s.Artist).FontSize(th.Type.Lead).TextColor(th.Color.Muted).SingleLine()
		})
		a.likeButton(c, s.ID, btnChrome)
		more := iconButton(c, "more", icMore, locales.More(), btnChrome, iconOpts{isDisabled: s.ID == ""})
		more.PopoverMenuButton(func(m *ui.Menu) { a.nowPlayingMenu(m, s) }, endMenu)
	})
}

// nowPlayingMenu is the current song's More menu.
func (a *app) nowPlayingMenu(m *ui.Menu, s *catalog.Song) {
	a.albumItem(m, s)
	a.likeItem(m, s.ID)
	a.playlistMenu(m, s)
}

// lyricsHeadHeight is the song heading the lyrics, fixed so that a build
// knows the viewport's height (lyricsTab).
func lyricsHeadHeight() float32 { return th.Layout.Sized().RowArt + th.Space(1) + th.Space(4) }

// lyricsTab shows the current song's lyrics under its title, and the
// button to Lyrics view.
func (a *app) lyricsTab(c *ui.Context) {
	s := a.currentSong()
	ty := &th.Type
	// The right padding lines the button's icon up with the header's.
	head := ui.Row(c).Height(lyricsHeadHeight()).Shrink(0).Padding(th.Space(1), th.Space(3), th.Space(4), th.Space(6)).
		Gap(th.Space(3)).AlignItems(ui.Center)
	head.Children(func() {
		coverArt(c, s.Art, th.Layout.Sized().RowArt, th.Radius.Small)
		ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(0.75)).Children(func() {
			ui.Text(c, s.Title).FontSize(ty.Title).FontWeight(600).SingleLine()
			ui.Text(c, s.Artist).FontSize(ty.Sub).TextColor(th.Color.Muted).SingleLine()
		})
		a.lyricsViewButton(c, "expand", icExpand, locales.ShowLyricsView())
	})
	look := lyricsLook{
		size:   ty.Section,
		height: max(0, a.panelHeight(c)-th.Layout.Header-lyricsHeadHeight()),
		inset:  th.Space(6),
	}
	a.lyricsViewport(c, &a.lyrics.tab, tabLyrics, look)
}

func (b *barText) fromAlbum(album string) string {
	if b.from.stale(album) {
		b.from.v = fromAlbum.say1(album)
	}
	return b.from.v
}
