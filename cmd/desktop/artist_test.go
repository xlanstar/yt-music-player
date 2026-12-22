package main

import (
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"
	"yt-music-player/internal/catalog"

	"github.com/egoist/mygo/ui"
)

// pageTester shows a in a window tall enough for a whole artist's page.
func pageTester(a *app, width int) *ui.Tester {
	y := ytmdOf(a)
	tt := ui.NewTester(func(c *ui.Context) {
		y.runClient()
		a.view(c)
	}, width, 1400)
	tt.SetTitleBar(ui.TitleBar{Height: a.theme.Layout.TitleBar, Left: 78})
	return tt
}

// artistApp shows the placeholder's artist id, fetched through ytmd.
func artistApp(t *testing.T, id string) (*app, *ui.Tester) {
	t.Helper()
	a, q := testApp(t)
	a.panel.isShown = false
	tt := pageTester(a, 1360)
	a.router.Push(artistPath(id))
	settleLoads(t, tt, a, q)
	return a, tt
}

// An artist's page shows the artist, plays their top songs, and opens
// their releases and the artists their fans like.
func TestArtistPage(t *testing.T) {
	a, tt := artistApp(t, "ivy-calder")
	if a.router.Title() != "Ivy Calder" {
		t.Errorf("title %q", a.router.Title())
	}
	wantTexts(t, tt, "ARTIST", "Ivy Calder", "845K subscribers", "Top songs", "Paper Moons", "Slow Burn Summer",
		"Albums", "2024", "Fans might also like", "Lumen Drive")
	if tt.HasText("Singles & EPs") {
		t.Error("a shelf of no singles")
	}
	click(t, tt, "Play")
	settled(t, a)
	if got, want := a.mirror.Queue(), []string{"paper-moons", "slow-burn-summer"}; !slices.Equal(got, want) {
		t.Errorf("queue %q, want the top songs %q", got, want)
	}
	wantPlaying(t, a, "paper-moons")

	clickAccess(t, tt, ui.RoleButton, "Paper Moons")
	wantPath(t, a, albumPath("paper-moons"))
	click(t, tt, "Back")
	frames(tt, 2)
	openArtist(t, a, tt, ui.RoleButton, "Lumen Drive", "lumen-drive")
}

// An artist's page plays their top songs but offers neither to save nor to
// download them, as an album's does.
func TestArtistPageActions(t *testing.T) {
	a, tt := artistApp(t, "ivy-calder")
	actions := []string{"Save to library", "Download"}
	for _, name := range actions {
		if _, ok := tt.Access(name); ok {
			t.Errorf("%q on an artist's page", name)
		}
	}
	a.router.Push(albumPath("paper-moons"))
	frames(tt, 2)
	for _, name := range actions {
		if _, ok := tt.Access(name); !ok {
			t.Errorf("no %q on an album's page", name)
		}
	}
}

// An EP is among the singles, said with its year.
func TestArtistPageSingles(t *testing.T) {
	_, tt := artistApp(t, "orbit-kids")
	wantTexts(t, tt, "Singles & EPs", "Low Orbit", "EP · 2025")
	if tt.HasText("Albums") {
		t.Error("a shelf of no albums")
	}
}

// clickAccess clicks the element of role named name, as a card or link
// whose name other texts repeat.
func clickAccess(t *testing.T, tt *ui.Tester, role ui.Role, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(role, name)
	if r := info.Bounds; !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("no %v %q shown (%v), texts %q", role, name, r, tt.Texts())
	}
	r := info.Bounds
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	frames(tt, 2)
}

// openArtist clicks the element named name, a link or a card, and wants
// the artist's page.
func openArtist(t *testing.T, a *app, tt *ui.Tester, role ui.Role, name, id string) {
	t.Helper()
	clickAccess(t, tt, role, name)
	wantPath(t, a, artistPath(id))
}

