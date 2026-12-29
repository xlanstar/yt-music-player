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

// frameBudgets are BenchmarkPages' ceilings, live KB some 15% over today's.
var frameBudgets = map[string]frameBudget{
	"Home":              {30, 1160, 1, 4460}, // 26 allocs, 1008 B, 3873 KB today.
	"Explore":           {11, 540, 1, 3910},  // 9 allocs, 464 B, 3395 KB today.
	"Mood":              {17, 1270, 1, 3530}, // 15 allocs, 1104 B, 3071 KB today.
	"Library/Playlists": {27, 1500, 1, 2770}, // 23 allocs, 1296 B, 2408 KB today.
	"Library/Songs":     {33, 2060, 1, 3850}, // 28 allocs, 1800 B, 3346 KB today.
	"Library/Albums":    {29, 1900, 1, 2850}, // 25 allocs, 1648 B, 2471 KB today.
	"Library/Artists":   {29, 1880, 1, 2840}, // 25 allocs, 1632 B, 2462 KB today.
	"Album":             {24, 1320, 1, 2450}, // 21 allocs, 1144 B, 2139 KB today, one the artist's link's.
	"Playlist":          {21, 1170, 1, 3090}, // 20 allocs, 1096 B, 2615 KB today.
	"Artist":            {15, 670, 1, 2970},  // 13 allocs, 576 B, 2577 KB today.
	"LikedMusic":        {20, 1100, 1, 2830}, // 19 allocs, 1032 B, 2454 KB today.
	"Search":            {18, 1220, 1, 2580}, // 15 allocs, 1056 B, 2241 KB today, with an artist's card.
	"Home/PanelHidden":  {25, 980, 1, 4280},  // 21 allocs, 848 B, 3719 KB today.
	"Home/Lyrics":       {30, 1160, 1, 4420}, // 26 allocs, 1008 B, 3838 KB today.
	// The equalizer only paints: the frame builds once.
	"Home/Playing":       {30, 1160, 1, 4460}, // 27 allocs, 1136 B, 3876 KB today.
	"Library/Songs/2000": {33, 2060, 1, 5220}, // 28 allocs, 1800 B (as 18 songs), 4532 KB today.
	// The covers' pixels at the size they show.
	"Library/Albums/Thumbnails": {29, 1900, 1, 9020}, // 25 allocs, 1648 B, 7840 KB today.
	// Some 90 cards, the covers near the view loaded: all would take 48 MB.
	// Each of Home's chips takes 2 allocs.
	"Home/Feed": {30, 1160, 1, 14900}, // 27 allocs, 1024 B, 12923 KB today.
	// 290 cards: all would take 184 MB.
	"Mood/Feed": {17, 1270, 1, 29300}, // 15 allocs, 1104 B, 25477 KB today.
	// The page's covers and those of Home artwork's memory keeps, not
	// all those MyGo's states of Home keep (releaseBitmap).
	"Library/Playlists/AfterFeed": {27, 1500, 1, 29400}, // 24 allocs, 1312 B, 25556 KB today.
	"Playlist/2000":               {21, 1170, 1, 5470},  // 20 allocs, 1096 B, 4855 KB today.
	// The sheet's radios and segmented controls, MyGo's, built only while
	// it is open; a disabled switch's Opacity paints a layer (MyGo 0.8).
	"Home/Appearance": {87, 2800, 1, 5780}, // 76 allocs, 2432 B, 5028 KB today, with 10 presets and the background player's switches.
	"LikedMusic/2000": {20, 1100, 1, 5960}, // 19 allocs, 1032 B, 5285 KB today.
	// ListState.Reorder makes each row built a drag source: 14 allocs,
	// MyGo's (list.go's dragFrom), by the rows shown, not the queue's.
	"Queue":      {36, 1460, 1, 3890}, // 31 allocs, 1184 B, 3375 KB today.
	"Queue/2000": {36, 1460, 1, 5490}, // 31 allocs, 1184 B (as 18 songs), 4771 KB today.
	// Home builds hidden behind it, keeping its state: Home's allocations.
	// Their live KB varies between runs since songs carry their artist's ID.
	"Cover":        {30, 1160, 1, 4380}, // 26 allocs, 1008 B, 3303 to 3806 KB today.
	"Cover/Lyrics": {30, 1160, 1, 4260}, // 26 allocs, 1008 B, 3179 to 3702 KB today.
	// Home/PanelHidden's: Home behind it, no panel.
	"LyricsView": {25, 980, 1, 3460}, // 21 allocs, 848 B, 3002 KB today.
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
			s := showPage(t, pc.name, pc.setup)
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
	"HoverRows":  {36, 9930, 1, 20, false},   // 31 allocs, 8628 B today.
	"HoverCards": {598, 23240, 20, 3, false}, // 520 allocs, 20160 B today.
	"HoverPlay":  {600, 31140, 20, 3, false}, // 522 allocs, 27072 B today, Add to queue's fade as HoverRows'.
	"HoverHero":  {31, 1180, 20, 3, true},    // 26 allocs, 1009 B a build today.
	// The placeholder's painted sleeves.
	"HoverHero/Painted": {601, 23290, 20, 3, false}, // 520 allocs, 20160 B today.
	// Rows coming into view, their text laid out anew, then the row the
	// scroll brought under the pointer built hovered.
	"ScrollSongs": {435, 29630, 2, 10, false}, // 371 allocs, 25765 B today.
	// 3 builds deleting a letter, 2 typing one: 53 over 21 ops.
	// With the suggestions listed, and new ones asked for at each letter.
	"TypeSearch":  {141, 8610, 2.53, 20, false}, // 122 allocs, 7487 B today.
	"LibraryTabs": {114, 52500, 1, 8, false},    // 106 allocs, 45652 B today.
	// With the other front-end's request and ytmd's work, in this process.
	"remote-event": {79, 3880, 1, 20, false}, // 68 allocs, 3370 B today.
	// The event's 2000 IDs decode, as on any page (remote's Mirror); the
	// page derives only its title's line.
	"QueueEvent":     {2380, 172760, 1, 20, false}, // 2069 allocs, 150169 B today.
	"HoverQueueRows": {38, 8370, 1, 20, false},     // 33 allocs, 7277 B today.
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

// onLyricsTab shows show's panel at the Lyrics tab, loaded.
func onLyricsTab(show func(testing.TB) *screen) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		s := show(tb)
		s.a.panel.tab = tabLyrics
		settleLoads(tb, s.tt, s.a, s.q)
		return s
	}
}

