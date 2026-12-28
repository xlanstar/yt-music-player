// Package catalogtest provides a catalog.Source and catalog.Accounts whose
// requests tests answer by hand.
package catalogtest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
)

// Call is a request to a Source; it blocks until the test sends a Reply.
type Call struct {
	// Kind is "album", "playlist", "artist", "search", "suggestions", "home",
	// "explore", "lyrics", "account", "library", "like", "create", "add", "remove",
	// "signin" or "signout"; ID is what the call names, as each method of
	// Source says.
	Kind, ID string
	Ctx      context.Context
	Reply    chan Reply
}

// Reply answers a Call with the fields of its kind, or Err.
type Reply struct {
	Album    catalog.Album
	Playlist catalog.Playlist
	Artist   catalog.ArtistPage
	Songs    []catalog.Song
	Results  catalog.Results
	// Suggestions answer "suggestions".
	Suggestions []string
	Home        catalog.Home
	Explore     catalog.Explore
	Lyrics      catalog.Lyrics
	Account     catalog.Account
	Library     catalog.Library
	// EntryID is the entry an "add" made.
	EntryID string
	Err     error
}

// Source hands each request to the test to answer. It answers even after
// cancellation, as a real source may, so callers must drop stale results.
type Source struct {
	Calls chan Call
	// done closes when the test ends, failing the requests left unanswered
	// so that their goroutines return rather than leak.
	done <-chan struct{}
}

var (
	_ catalog.Source   = Source{}
	_ catalog.Accounts = Accounts{}
)

// errEnded answers the requests left when the test ended.
var errEnded = errors.New("catalogtest: the test ended")

// New returns a Source whose Calls channel buffers a burst of concurrent
// requests, until tb ends: then requests unanswered fail.
func New(tb testing.TB) Source {
	done := make(chan struct{})
	tb.Cleanup(func() { close(done) })
	return Source{Calls: make(chan Call, 16), done: done}
}

func (s Source) ask(ctx context.Context, kind, id string) Reply {
	call := Call{kind, id, ctx, make(chan Reply, 1)}
	select {
	case s.Calls <- call:
	case <-s.done:
		return Reply{Err: errEnded}
	}
	select {
	case reply := <-call.Reply:
		return reply
	case <-s.done:
		return Reply{Err: errEnded}
	}
}

// Search asks for "search query".
func (s Source) Search(ctx context.Context, query string) (catalog.Results, error) {
	reply := s.ask(ctx, "search", query)
	return reply.Results, reply.Err
}

// SearchSuggestions asks for "suggestions text".
func (s Source) SearchSuggestions(ctx context.Context, text string) ([]string, error) {
	reply := s.ask(ctx, "suggestions", text)
	return reply.Suggestions, reply.Err
}

// Album asks for "album id".
func (s Source) Album(ctx context.Context, id string) (catalog.Album, []catalog.Song, error) {
	reply := s.ask(ctx, "album", id)
	return reply.Album, reply.Songs, reply.Err
}

// Playlist asks for "playlist id".
func (s Source) Playlist(ctx context.Context, id string) (catalog.Playlist, []catalog.Song, error) {
	reply := s.ask(ctx, "playlist", id)
	return reply.Playlist, reply.Songs, reply.Err
}

// Artist asks for "artist id".
func (s Source) Artist(ctx context.Context, id string) (catalog.ArtistPage, error) {
	reply := s.ask(ctx, "artist", id)
	return reply.Artist, reply.Err
}

// Home asks for "home".
func (s Source) Home(ctx context.Context) (catalog.Home, error) {
	reply := s.ask(ctx, "home", "")
	return reply.Home, reply.Err
}

// Explore asks for "explore".
func (s Source) Explore(ctx context.Context) (catalog.Explore, error) {
	reply := s.ask(ctx, "explore", "")
	return reply.Explore, reply.Err
}

// Mood asks for "mood page/id", the page a number; Home's shelves answer it.
func (s Source) Mood(ctx context.Context, page catalog.MoodPage, id string) ([]catalog.Shelf, error) {
	reply := s.ask(ctx, "mood", strconv.Itoa(int(page))+"/"+id)
	return reply.Home.Shelves, reply.Err
}

// Lyrics asks for "lyrics id".
func (s Source) Lyrics(ctx context.Context, songID string) (catalog.Lyrics, error) {
	reply := s.ask(ctx, "lyrics", songID)
	return reply.Lyrics, reply.Err
}

// Account asks for "account".
func (s Source) Account(ctx context.Context) (catalog.Account, error) {
	reply := s.ask(ctx, "account", "")
	return reply.Account, reply.Err
}

// Library asks for "library".
func (s Source) Library(ctx context.Context) (catalog.Library, error) {
	reply := s.ask(ctx, "library", "")
	return reply.Library, reply.Err
}

// Like asks for "like +id", or "like -id" to unlike.
func (s Source) Like(ctx context.Context, id string, liked bool) error {
	return s.ask(ctx, "like", sign(liked)+id).Err
}

func sign(isOn bool) string {
	if isOn {
		return "+"
	}
	return "-"
}

// SaveAlbum asks for "save album +id", or "save album -id" to take it out.
func (s Source) SaveAlbum(ctx context.Context, id string, saved bool) error {
	return s.ask(ctx, "save album", sign(saved)+id).Err
}

