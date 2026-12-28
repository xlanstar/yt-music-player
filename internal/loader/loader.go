// Package loader fetches what pages show (albums, playlists, artists, the
// home and explore feeds, their moods, search results) and the lyrics shown
// from a Source. Only the shown page and lyrics fetch, and what is about to
// play (FetchThen), each resource once per session, lyrics while among the
// last keptLyrics songs' and moods among the last keptMoods; leaving them
// cancels their fetch and drops its result.
//
// A Loader belongs to the UI thread, which owns the catalog. Fetches run
// on goroutines that call only the Source; results are stored on the UI
// thread through post.
package loader

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/job"

	"github.com/rs/zerolog/log"
)

// Feed resources; feeds have no ID.
var (
	HomeRes    = fetchstate.Resource{Kind: fetchstate.Home}
	ExploreRes = fetchstate.Resource{Kind: fetchstate.Explore}
)

// LyricsRes is the fetch of a song's lyrics: Loaded ones are the
// catalog's (Catalog.Lyrics), Missing ones none.
func LyricsRes(songID string) fetchstate.Resource {
	return fetchstate.Resource{Kind: fetchstate.Lyrics, ID: songID}
}

// keptLyrics is how many songs' lyrics fetches the loader keeps: they come
// as songs play, for as long as the app runs.
const keptLyrics = 16

// MoodRes is the fetch of one of page's moods, whose shelves are Mood's.
func MoodRes(page catalog.MoodPage, id string) fetchstate.Resource {
	kind := fetchstate.ExploreMood
	if page == catalog.MoodHome {
		kind = fetchstate.HomeMood
	}
	return fetchstate.Resource{Kind: kind, ID: id}
}

// keptMoods is how many moods' shelves the loader keeps: one of Explore's
// may hold hundreds of playlists.
const keptMoods = 8

// errNoLyrics records lyrics without lines as Missing.
var errNoLyrics = fmt.Errorf("loader: %w: no lyrics", catalog.ErrNotFound)

// SearchDebounce is how long typing must pause before a search, so a word
// sends one request rather than one per letter.
const SearchDebounce = 250 * time.Millisecond

// Found is the state of search: the last query that completed with its
// Results, and the last query that failed with its Err.
type Found struct {
	Query       string
	Results     catalog.Results
	FailedQuery string
	Err         error
}

// Source is where the pages' music comes from: a catalog.Source, or ytmd
// through remote.Client. Methods are called off the UI thread.
type Source interface {
	Search(ctx context.Context, query string) (catalog.Results, error)
	SearchSuggestions(ctx context.Context, text string) ([]string, error)
	Album(ctx context.Context, id string) (catalog.Album, []catalog.Song, error)
	Playlist(ctx context.Context, id string) (catalog.Playlist, []catalog.Song, error)
	Artist(ctx context.Context, id string) (catalog.ArtistPage, error)
	Home(ctx context.Context) (catalog.Home, error)
	Explore(ctx context.Context) (catalog.Explore, error)
	Mood(ctx context.Context, page catalog.MoodPage, id string) ([]catalog.Shelf, error)
	Lyrics(ctx context.Context, songID string) (catalog.Lyrics, error)
}

// Loader fetches the pages' resources and searches.
type Loader struct {
	src     Source
	fetches *fetchstate.Registry
	cat     *catalog.Catalog
	post    func(func())

	// Debounce is how long Search and Suggest wait for typing to pause.
	// Tests lengthen it because the race detector slows typing past it.
	Debounce time.Duration

	// page fetches the shown page's resource, lyrics the lyrics shown, and
	// next FetchThen's.
	page, lyrics, next slot
	// lyricsKept are the songs whose lyrics fetches are kept, oldest first.
	lyricsKept []string
	home       catalog.Home
	explore    catalog.Explore
	// moods are the shelves of moodsKept, oldest shown first.
	moods     map[fetchstate.Resource][]catalog.Shelf
	moodsKept []fetchstate.Resource

	// searchJob runs the debounce, then the source's search for
	// pendingQuery. wanted is the search page's query, "" off it.
	searchJob    job.Job
	pendingQuery string
	wanted       string
	found        Found

	// suggestJob runs the debounce, then the source's suggestions for
	// suggestFor, the text typed; suggestions are the last that came.
	suggestJob  job.Job
	suggestFor  string
	suggestions []string
}

// slot fetches the one resource of its kind shown, zero none.
type slot struct {
	shown fetchstate.Resource
	job   job.Job
}

