package main

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"
	"yt-music-player/internal/theme"

	"github.com/egoist/mygo/ui"
)

// The panel's More goes to the current song's album.
func TestNowPlayingMenuGoesToAlbum(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	frames(tt, 2)
	s := a.currentSong()
	if s.AlbumID == "" {
		t.Fatalf("current song %+v has no album", s)
	}
	click(t, tt, "More")
	like := "Like"
	if a.session.IsLiked(s.ID) {
		like = "Unlike"
	}
	wantMenu(t, tt, "Go to album", like)
	chooseMenuItem(t, tt, "Go to album")
	wantPath(t, a, albumPath(s.AlbumID))
}

// The Lyrics tab fetches the current song's lyrics through ytmd.
func TestLyricsTabFetches(t *testing.T) {
	a, q := testApp(t)
	tt := newTester(a)
	settleLoads(t, tt, a, q)
	id := a.currentID()
	if a.fetches.Get(loader.LyricsRes(id)).State != fetchstate.Idle {
		t.Fatal("lyrics fetched before the Lyrics tab showed")
	}
	click(t, tt, "Lyrics")
	settleLoads(t, tt, a, q)
	if got := a.fetches.Get(loader.LyricsRes(id)); got.State != fetchstate.Loaded {
		t.Fatalf("lyrics of %s: %+v", id, got)
	}
	if !tt.HasText(a.cat.Lyrics(id).Lines[1].Text) {
		t.Errorf("lyrics of %s not shown: %q", id, tt.Texts())
	}
}

// lyricsTester shows a with the Lyrics tab, its lyrics loaded, on a
// screen that counts builds; viewport is where the lines scroll, the
// tab's or Lyrics view's, as the last frame laid it out.
func lyricsTester(t *testing.T, a *app, q posts) (s *screen, viewport *ui.Rect) {
	t.Helper()
	a.panel.isShown, a.panel.tab = true, tabLyrics
	s, viewport = &screen{a: a, q: q}, new(ui.Rect)
	y := q.ytmd
	s.tt = ui.NewTester(func(c *ui.Context) {
		s.builds++
		y.runClient()
		a.view(c)
		st := &a.lyrics
		if a.full.shown == fullLyrics {
			st = &a.full.lyrics
		}
		*viewport = st.scroll.Bounds(c)
	}, 1360, 860)
	s.tt.SetTitleBar(ui.TitleBar{Height: a.theme.Layout.TitleBar, Left: 78})
	settleLoads(t, s.tt, a, q)
	settleMotion(t, s.tt)
	return s, viewport
}

// lyricsPlaces are where the lyrics show: the panel's Lyrics tab, beside
// the pages, and Lyrics view.
var lyricsPlaces = [...]struct {
	name string
	view fullView
}{{"tab", fullPages}, {"view", fullLyrics}}

// forLyricsPlaces runs test in each of lyricsPlaces.
func forLyricsPlaces(t *testing.T, test func(t *testing.T, view fullView)) {
	for _, p := range lyricsPlaces {
		t.Run(p.name, func(t *testing.T) { test(t, p.view) })
	}
}

// showLyricsIn shows s's lyrics in view; Lyrics view with the panel
// closed, so that it fetches the lyrics alone.
func showLyricsIn(t *testing.T, s *screen, view fullView) {
	t.Helper()
	if view == fullPages {
		return
	}
	s.a.panel.isShown = false
	s.a.enterFull(view, false)
	s.tt.Frame()
	settleLoads(t, s.tt, s.a, s.q)
	settleMotion(t, s.tt)
	if _, ok := s.tt.Find("Close Lyrics view"); !ok {
		t.Fatalf("no Lyrics view, texts %q", s.tt.Texts())
	}
}

// tabTo moves the focus with Tab to the control named name.
func tabTo(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for range 100 {
		if tt.Focused(name) {
			return
		}
		tt.Key(0, ui.KeyTab)
	}
	t.Fatalf("Tab reaches no %q", name)
}

// settleMotion moves the Tester's clock a frame at a time until no frame
// is asked for.
func settleMotion(t *testing.T, tt *ui.Tester) {
	t.Helper()
	settle(t, tt, "motion settling", func() bool { return !tt.FramePending() })
	tt.Frame()
}

