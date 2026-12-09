package main

import (
	"runtime"
	"slices"
	"testing"
	"time"
	"yt-music-player/internal/theme"

	"github.com/egoist/mygo/ui"
)

// enterCover clicks the player bar's cover.
func enterCover(t *testing.T, tt *ui.Tester) {
	t.Helper()
	click(t, tt, "Now playing")
	frames(tt, 2)
	if _, ok := tt.Find("Close Cover view"); !ok {
		t.Fatalf("no Cover view, texts %q", tt.Texts())
	}
}

// wantPages wants the pages shown with the sidebar, top bar and player
// bar, or hidden by a full view.
func wantPages(t *testing.T, tt *ui.Tester, shown bool) {
	t.Helper()
	for _, s := range []string{"Explore", "Back", "Show queue"} {
		if _, ok := tt.Find(s); ok != shown {
			t.Errorf("%q shown %v, want %v", s, ok, shown)
		}
	}
	if _, ok := tt.Find("Close Cover view"); ok == shown {
		t.Errorf("Cover view shown %v with the pages %v", ok, shown)
	}
}

// coverRect is where Cover view's cover shows in a window w by h: above
// the song's title by coverGap.
func coverRect(t *testing.T, tt *ui.Tester, a *app, w, h float32) ui.Rect {
	t.Helper()
	title := find(t, tt, a.currentSong().Title)
	side := coverSide(w, h, coverHasPanel(w))
	return ui.Rect{X: title.X, Y: title.Y - coverGap() - side, W: side, H: side}
}

// exploreTitle heads a section of Explore, which scrollExplore moves.
const exploreTitle = "Trending"

// scrollExplore scrolls the Explore page shown, and returns where its
// exploreTitle then shows.
func scrollExplore(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	frames(tt, 2)
	top, main := find(t, tt, exploreTitle), find(t, tt, "Back")
	tt.Scroll(main.X+300, main.Y+300, 0, 200)
	frames(tt, 2)
	r := find(t, tt, exploreTitle)
	if r.Y >= top.Y {
		t.Fatalf("scrolled, the title at %v, at %v before", r, top)
	}
	return r
}

// Cover view hides the sidebar, top bar and player bar; Esc, the collapse
// button or the cover leave it for the page shown before, scrolled where
// it was.
func TestCoverViewEntersAndLeaves(t *testing.T) {
	for _, leave := range []string{"Esc", "collapse", "cover"} {
		t.Run(leave, func(t *testing.T) {
			a := idleApp(t)
			a.router.Push(pathExplore)
			tt := newTester(a)
			before := scrollExplore(t, tt)
			wantPages(t, tt, true)

			enterCover(t, tt)
			wantPages(t, tt, false)
			switch leave {
			case "Esc":
				tt.Key(0, ui.KeyEscape)
			case "collapse":
				click(t, tt, "Close Cover view")
			case "cover":
				r := coverRect(t, tt, a, 1360, 860)
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			}
			frames(tt, 2)
			wantPages(t, tt, true)
			wantPath(t, a, pathExplore)
			if after := find(t, tt, exploreTitle); after != before {
				t.Errorf("the page's title at %v, at %v before", after, before)
			}
		})
	}
}

// From the top: the cover, the song's title, artist and Like, the seek
// bar with its times, the transport and the volume.
func TestCoverViewShowsTheSong(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	enterCover(t, tt)
	s := a.currentSong()
	cover := coverRect(t, tt, a, 1360, 860)
	title, artist := find(t, tt, s.Title), find(t, tt, s.Artist)
	like, seek := find(t, tt, "Like"), find(t, tt, "Seek")
	play, mute, volume := find(t, tt, "Play"), find(t, tt, "Mute"), find(t, tt, "Volume")
	if cover.W < 300 || title.Y <= cover.Y+cover.H || artist.Y <= title.Y || seek.Y <= artist.Y ||
		play.Y <= seek.Y || mute.Y <= play.Y || volume.Y+volume.H/2 != mute.Y+mute.H/2 {
		t.Errorf("cover %v, title %v, artist %v, seek %v, play %v, mute %v, volume %v",
			cover, title, artist, seek, play, mute, volume)
	}
	if like.Y > artist.Y+artist.H || like.Y+like.H < title.Y || like.X < title.X+title.W {
		t.Errorf("Like at %v beside the title at %v", like, title)
	}
	for _, s := range []string{"0:00", "3:47", "Shuffle", "Previous", "Next", "Repeat"} {
		if r := find(t, tt, s); r.Y < seek.Y-seek.H || r.Y > mute.Y {
			t.Errorf("%q at %v, not between the seek bar and the volume", s, r)
		}
	}
	// What the player bar alone offers stays out.
	for _, s := range []string{"Show queue", "Hide panel", "More"} {
		if _, ok := tt.Find(s); ok {
			t.Errorf("%q shown in Cover view", s)
		}
	}
}

