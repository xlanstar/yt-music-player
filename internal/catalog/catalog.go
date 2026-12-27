// Package catalog holds the music the player shows, keyed by stable string
// IDs so routes, queues and likes survive a reload or refetch.
package catalog

import (
	"slices"
	"strings"
)

// Art names a release's artwork; the UI resolves it to a thumbnail or a
// generated cover.
type Art string

// IsURL reports artwork to fetch, not a generated cover as the placeholder's.
func (a Art) IsURL() bool {
	return strings.HasPrefix(string(a), "https://") || strings.HasPrefix(string(a), "http://")
}

// Song is a track.
type Song struct {
	ID, Title, Artist string
	// ArtistID is the first artist's channel; empty when unknown.
	ArtistID string
	// AlbumID is empty when the album is not in the catalog.
	Album, AlbumID string
	Seconds        int
	Art            Art
}

// Release is YouTube Music's release type.
type Release string

// Release types, by size.
const (
	ReleaseAlbum  Release = "Album"
	ReleaseEP     Release = "EP"
	ReleaseSingle Release = "Single"
)

// Album is a release by one artist.
type Album struct {
	ID, Title, Artist string
	// ArtistID is the artist's channel; empty when unknown.
	ArtistID string
	Year     int
	Kind     Release
	Art      Art
	// ArtistArt is the artist's picture, which only the album's page says.
	ArtistArt Art `json:",omitzero"`
}

// Playlist is a user's list of songs.
type Playlist struct {
	ID, Name, Owner string
	Art             Art
	Songs           []string
	// EntryIDs name each of Songs' places in an editable playlist, which
	// removing it needs: YouTube Music's setVideoId. Nil in the others.
	EntryIDs []string `json:",omitzero"`
	// Editable reports a playlist of the signed-in account's, whose songs
	// it may add and remove. Neither goes in JSON when zero, so that the
	// account's cache (package accountcache) keeps no more for others'.
	Editable bool `json:",omitzero"`
}

// Privacy is who may find a playlist, from 1: 0 is none, as in a Frame
// that lacks it (package api).
type Privacy uint8

// Privacy levels, as YouTube Music has them.
const (
	_ Privacy = iota
	PrivacyPrivate
	PrivacyUnlisted
	PrivacyPublic
)

// IsValid reports whether p is one of the levels.
func (p Privacy) IsValid() bool { return p >= PrivacyPrivate && p <= PrivacyPublic }

// Tint is an OKLCH color, so the catalog needn't import a UI toolkit.
type Tint struct{ L, C, H float32 }

// Mood is a mood or genre to browse by.
type Mood struct {
	Name string
	Tint Tint
	// ID is YouTube Music's "params" for the mood's page.
	ID string
}

// Key returns m's ID, or its name when it has none.
func (m Mood) Key() string {
	if m.ID != "" {
		return m.ID
	}
	return m.Name
}

// Artist is a performer, with the art of their first release.
type Artist struct {
	Name string
	Art  Art
	// ID is the artist's channel; empty when unknown.
	ID string
}

// Key returns the artist's channel, or the name when unknown.
func (a Artist) Key() string {
	if a.ID != "" {
		return a.ID
	}
	return a.Name
}

// ArtistPage is an artist and their music, each list in the source's
// order.
type ArtistPage struct {
	Artist Artist
	// Subscribers is the count as the source says it, like "7.24M"; empty
	// when hidden.
	Subscribers string
	// Songs are the top songs.
	Songs  []Song
	Albums []Album
	// Singles are the singles and EPs.
	Singles []Album
	// Related are artists the artist's fans like.
	Related []Artist
}

// ItemKind is the type of a feed Item.
type ItemKind uint8

// Feed item kinds, from 1: 0 is none, as in a Frame that lacks it
// (package api).
const (
	_ ItemKind = iota
	ItemSong
	ItemAlbum
	ItemPlaylist
	ItemArtist
)

// Item is a shelf entry; only the field matching Kind is set. A playlist's
// Songs are usually empty until fetched.
type Item struct {
	Kind     ItemKind
	Song     Song
	Album    Album
	Playlist Playlist
	Artist   Artist
}

// Key returns the ID of the item's kind (artist Key for artists). The UI
// keys elements by it, so a shelf keeps only the first item per key.
func (it *Item) Key() string {
	switch it.Kind {
	case ItemSong:
		return it.Song.ID
	case ItemAlbum:
		return it.Album.ID
	case ItemPlaylist:
		return it.Playlist.ID
	default:
		return it.Artist.Key()
	}
}

