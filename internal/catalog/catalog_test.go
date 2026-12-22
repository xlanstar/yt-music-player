package catalog

import (
	"reflect"
	"slices"
	"strconv"
	"testing"
)

func TestArtIsURL(t *testing.T) {
	for art, want := range map[Art]bool{
		"https://lh3.googleusercontent.com/a=w120": true, "http://x/y.jpg": true,
		"generated:neon-tide": false, "": false, "ftp://x": false,
	} {
		if got := art.IsURL(); got != want {
			t.Errorf("Art(%q).IsURL() = %t, want %t", art, got, want)
		}
	}
}

func TestPlaceholderReferencesResolve(t *testing.T) {
	c := Placeholder()
	check := func(what, id string) {
		t.Helper()
		if _, ok := c.Song(id); !ok {
			t.Errorf("%s refers to unknown song %q", what, id)
		}
	}
	for _, playlist := range c.Playlists {
		for _, id := range playlist.Songs {
			check(playlist.ID, id)
		}
	}
	for _, id := range placeholderTrending() {
		check("trending", id)
	}
	for _, id := range PlaceholderLikes() {
		check("likes", id)
	}
	for _, s := range c.Songs {
		if _, ok := c.Album(s.AlbumID); s.AlbumID != "" && !ok {
			t.Errorf("song %q is on unknown album %q", s.ID, s.AlbumID)
		}
		if al, ok := c.Album(s.AlbumID); ok && al.ArtistID != s.ArtistID {
			t.Errorf("song %q is by %q, its album by %q", s.ID, s.ArtistID, al.ArtistID)
		}
		if s.ArtistID == "" {
			t.Errorf("song %q has no artist ID", s.ID)
		}
	}
	seen := map[string]bool{}
	for _, id := range c.SongIDs() {
		if seen[id] {
			t.Errorf("duplicate song ID %q", id)
		}
		seen[id] = true
	}
}

func TestAlbumTracks(t *testing.T) {
	c := Placeholder()
	var titles []string
	for _, s := range c.AlbumTracks("paper-moons") {
		titles = append(titles, s.Title)
	}
	if want := []string{"Paper Moons", "Slow Burn Summer"}; !slices.Equal(titles, want) {
		t.Errorf("tracks %q, want %q", titles, want)
	}
	if got := c.AlbumTracks("nope"); len(got) != 0 {
		t.Errorf("unknown album has tracks %v", got)
	}
}

func TestAlbumArtists(t *testing.T) {
	c := Placeholder()
	if artists := AlbumArtists(c.Albums); len(artists) != len(c.Albums) {
		// Every placeholder album has its own artist.
		t.Fatalf("%d artists for %d albums", len(artists), len(c.Albums))
	}
	albums := []Album{
		{ID: "a", Artist: "X", ArtistID: "UCx", Art: "1"},
		{ID: "b", Artist: "Y", Art: "2"},
		{ID: "c", Artist: "X", ArtistID: "UCx", Art: "3"},
	}
	want := []Artist{{Name: "X", Art: "1", ID: "UCx"}, {Name: "Y", Art: "2"}}
	if got := AlbumArtists(albums); !slices.Equal(got, want) {
		t.Errorf("artists %v, want %v", got, want)
	}
}

// An artist's page adds its songs and releases, for their pages and to
// play, and is kept whole.
func TestAddArtist(t *testing.T) {
	c := New(nil, nil, nil)
	gen := c.Gen()
	page := ArtistPage{
		Artist:      Artist{ID: "UCx", Name: "X"},
		Subscribers: "1M",
		Songs:       []Song{{ID: "s1", ArtistID: "UCx"}},
		Albums:      []Album{{ID: "a1", ArtistID: "UCx"}},
		Singles:     []Album{{ID: "a2", ArtistID: "UCx", Kind: ReleaseSingle}},
		Related:     []Artist{{ID: "UCy", Name: "Y"}},
	}
	c.AddArtist(page)
	if c.Gen() == gen {
		t.Error("Gen stayed")
	}
	got, ok := c.Artist("UCx")
	if !ok || !reflect.DeepEqual(got, page) {
		t.Errorf("artist %+v, %v; want %+v", got, ok, page)
	}
	_, hasSong := c.Song("s1")
	_, hasAlbum := c.Album("a1")
	_, hasSingle := c.Album("a2")
	if !hasSong || !hasAlbum || !hasSingle {
		t.Errorf("catalog has song %v, album %v, single %v", hasSong, hasAlbum, hasSingle)
	}
	if _, ok := c.Artist("UCy"); ok {
		t.Error("a related artist has a page")
	}
}

func TestSongsByIDSkipsUnknown(t *testing.T) {
	c := Placeholder()
	got := c.SongsByID([]string{"rewind", "nope", "ember"})
	if len(got) != 2 || got[0].ID != "rewind" || got[1].ID != "ember" {
		t.Errorf("got %v", got)
	}
	if TotalSeconds(got) != 204+252 {
		t.Errorf("total %d", TotalSeconds(got))
	}
}