// New returns a Loader that fetches from src into cat and records each
// fetch in fetches. post runs a func on the UI thread; it is first called
// only once the app shows or searches something.
func New(src Source, fetches *fetchstate.Registry, cat *catalog.Catalog, post func(func())) *Loader {
	return &Loader{src: src, fetches: fetches, cat: cat, post: post, Debounce: SearchDebounce}
}

// Show fetches res, the shown page's resource (zero for none), and
// cancels the fetch of the page left. A failed resource is fetched again.
func (l *Loader) Show(res fetchstate.Resource) {
	if _, ok := l.moods[res]; ok {
		l.moodsKept, _ = keepLast(l.moodsKept, res, keptMoods)
	}
	l.show(&l.page, res)
}

// Retry refetches res, the shown page's resource.
func (l *Loader) Retry(res fetchstate.Resource) { l.fetchIn(&l.page, res, nil) }

// RetryFailed fetches again what failed and is still shown: the page's
// resource, the lyrics and the search page's query, as when the computer
// is back online.
func (l *Loader) RetryFailed() {
	for _, s := range [...]*slot{&l.page, &l.lyrics} {
		if s.shown != (fetchstate.Resource{}) && l.fetches.Get(s.shown).State == fetchstate.Failed {
			l.fetchIn(s, s.shown, nil)
		}
	}
	if l.found.Err != nil && l.found.FailedQuery == l.wanted {
		l.RetrySearch(l.wanted)
	}
}

// show fetches res in s unless fetched before or failed, and cancels s's
// fetch of the resource left.
func (l *Loader) show(s *slot, res fetchstate.Resource) {
	if res != s.shown {
		l.stop(s)
		s.shown = res
	}
	if res == (fetchstate.Resource{}) {
		return
	}
	switch state := l.fetches.Get(res).State; {
	case state == fetchstate.Idle, state == fetchstate.Failed,
		// Another slot's, which may stop it.
		state == fetchstate.Loading && !s.job.IsRunning():
		l.fetchIn(s, res, nil)
	}
}

// fetchIn fetches res in s, in place of what s fetched, then runs then, if
// any, unless stopped.
func (l *Loader) fetchIn(s *slot, res fetchstate.Resource, then func()) {
	l.stop(s)
	s.shown = res
	l.fetches.Set(res, fetchstate.Fetch{State: fetchstate.Loading})
	src := l.src
	s.job.Run(l.post,
		func(ctx context.Context) (func(*Loader), error) { return fetch(ctx, src, res) },
		func(keep func(*Loader), err error) {
			l.finish(res, keep, err)
			if then != nil {
				then()
			}
		})
}

// stop cancels s's fetch in flight and forgets it, so its resource
// refetches when shown again.
func (l *Loader) stop(s *slot) {
	if !s.job.IsRunning() {
		return
	}
	s.job.Stop()
	for _, other := range [...]*slot{&l.page, &l.next} {
		if other.shown == s.shown && other.job.IsRunning() {
			return
		}
	}
	l.fetches.Set(s.shown, fetchstate.Fetch{})
}

// Forget makes res refetch: now if its page is shown, else when it next
// is. Home's moods go with it, one shown giving way to Home.
func (l *Loader) Forget(res fetchstate.Resource) {
	isShown := res == l.page.shown
	if res == HomeRes {
		if l.page.shown.Kind == fetchstate.HomeMood {
			l.stop(&l.page)
			isShown = true
		}
		for _, mood := range l.home.Moods {
			l.dropMood(MoodRes(catalog.MoodHome, mood.ID))
		}
	}
	if isShown {
		l.Retry(res)
		return
	}
	l.fetches.Set(res, fetchstate.Fetch{})
}

// ForgetAll makes everything refetch, as in another language: what shows
// now, the rest when it next shows.
func (l *Loader) ForgetAll() {
	for _, s := range [...]*slot{&l.page, &l.lyrics, &l.next} {
		l.stop(s)
	}
	for res := range l.fetches.All() {
		switch res.Kind {
		case fetchstate.Account, fetchstate.Library, fetchstate.Liked: // the session's
		default:
			l.fetches.Set(res, fetchstate.Fetch{})
		}
	}
	for _, songID := range l.lyricsKept {
		l.cat.DropLyrics(songID)
	}
	l.lyricsKept, l.moods, l.moodsKept = nil, nil, nil
	switch res := l.page.shown; res.Kind {
	case 0:
	case fetchstate.HomeMood:
		l.Retry(HomeRes)
	default:
		l.Retry(res)
	}
	l.RetryLyrics()
	l.searchJob.Stop()
	l.found = Found{}
	l.Suggest("")
	if l.wanted != "" {
		l.RetrySearch(l.wanted)
	}
}