// Shelf is a titled row of a feed, in the source's order.
type Shelf struct {
	// Strapline is the small line above the title, e.g. "Start radio from
	// a song"; often empty.
	Title, Strapline string
	Items            []Item
}

// Home is the home feed.
type Home struct {
	Shelves []Shelf
	// Moods are those the feed can be narrowed to, without tints.
	Moods []Mood
}

// MoodPage is where a mood is browsed, whose IDs only it knows.
type MoodPage uint8

// The mood pages, from 1, as they travel (package api); add new ones only
// at the end.
const (
	_           MoodPage = iota
	MoodHome             // Home.Moods: the home feed, narrowed
	MoodExplore          // Explore.Moods: a page of the mood's own
)

// Explore is the explore page.
type Explore struct {
	NewReleases []Album
	Moods       []Mood
	// Trending is the chart, highest first.
	Trending []Song
}

// Catalog is the music known to the player, with lookups by ID. It is not
// safe for concurrent use: UI thread only.
type Catalog struct {
	Songs     []Song
	Albums    []Album
	Playlists []Playlist

	// Playlists also holds playlists only seen in a feed or opened;
	// libraryIDs and libraryPlaylists hold only the saved ones.
	libraryIDs       []string
	libraryPlaylists []Playlist

	songIndex     map[string]int
	albumIndex    map[string]int
	playlistIndex map[string]int
	lyrics        map[string]Lyrics
	// albumTrackIDs keeps the track order of albums added by AddAlbum.
	albumTrackIDs map[string][]string
	artists       map[string]ArtistPage
	gen           uint64
}

// New indexes the given music.
func New(songs []Song, albums []Album, playlists []Playlist) *Catalog {
	c := &Catalog{Songs: songs, Albums: albums, Playlists: playlists}
	c.index()
	return c
}

func (c *Catalog) index() {
	c.gen++
	c.songIndex = make(map[string]int, len(c.Songs))
	for i, song := range c.Songs {
		c.songIndex[song.ID] = i
	}
	c.albumIndex = make(map[string]int, len(c.Albums))
	for i, album := range c.Albums {
		c.albumIndex[album.ID] = i
	}
	c.playlistIndex = make(map[string]int, len(c.Playlists))
	for i, playlist := range c.Playlists {
		c.playlistIndex[playlist.ID] = i
	}
	c.indexLibrary()
}

func (c *Catalog) indexLibrary() {
	// A new slice, not the old one reused: the UI may hold the old one.
	// Sized for every ID, as nearly all are known playlists.
	c.libraryPlaylists = nil
	if len(c.libraryIDs) > 0 {
		c.libraryPlaylists = make([]Playlist, 0, len(c.libraryIDs))
	}
	for _, id := range c.libraryIDs {
		if playlist, ok := c.Playlist(id); ok {
			c.libraryPlaylists = append(c.libraryPlaylists, playlist)
		}
	}
}

// AlbumArtists returns each artist of albums once, in album order, with
// the art of their first album.
func AlbumArtists(albums []Album) []Artist {
	seen := map[string]bool{}
	var artists []Artist
	for _, album := range albums {
		if seen[album.Artist] {
			continue
		}
		seen[album.Artist] = true
		artists = append(artists, Artist{Name: album.Artist, Art: album.Art, ID: album.ArtistID})
	}
	return artists
}

// Add merges music fetched from a Source: items with a known ID are
// replaced in place, a song keeping its known length and an album its
// artist's picture over none, new ones appended. It indexes only what it
// adds, as it runs for every page fetched.
func (c *Catalog) Add(songs []Song, albums []Album, playlists []Playlist) {
	c.gen++
	c.Songs = upsert(c.Songs, c.songIndex, songs, func(s Song) string { return s.ID }, keepLength)
	c.Albums = upsert(c.Albums, c.albumIndex, albums, func(a Album) string { return a.ID }, keepArtistArt)
	for i, playlist := range playlists {
		// Feeds and the library list playlists without songs; keep the songs
		// already fetched, and that a page said the account's own: a feed's
		// card never says so.
		if known, ok := c.Playlist(playlist.ID); ok && playlist.Songs == nil {
			playlists[i].Songs, playlists[i].EntryIDs = known.Songs, known.EntryIDs
			playlists[i].Editable = playlist.Editable || known.Editable
		}
	}
	c.Playlists = upsert(c.Playlists, c.playlistIndex, playlists, func(p Playlist) string { return p.ID }, nil)
	if len(playlists) > 0 {
		c.indexLibrary()
	}
}

