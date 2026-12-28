package loader

import (
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/fetchstate"
)

// posts stands in for the UI thread: the test runs queued results itself.
type posts chan func()

// scripted returns a Loader over a catalogtest.Source the test answers,
// with an empty catalog.
func scripted(tb testing.TB) (catalogtest.Source, *Loader, *catalog.Catalog, posts) {
	src, cat, queue := catalogtest.New(tb), catalog.New(nil, nil, nil), make(posts, 16)
	l := New(src, &fetchstate.Registry{}, cat, func(fn func()) { queue <- fn })
	return src, l, cat, queue
}

// held waits for one result and returns it to run later.
func held(t *testing.T, queue posts) func() {
	t.Helper()
	select {
	case fn := <-queue:
		return fn
	case <-time.After(5 * time.Second):
		t.Fatal("no result came back")
		return nil
	}
}

func drain(queue posts) {
	for {
		select {
		case fn := <-queue:
			fn()
		default:
			return
		}
	}
}

func wantState(t *testing.T, l *Loader, res fetchstate.Resource, want fetchstate.State) {
	t.Helper()
	if got := l.fetches.Get(res); got.State != want {
		t.Fatalf("%+v is %d (%v), want %d", res, got.State, got.Err, want)
	}
}

var (
	remote       = fetchstate.Resource{Kind: fetchstate.Album, ID: "remote"}
	remoteAlbum  = catalog.Album{ID: "remote", Title: "Far Signals", Artist: "Nova Static"}
	remoteTracks = []catalog.Song{
		{ID: "far-1", Title: "Carrier Wave", Artist: "Nova Static", AlbumID: "remote"},
		{ID: "far-2", Title: "Dead Air", Artist: "Nova Static", AlbumID: "remote"},
	}
)

func TestShowFetchesOnce(t *testing.T) {
	src, l, cat, queue := scripted(t)
	wantState(t, l, remote, fetchstate.Idle)
	l.Show(remote)
	call := src.Next(t, nil, "album", "remote")
	wantState(t, l, remote, fetchstate.Loading)
	if !l.IsBusy() {
		t.Error("not busy while fetching")
	}
	call.Reply <- catalogtest.Reply{Album: remoteAlbum, Songs: remoteTracks}
	held(t, queue)()
	wantState(t, l, remote, fetchstate.Loaded)
	if _, ok := cat.Album("remote"); !ok || len(cat.AlbumTracks("remote")) != 2 {
		t.Error("the album did not join the catalog")
	}
	if call.Ctx.Err() == nil || l.IsBusy() {
		t.Error("the finished fetch's context is still live")
	}
	// Fetched once per session: showing it again asks nothing.
	l.Show(fetchstate.Resource{})
	l.Show(remote)
	src.None(t, nil, 30*time.Millisecond)
}

// An artist's page joins the catalog with its music, which then plays and
// opens like the rest.
func TestShowArtist(t *testing.T) {
	src, l, cat, queue := scripted(t)
	res := fetchstate.Resource{Kind: fetchstate.Artist, ID: "UCnova"}
	l.Show(res)
	page := catalog.ArtistPage{
		Artist: catalog.Artist{ID: "UCnova", Name: "Nova Static"}, Songs: remoteTracks,
		Albums: []catalog.Album{remoteAlbum},
	}
	src.Next(t, nil, "artist", "UCnova").Reply <- catalogtest.Reply{Artist: page}
	held(t, queue)()
	wantState(t, l, res, fetchstate.Loaded)
	got, ok := cat.Artist("UCnova")
	_, hasAlbum := cat.Album(remoteAlbum.ID)
	_, hasSong := cat.Song(remoteTracks[0].ID)
	if !ok || got.Artist.Name != "Nova Static" || !hasAlbum || !hasSong {
		t.Errorf("artist %+v, %v; album %v, song %v in the catalog", got, ok, hasAlbum, hasSong)
	}
	l.Show(fetchstate.Resource{Kind: fetchstate.Artist, ID: "UCgone"})
	src.Next(t, nil, "artist", "UCgone").Reply <- catalogtest.Reply{Err: catalog.ErrNotFound}
	held(t, queue)()
	wantState(t, l, fetchstate.Resource{Kind: fetchstate.Artist, ID: "UCgone"}, fetchstate.Missing)
}

