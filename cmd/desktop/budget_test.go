package main

import (
	"bytes"
	"context"
	"slices"
	"testing"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/budget"
	"yt-music-player/internal/catalog"
)

// frameBudget is what a steady frame of a page may cost; builds is 1 for a
// page that does not animate. liveKB bounds the heap the screen retains:
// the Tester and the app, with the catalog and decoded thumbnails.
type frameBudget struct {
	allocs, bytes, builds float64
	liveKB                int64
}

// frameBudgets are BenchmarkPages' ceilings. MyGo 0.10's elements are
// larger and each Tester has its own text system: about 35% more live KB.
var frameBudgets = map[string]frameBudget{
	"Home":              {30, 1160, 1, 5030}, // 26 allocs, 1008 B, 4369 KB today.
	"Explore":           {11, 540, 1, 4370},  // 9 allocs, 464 B, 3800 KB today.
	"Library/Playlists": {27, 1500, 1, 3310}, // 23 allocs, 1296 B, 2876 KB today.
	"Library/Songs":     {33, 2060, 1, 4540}, // 28 allocs, 1784 B, 3944 KB today.
	"Library/Albums":    {29, 1900, 1, 3400}, // 25 allocs, 1648 B, 2951 KB today.
	"Library/Artists":   {29, 1880, 1, 3380}, // 25 allocs, 1632 B, 2938 KB today.
	"Album":             {21, 1170, 1, 2980}, // 18 allocs, 1016 B, 2589 KB today.
	"Playlist":          {21, 1170, 1, 3660}, // 18 allocs, 1016 B, 3181 KB today.
	"LikedMusic":        {20, 1100, 1, 3370}, // 17 allocs, 952 B, 2928 KB today.
	"Search":            {15, 1180, 1, 3060}, // 13 allocs, 1024 B, 2658 KB today.
	"Home/PanelHidden":  {25, 980, 1, 4730},  // 21 allocs, 848 B, 4109 KB today.
	// The equalizer only paints: the frame builds once.
	"Home/Playing":       {30, 1160, 1, 5030}, // 27 allocs, 1136 B, 4370 KB today.
	"Library/Songs/2000": {33, 2060, 1, 5920}, // 28 allocs, 1784 B (as 18 songs), 5144 KB today.
	// The covers' pixels at the size they show.
	"Library/Albums/Thumbnails": {29, 1900, 1, 9590}, // 25 allocs, 1648 B, 8338 KB today.
	// Some 90 covers of 352 px.
	"Home/Feed":     {30, 1160, 1, 55980}, // 26 allocs, 1008 B, 48675 KB today.
	"Playlist/2000": {21, 1170, 1, 6130},  // 18 allocs, 1016 B, 5326 KB today.
	// The sheet's radios and segmented controls, MyGo's, built only while
	// it is open; a disabled switch's Opacity paints a layer (MyGo 0.8).
	"Home/Appearance": {74, 2580, 1, 6160}, // 64 allocs, 2240 B, 5353 KB today, with the background player's switches.
	// The sheet cleans the pasted header once per edit, not per build.
	"Home/SignIn":     {36, 1350, 1, 6240}, // 31 allocs, 1168 B, 5419 KB today.
	"LikedMusic/2000": {20, 1100, 1, 6650}, // 17 allocs, 952 B, 5782 KB today.
	// ListState.Reorder makes each row built a drag source: 14 allocs,
	// MyGo's (list.go's dragFrom), by the rows shown, not the queue's.
	"Queue":      {36, 1460, 1, 4560}, // 31 allocs, 1168 B, 3964 KB today.
	"Queue/2000": {36, 1460, 1, 6170}, // 31 allocs, 1168 B (as 18 songs), 5363 KB today.
}

// frameRuns is how many steady frames a budget averages; they cost the same.
const frameRuns = 10