// FetchThen fetches res, whatever page shows, unless fetched before, then
// runs fn, also if that failed: res's Fetch says. Only the last call's fn
// runs, because only the last clicked playlist should play.
func (l *Loader) FetchThen(res fetchstate.Resource, fn func()) {
	l.stop(&l.next)
	switch l.fetches.Get(res).State {
	case fetchstate.Loaded, fetchstate.Missing:
		fn()
	default:
		l.fetchIn(&l.next, res, fn)
	}
}

// fetch runs off the UI thread; keep stores the result on the UI thread.
func fetch(ctx context.Context, src Source, res fetchstate.Resource) (keep func(*Loader), err error) {
	switch res.Kind {
	case fetchstate.Album:
		album, tracks, err := src.Album(ctx, res.ID)
		return func(l *Loader) { l.cat.AddAlbum(album, tracks) }, err
	case fetchstate.Playlist:
		playlist, songs, err := src.Playlist(ctx, res.ID)
		return func(l *Loader) { l.cat.Add(songs, nil, []catalog.Playlist{playlist}) }, err
	case fetchstate.Artist:
		page, err := src.Artist(ctx, res.ID)
		return func(l *Loader) { l.cat.AddArtist(page) }, err
	case fetchstate.Home:
		home, err := src.Home(ctx)
		return func(l *Loader) { l.KeepHome(home) }, err
	case fetchstate.Explore:
		explore, err := src.Explore(ctx)
		return func(l *Loader) { l.KeepExplore(explore) }, err
	case fetchstate.HomeMood, fetchstate.ExploreMood:
		page := catalog.MoodExplore
		if res.Kind == fetchstate.HomeMood {
			page = catalog.MoodHome
		}
		shelves, err := src.Mood(ctx, page, res.ID)
		return func(l *Loader) { l.KeepMood(res, shelves) }, err
	case fetchstate.Lyrics:
		lyrics, err := src.Lyrics(ctx, res.ID)
		if err == nil && len(lyrics.Lines) == 0 {
			err = errNoLyrics
		}
		return func(l *Loader) { l.cat.AddLyrics(res.ID, lyrics) }, err
	default:
		return nil, errors.New("loader: nothing to fetch")
	}
}

func (l *Loader) finish(res fetchstate.Resource, keep func(*Loader), err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		log.Debug().Stringer("kind", res.Kind).Str("id", res.ID).Msg("fetch found nothing")
		l.fetches.Set(res, fetchstate.Fetch{State: fetchstate.Missing})
	case err != nil:
		log.Debug().Stringer("kind", res.Kind).Str("id", res.ID).Err(err).Msg("fetch failed")
		l.fetches.Set(res, fetchstate.Fetch{State: fetchstate.Failed, Err: err})
	default:
		keep(l)
		l.fetches.Set(res, fetchstate.Fetch{State: fetchstate.Loaded})
	}
	if res.Kind == fetchstate.Lyrics {
		l.keepLyrics(res.ID)
	}
}

// keepLyrics keeps songID's lyrics fetch as the newest, and forgets the
// oldest past keptLyrics: shown again, its lyrics fetch again.
func (l *Loader) keepLyrics(songID string) {
	kept, oldest := keepLast(l.lyricsKept, songID, keptLyrics)
	l.lyricsKept = kept
	if oldest != "" {
		l.cat.DropLyrics(oldest)
		l.fetches.Set(LyricsRes(oldest), fetchstate.Fetch{})
	}
}

// keepLast makes item the last of kept, in place, and returns with it the
// first if there are then more than n, zero otherwise.
func keepLast[T comparable](kept []T, item T, n int) (last []T, dropped T) {
	if i := slices.Index(kept, item); i >= 0 {
		kept = slices.Delete(kept, i, i+1)
	}
	kept = append(kept, item)
	if len(kept) > n {
		dropped = kept[0]
		kept = slices.Delete(kept, 0, 1)
	}
	return kept, dropped
}