func TestLeavingCancels(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.Show(remote)
	first := src.Next(t, nil, "album", "remote")
	// The result is already posted when the page is left; showing the page
	// again refetches.
	stale := remoteAlbum
	stale.Title = "Stale Signals"
	first.Reply <- catalogtest.Reply{Album: stale, Songs: remoteTracks}
	finish := held(t, queue)
	l.Show(HomeRes)
	home := src.Next(t, nil, "home", "")
	if first.Ctx.Err() == nil {
		t.Fatal("leaving the page left its fetch running")
	}
	wantState(t, l, remote, fetchstate.Idle)
	l.Show(remote)
	second := src.Next(t, nil, "album", "remote")
	if home.Ctx.Err() == nil {
		t.Fatal("leaving Home left its fetch running")
	}
	finish()
	if _, ok := cat.Album("remote"); ok {
		t.Fatal("a canceled fetch's result was kept")
	}
	wantState(t, l, remote, fetchstate.Loading)
	// A late failure of the page left is dropped too.
	home.Reply <- catalogtest.Reply{Err: errors.New("late")}
	drain(queue)
	wantState(t, l, HomeRes, fetchstate.Idle)
	second.Reply <- catalogtest.Reply{Album: remoteAlbum, Songs: remoteTracks}
	held(t, queue)()
	if album, _ := cat.Album("remote"); album.Title != "Far Signals" {
		t.Errorf("kept %q", album.Title)
	}
}

func TestFailedThenRetry(t *testing.T) {
	src, l, cat, queue := scripted(t)
	res := fetchstate.Resource{Kind: fetchstate.Playlist, ID: "remote-list"}
	l.Show(res)
	src.Next(t, nil, "playlist", res.ID).Reply <- catalogtest.Reply{Err: errors.New("network is down")}
	held(t, queue)()
	if fetch := l.fetches.Get(res); fetch.State != fetchstate.Failed || fetch.Err == nil || fetch.Err.Error() != "network is down" {
		t.Fatalf("state %+v", fetch)
	}
	// A failure is not retried behind the user's back.
	src.None(t, nil, 30*time.Millisecond)

	l.Retry(res)
	wantState(t, l, res, fetchstate.Loading)
	playlist := catalog.Playlist{ID: res.ID, Name: "Night Shift", Songs: []string{"far-1"}}
	src.Next(t, nil, "playlist", res.ID).Reply <- catalogtest.Reply{Playlist: playlist, Songs: remoteTracks[:1]}
	held(t, queue)()
	if got, ok := cat.Playlist(res.ID); !ok || got.Name != "Night Shift" {
		t.Errorf("playlist not kept: %+v", got)
	}

	// Leaving a failed page and coming back tries again too.
	other := fetchstate.Resource{Kind: fetchstate.Playlist, ID: "other"}
	l.Show(other)
	src.Next(t, nil, "playlist", "other").Reply <- catalogtest.Reply{Err: errors.New("timeout")}
	held(t, queue)()
	l.Show(HomeRes)
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{}
	held(t, queue)()
	l.Show(other)
	src.Next(t, nil, "playlist", "other").Reply <- catalogtest.Reply{Err: catalog.ErrNotFound}
	held(t, queue)()
	wantState(t, l, other, fetchstate.Missing)
	// Missing is final: not asked again.
	l.Show(HomeRes)
	l.Show(other)
	src.None(t, nil, 30*time.Millisecond)
}