// The Library's artists, an album's artist, the home feed's artists and
// search's open the artist's page.
func TestArtistLinks(t *testing.T) {
	a, q := testApp(t)
	preload(a)
	a.panel.isShown = false
	tt := pageTester(a, 1360)
	open := func(path string, role ui.Role, name, id string) {
		t.Helper()
		a.router.Push(path)
		settleLoads(t, tt, a, q)
		openArtist(t, a, tt, role, name, id)
		settleLoads(t, tt, a, q)
	}
	open(libraryPath(tabArtists), ui.RoleButton, "Mara Holt", "mara-holt")
	open(albumPath("northbound"), ui.RoleLink, "Mara Holt", "mara-holt")
	open(searchPath("orbit"), ui.RoleButton, "Orbit Kids", "orbit-kids")
	// The home feed's artists alone, so that they show at its top.
	home := a.loader.Home()
	artists := home.Shelves[len(home.Shelves)-1]
	a.loader.KeepHome(catalog.Home{Shelves: []catalog.Shelf{artists}})
	open(pathHome, ui.RoleButton, artists.Items[0].Artist.Name, artists.Items[0].Artist.ID)
}

// The artist's name in a button, a song row or the top result, opens their
// page and plays nothing. Beside it, or on that page, a click plays.
func TestArtistLinkInButton(t *testing.T) {
	const playing = "midnight-arcade"
	for _, tc := range []struct {
		name, at, line string
		x              float32 // from the line's start
		path, current  string
	}{
		{"row", pathHome, "Ivy Calder · Paper Moons", 4, artistPath("ivy-calder"), playing},
		{"beside", pathQueue, "Ivy Calder", 200, pathQueue, "paper-moons"},
		{"top result", searchPath("orbit"), "Orbit Kids", 4, artistPath("orbit-kids"), playing},
		{"own page", artistPath("ivy-calder"), "Ivy Calder · Paper Moons", 4, artistPath("ivy-calder"), "paper-moons"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, q := testApp(t)
			tt := newTester(a)
			a.router.Push(tc.at)
			settleLoads(t, tt, a, q)
			r := find(t, tt, tc.line)
			x, y := r.X+tc.x, r.Y+r.H/2
			tt.Move(x, y)
			tt.ClickAt(x, y)
			wantPath(t, a, tc.path)
			if got := state(t, a).Current; got != tc.current {
				t.Errorf("%q is current, want %q", got, tc.current)
			}
		})
	}
}

// A right-to-left name keeps to the right, as its song's title does.
func TestArtistNameRightToLeft(t *testing.T) {
	a := idleApp(t)
	s := catalog.Song{Artist: "עומר אדם"}
	tt := ui.NewTester(func(c *ui.Context) { a.artistName(c, &s, ui.Element{}) }, 400, 40)
	tt.Frame()
	if r := find(t, tt, s.Artist); r.X < 200 {
		t.Errorf("the name at %v, want it at the right", r)
	}
}

// The song playing's artist is a link in the player bar and in each of the
// panel's tabs, which the keys reach, but not on the page it opens.
func TestPlayingArtistLink(t *testing.T) {
	a := idleApp(t)
	tt := newTester(a)
	s := a.currentSong()
	links := func() int {
		n := 0
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleLink && info.Name == s.Artist {
				n++
			}
		}
		return n
	}
	for _, tab := range []int{tabQueue, tabLyrics} {
		a.panel.tab = tab
		a.router.Push(pathLibrary)
		settleMotion(t, tt)
		if n := links(); n != 2 {
			t.Errorf("tab %d: %d links to %q, want the panel's and the bar's", tab, n, s.Artist)
		}
		tabTo(t, tt, s.Artist)
		tt.Key(0, ui.KeyEnter)
		wantPath(t, a, artistPath(s.ArtistID))
		if n := links(); n != 0 {
			t.Errorf("tab %d: %d links to the page shown", tab, n)
		}
	}
}

// An artist whose channel is unknown is named without a link, by the album
// and, its song playing, by the player bar and the panel.
func TestAlbumArtistWithoutLink(t *testing.T) {
	src, a, q := scriptedApp(t)
	tt := newTester(a)
	a.router.Push(albumPath("remote"))
	answer(t, tt, q, src.Next(t, tt.Frame, "album", "remote"), reply{Album: remoteAlbum, Songs: remoteTracks})
	if !tt.HasText("Nova Static") {
		t.Fatalf("no artist, texts %q", tt.Texts())
	}
	click(t, tt, rowLabel(remoteTracks[0]))
	wantPlaying(t, a, "far-1")
	frames(tt, 2)
	if _, ok := tt.AccessByRole(ui.RoleLink, "Nova Static"); ok {
		t.Error("the artist links to no page")
	}
}

