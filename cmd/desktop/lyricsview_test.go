package main

import (
	"image"
	"math"
	"testing"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/theme"

	"github.com/egoist/mygo/ui"
)

// enterLyricsView clicks label, a button entering Lyrics view, and waits
// for a's lyrics.
func enterLyricsView(t *testing.T, tt *ui.Tester, a *app, label string) {
	t.Helper()
	click(t, tt, label)
	settleLoads(t, tt, a, ytmdOf(a).q)
	if _, ok := tt.Find("Close Lyrics view"); !ok {
		t.Fatalf("no Lyrics view, texts %q", tt.Texts())
	}
}

// wantLyricsAlone wants Lyrics view showing the lyrics and its collapse
// button alone: no chrome, panel or song.
func wantLyricsAlone(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	s := a.currentSong()
	for _, name := range []string{
		"Explore", "Back", "Search", "Show queue", "Panel", "Close Cover view", "Now playing",
		"Seek", "Play", "Next", "Volume", "Mute", "Like", s.Title, s.Artist,
	} {
		if _, ok := tt.Find(name); ok {
			t.Errorf("%q shown in Lyrics view", name)
		}
	}
	wantTexts(t, tt, "Coins in my pocket, lights on the ceiling", "Source: Placeholder")
}

// Lyrics view, entered from the Lyrics tab beside the pages or Cover
// view, shows the lyrics alone; Esc or the collapse button go back where
// it was entered from, the pages scrolled where they were.
func TestLyricsViewEntersAndLeaves(t *testing.T) {
	for _, from := range []fullView{fullPages, fullCover} {
		for _, leave := range []string{"Esc", "collapse"} {
			t.Run(from.String()+"/"+leave, func(t *testing.T) {
				a := idleApp(t)
				a.router.Push(pathExplore)
				a.panel.isShown, a.panel.tab = true, tabLyrics
				tt := newTester(a)
				before := scrollExplore(t, tt)
				if from == fullCover {
					enterCover(t, tt)
				}

				enterLyricsView(t, tt, a, "Show Lyrics view")
				wantLyricsAlone(t, tt, a)
				switch leave {
				case "Esc":
					tt.Key(0, ui.KeyEscape)
				case "collapse":
					click(t, tt, "Close Lyrics view")
				}
				frames(tt, 2)
				if _, ok := tt.Find("Close Lyrics view"); ok {
					t.Fatal("Lyrics view stays")
				}
				if from == fullCover {
					find(t, tt, "Close Cover view")
					tt.Key(0, ui.KeyEscape)
					frames(tt, 2)
				}
				wantPages(t, tt, true)
				wantPath(t, a, pathExplore)
				if after := find(t, tt, exploreTitle); after != before {
					t.Errorf("the page's title at %v, at %v before", after, before)
				}
				if !a.panel.isShown || a.panel.tab != tabLyrics {
					t.Error("the panel left its Lyrics tab")
				}
			})
		}
	}
}

// The player bar's Lyrics opens and closes the panel's Lyrics tab; in a
// layout without the panel, it enters Lyrics view.
func TestLyricsViewFromThePlayerBar(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown = false
	tt := newTester(a)
	frames(tt, 2)
	// The bar's, below the panel's tab once it shows.
	clickBarLyrics := func() {
		t.Helper()
		var bar ui.Rect
		for _, info := range tt.AccessAll() {
			if info.Name == "Lyrics" && info.Bounds.Y > bar.Y {
				bar = info.Bounds
			}
		}
		tt.ClickAt(bar.X+bar.W/2, bar.Y+bar.H/2)
		frames(tt, 2)
	}
	clickBarLyrics()
	if _, ok := tt.Find("Close Lyrics view"); ok || !a.panel.isShown || a.panel.tab != tabLyrics {
		t.Fatalf("Lyrics: view %v, panel %v at tab %d", ok, a.panel.isShown, a.panel.tab)
	}
	clickBarLyrics()
	if a.panel.isShown {
		t.Fatal("Lyrics again left the panel open")
	}

	a = arranged(t, func(l *theme.Layout) { l.PanelSide = theme.Hidden })
	tt = newTester(a)
	frames(tt, 2)
	if info, ok := tt.Access("Lyrics"); !ok || info.Role != ui.RoleButton || info.Disabled {
		t.Fatalf("the bar's Lyrics reads %+v", info)
	}
	enterLyricsView(t, tt, a, "Lyrics")
	wantLyricsAlone(t, tt, a)
	tt.Key(0, ui.KeyEscape)
	frames(tt, 2)
	wantPages(t, tt, true)
}