func TestFetchThen(t *testing.T) {
	src, l, _, queue := scripted(t)
	playlist := func(id string) fetchstate.Resource {
		return fetchstate.Resource{Kind: fetchstate.Playlist, ID: id}
	}
	mix, other := playlist("mix"), playlist("other")
	var ran []string
	then := func(name string) func() { return func() { ran = append(ran, name) } }
	wantRan := func(want ...string) {
		t.Helper()
		if !slices.Equal(ran, want) {
			t.Fatalf("ran %q, want %q", ran, want)
		}
	}
	loaded := func(id string) catalogtest.Reply { return catalogtest.Reply{Playlist: catalog.Playlist{ID: id}} }

	// Only the last one asked runs; the page shown fetches on.
	l.Show(HomeRes)
	home := src.Next(t, nil, "home", "")
	l.FetchThen(other, then("other"))
	src.Next(t, nil, "playlist", "other")
	l.FetchThen(mix, then("mix"))
	wantState(t, l, other, fetchstate.Idle)
	src.Next(t, nil, "playlist", "mix").Reply <- loaded("mix")
	held(t, queue)()
	wantRan("mix")
	wantState(t, l, HomeRes, fetchstate.Loading)
	home.Reply <- catalogtest.Reply{}
	held(t, queue)()
	wantState(t, l, HomeRes, fetchstate.Loaded)

	// Fetched before, it runs at once; a failure runs it too.
	l.FetchThen(mix, then("again"))
	wantRan("mix", "again")
	l.FetchThen(other, then("failed"))
	src.Next(t, nil, "playlist", "other").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	wantRan("mix", "again", "failed")
	wantState(t, l, other, fetchstate.Failed)

	// A page shown meanwhile has a fetch of its own, which goes on once
	// another is asked for.
	l.FetchThen(other, then("dropped"))
	src.Next(t, nil, "playlist", "other")
	l.Show(other)
	page := src.Next(t, nil, "playlist", "other")
	l.FetchThen(mix, then("last"))
	wantState(t, l, other, fetchstate.Loading)
	page.Reply <- loaded("other")
	held(t, queue)()
	wantState(t, l, other, fetchstate.Loaded)
	wantRan("mix", "again", "failed", "last")
}

// In another language, what shows refetches now and the rest when it next
// shows; the account's is the session's.
func TestForgetAll(t *testing.T) {
	src, l, cat, queue := scripted(t)
	library := fetchstate.Resource{Kind: fetchstate.Library}
	l.fetches.Set(library, fetchstate.Fetch{State: fetchstate.Loaded})
	answer := func(kind, id string, r catalogtest.Reply) {
		t.Helper()
		src.Next(t, nil, kind, id).Reply <- r
		held(t, queue)()
	}
	l.Show(ExploreRes)
	answer("explore", "", catalogtest.Reply{})
	l.Show(HomeRes)
	answer("home", "", catalogtest.Reply{Home: catalog.Home{Moods: []catalog.Mood{{Name: "Relax", ID: "relax"}}}})
	l.Show(MoodRes(catalog.MoodHome, "relax"))
	answer("mood", "1/relax", catalogtest.Reply{})
	l.ShowLyrics("s1")
	answer("lyrics", "s1", catalogtest.Reply{Lyrics: catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "la"}}}})
	l.wanted = "moon"
	l.RetrySearch("moon")
	answer("search", "moon", catalogtest.Reply{Results: catalog.Results{Songs: remoteTracks}})

	l.ForgetAll()
	if len(l.Found().Results.Songs) != 0 || len(cat.Lyrics("s1").Lines) != 0 {
		t.Error("what was found or sung stays")
	}
	// Home's moods come with Home.
	asked := map[string]bool{}
	for range 3 {
		call := <-src.Calls
		asked[call.Kind] = true
		call.Reply <- catalogtest.Reply{}
		held(t, queue)()
	}
	if !asked["home"] || !asked["lyrics"] || !asked["search"] {
		t.Errorf("asked for %v", asked)
	}
	wantState(t, l, HomeRes, fetchstate.Loaded)
	wantState(t, l, library, fetchstate.Loaded)
	wantState(t, l, ExploreRes, fetchstate.Idle)
	src.None(t, nil, 30*time.Millisecond)
}