// The cover grows with the window, the controls under it within the
// window.
func TestCoverViewScales(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	enterCover(t, tt)
	var last float32
	for _, size := range [][2]int{{1040, 680}, {1360, 860}, {1800, 1100}, {2400, 1500}} {
		tt.SetSize(size[0], size[1])
		frames(tt, 2)
		cover := coverRect(t, tt, a, float32(size[0]), float32(size[1]))
		volume := find(t, tt, "Volume")
		if cover.W <= last || cover.Y < a.theme.Layout.Header {
			t.Errorf("%v: cover %v after %v", size, cover, last)
		}
		if bottom := volume.Y + volume.H; bottom > float32(size[1])-a.theme.Layout.Gutter {
			t.Errorf("%v: the volume ends at %v", size, bottom)
		}
		last = cover.W
	}
}

// The panel sits on the right of Cover view whatever the layout's side,
// hidden too, without its Hide button; a window too narrow for both drops
// it. The collapse button and the panel keep clear of the window controls.
func TestCoverViewPanel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(l *theme.Layout)
	}{
		{"Right", func(*theme.Layout) {}},
		{"Left", func(l *theme.Layout) { l.SidebarSide, l.PanelSide = theme.Right, theme.Left }},
		{"Hidden", func(l *theme.Layout) { l.PanelSide = theme.Hidden }},
		{"PlayerTop", func(l *theme.Layout) { l.PlayerBar = theme.Top }},
	} {
		for _, bar := range []struct {
			name string
			bar  ui.TitleBar
		}{{"mac", ui.TitleBar{Height: 52, Left: 78}}, {"linux", ui.TitleBar{Height: 52, Right: 138}}} {
			t.Run(tc.name+"/"+bar.name, func(t *testing.T) {
				a := arranged(t, tc.change)
				tt := newTester(a)
				tt.SetTitleBar(bar.bar)
				enterCover(t, tt)
				const w = 1360
				collapse, tabs := find(t, tt, "Close Cover view"), find(t, tt, "Panel")
				if collapse.X < bar.bar.Left || tabs.X+tabs.W > w-bar.bar.Right {
					t.Errorf("collapse at %v, tabs at %v, under the window controls %+v", collapse, tabs, bar.bar)
				}
				if cover := coverRect(t, tt, a, w, 860); tabs.X < cover.X+cover.W {
					t.Errorf("panel at %v, not right of the cover at %v", tabs, cover)
				}
				if _, ok := tt.Find("Hide panel"); ok {
					t.Error("Cover view's panel hides")
				}

				tt.SetSize(700, 860)
				frames(tt, 2)
				if _, ok := tt.Find("Panel"); ok {
					t.Error("a window too narrow keeps the panel")
				}
				if cover := coverRect(t, tt, a, 700, 860); cover.W < 300 {
					t.Errorf("cover %v alone in the window", cover)
				}
			})
		}
	}
}

// The Lyrics tab beside Cover view keeps the line sung in its middle, the
// first and last lines too.
func TestCoverViewLyrics(t *testing.T) {
	for _, side := range []theme.Side{theme.Right, theme.Hidden} {
		t.Run(side.String(), func(t *testing.T) {
			a := arranged(t, func(l *theme.Layout) { l.PanelSide = side })
			a.client.Seek(25)
			settled(t, a)
			s, viewport := lyricsTester(t, a, ytmdOf(a).q)
			tt := s.tt
			enterCover(t, tt)
			settleLoads(t, tt, a, ytmdOf(a).q)
			settleMotion(t, tt)
			wantSungCentered(t, tt, viewport, "Neon on your face like a slow-motion sunrise")
			wantEndsCentered(t, tt, a, viewport)
		})
	}
}

// With nothing to play, the cover enters nothing, and Cover view leaves.
func TestCoverViewNeedsASong(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	enterCover(t, tt)
	a.client.ClearUpNext()
	a.client.Remove(0, a.mirror.State().Current)
	settled(t, a)
	frames(tt, 2)
	wantPages(t, tt, true)
	if info, ok := tt.Access("Now playing"); !ok || !info.Disabled {
		t.Errorf("the empty cover reads %+v", info)
	}
	click(t, tt, "Now playing")
	frames(tt, 2)
	wantPages(t, tt, true)
}

