package main

import (
	"math"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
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
	b := &a.bar
	b.tint = panel.AnimateColor("tint", cv.to, ui.Smooth)
	if b.paintTint == nil {
		// Made once, like a.paints.
		b.paintTint = func(p *ui.Painter, r ui.Rect) {
			fade := ui.LinearGradient{From: b.tint.Alpha(0.35), To: b.tint.Alpha(0), Angle: 180, End: 0.65, Oklab: true}
			p.FillGradient(r, fade, th.Layout.PanelRadius)
		}
	}
	panel.Draw(b.paintTint)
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
			a.lyricsView(c)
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
	coverArt(c, s.Art, artSize, th.Radius.Large).Shadow(0, 24, 50, -10, coverOf(s.Art).from.Alpha(0.5))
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
}

// lyricsState is what the Lyrics tab keeps between builds.
type lyricsState struct {
	// scroll is the viewport's offset.
	scroll ui.ScrollState
	// placed is where the viewport was last moved to; the zero value
	// places the next lyrics at once.
	placed centeredLine
	// frameY is the offset the last build laid the lines out at, unknown
	// while isRevealing: ScrollIntoView moves it after the build.
	frameY      float32
	isRevealing bool
	// awayAt is when the user last moved the line sung from the middle,
	// zero while it is there; isCalled brings it back at once.
	awayAt   time.Time
	isCalled bool
}

// centeredLine is a line of the lyrics whose keyOf(Lines) is lyrics,
// centered in a viewport height high, its words size high; line -1 is
// untimed lyrics, shown from their top.
type centeredLine struct {
	lyrics       feedKey
	line         int
	height, size float32
}

// lyricsMotion moves the lines up as the next one is sung.
var lyricsMotion = ui.Animation{Duration: 360 * time.Millisecond}

// lyricsResume is how long the line sung stays where the user scrolled or
// tabbed it to before gliding back to the middle.
const lyricsResume = 1500 * time.Millisecond

// lyricsHeadHeight is the song heading the lyrics, fixed so that a build
// knows the viewport's height (lyricsView).
func lyricsHeadHeight() float32 { return th.Layout.Sized().RowArt + th.Space(1) + th.Space(4) }

// lyricsView shows the current song's lyrics under its title. Timed ones
// keep the line sung in the viewport's middle: half a viewport of padding
// above and below lets the first and last lines get there too.
func (a *app) lyricsView(c *ui.Context) {
	s := a.currentSong()
	ty := &th.Type
	head := ui.Row(c).Height(lyricsHeadHeight()).Shrink(0).Padding(th.Space(1), th.Space(6), th.Space(4)).
		Gap(th.Space(3)).AlignItems(ui.Center)
	head.Children(func() {
		coverArt(c, s.Art, th.Layout.Sized().RowArt, th.Radius.Small)
		ui.Column(c).Grow(1).MinWidth(0).Gap(th.Space(0.75)).Children(func() {
			ui.Text(c, s.Title).FontSize(ty.Title).FontWeight(600).SingleLine()
			ui.Text(c, s.Artist).FontSize(ty.Sub).TextColor(th.Color.Muted).SingleLine()
		})
	})
	height := max(0, a.panelHeight(c)-th.Layout.Header-lyricsHeadHeight())
	viewport := ui.Scroll(c.Key(tabLyrics)).Grow(1).TrackScroll(&a.lyrics.scroll)
	viewport.Children(func() {
		lyrics := a.cat.Lyrics(s.ID)
		switch {
		case len(lyrics.Lines) == 0:
			a.lyrics.placed = centeredLine{}
			a.lyricsNote(c, s.ID)
		case lyrics.IsTimed:
			a.timedLyrics(c, viewport, &lyrics, height)
		default:
			words := untimedLyrics(c, &lyrics)
			a.lyrics.showTop(words, centeredLine{lyrics: keyOf(lyrics.Lines), line: -1})
		}
	})
}

// lyricsNote stands in for the lyrics of song id while there are none to
// show: loading, failed, or none to be had.
func (a *app) lyricsNote(c *ui.Context, id string) {
	f := a.fetches.Get(loader.LyricsRes(id))
	ui.Column(c).Padding(th.Space(10), th.Space(6)).Gap(th.Space(2)).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icLyrics).Size(28, 28).TextColor(th.Color.Faint)
		switch {
		case id != "" && (f.State == fetchstate.Idle || f.State == fetchstate.Loading):
			loadingStatus(c).FontSize(th.Type.Title)
		case f.State == fetchstate.Failed:
			lyricsNoteText(c, locales.LyricsFailed())
			if pill(c, "retry", nil, locales.Retry(), pillOpts{style: pillLight}).MarginTop(th.Space(2)).Clicked() {
				a.loader.RetryLyrics()
			}
		default:
			lyricsNoteText(c, locales.LyricsUnavailable())
		}
	})
}

func lyricsNoteText(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(th.Type.Title).TextColor(th.Color.Muted).TextAlign(ui.Center)
}

// timedLyrics shows the line sung at the position bright, those sung
// dim, those ahead between; a line clicked plays from its start. Before
// the first line starts, it is centered and none is sung.
func (a *app) timedLyrics(c *ui.Context, viewport ui.Element, lyrics *catalog.Lyrics, height float32) {
	lines := lyrics.Lines
	sung := lyrics.LineAt(a.position(c))
	texts := a.lyricTexts(lines)
	var centerOn ui.Element
	ui.Column(c).Padding(height/2, th.Space(4)).FocusGroup(ui.Vertical).Children(func() {
		for i := range lines {
			line := a.lyricLine(c, &lines[i], &texts[i], i-sung)
			if i == max(sung, 0) {
				centerOn = line
			}
		}
		lyricsCredit(c, lyrics.Source)
	})
	a.lyrics.follow(c, viewport, centerOn, centeredLine{keyOf(lines), max(sung, 0), height, th.Type.Section})
}