func TestFeedsKeptUnique(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.Show(HomeRes)
	albumItem := catalog.Item{Kind: catalog.ItemAlbum, Album: remoteAlbum}
	mix := catalog.Item{Kind: catalog.ItemPlaylist, Playlist: catalog.Playlist{ID: "mix", Name: "Mix"}}
	home := catalog.Home{Shelves: []catalog.Shelf{
		{Title: "Picks", Items: []catalog.Item{{Kind: catalog.ItemSong, Song: remoteTracks[0]}}},
		// Feeds repeat items.
		{Title: "New", Items: []catalog.Item{albumItem, albumItem, mix}},
	}}
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{Home: home}
	held(t, queue)()
	if got := l.Home().Shelves; len(got) != 2 || len(got[1].Items) != 2 {
		t.Fatalf("home %+v", got)
	}
	_, song := cat.Song("far-1")
	_, album := cat.Album("remote")
	_, playlist := cat.Playlist("mix")
	if !song || !album || !playlist || len(cat.LibraryPlaylists()) != 0 {
		t.Error("the feed's music did not join the catalog, or joined the library")
	}

	l.Show(ExploreRes)
	moods := []catalog.Mood{{Name: "Night drive", ID: "night"}, {Name: "Night drive", ID: "night"}, {Name: "Chill"}}
	src.Next(t, nil, "explore", "").Reply <- catalogtest.Reply{Explore: catalog.Explore{
		Moods: moods, Trending: []catalog.Song{remoteTracks[1], remoteTracks[1]},
	}}
	held(t, queue)()
	if explore := l.Explore(); len(explore.Moods) != 2 || len(explore.Trending) != 1 {
		t.Errorf("explore %+v", explore)
	}
	if _, ok := cat.Song("far-2"); !ok {
		t.Error("the chart did not join the catalog")
	}

	// A feed kept from elsewhere counts as fetched.
	l.KeepHome(catalog.Home{Shelves: []catalog.Shelf{{Items: []catalog.Item{mix, mix}}}})
	wantState(t, l, HomeRes, fetchstate.Loaded)
	if count := len(l.Home().Shelves[0].Items); count != 1 {
		t.Errorf("kept %d items", count)
	}
}

func TestForget(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.Show(HomeRes)
	call := src.Next(t, nil, "home", "")
	// Shown: refetched at once.
	l.Forget(HomeRes)
	if call.Ctx.Err() == nil {
		t.Fatal("forgetting the feed left its fetch running")
	}
	call.Reply <- catalogtest.Reply{}
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{}
	held(t, queue)()
	wantState(t, l, HomeRes, fetchstate.Loaded)
	// Not shown: refetched when next shown.
	l.Show(fetchstate.Resource{})
	l.Forget(HomeRes)
	wantState(t, l, HomeRes, fetchstate.Idle)
	src.None(t, nil, 50*time.Millisecond)
	l.Show(HomeRes)
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{}
	held(t, queue)()
	wantState(t, l, HomeRes, fetchstate.Loaded)
}

var (
	relaxRes = MoodRes(catalog.MoodHome, "relax")
	focusRes = MoodRes(catalog.MoodHome, "focus")
	chillRes = MoodRes(catalog.MoodExplore, "chill")

	moodyHome = catalog.Home{Moods: []catalog.Mood{{Name: "Relax", ID: "relax"}, {Name: "Focus", ID: "focus"}}}
)

// moodReply answers a mood with a shelf of a playlist, twice.
func moodReply(id string) catalogtest.Reply {
	it := catalog.Item{Kind: catalog.ItemPlaylist, Playlist: catalog.Playlist{ID: id, Name: id}}
	return catalogtest.Reply{Home: catalog.Home{Shelves: []catalog.Shelf{{Title: id, Items: []catalog.Item{it, it}}}}}
}

// A mood's shelves join the catalog as the home feed's do; its page's own
// params tell it from another page's.
func TestShowMood(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.KeepHome(moodyHome)
	for _, tc := range []struct {
		res  fetchstate.Resource
		call string
	}{{relaxRes, "1/relax"}, {chillRes, "2/chill"}} {
		l.Show(tc.res)
		src.Next(t, nil, "mood", tc.call).Reply <- moodReply("PL" + tc.res.ID)
		held(t, queue)()
		wantState(t, l, tc.res, fetchstate.Loaded)
		if shelves := l.Mood(tc.res); len(shelves) != 1 || len(shelves[0].Items) != 1 {
			t.Errorf("%+v: shelves %+v", tc.res, shelves)
		}
		if _, ok := cat.Playlist("PL" + tc.res.ID); !ok {
			t.Errorf("%+v: its playlist is not in the catalog", tc.res)
		}
	}
	// Back to All, and to a mood kept, ask nothing.
	l.Show(HomeRes)
	l.Show(relaxRes)
	src.None(t, nil, 30*time.Millisecond)
}