// With nothing to play, the buttons enter nothing, and Lyrics view
// leaves.
func TestLyricsViewNeedsASong(t *testing.T) {
	for _, side := range []theme.Side{theme.Right, theme.Hidden} {
		t.Run(side.String(), func(t *testing.T) {
			a := arranged(t, func(l *theme.Layout) { l.PanelSide = side })
			a.panel.isShown, a.panel.tab = true, tabLyrics
			tt := newTester(a)
			frames(tt, 2)
			label := "Show Lyrics view"
			if side == theme.Hidden {
				label = "Lyrics"
			}
			enterLyricsView(t, tt, a, label)
			a.client.ClearUpNext()
			a.client.Remove(0, a.mirror.State().Current)
			settled(t, a)
			frames(tt, 2)
			wantPages(t, tt, true)
			if info, ok := tt.Access(label); !ok || !info.Disabled {
				t.Errorf("the empty %q reads %+v", label, info)
			}
			click(t, tt, label)
			frames(tt, 2)
			if _, ok := tt.Find("Close Lyrics view"); ok {
				t.Errorf("%q entered Lyrics view with nothing playing", label)
			}
		})
	}
}

// The line sung sits in the window's middle, larger as the window grows,
// the lines no wider than lyricsMeasure.
func TestLyricsViewScales(t *testing.T) {
	a, q := sourceApp(t, longLyricsSource{catalog.NewPlaceholderSource(0), true})
	q.ytmd.until(t, "fetched the account", func() bool { return !a.session.IsBusy() })
	a.client.Seek(15)
	settled(t, a)
	s, viewport := lyricsTester(t, a, q)
	showLyricsIn(t, s, fullLyrics)
	tt := s.tt
	var last float32
	for _, size := range [][2]int{{1040, 680}, {1360, 860}, {1800, 1100}, {2400, 1500}} {
		w, h := float32(size[0]), float32(size[1])
		tt.SetSize(size[0], size[1])
		tt.Frame()
		wantSungCentered(t, tt, viewport, "Short")
		_, sung := sungLine(tt)
		if middle := sung.Y + sung.H/2; math.Abs(float64(middle-h/2)) > 1 {
			t.Errorf("%v: the line sung's middle at %v, the window's at %v", size, middle, h/2)
		}
		if sung.H <= last {
			t.Errorf("%v: the line sung %v high, %v in a smaller window", size, sung.H, last)
		}
		last = sung.H
		look := lyricsViewLook(w, h)
		measure, twoLines := lyricsMeasure*look.size, 2*lyricLineHeight*look.size
		if long := find(t, tt, longLyric); long.W > measure || long.H < twoLines-1 {
			t.Errorf("%v: the long line at %v, the measure %v, two lines %v high", size, long, measure, twoLines)
		}
	}
}

// Lyrics view's notes stand in the window's middle.
func TestLyricsViewNote(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	frames(tt, 2)
	// The queue's next song has no lyrics.
	a.client.Next()
	settled(t, a)
	a.enterFull(fullLyrics, false)
	settleLoads(t, tt, a, ytmdOf(a).q)
	wantNoteMiddle(t, tt, "Lyrics aren't available for this song")
}

// wantNoteMiddle wants a note's text about the middle of an 860 high
// window: its icon above it and Retry below take it off by less than a
// sixteenth.
func wantNoteMiddle(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	const h = 860
	note := find(t, tt, text)
	if middle := note.Y + note.H/2; math.Abs(float64(middle-h/2)) > h/16 {
		t.Errorf("%q at %v, not about the window's middle (%v)", text, note, h/2)
	}
}