// AddAlbum adds an album and its tracks, keeping their order.
func (c *Catalog) AddAlbum(album Album, tracks []Song) {
	c.Add(tracks, []Album{album}, nil)
	if c.albumTrackIDs == nil {
		c.albumTrackIDs = map[string][]string{}
	}
	ids := make([]string, len(tracks))
	for i, track := range tracks {
		ids[i] = track.ID
	}
	c.albumTrackIDs[album.ID] = ids
}

// AddArtist adds an artist's page, and its songs and releases as Add
// does.
func (c *Catalog) AddArtist(page ArtistPage) {
	c.Add(page.Songs, slices.Concat(page.Albums, page.Singles), nil)
	if c.artists == nil {
		c.artists = map[string]ArtistPage{}
	}
	c.artists[page.Artist.ID] = page
}

// Artist returns the page of the artist with the given ID, once added by
// AddArtist. Its lists are the catalog's own: don't modify them.
func (c *Catalog) Artist(id string) (ArtistPage, bool) {
	page, ok := c.artists[id]
	return page, ok
}

// Gen changes whenever Add, AddAlbum, AddArtist, KeepSongs, SetLibrary,
// ForgetOwned or a playlist's entries change the music, so the UI can
// cache what it derives until then. Editing the exported slices in
// place does not change it.
func (c *Catalog) Gen() uint64 { return c.gen }

// upsert replaces the items of add whose ID index knows, by merge's of the
// known and the new if set, and appends the others.
func upsert[T any](items []T, index map[string]int, add []T, id func(T) string, merge func(known, item T) T) []T {
	for _, item := range add {
		if i, ok := index[id(item)]; ok {
			if merge != nil {
				item = merge(items[i], item)
			}
			items[i] = item
			continue
		}
		index[id(item)] = len(items)
		items = append(items, item)
	}
	return items
}

// keepLength keeps a song's known length when s has none: feeds and artist
// pages leave lengths out.
func keepLength(known, s Song) Song {
	if s.Seconds == 0 {
		s.Seconds = known.Seconds
	}
	return s
}

// keepArtistArt keeps an album's known picture of its artist when a has
// none.
func keepArtistArt(known, a Album) Album {
	if a.ArtistArt == "" {
		a.ArtistArt = known.ArtistArt
	}
	return a
}

// KeepSongs drops the songs at the indexes of Songs that keep rejects, the
// others in their order: a daemon's catalog holds only its queue's songs.
// keep may be asked twice an index. The slice Songs is new, as callers may
// hold the old one.
func (c *Catalog) KeepSongs(keep func(i int) bool) {
	n := 0
	for i := range c.Songs {
		if keep(i) {
			n++
		}
	}
	if n == len(c.Songs) {
		return
	}
	// Sized for n when many go, the index too (clear never shrinks it): a
	// queue replaced leaves twice its songs. Else room for songs added next.
	size := len(c.Songs)
	many := size-n > n/4
	if many {
		size = n
	}
	kept := make([]Song, 0, size)
	for i, s := range c.Songs {
		if keep(i) {
			kept = append(kept, s)
		}
	}
	c.gen++
	c.Songs = kept
	if many {
		c.songIndex = make(map[string]int, n)
	} else {
		clear(c.songIndex)
	}
	for i, s := range kept {
		c.songIndex[s.ID] = i
	}
}

// SongIDs returns the IDs of all songs, in catalog order.
func (c *Catalog) SongIDs() []string {
	ids := make([]string, len(c.Songs))
	for i, s := range c.Songs {
		ids[i] = s.ID
	}
	return ids
}

// SongIndex returns the index in Songs of the song with the given ID.
func (c *Catalog) SongIndex(id string) (int, bool) {
	i, ok := c.songIndex[id]
	return i, ok
}

// Song returns the song with the given ID.
func (c *Catalog) Song(id string) (Song, bool) {
	i, ok := c.songIndex[id]
	if !ok {
		return Song{}, false
	}
	return c.Songs[i], true
}

// SongsByID returns the known songs among ids, in their order.
func (c *Catalog) SongsByID(ids []string) []Song {
	songs := make([]Song, 0, len(ids))
	for _, id := range ids {
		if song, ok := c.Song(id); ok {
			songs = append(songs, song)
		}
	}
	return songs
}