// Quick changes end with the last mood: the others' fetches are canceled,
// their results dropped, and a failure is fetched again by Retry.
func TestLastMoodWins(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.KeepHome(moodyHome)
	l.Show(relaxRes)
	relax := src.Next(t, nil, "mood", "1/relax")
	relax.Reply <- moodReply("PLrelax")
	late := held(t, queue)
	l.Show(focusRes)
	focus := src.Next(t, nil, "mood", "1/focus")
	late()
	if relax.Ctx.Err() == nil || l.Mood(relaxRes) != nil {
		t.Error("the mood left was kept")
	}
	wantState(t, l, relaxRes, fetchstate.Idle)
	focus.Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	wantState(t, l, focusRes, fetchstate.Failed)
	l.Retry(focusRes)
	src.Next(t, nil, "mood", "1/focus").Reply <- moodReply("PLfocus")
	held(t, queue)()
	wantState(t, l, focusRes, fetchstate.Loaded)
}

// Only the last keptMoods moods are kept, one shown again the newest.
func TestShowMoodKeepsTheLast(t *testing.T) {
	src, l, _, queue := scripted(t)
	mood := func(i int) fetchstate.Resource { return MoodRes(catalog.MoodExplore, strconv.Itoa(i)) }
	show := func(i int) {
		t.Helper()
		l.Show(mood(i))
		src.Next(t, nil, "mood", "2/"+strconv.Itoa(i)).Reply <- moodReply("PL" + strconv.Itoa(i))
		held(t, queue)()
	}
	for i := range keptMoods {
		show(i)
	}
	l.Show(mood(0))
	show(keptMoods)
	wantState(t, l, mood(0), fetchstate.Loaded)
	wantState(t, l, mood(1), fetchstate.Idle)
	if l.Mood(mood(1)) != nil || len(l.moods) != keptMoods || len(l.moodsKept) != keptMoods {
		t.Errorf("%d moods kept, %d listed; want %d", len(l.moods), len(l.moodsKept), keptMoods)
	}
	show(1)
}

// Forgetting Home, as another account signs in, forgets its moods: one
// shown gives way to Home, whose fetch follows. Explore's stay, as Explore
// does, and another page's fetch goes on.
func TestForgetHomeMoods(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.KeepHome(moodyHome)
	l.KeepMood(relaxRes, nil)
	l.KeepMood(chillRes, nil)
	l.Show(focusRes)
	focus := src.Next(t, nil, "mood", "1/focus")
	l.Forget(HomeRes)
	if focus.Ctx.Err() == nil {
		t.Error("the mood's fetch goes on")
	}
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{Home: moodyHome}
	held(t, queue)()
	wantState(t, l, HomeRes, fetchstate.Loaded)
	wantState(t, l, relaxRes, fetchstate.Idle)
	wantState(t, l, focusRes, fetchstate.Idle)
	wantState(t, l, chillRes, fetchstate.Loaded)

	l.Show(remote)
	album := src.Next(t, nil, "album", "remote")
	l.Forget(HomeRes)
	if album.Ctx.Err() != nil {
		t.Error("forgetting Home canceled the page shown")
	}
	src.None(t, nil, 30*time.Millisecond)
}

func TestSearchDebouncesAndCancels(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.Debounce = 200 * time.Millisecond
	l.Search("o")
	l.Search("or")
	start := time.Now()
	l.Search("orb")
	l.Search("orb")
	// Typing a word asks once, for the word, after the debounce.
	call := src.Next(t, nil, "search", "orb")
	if elapsed := time.Since(start); elapsed < l.Debounce {
		t.Errorf("searched %v after typing, before the debounce", elapsed)
	}
	l.Debounce = 0
	call.Reply <- catalogtest.Reply{Results: catalog.Results{Songs: remoteTracks[:1]}}
	held(t, queue)()
	if found := l.Found(); found.Query != "orb" || len(found.Results.Songs) != 1 {
		t.Fatalf("found %+v", found)
	}
	if _, ok := cat.Song("far-1"); !ok {
		t.Error("a song found did not join the catalog")
	}
	// Searching for the shown query asks nothing.
	l.Search("orb")
	src.None(t, nil, 30*time.Millisecond)

	// A newer query cancels the search in flight even with its result
	// posted; the last results stay until the new ones arrive.
	l.Search("orbi")
	call = src.Next(t, nil, "search", "orbi")
	call.Reply <- catalogtest.Reply{Results: catalog.Results{Songs: remoteTracks}}
	finish := held(t, queue)
	l.Search("orbit")
	if call.Ctx.Err() == nil {
		t.Error("a newer query left the old search running")
	}
	finish()
	if found := l.Found(); found.Query != "orb" {
		t.Errorf("a canceled search's results were kept, for %q", found.Query)
	}
	src.Next(t, nil, "search", "orbit").Reply <- catalogtest.Reply{}
	held(t, queue)()
	if found := l.Found(); found.Query != "orbit" || !found.Results.IsEmpty() {
		t.Errorf("found %+v", found)
	}
}