func TestAddMergesByID(t *testing.T) {
	c := Placeholder()
	before := len(c.Songs)
	renamed := c.Songs[0]
	renamed.Title = "Renamed"
	fresh := Song{ID: "fresh", Title: "Fresh", Artist: "New Artist", AlbumID: "fresh-album"}
	c.AddAlbum(Album{ID: "fresh-album", Title: "Fresh Album", Artist: "New Artist"}, []Song{fresh, renamed})

	if len(c.Songs) != before+1 {
		t.Fatalf("songs = %d, want %d", len(c.Songs), before+1)
	}
	if s, _ := c.Song(renamed.ID); s.Title != "Renamed" {
		t.Errorf("known song not replaced: %+v", s)
	}
	if album, ok := c.Album("fresh-album"); !ok || album.Title != "Fresh Album" {
		t.Errorf("added album missing: %+v", album)
	}
	var ids []string
	for _, s := range c.AlbumTracks("fresh-album") {
		ids = append(ids, s.ID)
	}
	if want := []string{"fresh", renamed.ID}; !slices.Equal(ids, want) {
		t.Errorf("album tracks = %v, want %v", ids, want)
	}
}

// A song listed without its length, as by an artist's page, keeps the one
// known; one with a length takes it.
func TestAddKeepsKnownLength(t *testing.T) {
	c := New([]Song{{ID: "s1", Title: "Old", Seconds: 201}, {ID: "s2", Seconds: 99}}, nil, nil)
	added := []Song{{ID: "s1", Title: "New"}, {ID: "s2", Seconds: 120}}
	c.AddArtist(ArtistPage{Artist: Artist{ID: "UCx"}, Songs: added})
	if s, _ := c.Song("s1"); s.Title != "New" || s.Seconds != 201 {
		t.Errorf("s1 = %+v, want the new title and the known length", s)
	}
	if s, _ := c.Song("s2"); s.Seconds != 120 {
		t.Errorf("s2 = %+v, want the new length", s)
	}
	if added[0].Seconds != 0 {
		t.Error("Add changed the caller's songs")
	}
}

// An album listed again, as by a feed, keeps the artist's picture its page
// said.
func TestAddKeepsArtistArt(t *testing.T) {
	c := New(nil, nil, nil)
	c.AddAlbum(Album{ID: "a1", Title: "Old", ArtistArt: "picture"}, nil)
	c.Add(nil, []Album{{ID: "a1", Title: "New"}}, nil)
	if al, _ := c.Album("a1"); al.Title != "New" || al.ArtistArt != "picture" {
		t.Errorf("album = %+v, want the new title and the known picture", al)
	}
}

func TestAddKeepsKnownPlaylistSongs(t *testing.T) {
	c := Placeholder()
	known := c.Playlists[0]
	c.Add(nil, nil, []Playlist{{ID: known.ID, Name: "From a feed"}})
	got, _ := c.Playlist(known.ID)
	if got.Name != "From a feed" || !slices.Equal(got.Songs, known.Songs) {
		t.Errorf("playlist = %+v, want the new name and the known songs", got)
	}
}

func TestAddKeepsKnownPlaylistEntries(t *testing.T) {
	c := New(nil, nil, []Playlist{{ID: "own", Songs: []string{"a"}, EntryIDs: []string{"e1"}, Editable: true}})
	// A feed's card says nothing of whose; a page says it is another's.
	c.Add(nil, nil, []Playlist{{ID: "own", Name: "From a feed"}})
	if got, _ := c.Playlist("own"); !got.Editable || !slices.Equal(got.EntryIDs, []string{"e1"}) {
		t.Errorf("after a feed: %+v", got)
	}
	c.Add(nil, nil, []Playlist{{ID: "own", Songs: []string{"a"}}})
	if got, _ := c.Playlist("own"); got.Editable || got.EntryIDs != nil {
		t.Errorf("after a page: %+v", got)
	}
}