// sungLine is the lyric line shown as sung, "" none, and where it shows:
// a song row may be current too.
func sungLine(tt *ui.Tester) (string, ui.Rect) {
	for _, info := range tt.AccessAll() {
		if info.Current == ui.CurrentItem && strings.HasPrefix(info.Description, "Play from ") {
			return info.Name, info.Bounds
		}
	}
	return "", ui.Rect{}
}

func wantSung(t *testing.T, tt *ui.Tester, line string) {
	t.Helper()
	if got, _ := sungLine(tt); got != line {
		t.Fatalf("sung %q, want %q", got, line)
	}
}

// advanceTo moves tt's clock on until a's position is at least pos, once
// ytmd has sent what it will. The Mirror dates a State by the wall clock,
// which goes on while tt's stands still: one arriving after tt started
// shows the position behind, by as much as the test took since.
func advanceTo(t *testing.T, tt *ui.Tester, a *app, pos float64) {
	t.Helper()
	settled(t, a)
	for range 10 {
		d := pos - a.mirror.Position(tt.Now())
		if d <= 0 {
			return
		}
		tt.Advance(time.Duration(math.Ceil(d * float64(time.Second))))
	}
	t.Fatalf("the position stays at %v, want %v", a.mirror.Position(tt.Now()), pos)
}

// wantCentered wants r's middle in the viewport's, within a pixel.
func wantCentered(t *testing.T, r ui.Rect, viewport *ui.Rect) {
	t.Helper()
	got, want := r.Y+r.H/2, viewport.Y+viewport.H/2
	if viewport.H == 0 || math.Abs(float64(got-want)) > 1 {
		t.Fatalf("the line's middle (%v) at %v, the viewport's (%v) at %v", r, got, *viewport, want)
	}
}

// wantSungCentered wants line sung, in the viewport's middle.
func wantSungCentered(t *testing.T, tt *ui.Tester, viewport *ui.Rect, line string) {
	t.Helper()
	wantSung(t, tt, line)
	_, r := sungLine(tt)
	wantCentered(t, r, viewport)
}

// The line sung follows the position as it plays, with a frame of its own
// as each starts, and as the user seeks; in the tab as in Lyrics view.
func TestLyricsFollowPlayback(t *testing.T) { forLyricsPlaces(t, lyricsFollowPlayback) }

func lyricsFollowPlayback(t *testing.T, view fullView) {
	a, q, e := playbackApp(t, &instantResolver{})
	startPlaying(t, a, q, e)
	// Unfocused, the position's steps are 5 s apart: the lines' frames
	// come on their own.
	a.progress.setFocused(false)
	a.client.Seek(16)
	settled(t, a)
	s, viewport := lyricsTester(t, a, q)
	showLyricsIn(t, s, view)
	tt := s.tt
	advanceTo(t, tt, a, 16)
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, "Coins in my pocket, lights on the ceiling")

	// 18.6 s: the next line, before the step at 20 s.
	advanceTo(t, tt, a, 19)
	wantSung(t, tt, "We were the high score nobody was keeping")

	// The Tester's clock is up to 3 s ahead of the one the State arrives
	// by: the position shown is 62 to 64 s or so.
	a.client.Seek(61)
	advanceTo(t, tt, a, 62)
	tt.Frame()
	wantSung(t, tt, "Pixels in the rain, we were brave in the glow")
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, "Pixels in the rain, we were brave in the glow")
}

// Each line's start draws a frame, then the lines' motion until it
// settles, and nothing more until the next; paused, nothing at all; in
// Cover view and Lyrics view as beside the pages.
func TestLyricsFramesSettle(t *testing.T) {
	for _, view := range []fullView{fullPages, fullCover, fullLyrics} {
		t.Run(view.String(), func(t *testing.T) { lyricsFramesSettle(t, view) })
	}
}