// Playback's shortcuts work in Cover view; going to a page, the one it
// hides too, back, or to search leaves it.
func TestCoverViewShortcuts(t *testing.T) {
	a := idleApp(t)
	a.router.Push(pathExplore)
	tt := newTester(a)
	enterCover(t, tt)
	tt.Key(0, ui.KeySpace)
	if !state(t, a).Playing {
		t.Fatal("Space did not play")
	}
	first := a.currentID()
	tt.Key(ui.Cmd, ui.KeyRight)
	if state(t, a).Current == first {
		t.Fatal("Cmd+Right did not skip")
	}
	frames(tt, 2)
	wantPages(t, tt, false)
	tt.Key(ui.Cmd, ui.Key2)
	frames(tt, 2)
	wantPages(t, tt, true)
	wantPath(t, a, pathExplore)

	enterCover(t, tt)
	if runtime.GOOS == "darwin" {
		tt.Key(ui.Super, ui.KeyBracketLeft)
	} else {
		tt.Key(ui.Alt, ui.KeyLeft)
	}
	frames(tt, 2)
	wantPages(t, tt, true)
	wantPath(t, a, pathHome)

	enterCover(t, tt)
	tt.Key(ui.Cmd, ui.KeyK)
	frames(tt, 2)
	wantPages(t, tt, true)
	if !tt.Focused("Search") {
		t.Error("Cmd+K left the search field unfocused")
	}
}

// Entered from the keys, Cover view takes the focus to its collapse
// button, and gives it back to the cover as it leaves.
func TestCoverViewFocus(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	a.full.openers[fullCover].Focus()
	frames(tt, 2)
	if !tt.Focused("Now playing") {
		t.Fatal("the cover took no focus")
	}
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	if !tt.Focused("Close Cover view") {
		t.Fatal("entered, the focus is not on the collapse button")
	}
	tt.Key(0, ui.KeyEscape)
	frames(tt, 2)
	if !tt.Focused("Now playing") {
		t.Fatal("left, the focus is not back on the cover")
	}
}

// Left as nothing plays, Cover view gives the focus to no control, and
// none takes it later: the cover, disabled, would as a song plays.
func TestCoverViewEmptiedFocus(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	a.full.openers[fullCover].Focus()
	frames(tt, 2)
	tt.Key(0, ui.KeyEnter)
	frames(tt, 2)
	if !tt.Focused("Close Cover view") {
		t.Fatal("entered, the focus is not on the collapse button")
	}
	ids := slices.Clone(a.mirror.Queue())
	a.client.ClearUpNext()
	a.client.Remove(0, a.mirror.State().Current)
	settled(t, a)
	frames(tt, 2)
	wantPages(t, tt, true)
	click(t, tt, "Search")

	a.playAll(ids)
	settled(t, a)
	frames(tt, 2)
	if !tt.Focused("Search") {
		t.Error("a song played, the focus left the search field")
	}
}

// The background of Cover view and Lyrics view takes the song's color as
// songs change, then draws no more frames.
func TestFullTintEases(t *testing.T) {
	for _, view := range []fullView{fullCover, fullLyrics} {
		t.Run(view.String(), func(t *testing.T) { fullTintEases(t, view) })
	}
}

func fullTintEases(t *testing.T, view fullView) {
	a, q := testApp(t)
	s := showApp(t, a, q)
	tt := s.tt
	a.enterFull(view, false)
	settleLoads(t, tt, a, q)
	settleMotion(t, tt)
	from := a.paints.full.color
	// The queue's next song of another cover.
	a.client.Next()
	a.client.Next()
	settled(t, a)
	s.builds = 0
	tt.Frame()
	to := coverOf(a.currentSong().Art).from
	if from == to {
		t.Fatalf("the song's color is the last one's, %v", to)
	}
	tt.Advance(frameTime)
	if mid := a.paints.full.color; mid == from || mid == to {
		t.Errorf("a frame in, the tint at %v, from %v to %v", mid, from, to)
	}
	settleMotion(t, tt)
	if a.paints.full.color != to {
		t.Errorf("settled, the tint at %v, want %v", a.paints.full.color, to)
	}
	// ui.Smooth's spring settling: 66 today.
	if s.builds > 66 {
		t.Errorf("%d frames for a song's tint", s.builds)
	}
	tt.Advance(10 * time.Second)
	if tt.FramePending() {
		t.Error("frames asked for after the tint settled")
	}
}