// inFull shows show's song in view.
func inFull(view fullView, show func(testing.TB) *screen) func(testing.TB) *screen {
	return func(tb testing.TB) *screen {
		s := show(tb)
		s.a.enterFull(view, false)
		settleLoads(tb, s.tt, s.a, s.q)
		return s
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
	{"Lyrics/Paused", onLyricsTab(playingScreen(false, true)), playingQuiet, false},
	{"Cover/Paused", inFull(fullCover, playingScreen(false, true)), playingQuiet, false},
	{"Cover/Lyrics/Paused", inFull(fullCover, onLyricsTab(playingScreen(false, true))), playingQuiet, false},
	{"Cover/Playing/focused", inFull(fullCover, playingScreen(true, true)), playingQuiet, true},
	{"Playing/focused", playingScreen(true, true), playingQuiet, true},
	{"Home", thumbScreen(pathHome), pageQuiet, false},
	{"Explore", thumbScreen(pathExplore), pageQuiet, false},
	// It reads which cards are near the view.
	{"Mood", func(tb testing.TB) *screen { return newScreen(tb, useFeedMood) }, pageQuiet, false},
	{"Library", thumbScreen(libraryPath(tabAlbums)), pageQuiet, false},
	{"Search", thumbScreen(searchPath("lumen")), pageQuiet, false},
	{"Artist", thumbScreen(artistPath("lumen-drive")), pageQuiet, false},
	// It follows the current song, reading which rows show.
	{"Queue", thumbScreen(pathQueue), pageQuiet, false},
	// The next frame is due as the position shown turns 65 s.
	{"Playing/unfocused", playingScreen(true, false), playingQuiet, false},
	{"Cover/Playing/unfocused", inFull(fullCover, playingScreen(true, false)), playingQuiet, false},
	// Nothing shows the position: only the next line's start, at 62 s.
	{"LyricsView/Playing/focused", inFull(fullLyrics, playingScreen(true, true)), playingQuiet, false},
	{"LyricsView/Paused", inFull(fullLyrics, playingScreen(false, true)), playingQuiet, false},
	{"LyricsView/Untimed/Playing", inFull(fullLyrics, untimedPlayingScreen), playingQuiet, false},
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
			before := slices.Clone(wholeFrame(s.tt).Pix)
			s.builds = 0
			s.tt.Advance(tc.quiet)
			moved := s.builds > 0 || s.tt.FramePending() || !bytes.Equal(before, wholeFrame(s.tt).Pix)
			switch {
			case moved && !tc.moves:
				t.Errorf("drew while idle: %d builds, frame pending %v", s.builds, s.tt.FramePending())
			case !moved && tc.moves:
				t.Error("drew nothing while the equalizer moves")
			case tc.moves && s.builds > 1:
				// The position's step builds; the equalizer only repaints.
				t.Errorf("%d builds in %v, more than the position's step", s.builds, tc.quiet)
			}
		})
	}
}

// framesPerMinute counts the frames a minute of s playing from pos asks
// for, each drawn when the previous one asked.
func framesPerMinute(p *progress, s *api.State, pos float64) int {
	asked := 0
	for end := pos + 60; pos < end; asked++ {
		next := p.nextFrame(s, pos, 0, true)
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