// KeepMood stores shelves as res's, loaded, as KeepHome does the home
// feed's. It forgets the mood shown longest ago past keptMoods, which
// fetches again when shown.
func (l *Loader) KeepMood(res fetchstate.Resource, shelves []catalog.Shelf) {
	if l.moods == nil {
		l.moods = map[fetchstate.Resource][]catalog.Shelf{}
	}
	l.moods[res] = l.keepShelves(shelves)
	l.fetches.Set(res, fetchstate.Fetch{State: fetchstate.Loaded})
	kept, oldest := keepLast(l.moodsKept, res, keptMoods)
	l.moodsKept = kept
	if oldest != (fetchstate.Resource{}) {
		l.dropMood(oldest)
	}
}

func (l *Loader) dropMood(res fetchstate.Resource) {
	delete(l.moods, res)
	l.moodsKept = slices.DeleteFunc(l.moodsKept, func(kept fetchstate.Resource) bool { return kept == res })
	l.fetches.Set(res, fetchstate.Fetch{})
}

// Mood returns the fetched shelves of a mood, by its MoodRes; see Home.
func (l *Loader) Mood(res fetchstate.Resource) []catalog.Shelf { return l.moods[res] }

// ShowLyrics follows the song whose lyrics show ("" none): it fetches
// them unless fetched before, and cancels the fetch of the song left. A
// failed fetch stays failed until RetryLyrics, or the song shows again:
// the Desktop calls it every build.
func (l *Loader) ShowLyrics(songID string) {
	var res fetchstate.Resource
	if songID != "" {
		res = LyricsRes(songID)
	}
	if res != l.lyrics.shown {
		l.show(&l.lyrics, res)
	}
}

// RetryLyrics refetches the lyrics shown.
func (l *Loader) RetryLyrics() {
	if l.lyrics.shown != (fetchstate.Resource{}) {
		l.fetchIn(&l.lyrics, l.lyrics.shown, nil)
	}
}

// Home returns the fetched home feed. A refetch replaces its slices;
// nothing changes them in place.
func (l *Loader) Home() *catalog.Home { return &l.home }

// Explore returns the fetched explore feed; see Home.
func (l *Loader) Explore() *catalog.Explore { return &l.explore }

// KeepHome stores home as the loaded home feed and adds its music to the
// catalog, so its items play and open like the rest. It drops repeated
// items: the UI keys items by Key, which must be unique among siblings.
func (l *Loader) KeepHome(home catalog.Home) {
	home.Shelves = l.keepShelves(home.Shelves)
	home.Moods = Unique(home.Moods, catalog.Mood.Key)
	l.home = home
	l.fetches.Set(HomeRes, fetchstate.Fetch{State: fetchstate.Loaded})
}

func (l *Loader) keepShelves(shelves []catalog.Shelf) []catalog.Shelf {
	for i := range shelves {
		shelves[i].Items = Unique(shelves[i].Items, func(item catalog.Item) string { return item.Key() })
	}
	l.cat.Add(shelfMusic(shelves))
	return shelves
}

// KeepExplore stores explore as the loaded explore feed; see KeepHome.
func (l *Loader) KeepExplore(explore catalog.Explore) {
	explore.Moods = Unique(explore.Moods, catalog.Mood.Key)
	explore.NewReleases = Unique(explore.NewReleases, func(album catalog.Album) string { return album.ID })
	explore.Trending = Unique(explore.Trending, func(song catalog.Song) string { return song.ID })
	l.explore = explore
	l.cat.Add(explore.Trending, explore.NewReleases, nil)
	l.fetches.Set(ExploreRes, fetchstate.Fetch{State: fetchstate.Loaded})
}

// Unique removes items whose key repeats an earlier item's, in place.
func Unique[T any, K comparable](items []T, key func(T) K) []T {
	seen := make(map[K]struct{}, len(items))
	return slices.DeleteFunc(items, func(item T) bool {
		k := key(item)
		if _, ok := seen[k]; ok {
			return true
		}
		seen[k] = struct{}{}
		return false
	})
}

// shelfMusic returns new slices because the catalog may change them as it
// adds them.
func shelfMusic(shelves []catalog.Shelf) (songs []catalog.Song, albums []catalog.Album, playlists []catalog.Playlist) {
	// Counted first so each slice is allocated once; items are read in
	// place, as each holds every kind.
	var count [catalog.ItemArtist + 1]int
	for _, shelf := range shelves {
		for i := range shelf.Items {
			if kind := shelf.Items[i].Kind; int(kind) < len(count) {
				count[kind]++
			}
		}
	}
	songs = make([]catalog.Song, 0, count[catalog.ItemSong])
	albums = make([]catalog.Album, 0, count[catalog.ItemAlbum])
	playlists = make([]catalog.Playlist, 0, count[catalog.ItemPlaylist])
	for _, shelf := range shelves {
		for i := range shelf.Items {
			switch item := &shelf.Items[i]; item.Kind {
			case catalog.ItemSong:
				songs = append(songs, item.Song)
			case catalog.ItemAlbum:
				albums = append(albums, item.Album)
			case catalog.ItemPlaylist:
				playlists = append(playlists, item.Playlist)
			}
		}
	}
	return songs, albums, playlists
}