func TestBudgetFrames(t *testing.T) {
	if budget.Race {
		t.Skip("the race detector allocates on its own")
	}
	for _, pc := range pageCases {
		t.Run(pc.name, func(t *testing.T) {
			want, ok := frameBudgets[pc.name]
			if !ok {
				t.Fatal("no budget: add the page to frameBudgets")
			}
			s := newScreen(t, pc.setup)
			s.steady()
			s.builds = 0
			got := budget.Measure(frameRuns, s.tt.Frame)
			builds := float64(s.builds) / (frameRuns + 1)
			live := retainedKB(t, &s)
			t.Logf("a frame: %.0f allocs, %.0f B, %.2f builds; %d KB live", got.Allocs, got.Bytes, builds, live)
			overBudget(t, "allocs a frame", got.Allocs, want.allocs)
			overBudget(t, "bytes a frame", got.Bytes, want.bytes)
			overBudget(t, "builds a frame", builds, want.builds)
			overBudget(t, "KB live", float64(live), float64(want.liveKB))
		})
	}
}

func overBudget(t *testing.T, what string, got, ceiling float64) {
	t.Helper()
	if got > ceiling {
		t.Errorf("%.2f %s, budget %.2f", got, what, ceiling)
	}
}

// interactionBudget is what an op may cost, input plus settled frames,
// averaged over runs ops after a first one; with perBuild, allocs and bytes
// are per build instead.
type interactionBudget struct {
	allocs, bytes, builds float64
	runs                  int
	perBuild              bool
}

// interactionBudgets are BenchmarkInteractions' ceilings; builds are exact:
// the Tester's clock stands still, so a hover settles its 20 frames, each
// built, at the input's instant. The hero's slow posed thumbnails are held
// per build; hovers, up to 400 ms an op, take fewer runs.
var interactionBudgets = map[string]interactionBudget{
	// The row's fade only paints; its Add to queue button, built while
	// hovered, makes MyGo's ~3.9 KB record of its color's fade.
	"HoverRows":  {36, 11140, 1, 20, false},  // 31 allocs, 9683 B today.
	"HoverCards": {598, 23240, 20, 3, false}, // 520 allocs, 20203 B today.
	"HoverPlay":  {600, 31140, 20, 3, false}, // 522 allocs, 27072 B today, Add to queue's fade as HoverRows'.
	"HoverHero":  {31, 1180, 20, 3, true},    // 26.1 allocs, 1012 B a build today.
	// The placeholder's painted sleeves.
	"HoverHero/Painted": {601, 23290, 20, 3, false}, // 522 allocs, 20245 B today.
	// Rows coming into view, their text laid out anew, then the row the
	// scroll brought under the pointer built hovered; MyGo 0.10's larger elements.
	"ScrollSongs": {435, 46830, 2, 10, false}, // 378 allocs, 40722 B today.
	// 3 builds deleting a letter, 2 typing one: 53 over 21 ops.
	"TypeSearch":  {114, 8130, 2.53, 20, false}, // 99 allocs, 7065 B today.
	"LibraryTabs": {114, 137160, 1, 8, false},   // 99 allocs, 119262 B today, with MyGo 0.10's larger elements.
	// With the other front-end's request and ytmd's work, in this process.
	"remote-event": {79, 6040, 1, 20, false}, // 68 allocs, 5248 B today.
	// The event's 2000 IDs decode, as on any page (remote's Mirror); the
	// page derives only its title's line.
	"QueueEvent":     {2380, 172760, 1, 20, false}, // 2068 allocs, 150223 B today.
	"HoverQueueRows": {38, 9740, 1, 20, false},     // 33 allocs, 8471 B today.
}