func lyricsFramesSettle(t *testing.T, view fullView) {
	a, q, e := playbackApp(t, &instantResolver{})
	startPlaying(t, a, q, e)
	a.progress.setFocused(false)
	a.client.Seek(20)
	settled(t, a)
	s, _ := lyricsTester(t, a, q)
	tt := s.tt
	a.enterFull(view, false)
	tt.Frame()
	advanceTo(t, tt, a, 20)
	settleMotion(t, tt)
	wantSung(t, tt, "We were the high score nobody was keeping")

	// Line 3 starts at 23.1 s; the 5 s step turns at 25.
	s.builds = 0
	advanceTo(t, tt, a, 23.5)
	wantSung(t, tt, "Neon on your face like a slow-motion sunrise")
	// The line's start, then lyricsMotion's: docs/performance.md's 24.
	if s.builds == 0 || s.builds > 24 || tt.FramePending() {
		t.Errorf("%d builds as the line started, frame pending %v after", s.builds, tt.FramePending())
	}

	a.client.Pause()
	settled(t, a)
	tt.Frame()
	settleMotion(t, tt)
	s.builds = 0
	tt.Advance(10 * time.Second)
	if s.builds > 0 || tt.FramePending() {
		t.Errorf("paused, %d builds, frame pending %v", s.builds, tt.FramePending())
	}
}

// The line sung sits in the viewport's middle as it changes and as the
// window is resized, the first and last lines too, wherever the player
// bar is.
func TestLyricsCentered(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layout func(l *theme.Layout)
	}{
		{"bottom bar", func(*theme.Layout) {}},
		{"top bar", func(l *theme.Layout) { l.PlayerBar = theme.Top }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := arranged(t, tc.layout)
			q := ytmdOf(a).q
			a.client.Seek(25)
			settled(t, a)
			s, viewport := lyricsTester(t, a, q)
			tt := s.tt
			wantSungCentered(t, tt, viewport, "Neon on your face like a slow-motion sunrise")

			const every = "Every game over felt like a new life"
			a.client.Seek(30)
			settled(t, a)
			tt.Frame()
			settleMotion(t, tt)
			wantSungCentered(t, tt, viewport, every)
			for _, size := range [][2]int{{1200, 640}, {1360, 1000}} {
				tt.SetSize(size[0], size[1])
				tt.Frame()
				wantSungCentered(t, tt, viewport, every)
			}

			wantEndsCentered(t, tt, a, viewport)
		})
	}
}

// wantEndsCentered seeks to the last line, then the first, and wants
// each in the viewport's middle.
func wantEndsCentered(t *testing.T, tt *ui.Tester, a *app, viewport *ui.Rect) {
	t.Helper()
	for _, at := range []float64{185, 1} {
		a.client.Seek(at)
		settled(t, a)
		tt.Frame()
		settleMotion(t, tt)
		_, r := sungLine(tt)
		wantCentered(t, r, viewport)
	}
}

// lateLyricsSource's lyrics start 10 s into every song.
type lateLyricsSource struct{ *catalog.PlaceholderSource }

func (lateLyricsSource) Lyrics(context.Context, string) (catalog.Lyrics, error) {
	return catalog.Lyrics{IsTimed: true, Lines: []catalog.LyricLine{
		{Text: "First light", Start: 10, End: 14},
		{Text: "Second light", Start: 14, End: 18},
	}}, nil
}

// longLyric wraps in the panel, its last line shorter than the others.
const longLyric = "Every light in the city is spelling out your name tonight and I run every red one just to get there"

// longLyricsSource's lyrics are longLyric and a short line, timed or not.
type longLyricsSource struct {
	*catalog.PlaceholderSource
	isTimed bool
}

func (s longLyricsSource) Lyrics(context.Context, string) (catalog.Lyrics, error) {
	return catalog.Lyrics{IsTimed: s.isTimed, Lines: []catalog.LyricLine{
		{Text: longLyric, Start: 10, End: 14},
		{Text: "Short", Start: 14, End: 18},
	}}, nil
}