// Search follows the search page's trimmed query as it changes: it
// searches once typing pauses, and cancels a search no longer wanted
// ("" means no search page). A failed search stays failed until
// RetrySearch or the next Search.
func (l *Loader) Search(query string) {
	l.wanted = query
	switch {
	case query == "" || query == l.found.Query:
		l.searchJob.Stop()
	case l.searchJob.IsRunning() && query == l.pendingQuery:
	default:
		l.startSearch(query, l.Debounce)
	}
}

// SearchNow is Search without debounce, for a query picked rather than
// typed.
func (l *Loader) SearchNow(query string) {
	query = strings.TrimSpace(query)
	l.wanted = query
	if query == "" || query == l.found.Query {
		l.searchJob.Stop()
		return
	}
	l.startSearch(query, 0)
}

// RetrySearch searches for query without debounce.
func (l *Loader) RetrySearch(query string) { l.startSearch(query, 0) }

func (l *Loader) startSearch(query string, delay time.Duration) {
	l.pendingQuery = query
	l.found.FailedQuery, l.found.Err = "", nil
	src := l.src
	l.searchJob.Run(l.post,
		func(ctx context.Context) (catalog.Results, error) {
			return debounced(ctx, delay, func() (catalog.Results, error) { return src.Search(ctx, query) })
		},
		func(results catalog.Results, err error) { l.finishSearch(query, results, err) })
}

// debounced asks once delay passed, unless ctx ends first.
func debounced[T any](ctx context.Context, delay time.Duration, ask func() (T, error)) (T, error) {
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			var none T
			return none, ctx.Err()
		case <-timer.C:
		}
	}
	return ask()
}

func (l *Loader) finishSearch(query string, results catalog.Results, err error) {
	if err != nil {
		log.Debug().Str("query", query).Err(err).Msg("search failed")
		l.found.FailedQuery, l.found.Err = query, err
		return
	}
	l.found.Query, l.found.Results = query, results
	// Playing a found song or opening a found album looks it up in the
	// catalog.
	l.cat.Add(results.Songs, results.Albums, nil)
}

// Suggest follows the text typed in the search field: it fetches the
// searches that complete it once typing pauses, and drops those of text no
// longer there. Blank text, as once a search is picked, has none.
func (l *Loader) Suggest(text string) {
	text = strings.TrimSpace(text)
	if text == l.suggestFor {
		return
	}
	l.suggestFor = text
	if text == "" {
		l.suggestJob.Stop()
		l.suggestions = nil
		return
	}
	src, delay := l.src, l.Debounce
	l.suggestJob.Run(l.post,
		func(ctx context.Context) ([]string, error) {
			return debounced(ctx, delay, func() ([]string, error) { return src.SearchSuggestions(ctx, text) })
		},
		func(suggestions []string, err error) {
			if err != nil {
				log.Debug().Err(err).Msg("search suggestions failed")
				suggestions = nil
			}
			l.suggestions = Unique(suggestions, func(s string) string { return s })
		})
}

// Suggestions returns the searches that complete the text typed, each once.
// While new ones load, the last stay, so the list does not blink at every
// keystroke; nothing changes them in place.
func (l *Loader) Suggestions() []string { return l.suggestions }

// Found returns the state of search.
func (l *Loader) Found() Found { return l.found }

// IsBusy reports whether a fetch, a search or its suggestions are in flight.
func (l *Loader) IsBusy() bool {
	return l.page.job.IsRunning() || l.lyrics.job.IsRunning() || l.next.job.IsRunning() ||
		l.searchJob.IsRunning() || l.suggestJob.IsRunning()
}

// Stop cancels the fetches and the search in flight; called as the window
// closes.
func (l *Loader) Stop() {
	l.stop(&l.page)
	l.stop(&l.lyrics)
	l.stop(&l.next)
	l.searchJob.Stop()
	l.suggestJob.Stop()
}