func TestBudgetInteractions(t *testing.T) {
	if budget.Race {
		t.Skip("the race detector allocates on its own")
	}
	for _, ic := range interactionCases {
		t.Run(ic.name, func(t *testing.T) {
			want, ok := interactionBudgets[ic.name]
			if !ok {
				t.Fatal("no budget: add the interaction to interactionBudgets")
			}
			s, op := interacting(t, ic.setup, ic.start)
			s.builds = 0
			i := 0
			got := budget.Measure(want.runs, func() {
				op(i)
				i++
			})
			builds := float64(s.builds) / float64(want.runs+1)
			per := "an op"
			if want.perBuild {
				per = "a build"
				got.Allocs, got.Bytes = got.Allocs/builds, got.Bytes/builds
			}
			t.Logf("%s: %.1f allocs, %.0f B; %.2f builds an op", per, got.Allocs, got.Bytes, builds)
			overBudget(t, "allocs "+per, got.Allocs, want.allocs)
			overBudget(t, "bytes "+per, got.Bytes, want.bytes)
			overBudget(t, "builds an op", builds, want.builds)
		})
	}
}

// thumbSource is the placeholder with thumbnailServer art, as YouTube
// Music's, except the playing song (kept): its cover tints the window,
// which would ease to each color as thumbnails load, 20 Tester frames each.
type thumbSource struct {
	*catalog.PlaceholderSource
	kept string
}

func (s thumbSource) song(song *catalog.Song) {
	if song.ID != s.kept {
		song.Art = thumbArt(song.Art)
	}
}

func (s thumbSource) songs(songs []catalog.Song) []catalog.Song {
	for i := range songs {
		s.song(&songs[i])
	}
	return songs
}

func thumbAlbums(albums []catalog.Album) []catalog.Album {
	for i := range albums {
		albums[i].Art = thumbArt(albums[i].Art)
	}
	return albums
}

func (s thumbSource) Search(ctx context.Context, q string) (catalog.Results, error) {
	r, err := s.PlaceholderSource.Search(ctx, q)
	r.Songs, r.Albums = s.songs(r.Songs), thumbAlbums(r.Albums)
	return r, err
}

func (s thumbSource) Home(ctx context.Context) (catalog.Home, error) {
	h, err := s.PlaceholderSource.Home(ctx)
	for _, sh := range h.Shelves {
		for i := range sh.Items {
			it := &sh.Items[i]
			s.song(&it.Song)
			it.Album.Art = thumbArt(it.Album.Art)
			it.Playlist.Art = thumbArt(it.Playlist.Art)
			it.Artist.Art = thumbArt(it.Artist.Art)
		}
	}
	return h, err
}

func (s thumbSource) Explore(ctx context.Context) (catalog.Explore, error) {
	e, err := s.PlaceholderSource.Explore(ctx)
	e.NewReleases, e.Trending = thumbAlbums(e.NewReleases), s.songs(e.Trending)
	return e, err
}

func (s thumbSource) Library(ctx context.Context) (catalog.Library, error) {
	l, err := s.PlaceholderSource.Library(ctx)
	l.Songs, l.Albums = s.songs(l.Songs), thumbAlbums(l.Albums)
	for i := range l.Playlists {
		l.Playlists[i].Art = thumbArt(l.Playlists[i].Art)
	}
	for i := range l.Artists {
		l.Artists[i].Art = thumbArt(l.Artists[i].Art)
	}
	return l, err
}

// thumbScreen shows loc over thumbSource once its thumbnails loaded.
func thumbScreen(loc string) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		// The song ytmd's queue starts at.
		playing := catalog.Placeholder().Songs[0].ID
		a, q := sourceApp(tb, thumbSource{catalog.NewPlaceholderSource(0), playing})
		a.loader.Debounce = 0
		a.router.Push(loc)
		return showApp(tb, a, q)
	}
}

func playingScreen(playing, focused bool) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		a, q, e := playbackApp(tb, &instantResolver{})
		startPlaying(tb, a, q, e)
		a.client.Seek(60)
		a.progress.setFocused(focused)
		if !playing {
			a.client.Pause()
		}
		syncDaemon(tb, q)
		return showApp(tb, a, q)
	}
}