// wantInkCentered wants each wrapped line of the text at r, as the last
// frame painted it at scale 1, in the viewport's middle across, within a
// pixel.
func wantInkCentered(t *testing.T, tt *ui.Tester, r ui.Rect, viewport *ui.Rect) {
	t.Helper()
	frame := tt.Image()
	x0, x1 := int(viewport.X)+1, int(viewport.X+viewport.W)-1
	bg := frame.RGBAAt(x0, int(r.Y))
	d := func(a, b uint8) int { return max(int(a)-int(b), int(b)-int(a)) }
	isInk := func(x, y int) bool {
		p := frame.RGBAAt(x, y)
		return d(p.R, bg.R)+d(p.G, bg.G)+d(p.B, bg.B) > 96
	}
	lines, left, right := 0, x1, x0
	endLine := func() {
		if left > right {
			return
		}
		lines++
		got, want := float32(left+right+1)/2, viewport.X+viewport.W/2
		if math.Abs(float64(got-want)) > 1 {
			t.Errorf("line %d of the text at %v centered at %v, the viewport's (%v) at %v", lines, r, got, *viewport, want)
		}
		left, right = x1, x0
	}
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		isInked := false
		for x := x0; x < x1; x++ {
			if isInk(x, y) {
				isInked, left, right = true, min(left, x), max(right, x)
			}
		}
		if !isInked {
			endLine()
		}
	}
	endLine()
	if lines < 2 {
		t.Fatalf("the text at %v shows %d lines, want it wrapped", r, lines)
	}
}

// Each lyric line is centered across, every line of one that wraps too,
// timed or not, in the tab as in Lyrics view.
func TestLyricsWrapCentered(t *testing.T) { forLyricsPlaces(t, lyricsWrapCentered) }

func lyricsWrapCentered(t *testing.T, view fullView) {
	for _, isTimed := range []bool{true, false} {
		t.Run(map[bool]string{true: "timed", false: "untimed"}[isTimed], func(t *testing.T) {
			a, q := sourceApp(t, longLyricsSource{catalog.NewPlaceholderSource(0), isTimed})
			q.ytmd.until(t, "fetched the account", func() bool { return !a.session.IsBusy() })
			s, viewport := lyricsTester(t, a, q)
			showLyricsIn(t, s, view)
			r := find(t, s.tt, longLyric)
			if got, want := r.X+r.W/2, viewport.X+viewport.W/2; math.Abs(float64(got-want)) > 1 {
				t.Errorf("the text (%v) centered at %v, the viewport's (%v) at %v", r, got, *viewport, want)
			}
			wantInkCentered(t, s.tt, r, viewport)
		})
	}
}

// Before the first line starts, it waits in the middle, not sung.
func TestLyricsBeforeTheFirstLine(t *testing.T) { forLyricsPlaces(t, lyricsBeforeTheFirstLine) }

func lyricsBeforeTheFirstLine(t *testing.T, view fullView) {
	a, q := sourceApp(t, lateLyricsSource{catalog.NewPlaceholderSource(0)})
	q.ytmd.until(t, "fetched the account", func() bool { return !a.session.IsBusy() })
	s, viewport := lyricsTester(t, a, q)
	showLyricsIn(t, s, view)
	wantSung(t, s.tt, "")
	wantCentered(t, find(t, s.tt, "First light"), viewport)
}

// A line clicked, or chosen from the keys, plays from its start; screen
// readers say so. Lyrics view stays.
func TestLyricsLinePlaysFrom(t *testing.T) { forLyricsPlaces(t, lyricsLinePlaysFrom) }

func lyricsLinePlaysFrom(t *testing.T, view fullView) {
	a := idleApp(t)
	s, _ := lyricsTester(t, a, ytmdOf(a).q)
	showLyricsIn(t, s, view)
	tt := s.tt
	const neon = "Neon on your face like a slow-motion sunrise"
	if info, ok := tt.Access(neon); !ok || info.Role != ui.RoleButton || info.Description != "Play from 0:23" {
		t.Errorf("%q reads %+v", neon, info)
	}
	click(t, tt, neon)
	if st := state(t, a); st.Position != 23.1 {
		t.Fatalf("clicked, at %v, want 23.1", st.Position)
	}
	tt.Frame()
	wantSung(t, tt, neon)

	// Tab enters the lines at the first, "♪".
	const coins = "Coins in my pocket, lights on the ceiling"
	tabTo(t, tt, "♪")
	tt.Key(0, ui.KeyDown)
	if !tt.Focused(coins) {
		t.Fatal("the arrows move to no line")
	}
	tt.Key(0, ui.KeyEnter)
	if st := state(t, a); st.Position != 14.2 {
		t.Errorf("Enter on a line, at %v, want 14.2", st.Position)
	}
	if a.full.shown != view {
		t.Errorf("a line played from, %v shows, not %v", a.full.shown, view)
	}
}