// Playback's shortcuts work in Lyrics view, which shows the next song's
// lyrics; going to a page leaves it.
func TestLyricsViewShortcuts(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown, a.panel.tab = true, tabLyrics
	tt := newTester(a)
	enterLyricsView(t, tt, a, "Show Lyrics view")
	tt.Key(0, ui.KeySpace)
	if !state(t, a).Playing {
		t.Fatal("Space did not play")
	}
	tt.Key(ui.Cmd, ui.KeyRight)
	settled(t, a)
	settleLoads(t, tt, a, ytmdOf(a).q)
	wantTexts(t, tt, "Close Lyrics view", "Lyrics aren't available for this song")
	tt.Key(ui.Cmd, ui.Key2)
	frames(tt, 2)
	wantPages(t, tt, true)
	if _, ok := tt.Find("Close Lyrics view"); ok {
		t.Error("Cmd+2 kept Lyrics view")
	}
}

// Entered from the keys, Lyrics view takes the focus to its collapse
// button, and gives it back to the button that entered it as it leaves:
// the tab's, in Cover view too, then the bar's cover, also as both leave
// at once for a page.
func TestLyricsViewFocus(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown, a.panel.tab = true, tabLyrics
	tt := newTester(a)
	enter := func() {
		t.Helper()
		a.full.openers[fullLyrics].Focus()
		frames(tt, 2)
		if !tt.Focused("Show Lyrics view") {
			t.Fatal("the button took no focus")
		}
		tt.Key(0, ui.KeyEnter)
		frames(tt, 2)
		if !tt.Focused("Close Lyrics view") {
			t.Fatal("entered, the focus is not on the collapse button")
		}
	}
	leave := func(back string) {
		t.Helper()
		tt.Key(0, ui.KeyEscape)
		frames(tt, 2)
		if !tt.Focused(back) {
			t.Fatalf("left, the focus is not back on %q", back)
		}
	}
	enter()
	leave("Show Lyrics view")

	a.full.openers[fullCover].Focus()
	frames(tt, 2)
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	enter()
	leave("Show Lyrics view")
	find(t, tt, "Close Cover view")
	leave("Now playing")

	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	enter()
	tt.Key(ui.Cmd, ui.Key1)
	frames(tt, 2)
	if !tt.Focused("Now playing") {
		t.Fatal("gone to a page, the focus is not back on the cover")
	}
}

// Lyrics view's collapse button shows while the pointer is over the view,
// as the scroll bar does, or while it has the keyboard focus, and hidden
// it asks for no frame.
func TestLyricsViewHidesCollapse(t *testing.T) {
	a := idleApp(t)
	a.panel.isShown, a.panel.tab = true, tabLyrics
	tt := newTester(a)
	enterLyricsView(t, tt, a, "Show Lyrics view")
	want := func(what string, isShown bool) {
		t.Helper()
		settle(t, tt, "the fade", func() bool { return !tt.FramePending() })
		if got := hasInk(wholeFrame(tt), find(t, tt, "Close Lyrics view")); got != isShown {
			t.Errorf("%s, the collapse button shown %v, want %v", what, got, isShown)
		}
	}
	want("entered by the pointer", true)
	tt.Move(-1, -1)
	want("the pointer gone", false)
	tt.Move(680, 430)
	want("the pointer over the lyrics", true)
	tt.Move(680, th.Layout.Gutter+th.Layout.Header/2)
	want("the pointer over the bar", true)
	tt.Move(-1, -1)
	want("the pointer gone again", false)
	a.full.collapse.Focus()
	tt.Frame()
	want("focused", true)
	tt.Key(0, ui.KeyEscape)
	frames(tt, 2)
	wantPages(t, tt, true)
}

// hasInk reports whether anything stands out from the background in r, a
// button's bounds in img at scale 1: its rows are of one color, but for
// the window's tint, when nothing does.
func hasInk(img *image.RGBA, r ui.Rect) bool {
	const tint = 24
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		lo, hi := uint8(255), uint8(0)
		for x := int(r.X); x < int(r.X+r.W); x++ {
			g := img.RGBAAt(x, y).G
			lo, hi = min(lo, g), max(hi, g)
		}
		if hi-lo > tint {
			return true
		}
	}
	return false
}

// untimedPlayingScreen plays a song of untimed lyrics, focused.
func untimedPlayingScreen(tb testing.TB) *screen {
	a, q := startApp(tb, longLyricsSource{catalog.NewPlaceholderSource(0), false}, ytmdOptions{resolver: &instantResolver{}})
	q.ytmd.until(tb, "fetched the account", func() bool { return !a.session.IsBusy() })
	startPlaying(tb, a, q, q.ytmd.engine)
	return showApp(tb, a, q)
}