// SearchNow skips the debounce, and the Search that follows it asks no more.
func TestSearchNow(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.Debounce = time.Hour
	l.Search("orb")
	l.SearchNow("orbit ")
	l.Search("orbit")
	src.Next(t, nil, "search", "orbit").Reply <- catalogtest.Reply{}
	held(t, queue)()
	if found := l.Found(); found.Query != "orbit" || l.IsBusy() {
		t.Errorf("found %+v, busy %t", found, l.IsBusy())
	}
	// Found already, or none.
	l.SearchNow("orbit")
	l.SearchNow("")
	src.None(t, nil, 30*time.Millisecond)
}

func TestSuggest(t *testing.T) {
	src, l, _, queue := scripted(t)
	want := func(when string, want ...string) {
		t.Helper()
		if got := l.Suggestions(); !slices.Equal(got, want) {
			t.Errorf("%s: suggested %q, want %q", when, got, want)
		}
	}
	// Blank text asks nothing; a word asks once, after the debounce.
	l.Debounce = 200 * time.Millisecond
	l.Suggest(" ")
	l.Suggest("周")
	start := time.Now()
	l.Suggest("周杰")
	l.Suggest("周杰 ")
	call := src.Next(t, nil, "suggestions", "周杰")
	if elapsed := time.Since(start); elapsed < l.Debounce {
		t.Errorf("asked %v after typing, before the debounce", elapsed)
	}
	l.Debounce = 0
	call.Reply <- catalogtest.Reply{Suggestions: []string{"周杰倫", "周杰倫精選", "周杰倫"}}
	held(t, queue)()
	want("answered, repeats dropped", "周杰倫", "周杰倫精選")

	// Typed on, the last stay, and an answer for the older text, even one
	// posted, never shows.
	l.Suggest("周杰倫")
	call = src.Next(t, nil, "suggestions", "周杰倫")
	call.Reply <- catalogtest.Reply{Suggestions: []string{"late"}}
	finish := held(t, queue)
	l.Suggest("周杰倫 稻")
	if call.Ctx.Err() == nil {
		t.Error("typing on left the old request running")
	}
	finish()
	want("a late answer", "周杰倫", "周杰倫精選")

	// A failure suggests nothing.
	src.Next(t, nil, "suggestions", "周杰倫 稻").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	want("failed")

	// Blank text cancels and clears.
	l.Suggest("orb")
	src.Next(t, nil, "suggestions", "orb").Reply <- catalogtest.Reply{Suggestions: []string{"orbit"}}
	held(t, queue)()
	want("answered", "orbit")
	l.Suggest("orbi")
	call = src.Next(t, nil, "suggestions", "orbi")
	call.Reply <- catalogtest.Reply{Suggestions: []string{"late"}}
	finish = held(t, queue)
	l.Suggest("")
	finish()
	want("cleared")
	if call.Ctx.Err() == nil || l.IsBusy() {
		t.Error("clearing left the request running")
	}
}

// Leaving cancels a request still in its debounce.
func TestStopSuggestions(t *testing.T) {
	src, l, _, _ := scripted(t)
	l.Debounce = 20 * time.Millisecond
	l.Suggest("orb")
	l.Stop()
	src.None(t, nil, 50*time.Millisecond)
	if l.IsBusy() {
		t.Error("still busy once stopped")
	}
}