// Idle screens must ask for no frame for longer than any step on them: the
// position's 1 s step while playing, else a few display frames.
const (
	playingQuiet = time.Second + 100*time.Millisecond
	pageQuiet    = 250 * time.Millisecond
)

// idleCases must draw no frame for quiet once settled: an idle window
// draws nothing and frees GPU memory. Playing focused is the control (the
// equalizer moves).
var idleCases = []struct {
	name   string
	screen func(testing.TB) *screen
	quiet  time.Duration
	moves  bool
}{
	{"Paused", playingScreen(false, true), playingQuiet, false},
	{"Playing/focused", playingScreen(true, true), playingQuiet, true},
	{"Home", thumbScreen(pathHome), pageQuiet, false},
	{"Explore", thumbScreen(pathExplore), pageQuiet, false},
	{"Library", thumbScreen(libraryPath(tabAlbums)), pageQuiet, false},
	{"Search", thumbScreen(searchPath("lumen")), pageQuiet, false},
	// It follows the current song, reading which rows show.
	{"Queue", thumbScreen(pathQueue), pageQuiet, false},
	// The next frame is due as the position shown turns 65 s.
	{"Playing/unfocused", playingScreen(true, false), playingQuiet, false},
}

func TestBudgetIdleFrames(t *testing.T) {
	if budget.Race {
		// Its screens load thumbnails against the wall clock, which -race
		// slows past settleLoads' wait; the budgets hook runs it without.
		t.Skip("the race detector slows the loads it waits for")
	}
	for _, tc := range idleCases {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.screen(t)
			s.steady()
			// The equalizer only repaints (Painter.After), which builds
			// nothing: its frames show in the pixels.
			before := slices.Clone(s.tt.Image().Pix)
			s.builds = 0
			s.tt.Advance(tc.quiet)
			moved := s.builds > 0 || s.tt.FramePending() || !bytes.Equal(before, s.tt.Image().Pix)
			switch {
			case moved && !tc.moves:
				t.Errorf("drew while idle: %d builds, frame pending %v", s.builds, s.tt.FramePending())
			case !moved && tc.moves:
				t.Error("drew nothing while the equalizer moves")
			}
		})
	}
}

// framesPerMinute counts the frames a minute of s playing from pos asks
// for, each drawn when the previous one asked.
func framesPerMinute(p *progress, s *api.State, pos float64) int {
	asked := 0
	for end := pos + 60; pos < end; asked++ {
		next := p.nextFrame(s, pos)
		if next <= 0 {
			break
		}
		pos += next.Seconds()
	}
	return asked
}

func TestBudgetPlayingFrames(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		playing, focused, visible bool
		want                      int
	}{
		{"focused", true, true, true, 60},
		{"unfocused", true, false, true, 12},
		{"hidden", true, true, false, 0},
		{"paused", false, true, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := api.State{Playing: tc.playing, Current: "s", Duration: 200}
			var p progress
			p.setFocused(tc.focused)
			p.setShown(tc.visible)
			if got := framesPerMinute(&p, &s, 30); got != tc.want {
				t.Errorf("%d frames a minute, want %d", got, tc.want)
			}
		})
	}
}

func TestBudgetHelpers(t *testing.T) {
	a := helperApp(t)
	for _, tc := range helperCases {
		t.Run(tc.name, func(t *testing.T) {
			i := 0
			budget.Allocs(t, tc.limit, 100, func() {
				tc.call(a, i)
				i++
			})
		})
	}
}

func TestBudgetMemo(t *testing.T) {
	a := helperApp(t)
	for _, tc := range memoCases {
		t.Run(tc.name, func(t *testing.T) {
			budget.Allocs(t, 0, 100, func() { tc.get(a) })
			budget.Allocs(t, tc.miss, 20, func() {
				a.memo = viewMemo{}
				tc.get(a)
			})
		})
	}
}
