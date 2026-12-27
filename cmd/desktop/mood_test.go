package main

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/loader"

	"github.com/egoist/mygo/ui"
)

// moodyHome is remoteHome with two moods.
func moodyHome() catalog.Home {
	h := remoteHome()
	h.Moods = []catalog.Mood{{Name: "Relax", ID: "relax"}, {Name: "Focus", ID: "focus"}}
	return h
}

// moodReply answers a mood with shelves of playlists: enough to scroll.
func moodReply(name string) reply {
	shelves := make([]catalog.Shelf, 6)
	for i := range shelves {
		id := name + " " + strconv.Itoa(i)
		shelves[i] = catalog.Shelf{Title: id + " shelf", Items: []catalog.Item{
			{Kind: catalog.ItemPlaylist, Playlist: catalog.Playlist{ID: "PL" + id, Name: id + " mix", Owner: "Lan"}},
			{Kind: catalog.ItemPlaylist, Playlist: catalog.Playlist{ID: "PLb" + id, Name: id + " tape", Owner: "Lan"}},
		}}
	}
	return reply{Home: catalog.Home{Shelves: shelves}}
}

// homeChips returns Home's chips, and those chosen; the panel's tabs are
// radio buttons too.
func homeChips(tt *ui.Tester) (names, chosen []string) {
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleRadio || info.Name == "Up next" || info.Name == "Lyrics" {
			continue
		}
		names = append(names, info.Name)
		if info.Checked {
			chosen = append(chosen, info.Name)
		}
	}
	return names, chosen
}

func wantChip(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if names, chosen := homeChips(tt); !slices.Equal(chosen, []string{name}) {
		t.Errorf("chip %q chosen of %q, want %q", chosen, names, name)
	}
}

// Home's chips are the feed's moods after All: one shows its shelves in
// place of the feed, the last of quick changes too, and All the feed
// again without asking.
func TestHomeMoods(t *testing.T) {
	src, a, q, tt := feedApp(t, moodyHome())
	if got, _ := homeChips(tt); !slices.Equal(got, []string{"All", "Relax", "Focus"}) {
		t.Fatalf("chips %q", got)
	}
	wantChip(t, tt, "All")

	click(t, tt, "Relax")
	relax := src.Next(t, tt.Frame, "mood", "1/relax")
	wantChip(t, tt, "Relax")
	if !tt.HasText("Loading…") || tt.HasText("Fresh picks") {
		t.Errorf("loading a mood, texts %q", tt.Texts())
	}
	click(t, tt, "Focus")
	focus := src.Next(t, tt.Frame, "mood", "1/focus")
	if !canceled(relax) {
		t.Error("the mood left goes on loading")
	}
	relax.Reply <- moodReply("Relax")
	answer(t, tt, q, focus, moodReply("Focus"))
	wantTexts(t, tt, "Focus 0 shelf", "Focus 0 mix")
	if tt.HasText("Relax 0 shelf") || tt.HasText("Fresh picks") {
		t.Errorf("the last mood does not show alone, texts %q", tt.Texts())
	}

	click(t, tt, "All")
	frames(tt, 1)
	wantTexts(t, tt, "Fresh picks")
	wantChip(t, tt, "All")
	click(t, tt, "Focus")
	frames(tt, 1)
	wantTexts(t, tt, "Focus 0 shelf")

	// Home comes back as it was left.
	a.router.Push(pathExplore)
	answer(t, tt, q, src.Next(t, tt.Frame, "explore", ""), reply{})
	click(t, tt, "Back")
	frames(tt, 1)
	wantTexts(t, tt, "Focus 0 shelf")
	wantChip(t, tt, "Focus")
	src.None(t, tt.Frame, 50*time.Millisecond)
}

// A feed without moods, as an older ytmd's, has no chips.
func TestHomeWithoutMoods(t *testing.T) {
	_, _, _, tt := feedApp(t, remoteHome())
	if got, _ := homeChips(tt); len(got) != 0 {
		t.Errorf("chips %q", got)
	}
}

// A mood that fails, as an older ytmd refuses its method, says so under
// the chips; Retry asks again, and All still shows the feed.
func TestHomeMoodFails(t *testing.T) {
	src, _, q, tt := feedApp(t, moodyHome())
	click(t, tt, "Relax")
	answer(t, tt, q, src.Next(t, tt.Frame, "mood", "1/relax"), reply{Err: api.ErrInvalid})
	if names, _ := homeChips(tt); !tt.HasText("Couldn’t load your home") || !tt.HasText(ytmdFailed) || len(names) != 3 {
		t.Fatalf("no error, texts %q", tt.Texts())
	}
	click(t, tt, "Retry")
	answer(t, tt, q, src.Next(t, tt.Frame, "mood", "1/relax"), reply{})
	if !tt.HasText("Nothing to recommend yet") {
		t.Errorf("no empty state, texts %q", tt.Texts())
	}
	click(t, tt, "All")
	frames(tt, 1)
	wantTexts(t, tt, "Fresh picks")
}