func TestSearchErrorThenRetry(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.Debounce = 0
	l.Search("zzz")
	src.Next(t, nil, "search", "zzz").Reply <- catalogtest.Reply{Err: errors.New("rate limited")}
	held(t, queue)()
	if found := l.Found(); found.FailedQuery != "zzz" || found.Err == nil || found.Query != "" {
		t.Fatalf("found %+v", found)
	}
	l.RetrySearch("zzz")
	if found := l.Found(); found.FailedQuery != "" {
		t.Error("still failed while retrying")
	}
	src.Next(t, nil, "search", "zzz").Reply <- catalogtest.Reply{}
	held(t, queue)()
	if found := l.Found(); found.Query != "zzz" {
		t.Fatalf("found %+v", found)
	}

	// Leaving search cancels the pending one and drops its answer.
	l.Debounce = time.Hour
	l.Search("zzzz")
	l.Search("")
	if l.IsBusy() {
		t.Error("search still pending after leaving search")
	}
	l.Debounce = 0
	l.Search("late")
	call := src.Next(t, nil, "search", "late")
	l.Stop()
	if call.Ctx.Err() == nil || l.IsBusy() {
		t.Error("Stop left the search running")
	}
	call.Reply <- catalogtest.Reply{Results: catalog.Results{Songs: remoteTracks}}
	drain(queue)
	if found := l.Found(); found.Query != "zzz" {
		t.Errorf("a canceled search's results were kept, for %q", found.Query)
	}
}

func TestRetryFailed(t *testing.T) {
	src, l, _, queue := scripted(t)
	l.Debounce = 0
	// Nothing failed: nothing is asked.
	l.RetryFailed()
	src.None(t, nil, 30*time.Millisecond)

	l.Show(remote)
	src.Next(t, nil, "album", "remote").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.Search("zzz")
	src.Next(t, nil, "search", "zzz").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.RetryFailed()
	wantState(t, l, remote, fetchstate.Loading)
	src.Take(t, nil, "album remote", "search zzz")
	drain(queue)

	// What failed but no longer shows waits to be shown again.
	l.Stop()
	l.Show(remote)
	src.Next(t, nil, "album", "remote").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.Search("zzz")
	src.Next(t, nil, "search", "zzz").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.Show(HomeRes)
	src.Next(t, nil, "home", "").Reply <- catalogtest.Reply{}
	held(t, queue)()
	l.Search("")
	l.RetryFailed()
	src.None(t, nil, 30*time.Millisecond)
}

var songLyrics = catalog.Lyrics{
	Lines:   []catalog.LyricLine{{Text: "Carrier wave", Start: 1, End: 3}, {Text: "Dead air", Start: 3, End: 5}},
	Source:  "Source: Nova Static",
	IsTimed: true,
}

// Lyrics shown are fetched once, into the catalog; none are Missing.
func TestShowLyrics(t *testing.T) {
	src, l, cat, queue := scripted(t)
	gen := cat.Gen()
	l.ShowLyrics("far-1")
	call := src.Next(t, nil, "lyrics", "far-1")
	wantState(t, l, LyricsRes("far-1"), fetchstate.Loading)
	if !l.IsBusy() {
		t.Error("not busy while fetching lyrics")
	}
	call.Reply <- catalogtest.Reply{Lyrics: songLyrics}
	held(t, queue)()
	wantState(t, l, LyricsRes("far-1"), fetchstate.Loaded)
	if got := cat.Lyrics("far-1"); got.Source != songLyrics.Source || len(got.Lines) != 2 || cat.Gen() != gen {
		t.Errorf("catalog has %+v (gen %d, was %d)", got, cat.Gen(), gen)
	}

	l.ShowLyrics("far-2")
	src.Next(t, nil, "lyrics", "far-2").Reply <- catalogtest.Reply{}
	held(t, queue)()
	wantState(t, l, LyricsRes("far-2"), fetchstate.Missing)
	l.ShowLyrics("far-3")
	src.Next(t, nil, "lyrics", "far-3").Reply <- catalogtest.Reply{Err: catalog.ErrNotFound}
	held(t, queue)()
	wantState(t, l, LyricsRes("far-3"), fetchstate.Missing)

	// Fetched once per session, none too.
	l.ShowLyrics("")
	l.ShowLyrics("far-1")
	l.ShowLyrics("far-2")
	src.None(t, nil, 30*time.Millisecond)
}