func TestPlaylistEntries(t *testing.T) {
	c := New(nil, nil, []Playlist{{ID: "own", Songs: []string{"a", "b"}, EntryIDs: []string{"e1", "e2"}, Editable: true}})
	c.SetLibrary([]string{"own"})
	held := c.LibraryPlaylists()[0]
	gen := c.Gen()
	if !c.InsertPlaylistEntry("own", 2, "c", "e3") || !c.InsertPlaylistEntry("own", 0, "d", "e4") {
		t.Fatal("inserting failed")
	}
	got, _ := c.Playlist("own")
	if !slices.Equal(got.Songs, []string{"d", "a", "b", "c"}) || !slices.Equal(got.EntryIDs, []string{"e4", "e1", "e2", "e3"}) {
		t.Errorf("after inserting: %q, %q", got.Songs, got.EntryIDs)
	}
	at, song, ok := c.RemovePlaylistEntry("own", "e2")
	if !ok || at != 2 || song != "b" {
		t.Errorf("removed %q at %d, %v", song, at, ok)
	}
	got, _ = c.Playlist("own")
	if !slices.Equal(got.Songs, []string{"d", "a", "c"}) || !slices.Equal(got.EntryIDs, []string{"e4", "e1", "e3"}) {
		t.Errorf("after removing: %q, %q", got.Songs, got.EntryIDs)
	}
	if lib := c.LibraryPlaylists(); !slices.Equal(lib[0].Songs, got.Songs) || c.Gen() == gen {
		t.Errorf("library %q, gen %d", lib[0].Songs, c.Gen())
	}
	// What a caller holds stays as it was.
	if !slices.Equal(held.Songs, []string{"a", "b"}) || !slices.Equal(held.EntryIDs, []string{"e1", "e2"}) {
		t.Errorf("held %q, %q", held.Songs, held.EntryIDs)
	}
	if _, _, ok := c.RemovePlaylistEntry("own", "e2"); ok {
		t.Error("removed an entry gone")
	}
	if c.InsertPlaylistEntry("own", 9, "x", "e9") || c.InsertPlaylistEntry("none", 0, "x", "e9") {
		t.Error("inserted out of range, or into no playlist")
	}
}

func TestForgetOwned(t *testing.T) {
	c := New(nil, nil, []Playlist{{ID: "own", Songs: []string{"a"}, EntryIDs: []string{"e1"}, Editable: true}})
	c.SetLibrary([]string{"own"})
	gen := c.Gen()
	c.ForgetOwned()
	got, _ := c.Playlist("own")
	if got.Editable || got.EntryIDs != nil || c.LibraryPlaylists()[0].Editable || c.Gen() == gen {
		t.Errorf("after ForgetOwned: %+v", got)
	}
	// Another account's library card no longer keeps it editable.
	c.Add(nil, nil, []Playlist{{ID: "own"}})
	if got, _ := c.Playlist("own"); got.Editable {
		t.Error("editable again from a card")
	}
}

func TestLibraryIsSavedPlaylistsOnly(t *testing.T) {
	c := Placeholder()
	var ids []string
	for _, playlist := range c.LibraryPlaylists() {
		ids = append(ids, playlist.ID)
	}
	if len(ids) != len(placeholderPlaylists()) || slices.Contains(ids, "supermix") {
		t.Fatalf("library %q, want the saved playlists without mixes", ids)
	}
	if _, ok := c.Playlist("supermix"); !ok {
		t.Error("mixes are not in the catalog")
	}
	// Feed playlists stay out of the library; a saved one renamed by a
	// fetch is renamed in it too.
	c.Add(nil, nil, []Playlist{{ID: "feed-only", Name: "Feed"}, {ID: ids[0], Name: "Renamed"}})
	got := c.LibraryPlaylists()
	if len(got) != len(ids) || got[0].Name != "Renamed" {
		t.Errorf("library after Add %+v", got)
	}
}

func TestKeepSongs(t *testing.T) {
	c := New([]Song{{ID: "a"}, {ID: "b"}, {ID: "c"}}, nil, nil)
	gen := c.Gen()
	c.KeepSongs(func(int) bool { return true })
	if c.Gen() != gen {
		t.Error("keeping every song changed the gen")
	}
	c.KeepSongs(func(i int) bool { return c.Songs[i].ID != "b" })
	if _, ok := c.Song("b"); ok || c.Gen() == gen {
		t.Errorf("b kept, or the gen kept")
	}
	if i, ok := c.SongIndex("c"); !ok || i != 1 || cap(c.Songs) != 2 {
		t.Errorf("c at %d, %v; songs %d, room for %d", i, ok, len(c.Songs), cap(c.Songs))
	}
	if s, ok := c.Song("c"); !ok || s.ID != "c" || len(c.Songs) != 2 {
		t.Errorf("c is %+v, %v; songs %+v", s, ok, c.Songs)
	}
	c.Add([]Song{{ID: "b"}}, nil, nil)
	if s, ok := c.Song("b"); !ok || s.ID != "b" {
		t.Error("b not added back")
	}
	// One of many dropped leaves its room.
	many := New(make([]Song, 9), nil, nil)
	for i := range many.Songs {
		many.Songs[i].ID = strconv.Itoa(i)
	}
	many.index()
	many.KeepSongs(func(i int) bool { return i != 4 })
	if i, ok := many.SongIndex("5"); !ok || i != 4 || len(many.Songs) != 8 || cap(many.Songs) != 9 {
		t.Errorf("5 at %d, %v; songs %d, room for %d", i, ok, len(many.Songs), cap(many.Songs))
	}
}