// Another account's Home replaces the one shown, its moods' shelves too.
func TestHomeMoodsOfAnotherAccount(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	a.loader.KeepHome(moodyHome())
	frames(tt, 2)
	click(t, tt, "Relax")
	answer(t, tt, q, src.Next(t, tt.Frame, "mood", "1/relax"), moodReply("Ada"))
	wantTexts(t, tt, "Ada 0 shelf")

	a.session.ApplyAccount(api.AccountEvent{Account: catalog.Account{Name: "Grace", ID: "grace"}, SignedIn: true, Switched: true})
	calls := src.Take(t, tt.Frame, "library", "playlist LM", "home")
	frames(tt, 1)
	if names, _ := homeChips(tt); tt.HasText("Ada 0 shelf") || len(names) != 0 {
		t.Errorf("Ada's shelves show, texts %q", tt.Texts())
	}
	calls["library"].Reply <- reply{}
	calls["playlist LM"].Reply <- reply{}
	theirs := moodyHome()
	theirs.Moods = theirs.Moods[1:]
	answer(t, tt, q, calls["home"], reply{Home: theirs})
	settleLoads(t, tt, a, q)
	wantTexts(t, tt, "Fresh picks")
	wantChip(t, tt, "All")
}

// exploring shows Explore with all its sections, or without those named.
func exploring(t *testing.T, change func(e *catalog.Explore)) (catalogtest.Source, *app, posts, *ui.Tester) {
	t.Helper()
	src, a, q := scriptedApp(t)
	a.loader.Forget(loader.ExploreRes)
	tt := newTester(a)
	a.router.Push(pathExplore)
	call := src.Next(t, tt.Frame, "explore", "")
	explore, err := catalog.NewPlaceholderSource(0).Explore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	change(&explore)
	answer(t, tt, q, call, reply{Explore: explore})
	return src, a, q, tt
}

// A mood's page has the mood's name and shelves; Back and Forward find it
// as it was left, scrolled, without asking again.
func TestMoodPage(t *testing.T) {
	src, a, q, tt := exploring(t, func(*catalog.Explore) {})
	click(t, tt, "Chill")
	const path = "/mood/mood-chill?name=Chill"
	call := src.Next(t, tt.Frame, "mood", "2/mood-chill")
	if a.router.Location() != path || a.router.Title() != "Chill" || !tt.HasText("Loading…") {
		t.Fatalf("at %q, titled %q, texts %q", a.router.Location(), a.router.Title(), tt.Texts())
	}
	answer(t, tt, q, call, moodReply("Chill"))
	wantTexts(t, tt, "Chill", "Chill 0 shelf", "Chill 1 tape")

	tt.Scroll(600, 400, 0, 700)
	frames(tt, 2)
	at := find(t, tt, "Chill 2 shelf").Y
	click(t, tt, "Chill 2 tape")
	wantPath(t, a, playlistPath("PLbChill 2"))
	answer(t, tt, q, src.Next(t, tt.Frame, "playlist", "PLbChill 2"), reply{})
	click(t, tt, "Back")
	settle(t, tt, "the mood's page back", func() bool { r, ok := tt.Find("Chill 2 shelf"); return ok && r.Y == at })
	click(t, tt, "Back")
	wantPath(t, a, pathExplore)
	click(t, tt, "Forward")
	settle(t, tt, "the mood's page forward", func() bool { r, ok := tt.Find("Chill 2 shelf"); return ok && r.Y == at })
	src.None(t, tt.Frame, 50*time.Millisecond)
}

// Opened without Explore, as its location may be, a mood's page still has
// its name; it fails, retries and may hold nothing.
func TestMoodPageStates(t *testing.T) {
	src, a, q := scriptedApp(t)
	a.fetches.Set(loader.ExploreRes, fetchstate.Fetch{})
	tt := newTester(a)
	a.router.Push(moodPath(&catalog.Mood{Name: "R&B / Soul", ID: "a/b%3D"}))
	answer(t, tt, q, src.Next(t, tt.Frame, "mood", "2/a/b%3D"), reply{Err: errors.New("offline")})
	if a.router.Title() != "R&B / Soul" || !tt.HasText("Couldn’t load “R&B / Soul”") || !tt.HasText(ytmdFailed) {
		t.Fatalf("title %q, texts %q", a.router.Title(), tt.Texts())
	}
	click(t, tt, "Retry")
	answer(t, tt, q, src.Next(t, tt.Frame, "mood", "2/a/b%3D"), reply{})
	wantTexts(t, tt, "R&B / Soul", "Nothing here yet")
}