func TestArtistErrorThenRetry(t *testing.T) {
	src, a, q := scriptedApp(t)
	tt := newTester(a)
	a.router.Push(artistPath("UCremote"))
	c := src.Next(t, tt.Frame, "artist", "UCremote")
	if !tt.HasText("Loading…") || a.router.Title() != "Artist" {
		t.Fatalf("loading page wrong, title %q, texts %q", a.router.Title(), tt.Texts())
	}
	answer(t, tt, q, c, reply{Err: errors.New("network is down")})
	if !tt.HasText("Couldn’t load this artist") || !tt.HasText(ytmdFailed) {
		t.Fatalf("no error, texts %q", tt.Texts())
	}
	src.None(t, tt.Frame, 50*time.Millisecond)

	click(t, tt, "Retry")
	page := catalog.ArtistPage{
		Artist:  catalog.Artist{ID: "UCremote", Name: "Nova Static", Art: "neon-tide"},
		Songs:   []catalog.Song{{ID: "far-1", Title: "Carrier Wave", Artist: "Nova Static"}},
		Singles: []catalog.Album{remoteAlbum},
	}
	answer(t, tt, q, src.Next(t, tt.Frame, "artist", "UCremote"), reply{Artist: page})
	// No subscriber count, a top song without album or length: none shows.
	wantTexts(t, tt, "Nova Static", "Carrier Wave", "Singles & EPs", "Far Signals", "EP · 2026")
	if tt.HasText("subscribers") || tt.HasText("Fans might also like") || tt.HasText("Nova Static · ") {
		t.Errorf("an empty part shows, texts %q", tt.Texts())
	}
}

// An artist's page, whose top songs come without lengths, leaves those an
// album gave them.
func TestArtistPageKeepsLengths(t *testing.T) {
	src, a, q := scriptedApp(t)
	tt := newTester(a)
	a.router.Push(albumPath("remote"))
	answer(t, tt, q, src.Next(t, tt.Frame, "album", "remote"), reply{Album: remoteAlbum, Songs: remoteTracks})
	top := remoteTracks[0]
	top.Seconds = 0
	page := catalog.ArtistPage{
		Artist: catalog.Artist{ID: "UCnova", Name: "Nova Static", Art: "neon-tide"},
		Songs:  []catalog.Song{top}, Albums: []catalog.Album{remoteAlbum},
	}
	a.router.Push(artistPath("UCnova"))
	answer(t, tt, q, src.Next(t, tt.Frame, "artist", "UCnova"), reply{Artist: page})
	click(t, tt, "Back")
	frames(tt, 2)
	wantTexts(t, tt, "Far Signals", clock(remoteTracks[0].Seconds), clock(remoteTracks[1].Seconds))
}

// Whatever the window's width, with the panel open, the artist's name, the
// top songs and the shelves stay within the main panel.
func TestArtistPageFits(t *testing.T) {
	for _, width := range []int{1040, 1360} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			a, q := testApp(t)
			tt := pageTester(a, width)
			a.router.Push(artistPath("lumen-drive"))
			settleLoads(t, tt, a, q)
			settle(t, tt, "the page change's motions", func() bool { return !tt.FramePending() })
			if !a.panelOpen() {
				t.Fatal("the panel is shut")
			}
			// The main panel, from the top bar's start to the panel's tabs.
			left, right := find(t, tt, "Back").X, find(t, tt, "Panel").X
			page, _ := a.cat.Artist("lumen-drive")
			last := page.Songs[len(page.Songs)-1]
			parts := []struct {
				role ui.Role
				name string
			}{
				{ui.RoleHeading, "Lumen Drive"},
				{ui.RoleHeading, "Top songs"},
				{ui.RoleButton, rowLabel(page.Songs[0])},
				{ui.RoleButton, rowLabel(last)},
				{ui.RoleHeading, "Albums"},
				{ui.RoleButton, "Neon Tide"},
			}
			var bounds []ui.Rect
			for _, p := range parts {
				info, ok := tt.AccessByRole(p.role, p.name)
				r := info.Bounds
				if !ok || r.W <= 0 || r.X < left || r.X+r.W > right {
					t.Errorf("%q at %v (%v), out of the main panel from %v to %v", p.name, r, ok, left, right)
				}
				bounds = append(bounds, r)
			}
			// Top to bottom, none over the next.
			for i := 1; i < len(bounds); i++ {
				if prev := bounds[i-1]; prev.Y+prev.H > bounds[i].Y {
					t.Errorf("%q at %v over %q at %v", parts[i-1].name, prev, parts[i].name, bounds[i])
				}
			}
		})
	}
}