// Only the last keptLyrics songs' lyrics fetches are kept, a song fetched
// again the newest: the oldest forgotten fetch again as they show.
func TestShowLyricsKeepsTheLast(t *testing.T) {
	src, l, cat, queue := scripted(t)
	show := func(id string, reply catalogtest.Reply) {
		t.Helper()
		l.ShowLyrics(id)
		src.Next(t, nil, "lyrics", id).Reply <- reply
		held(t, queue)()
	}
	song := func(i int) string { return "song-" + strconv.Itoa(i) }
	show(song(0), catalogtest.Reply{Lyrics: songLyrics})
	show(song(1), catalogtest.Reply{})
	show(song(2), catalogtest.Reply{Err: errors.New("offline")})
	for i := 3; i < keptLyrics; i++ {
		show(song(i), catalogtest.Reply{Lyrics: songLyrics})
	}
	wantState(t, l, LyricsRes(song(0)), fetchstate.Loaded)
	show(song(2), catalogtest.Reply{Lyrics: songLyrics})

	show(song(keptLyrics), catalogtest.Reply{Lyrics: songLyrics})
	wantState(t, l, LyricsRes(song(0)), fetchstate.Idle)
	if len(cat.Lyrics(song(0)).Lines) != 0 {
		t.Error("the oldest song's lyrics stay")
	}
	show(song(keptLyrics+1), catalogtest.Reply{Lyrics: songLyrics})
	show(song(keptLyrics+2), catalogtest.Reply{Lyrics: songLyrics})
	wantState(t, l, LyricsRes(song(1)), fetchstate.Idle)
	wantState(t, l, LyricsRes(song(3)), fetchstate.Idle)
	wantState(t, l, LyricsRes(song(2)), fetchstate.Loaded)
	if len(l.lyricsKept) != keptLyrics {
		t.Errorf("%d songs' lyrics kept, want %d", len(l.lyricsKept), keptLyrics)
	}
	show(song(0), catalogtest.Reply{Lyrics: songLyrics})
}

// Another song's lyrics cancel the fetch of the song left, which shows
// again with a fetch of its own.
func TestShowLyricsCancels(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.ShowLyrics("far-1")
	first := src.Next(t, nil, "lyrics", "far-1")
	first.Reply <- catalogtest.Reply{Lyrics: songLyrics}
	finish := held(t, queue)
	l.ShowLyrics("far-2")
	second := src.Next(t, nil, "lyrics", "far-2")
	if first.Ctx.Err() == nil {
		t.Fatal("the song left kept its fetch running")
	}
	wantState(t, l, LyricsRes("far-1"), fetchstate.Idle)
	finish()
	if len(cat.Lyrics("far-1").Lines) != 0 {
		t.Fatal("a canceled fetch's lyrics were kept")
	}
	l.Stop()
	if second.Ctx.Err() == nil || l.IsBusy() {
		t.Fatal("Stop left the lyrics' fetch running")
	}
	l.ShowLyrics("far-1")
	src.Next(t, nil, "lyrics", "far-1")
}

// Failed lyrics stay failed while shown, until RetryLyrics or RetryFailed.
func TestLyricsFailedThenRetry(t *testing.T) {
	src, l, cat, queue := scripted(t)
	l.ShowLyrics("far-1")
	src.Next(t, nil, "lyrics", "far-1").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	wantState(t, l, LyricsRes("far-1"), fetchstate.Failed)
	l.ShowLyrics("far-1")
	src.None(t, nil, 30*time.Millisecond)

	l.RetryLyrics()
	wantState(t, l, LyricsRes("far-1"), fetchstate.Loading)
	src.Next(t, nil, "lyrics", "far-1").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.RetryFailed()
	src.Next(t, nil, "lyrics", "far-1").Reply <- catalogtest.Reply{Lyrics: songLyrics}
	held(t, queue)()
	wantState(t, l, LyricsRes("far-1"), fetchstate.Loaded)
	if len(cat.Lyrics("far-1").Lines) != 2 {
		t.Error("the retry's lyrics did not join the catalog")
	}

	// Hidden lyrics wait to be shown again.
	l.ShowLyrics("far-2")
	src.Next(t, nil, "lyrics", "far-2").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	held(t, queue)()
	l.ShowLyrics("")
	l.RetryLyrics()
	l.RetryFailed()
	src.None(t, nil, 30*time.Millisecond)
	l.ShowLyrics("far-2")
	src.Next(t, nil, "lyrics", "far-2")
}