// SavePlaylist asks for "save playlist +id", or "save playlist -id".
func (s Source) SavePlaylist(ctx context.Context, id string, saved bool) error {
	return s.ask(ctx, "save playlist", sign(saved)+id).Err
}

// CreatePlaylist asks for "create name/song/privacy", the privacy a
// number; Playlist answers it.
func (s Source) CreatePlaylist(
	ctx context.Context,
	name string,
	privacy catalog.Privacy,
	songID string,
) (catalog.Playlist, error) {
	reply := s.ask(ctx, "create", name+"/"+songID+"/"+strconv.Itoa(int(privacy)))
	return reply.Playlist, reply.Err
}

// AddToPlaylist asks for "add playlist/song"; EntryID answers it.
func (s Source) AddToPlaylist(ctx context.Context, playlistID, songID string) (string, error) {
	reply := s.ask(ctx, "add", playlistID+"/"+songID)
	return reply.EntryID, reply.Err
}

// RemoveFromPlaylist asks for "remove playlist/song/entry".
func (s Source) RemoveFromPlaylist(ctx context.Context, playlistID, songID, entryID string) error {
	return s.ask(ctx, "remove", playlistID+"/"+songID+"/"+entryID).Err
}

// Accounts is a Source that also signs in and out.
type Accounts struct{ Source }

// SignIn asks for "signin credentials".
func (a Accounts) SignIn(ctx context.Context, credentials string) (catalog.Account, error) {
	reply := a.ask(ctx, "signin", credentials)
	return reply.Account, reply.Err
}

// SignOut asks for "signout".
func (a Accounts) SignOut() error { return a.ask(context.Background(), "signout", "").Err }

// tick is how often waits call idle, so the app builds frames meanwhile.
const tick = 10 * time.Millisecond

// await hands each request arriving within wait to handle until handle
// returns true, calling idle while none arrives. It reports whether handle
// returned true in time.
func (s Source) await(idle func(), wait time.Duration, handle func(Call) bool) bool {
	timeout := time.After(wait)
	for {
		select {
		case call := <-s.Calls:
			if handle(call) {
				return true
			}
		case <-time.After(tick):
			if idle != nil {
				idle()
			}
		case <-timeout:
			return false
		}
	}
}

// Next waits for the next request, which must match kind and id, calling
// idle while none arrives.
func (s Source) Next(t testing.TB, idle func(), kind, id string) Call {
	t.Helper()
	var got Call
	ok := s.await(idle, 5*time.Second, func(call Call) bool {
		got = call
		return true
	})
	if !ok {
		t.Fatalf("no request for %s %q", kind, id)
	}
	if got.Kind != kind || got.ID != id {
		t.Fatalf("asked for %s %q, want %s %q", got.Kind, got.ID, kind, id)
	}
	return got
}

// Take waits for concurrent requests in any order, each given as kind and
// ID ("playlist LM", "account"), and returns them keyed the same way.
func (s Source) Take(t testing.TB, idle func(), want ...string) map[string]Call {
	t.Helper()
	got := map[string]Call{}
	ok := s.await(idle, 5*time.Second, func(call Call) bool {
		key := strings.TrimSpace(call.Kind + " " + call.ID)
		if !slices.Contains(want, key) || got[key].Reply != nil {
			t.Fatalf("unexpected request for %s, want %q", key, want)
		}
		got[key] = call
		return len(got) == len(want)
	})
	if !ok {
		t.Fatalf("got requests %v, want %q", slices.Collect(maps.Keys(got)), want)
	}
	return got
}

// None fails t if any request arrives within wait.
func (s Source) None(t testing.TB, idle func(), wait time.Duration) {
	t.Helper()
	s.await(idle, wait, func(call Call) bool {
		t.Fatalf("unexpected request for %s %q", call.Kind, call.ID)
		return true
	})
}

// Decoded returns n songs as a Source decoding YouTube Music's pages gives
// them, every string its own copy: seven in ten from albums of about three,
// with the album's cover, the rest videos with their own; artists of about
// four.
func Decoded(n int) []catalog.Song {
	artists, albums := max(n/4, 1), max(n*35/100, 1)
	songs := make([]catalog.Song, n)
	for i := range songs {
		id := fmt.Sprintf("v%010d", i)
		artist := i * 7919 % artists
		song := catalog.Song{
			ID:       id,
			Title:    "Song title number " + strconv.Itoa(i) + " (Remastered)",
			Artist:   "Artist " + strconv.Itoa(artist),
			ArtistID: fmt.Sprintf("UC%022d", artist),
			Seconds:  221,
		}
		if i%10 < 7 {
			// Primes spread an album's songs over the list.
			album := i * 104729 % albums
			song.Album = "Album name " + strconv.Itoa(album)
			song.AlbumID = fmt.Sprintf("MPREb_%011d", album)
			song.Art = catalog.Art(fmt.Sprintf("https://lh3.googleusercontent.com/%080d=w120-h120-l90-rj", album))
		} else {
			song.Art = catalog.Art("https://i.ytimg.com/vi/" + id + "/hqdefault.jpg?sqp=-oaymwEWCJADEOEBIAQqCggAEOADGC0guwJIWg" +
				fmt.Sprintf("&rs=AMzJL3%026d", i))
		}
		songs[i] = song
	}
	return songs
}