// A shelf of many cards loads the covers near the view, the others as it
// scrolls to them.
func TestLongShelfLoadsCoversNearby(t *testing.T) {
	long := catalog.Shelf{Title: "Long shelf"}
	for i := range 50 {
		id := "long-" + strconv.Itoa(i)
		long.Items = append(long.Items, catalog.Item{Kind: catalog.ItemPlaylist, Playlist: catalog.Playlist{
			ID: id, Name: id, Art: thumbArt(catalog.Art(id)),
		}})
	}
	a, q := testApp(t)
	a.loader.KeepMood(loader.MoodRes(catalog.MoodExplore, "long"), []catalog.Shelf{long})
	a.router.Push(moodPath(&catalog.Mood{Name: "Long", ID: "long"}))
	tt := newTester(a)
	settleLoads(t, tt, a, q)
	frames(tt, 2)
	settleLoads(t, tt, a, q)
	isLoaded := func(i int) bool {
		px := int(math.Ceil(float64(th.Layout.Sized().Card * artScale)))
		return a.art.Get(string(long.Items[i].Playlist.Art), px) != nil
	}
	// Asking loads it, so each is asked of once.
	if !isLoaded(1) || isLoaded(30) {
		t.Fatal("want the second cover loaded, and not the thirty-first")
	}
	settleLoads(t, tt, a, q)
	card := find(t, tt, "long-1")
	tt.Scroll(card.X+10, card.Y+10, 20000, 0)
	frames(tt, 2)
	settleLoads(t, tt, a, q)
	if !isLoaded(49) {
		t.Error("the last cover is not loaded once in view")
	}
}

// Each of Explore's tiles brings its section into view and the focus to
// it, whence Tab goes on into it.
func TestExploreTiles(t *testing.T) {
	_, a, _, tt := exploring(t, func(e *catalog.Explore) {
		// So that every section can reach the top.
		e.Moods = slices.Concat(e.Moods, []catalog.Mood{{Name: "Last mood", ID: "last"}})
	})
	tt.SetSize(1040, 420)
	frames(tt, 2)
	for _, tc := range []struct {
		tile, section string
		first         string
	}{
		{"New releases", "New albums & singles", a.loader.Explore().NewReleases[0].Title},
		{"Charts", "Trending", rowLabel(a.loader.Explore().Trending[0])},
		{"Moods & genres", "Moods & genres", "Chill"},
	} {
		tt.Scroll(600, 300, 0, -5000)
		frames(tt, 2)
		clickAccess(t, tt, ui.RoleButton, tc.tile)
		tt.Advance(2 * time.Second)
		frames(tt, 2)
		region, ok := tt.AccessByRole(ui.RoleRegion, tc.section)
		if !ok || region.Bounds.Y < 0 || region.Bounds.Y > 120 {
			t.Errorf("%s: its section is at %v, %v", tc.tile, region.Bounds, ok)
		}
		tt.Key(0, ui.KeyTab)
		if !tt.Focused(tc.first) {
			t.Errorf("%s: Tab does not reach %q", tc.tile, tc.first)
		}
	}
	wantPath(t, a, pathExplore)
}

// A tile whose section is empty is not shown, nor any without sections.
func TestExploreTilesHide(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(e *catalog.Explore)
		tiles  []string
	}{
		{"no releases", func(e *catalog.Explore) { e.NewReleases = nil }, []string{"Charts", "Moods & genres"}},
		{"no chart", func(e *catalog.Explore) { e.Trending = nil }, []string{"New releases", "Moods & genres"}},
		{"no moods", func(e *catalog.Explore) { e.Moods = nil }, []string{"New releases", "Charts"}},
		{"nothing", func(e *catalog.Explore) { *e = catalog.Explore{} }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, tt := exploring(t, tc.change)
			var tiles []string
			for _, name := range []string{"New releases", "Charts", "Moods & genres"} {
				if _, ok := tt.AccessByRole(ui.RoleButton, name); ok {
					tiles = append(tiles, name)
				}
			}
			if !slices.Equal(tiles, tc.tiles) {
				t.Errorf("tiles %q, want %q", tiles, tc.tiles)
			}
		})
	}
}