// lyricLine shows a line from (negative) or after (positive) the one sung
// by ahead lines.
func (a *app) lyricLine(c *ui.Context, line *catalog.LyricLine, t *lyricText, ahead int) ui.Element {
	if line.Text == "" {
		// A break between verses, nothing to play from.
		return ui.Box(c).Height(th.Space(2))
	}
	b := ui.ButtonBase(c.Key(t.key)).Column().Padding(th.Space(1.5), th.Space(2)).Radius(th.Radius.Control).
		Cursor(ui.CursorPointer).KeepFocus().Description(t.playFrom)
	fg := th.Color.LyricAhead
	switch {
	case ahead < 0:
		fg = th.Color.LyricSung
	case ahead == 0:
		fg = th.Color.Text
		b.Current(ui.CurrentItem)
	}
	if b.Hovered() {
		b.Background(th.Color.RowHover)
	}
	b.TextColor(fg).Transition(colorFade)
	b.Children(func() { lyricWords(c, line.Text) })
	if b.Clicked() {
		a.client.Seek(line.Start)
		// Another line comes to the middle as it is sung; this one stays.
		a.lyrics.isCalled = ahead == 0
	}
	return b
}

func lyricWords(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(th.Type.Section).FontWeight(700).LineHeight(1.3).LetterSpacing(-0.3).
		TextAlign(ui.Center)
}

// untimedLyrics are words alone: none is sung, nothing plays from them.
func untimedLyrics(c *ui.Context, lyrics *catalog.Lyrics) ui.Element {
	return ui.Column(c).Padding(th.Space(1), th.Space(6), th.Space(8)).Gap(th.Space(4)).Children(func() {
		for i := range lyrics.Lines {
			lyricWords(c, lyrics.Lines[i].Text)
		}
		lyricsCredit(c, lyrics.Source).MarginTop(th.Space(2))
	})
}

// lyricsCredit says who wrote the lyrics down, as YouTube does.
func lyricsCredit(c *ui.Context, source string) ui.Element {
	if source == "" {
		return ui.Element{}
	}
	return ui.Text(c, source).FontSize(th.Type.Caption).TextColor(th.Color.Faint).TextAlign(ui.Center).
		Margin(th.Space(4), th.Space(2), 0)
}

// showTop shows untimed lyrics, words, from their top as they come.
func (s *lyricsState) showTop(words ui.Element, at centeredLine) {
	if at != s.placed {
		words.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
		s.placed = at
	}
}

// follow keeps line, the one sung, in viewport's middle as at says: at
// once in new lyrics or a viewport resized, gliding to the next line, and
// back lyricsResume after the user last moved it away, or at once when
// called back. Away, it asks for that one frame; it never ticks.
func (s *lyricsState) follow(c *ui.Context, viewport, line ui.Element, at centeredLine) {
	y := s.scroll.Y
	r, v := line.Bounds(), viewport.Bounds()
	isNew := at.lyrics != s.placed.lyrics || at.height != s.placed.height || at.size != s.placed.size
	if isNew || r.H == 0 || v.H == 0 {
		line.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		s.placed, s.awayAt, s.isCalled, s.isRevealing = at, time.Time{}, false, true
		return
	}
	if s.isRevealing {
		s.frameY, s.isRevealing = y, false
	}
	// Where the last frame would have centered the line.
	target := s.frameY + r.Y + r.H/2 - (v.Y + v.H/2)
	isMoved := y != s.frameY
	s.frameY = y
	switch {
	case at.line != s.placed.line || s.isCalled:
	case s.scroll.Scrolling() || math.Abs(float64(y-target)) <= 1:
		s.awayAt = time.Time{}
		return
	default:
		if isMoved || s.awayAt.IsZero() {
			s.awayAt = c.Now()
		}
		if wait := s.awayAt.Add(lyricsResume).Sub(c.Now()); wait > 0 {
			c.After(wait)
			return
		}
	}
	s.scroll.ScrollTo(0, target, lyricsMotion)
	s.placed, s.awayAt, s.isCalled = at, time.Time{}, false
}

// nextLyricStart is when the line after the one sung at pos starts, in
// seconds, while the Lyrics tab shows timed lyrics; 0 when none is to.
func (a *app) nextLyricStart(c *ui.Context, pos float64) float64 {
	if !a.lyricsShown(c) {
		return 0
	}
	lyrics := a.cat.Lyrics(a.currentID())
	next := lyrics.LineAt(pos) + 1
	if !lyrics.IsTimed || next >= len(lyrics.Lines) {
		return 0
	}
	return lyrics.Lines[next].Start
}

// lyricText is what a timed line says besides its words.
type lyricText struct {
	// key is the line's index, boxed once.
	key      any
	playFrom string
}

// lyricTexts are lines', made once per lyrics.
func (a *app) lyricTexts(lines []catalog.LyricLine) []lyricText {
	m := &a.memo.lyrics
	if m.stale(keyOf(lines)) {
		m.v = make([]lyricText, len(lines))
		for i := range lines {
			m.v[i] = lyricText{key: i, playFrom: playFrom.say1(clock(int(lines[i].Start)))}
		}
	}
	return m.v
}

func (b *barText) fromAlbum(album string) string {
	if b.from.stale(album) {
		b.from.v = fromAlbum.say1(album)
	}
	return b.from.v
}