// Lyrics that failed show Retry; untimed ones are words alone, none sung
// nor played from; in the tab as in Lyrics view, with the panel closed.
func TestLyricsFailedThenUntimed(t *testing.T) { forLyricsPlaces(t, lyricsFailedThenUntimed) }

func lyricsFailedThenUntimed(t *testing.T, view fullView) {
	src, a, q := scriptedApp(t)
	if view == fullPages {
		a.panel.isShown, a.panel.tab = true, tabLyrics
	} else {
		a.enterFull(view, false)
	}
	tt := newTester(a)
	id := a.currentID()
	answer(t, tt, q, src.Next(t, tt.Frame, "lyrics", id), reply{Err: errors.New("network is down")})
	wantTexts(t, tt, "Couldn’t load the lyrics", "Retry")
	if view == fullLyrics {
		wantNoteMiddle(t, tt, "Couldn’t load the lyrics")
	}

	click(t, tt, "Retry")
	c := src.Next(t, tt.Frame, "lyrics", id)
	wantTexts(t, tt, "Loading…")
	if view == fullLyrics {
		wantNoteMiddle(t, tt, "Loading…")
	}
	words := catalog.Lyrics{Source: "Source: Somebody", Lines: []catalog.LyricLine{{Text: "Words alone"}, {Text: "Untimed"}}}
	answer(t, tt, q, c, reply{Lyrics: words})
	wantTexts(t, tt, "Words alone", "Untimed", "Source: Somebody")
	if a.full.shown != view {
		t.Errorf("%v shows, not %v", a.full.shown, view)
	}
	if info, ok := tt.Access("Words alone"); !ok || info.Role == ui.RoleButton {
		t.Errorf("an untimed line reads %+v", info)
	}
	wantSung(t, tt, "")
}

// queueLyricsSource gives the queue's second song timed lyrics, a line
// every 4 s, and its third untimed ones longer than the viewport.
type queueLyricsSource struct{ *catalog.PlaceholderSource }

func (s queueLyricsSource) Lyrics(ctx context.Context, id string) (catalog.Lyrics, error) {
	var lyrics catalog.Lyrics
	switch id {
	case "satellite-hearts":
		lyrics.IsTimed = true
		for i := range 40 {
			start := float64(4 * i)
			lyrics.Lines = append(lyrics.Lines, catalog.LyricLine{Text: "Orbit line " + strconv.Itoa(i), Start: start, End: start + 4})
		}
	case "paper-moons":
		for i := range 60 {
			lyrics.Lines = append(lyrics.Lines, catalog.LyricLine{Text: "Paper line " + strconv.Itoa(i)})
		}
	default:
		return s.PlaceholderSource.Lyrics(ctx, id)
	}
	return lyrics, nil
}

// wantTop wants queueLyricsSource's untimed lyrics shown from their first
// line, whole: a line scrolled out reads clipped to the viewport's edge.
func wantTop(t *testing.T, tt *ui.Tester, viewport *ui.Rect) {
	t.Helper()
	const first = "Paper line 0"
	if r := find(t, tt, first); r.H == 0 || r.Y < viewport.Y || r.Y > viewport.Y+th.Space(2) {
		t.Fatalf("%q at %v, the viewport's top at %v", first, r, viewport.Y)
	}
}

// A song's lyrics, fetched or kept, show at once: timed centered on the
// line sung, untimed from their top, wherever the last song's were
// scrolled; in the tab as in Lyrics view, which fetches them alone.
func TestLyricsSongChanges(t *testing.T) { forLyricsPlaces(t, lyricsSongChanges) }