// Album returns the album with the given ID.
func (c *Catalog) Album(id string) (Album, bool) {
	i, ok := c.albumIndex[id]
	if !ok {
		return Album{}, false
	}
	return c.Albums[i], true
}

// AlbumTracks returns an album's songs: in track order once added by
// AddAlbum, else in catalog order.
func (c *Catalog) AlbumTracks(albumID string) []Song {
	if ids, ok := c.albumTrackIDs[albumID]; ok {
		return c.SongsByID(ids)
	}
	var tracks []Song
	for _, song := range c.Songs {
		if song.AlbumID == albumID {
			tracks = append(tracks, song)
		}
	}
	return tracks
}

// Playlist returns the playlist with the given ID.
func (c *Catalog) Playlist(id string) (Playlist, bool) {
	i, ok := c.playlistIndex[id]
	if !ok {
		return Playlist{}, false
	}
	return c.Playlists[i], true
}

// InsertPlaylistEntry puts song songID, as entry entryID, at index at of
// playlist id's songs (their length appends it), if the catalog has the
// playlist and at is in range. The slices are new, as callers may hold
// the old ones.
func (c *Catalog) InsertPlaylistEntry(id string, at int, songID, entryID string) bool {
	i, ok := c.playlistIndex[id]
	if !ok || at < 0 || at > len(c.Playlists[i].Songs) {
		return false
	}
	pl := &c.Playlists[i]
	if len(pl.EntryIDs) == len(pl.Songs) {
		pl.EntryIDs = slices.Insert(slices.Clip(pl.EntryIDs), at, entryID)
	}
	pl.Songs = slices.Insert(slices.Clip(pl.Songs), at, songID)
	c.gen++
	c.indexLibrary()
	return true
}

// RemovePlaylistEntry takes entry entryID out of playlist id's songs and
// returns where it was, if there. The slices are new, as in
// InsertPlaylistEntry.
func (c *Catalog) RemovePlaylistEntry(id, entryID string) (at int, songID string, ok bool) {
	i, ok := c.playlistIndex[id]
	if !ok {
		return 0, "", false
	}
	pl := &c.Playlists[i]
	at = slices.Index(pl.EntryIDs, entryID)
	if entryID == "" || at < 0 || at >= len(pl.Songs) {
		return 0, "", false
	}
	songID = pl.Songs[at]
	pl.Songs = slices.Delete(slices.Clone(pl.Songs), at, at+1)
	pl.EntryIDs = slices.Delete(slices.Clone(pl.EntryIDs), at, at+1)
	c.gen++
	c.indexLibrary()
	return at, songID, true
}

// ForgetOwned makes every playlist another's, without entries: which are
// editable is the account's to say, and it changed.
func (c *Catalog) ForgetOwned() {
	for i := range c.Playlists {
		c.Playlists[i].EntryIDs, c.Playlists[i].Editable = nil, false
	}
	c.gen++
	c.indexLibrary()
}

// SetLibrary sets the user's saved playlists, in order.
func (c *Catalog) SetLibrary(ids []string) {
	// The catalog alone reads its IDs: reuse their array, the old IDs past
	// the new ones cleared.
	old := len(c.libraryIDs)
	c.libraryIDs = append(c.libraryIDs[:0], ids...)
	if old > len(ids) {
		clear(c.libraryIDs[len(ids):old])
	}
	c.gen++
	c.indexLibrary()
}

// LibraryPlaylists returns the user's saved playlists. The slice is the
// catalog's own: don't modify it.
func (c *Catalog) LibraryPlaylists() []Playlist { return c.libraryPlaylists }

// AddLyrics keeps a song's lyrics, replacing those it had. Gen stays:
// nothing derived from the music reads lyrics.
func (c *Catalog) AddLyrics(songID string, lyrics Lyrics) {
	if c.lyrics == nil {
		c.lyrics = map[string]Lyrics{}
	}
	c.lyrics[songID] = lyrics
}

// DropLyrics forgets a song's lyrics.
func (c *Catalog) DropLyrics(songID string) { delete(c.lyrics, songID) }

// Lyrics returns a song's lyrics, none unless added. Its Lines are the
// catalog's own: don't modify them.
func (c *Catalog) Lyrics(songID string) Lyrics { return c.lyrics[songID] }

// TotalSeconds returns the summed length of songs.
func TotalSeconds(songs []Song) int {
	sum := 0
	for _, s := range songs {
		sum += s.Seconds
	}
	return sum
}