func lyricsSongChanges(t *testing.T, view fullView) {
	a, q := sourceApp(t, queueLyricsSource{catalog.NewPlaceholderSource(0)})
	q.ytmd.until(t, "fetched the account", func() bool { return !a.session.IsBusy() })
	a.client.Seek(1)
	settled(t, a)
	s, viewport := lyricsTester(t, a, q)
	showLyricsIn(t, s, view)
	tt := s.tt
	wantSungCentered(t, tt, viewport, "♪")
	step := func(move func()) {
		move()
		settled(t, a)
		settleLoads(t, tt, a, q)
	}

	step(a.client.Next)
	wantSungCentered(t, tt, viewport, "Orbit line 0")
	step(a.client.Next)
	wantTop(t, tt, viewport)
	step(a.client.Prev)
	wantSungCentered(t, tt, viewport, "Orbit line 0")

	// Kept, the untimed show at once, from their top; scrolled, they leave
	// the line centered before to come back to the middle.
	scrollDown := func() {
		t.Helper()
		tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 300)
		tt.Frame()
		if r := find(t, tt, "Paper line 1"); r.Y > viewport.Y {
			t.Fatalf("scrolled, the second line still at %v", r.Y)
		}
	}
	step(a.client.Next)
	wantTop(t, tt, viewport)
	scrollDown()
	step(a.client.Prev)
	wantSungCentered(t, tt, viewport, "Orbit line 0")

	step(func() { a.client.Seek(41) })
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, "Orbit line 10")
	step(a.client.Next)
	wantTop(t, tt, viewport)

	// Scrolled, then hidden and shown again, they show from their top.
	scrollDown()
	if view == fullPages {
		a.panel.isShown = false
	} else {
		a.full.leave()
	}
	tt.Frame()
	showLyricsIn(t, s, view)
	if view == fullPages {
		a.panel.isShown = true
		tt.Frame()
		settleMotion(t, tt)
	}
	wantTop(t, tt, viewport)
}

// Moved away by a scroll or the keys, the line sung glides back to the
// middle lyricsResume after the user last moved it, at the next line, or
// as it is clicked; then no frame comes until the next. In the tab as in
// Lyrics view.
func TestLyricsComeBack(t *testing.T) { forLyricsPlaces(t, lyricsComeBack) }

func lyricsComeBack(t *testing.T, view fullView) {
	a := idleApp(t)
	a.client.Seek(25)
	settled(t, a)
	s, viewport := lyricsTester(t, a, ytmdOf(a).q)
	showLyricsIn(t, s, view)
	tt := s.tt
	const neon, every = "Neon on your face like a slow-motion sunrise", "Every game over felt like a new life"
	isAway := func() bool {
		_, r := sungLine(tt)
		return math.Abs(float64(r.Y+r.H/2-viewport.Y-viewport.H/2)) > 1
	}
	scrollAway := func() {
		t.Helper()
		tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 120)
		settleMotion(t, tt)
		if !isAway() {
			t.Fatal("scrolled, the line sung still in the middle")
		}
	}

	scrollAway()
	tt.Advance(time.Second)
	scrollAway()
	tt.Advance(time.Second)
	if !isAway() {
		t.Fatal("back before lyricsResume after the last scroll")
	}
	tt.Advance(lyricsResume - time.Second)
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, neon)
	s.builds = 0
	tt.Advance(10 * time.Second)
	if s.builds > 0 || tt.FramePending() {
		t.Errorf("back, %d builds, frame pending %v", s.builds, tt.FramePending())
	}

	// End takes the focus to the last line, far below.
	tabTo(t, tt, "♪")
	tt.Key(0, ui.KeyEnd)
	settleMotion(t, tt)
	if !isAway() {
		t.Fatal("the keys moved the view nowhere")
	}
	tt.Advance(lyricsResume)
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, neon)

	scrollAway()
	a.client.Seek(30)
	settled(t, a)
	tt.Frame()
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, every)

	scrollAway()
	clicked := tt.Now()
	click(t, tt, every)
	settled(t, a)
	tt.Frame()
	settleMotion(t, tt)
	wantSungCentered(t, tt, viewport, every)
	if waited := tt.Now().Sub(clicked); waited >= lyricsResume {
		t.Errorf("clicked, back after %v", waited)
	}
}
