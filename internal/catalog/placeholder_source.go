package catalog

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PlaceholderSource serves the placeholder catalog through the Source
// interface, so the UI fetches it as it would YouTube Music.
type PlaceholderSource struct {
	// cat is private to the source and read-only, which makes the source
	// safe for concurrent use.
	cat     *Catalog
	artists []Artist
	lyrics  map[string]Lyrics
	delay   time.Duration
	// songText, albumText and artistText hold Search's lowercased fields
	// by index, so typing doesn't lowercase the catalog per keystroke.
	songText, albumText, artistText [][]string

	mu sync.Mutex
	// likes holds liked song IDs, newest first; guarded by mu.
	likes []string
	// library holds the saved playlists, which edits change, newest first;
	// added counts the entries added, which it names. Guarded by mu.
	library []Playlist
	added   int
	// albums holds the saved albums, newest first; guarded by mu.
	albums []Album
}

var _ Source = (*PlaceholderSource)(nil)

// NewPlaceholderSource returns a Source of the placeholder music. It
// answers after delay to mimic a network, so loading states show.
func NewPlaceholderSource(delay time.Duration) *PlaceholderSource {
	return newPlaceholderSource(Placeholder(), delay)
}

// newPlaceholderSource takes cat so benchmarks can pass a large one.
func newPlaceholderSource(cat *Catalog, delay time.Duration) *PlaceholderSource {
	s := &PlaceholderSource{
		cat:       cat,
		artists:   AlbumArtists(cat.Albums),
		lyrics:    placeholderLyrics(),
		delay:     delay,
		songText:  make([][]string, len(cat.Songs)),
		albumText: make([][]string, len(cat.Albums)),
		likes:     PlaceholderLikes(),
		library:   placeholderLibrary(cat),
		albums:    slices.Clone(cat.Albums),
	}
	s.artistText = make([][]string, len(s.artists))
	for i, song := range cat.Songs {
		s.songText[i] = lower(song.Title, song.Artist, song.Album)
	}
	for i, album := range cat.Albums {
		s.albumText[i] = lower(album.Title, album.Artist)
	}
	for i, artist := range s.artists {
		s.artistText[i] = lower(artist.Name)
	}
	return s
}

// lower lowercases fields in place.
func lower(fields ...string) []string {
	for i, field := range fields {
		fields[i] = strings.ToLower(field)
	}
	return fields
}

// Search implements Source. It matches songs by title, artist or album,
// albums by title or artist and artists by name, in catalog order,
// ignoring case and surrounding space. A blank query finds nothing.
func (s *PlaceholderSource) Search(ctx context.Context, query string) (Results, error) {
	if err := s.wait(ctx); err != nil {
		return Results{}, err
	}
	return s.search(query), nil
}

func (s *PlaceholderSource) search(query string) Results {
	needle := strings.ToLower(strings.TrimSpace(query))
	var results Results
	if needle == "" {
		return results
	}
	for i, fields := range s.songText {
		if contains(fields, needle) {
			results.Songs = append(results.Songs, s.cat.Songs[i])
		}
	}
	for i, fields := range s.albumText {
		if contains(fields, needle) {
			results.Albums = append(results.Albums, s.cat.Albums[i])
		}
	}
	for i, fields := range s.artistText {
		if contains(fields, needle) {
			results.Artists = append(results.Artists, s.artists[i])
		}
	}
	return results
}

func contains(fields []string, needle string) bool {
	return slices.ContainsFunc(fields, func(field string) bool { return strings.Contains(field, needle) })
}

// maxSuggestions is about as many as YouTube Music suggests.
const maxSuggestions = 7

// SearchSuggestions implements Source: the names of what Search finds.
func (s *PlaceholderSource) SearchSuggestions(ctx context.Context, text string) ([]string, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	found := s.search(text)
	var names []string
	for _, artist := range found.Artists {
		names = append(names, artist.Name)
	}
	for _, album := range found.Albums {
		names = append(names, album.Title)
	}
	for _, song := range found.Songs {
		names = append(names, song.Title)
	}
	return names[:min(len(names), maxSuggestions)], nil
}

// Album implements Source.
func (s *PlaceholderSource) Album(ctx context.Context, id string) (Album, []Song, error) {
	if err := s.wait(ctx); err != nil {
		return Album{}, nil, err
	}
	album, ok := s.cat.Album(id)
	if !ok {
		return Album{}, nil, fmt.Errorf("album %q: %w", id, ErrNotFound)
	}
	return album, s.cat.AlbumTracks(id), nil
}

// Playlist implements Source. LikedID returns the songs liked through Like.
func (s *PlaceholderSource) Playlist(ctx context.Context, id string) (Playlist, []Song, error) {
	if err := s.wait(ctx); err != nil {
		return Playlist{}, nil, err
	}
	if id == LikedID {
		s.mu.Lock()
		ids := slices.Clone(s.likes)
		s.mu.Unlock()
		liked := Playlist{ID: LikedID, Name: "Liked music", Owner: placeholderUser, Songs: ids}
		return liked, s.cat.SongsByID(ids), nil
	}
	s.mu.Lock()
	i := s.saved(id)
	var playlist Playlist
	if i >= 0 {
		playlist = clonePlaylist(s.library[i])
	}
	s.mu.Unlock()
	if i < 0 {
		var ok bool
		if playlist, ok = s.cat.Playlist(id); !ok {
			return Playlist{}, nil, fmt.Errorf("playlist %q: %w", id, ErrNotFound)
		}
		// The caller keeps it; don't share songs other goroutines read.
		playlist = clonePlaylist(playlist)
	}
	return playlist, s.cat.SongsByID(playlist.Songs), nil
}

// saved returns the index in library of playlist id, or -1; s.mu held.
func (s *PlaceholderSource) saved(id string) int {
	return slices.IndexFunc(s.library, func(p Playlist) bool { return p.ID == id })
}

// placeholderLibrary is a copy of cat's library, whose editable
// playlists' entries are named after the playlist and their place.
func placeholderLibrary(cat *Catalog) []Playlist {
	library := clonePlaylists(cat.LibraryPlaylists())
	for i := range library {
		p := &library[i]
		if !p.Editable {
			continue
		}
		p.EntryIDs = make([]string, len(p.Songs))
		for j := range p.Songs {
			p.EntryIDs[j] = p.ID + "/" + strconv.Itoa(j)
		}
	}
	return library
}

func clonePlaylist(p Playlist) Playlist {
	p.Songs, p.EntryIDs = slices.Clone(p.Songs), slices.Clone(p.EntryIDs)
	return p
}

func clonePlaylists(playlists []Playlist) []Playlist {
	playlists = slices.Clone(playlists)
	for i := range playlists {
		playlists[i] = clonePlaylist(playlists[i])
	}
	return playlists
}

// relatedArtists is how many artists an artist page relates.
const relatedArtists = 4

// Artist implements Source: the artist's songs and releases, in catalog
// order, and the first other artists as related. An artist without
// albums takes the art of their first song.
func (s *PlaceholderSource) Artist(ctx context.Context, id string) (ArtistPage, error) {
	if err := s.wait(ctx); err != nil {
		return ArtistPage{}, err
	}
	page := ArtistPage{Subscribers: placeholderSubscribers()[id]}
	for _, song := range s.cat.Songs {
		if song.ArtistID == id {
			page.Songs = append(page.Songs, song)
		}
	}
	for _, album := range s.cat.Albums {
		switch {
		case album.ArtistID != id:
		case album.Kind == ReleaseAlbum:
			page.Albums = append(page.Albums, album)
		default:
			page.Singles = append(page.Singles, album)
		}
	}
	switch i := slices.IndexFunc(s.artists, func(a Artist) bool { return a.ID == id }); {
	case i >= 0:
		page.Artist = s.artists[i]
	case len(page.Songs) > 0:
		first := page.Songs[0]
		page.Artist = Artist{Name: first.Artist, Art: first.Art, ID: id}
	default:
		return ArtistPage{}, fmt.Errorf("artist %q: %w", id, ErrNotFound)
	}
	for _, artist := range s.artists {
		if artist.ID != id && len(page.Related) < relatedArtists {
			page.Related = append(page.Related, artist)
		}
	}
	return page, nil
}

func (s *PlaceholderSource) wait(ctx context.Context) error {
	if s.delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(s.delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

const quickPicks = 12

// Home implements Source. Playlists come without songs, as in YouTube
// Music's feed.
func (s *PlaceholderSource) Home(ctx context.Context) (Home, error) {
	if err := s.wait(ctx); err != nil {
		return Home{}, err
	}
	picks := Shelf{Title: "Quick picks", Strapline: "Start radio from a song"}
	songs := s.cat.Songs[:min(quickPicks, len(s.cat.Songs))]
	picks.Items = make([]Item, len(songs))
	for i, song := range songs {
		picks.Items[i] = Item{Kind: ItemSong, Song: song}
	}
	albums := Shelf{Title: "Albums for you", Strapline: "Based on your listening"}
	albums.Items = make([]Item, len(s.cat.Albums))
	for i, album := range s.cat.Albums {
		albums.Items[i] = Item{Kind: ItemAlbum, Album: album}
	}
	mixes := Shelf{Title: "Mixed for you", Strapline: "Made for you"}
	mixList := placeholderMixes()
	mixes.Items = make([]Item, len(mixList))
	for i, mix := range mixList {
		mix.Songs = nil
		mixes.Items[i] = Item{Kind: ItemPlaylist, Playlist: mix}
	}
	artists := Shelf{Title: "Artists you love"}
	artists.Items = make([]Item, len(s.artists))
	for i, artist := range s.artists {
		artists.Items[i] = Item{Kind: ItemArtist, Artist: artist}
	}
	return Home{Shelves: []Shelf{picks, albums, mixes, artists}, Moods: placeholderHomeMoods()}, nil
}

// Mood implements Source: songs and playlists, others for each mood.
func (s *PlaceholderSource) Mood(ctx context.Context, page MoodPage, id string) ([]Shelf, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	moods := placeholderMoods()
	if page == MoodHome {
		moods = placeholderHomeMoods()
	}
	at := slices.IndexFunc(moods, func(m Mood) bool { return m.ID == id })
	if at < 0 {
		return nil, fmt.Errorf("mood %q: %w", id, ErrNotFound)
	}
	mixes := placeholderMixes()
	playlists := Shelf{Title: moods[at].Name + " playlists", Items: make([]Item, len(mixes))}
	for i := range mixes {
		mix := mixes[(at+i)%len(mixes)]
		mix.Songs = nil
		playlists.Items[i] = Item{Kind: ItemPlaylist, Playlist: mix}
	}
	songs := Shelf{Title: moods[at].Name + " songs", Items: make([]Item, min(quickPicks, len(s.cat.Songs)))}
	for i := range songs.Items {
		songs.Items[i] = Item{Kind: ItemSong, Song: s.cat.Songs[(at+i)%len(s.cat.Songs)]}
	}
	return []Shelf{playlists, songs}, nil
}

// Explore implements Source. New releases are the albums, last added
// first.
func (s *PlaceholderSource) Explore(ctx context.Context) (Explore, error) {
	if err := s.wait(ctx); err != nil {
		return Explore{}, err
	}
	releases := slices.Clone(s.cat.Albums)
	slices.Reverse(releases)
	return Explore{
		NewReleases: releases,
		Moods:       placeholderMoods(),
		Trending:    s.cat.SongsByID(placeholderTrending()),
	}, nil
}

// Lyrics implements Source: a song without lyrics has none, an unknown
// one is ErrNotFound.
func (s *PlaceholderSource) Lyrics(ctx context.Context, songID string) (Lyrics, error) {
	if err := s.wait(ctx); err != nil {
		return Lyrics{}, err
	}
	if _, ok := s.cat.Song(songID); !ok {
		return Lyrics{}, fmt.Errorf("song %q: %w", songID, ErrNotFound)
	}
	lyrics := s.lyrics[songID]
	// The caller keeps them; don't share lines other goroutines read.
	lyrics.Lines = slices.Clone(lyrics.Lines)
	return lyrics, nil
}

// placeholderUser is always signed in, so the placeholder needs no
// Accounts.
const placeholderUser = "Lan"

// Account implements Source.
func (s *PlaceholderSource) Account(ctx context.Context) (Account, error) {
	if err := s.wait(ctx); err != nil {
		return Account{}, err
	}
	return Account{Name: placeholderUser, Handle: "@lan", ID: "placeholder"}, nil
}

// Library implements Source: the saved playlists and albums and every song
// and artist, all copied so the caller may keep them.
func (s *PlaceholderSource) Library(ctx context.Context) (Library, error) {
	if err := s.wait(ctx); err != nil {
		return Library{}, err
	}
	s.mu.Lock()
	playlists, albums := clonePlaylists(s.library), slices.Clone(s.albums)
	s.mu.Unlock()
	return Library{
		Playlists: playlists,
		Albums:    albums,
		Artists:   slices.Clone(s.artists),
		Songs:     slices.Clone(s.cat.Songs),
	}, nil
}

// Like implements Source. The last liked song goes first, as on YouTube
// Music; an unknown song is ErrNotFound.
func (s *PlaceholderSource) Like(ctx context.Context, songID string, liked bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	if _, ok := s.cat.Song(songID); !ok {
		return fmt.Errorf("song %q: %w", songID, ErrNotFound)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.likes = slices.DeleteFunc(s.likes, func(id string) bool { return id == songID })
	if liked {
		s.likes = slices.Insert(s.likes, 0, songID)
	}
	return nil
}

// SaveAlbum implements Source; the album saved last goes first.
func (s *PlaceholderSource) SaveAlbum(ctx context.Context, id string, saved bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	album, ok := s.cat.Album(id)
	if !ok {
		return fmt.Errorf("album %q: %w", id, ErrNotFound)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.albums = slices.DeleteFunc(s.albums, func(a Album) bool { return a.ID == id })
	if saved {
		s.albums = slices.Insert(s.albums, 0, album)
	}
	return nil
}

// SavePlaylist implements Source, for playlists not the user's; the one
// saved last goes first.
func (s *PlaceholderSource) SavePlaylist(ctx context.Context, id string, saved bool) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	playlist, ok := s.cat.Playlist(id)
	if i := s.saved(id); i >= 0 {
		playlist, ok = s.library[i], true
	}
	switch {
	case !ok:
		return fmt.Errorf("playlist %q: %w", id, ErrNotFound)
	case playlist.Editable:
		return fmt.Errorf("playlist %q: the user's", id)
	}
	s.library = slices.DeleteFunc(s.library, func(p Playlist) bool { return p.ID == id })
	if saved {
		s.library = slices.Insert(s.library, 0, clonePlaylist(playlist))
	}
	return nil
}

// CreatePlaylist implements Source: the playlist, the user's, goes first
// in the library, holding the song, if any.
func (s *PlaceholderSource) CreatePlaylist(ctx context.Context, name string, privacy Privacy, songID string) (Playlist, error) {
	if err := s.wait(ctx); err != nil {
		return Playlist{}, err
	}
	if strings.TrimSpace(name) == "" || !privacy.IsValid() {
		return Playlist{}, fmt.Errorf("playlist %q: no name or privacy", name)
	}
	if _, ok := s.cat.Song(songID); !ok && songID != "" {
		return Playlist{}, fmt.Errorf("song %q: %w", songID, ErrNotFound)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.added++
	created := Playlist{ID: "created-" + strconv.Itoa(s.added), Name: name, Owner: placeholderUser, Editable: true}
	saved := created
	if songID != "" {
		saved.Songs, saved.EntryIDs = []string{songID}, []string{created.ID + "/0"}
	}
	s.library = slices.Insert(s.library, 0, saved)
	return created, nil
}

// AddToPlaylist implements Source, for the user's playlists, which hold a
// song once.
func (s *PlaceholderSource) AddToPlaylist(ctx context.Context, playlistID, songID string) (string, error) {
	if err := s.wait(ctx); err != nil {
		return "", err
	}
	if _, ok := s.cat.Song(songID); !ok {
		return "", fmt.Errorf("song %q: %w", songID, ErrNotFound)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.saved(playlistID)
	switch {
	case i < 0 || !s.library[i].Editable:
		return "", fmt.Errorf("playlist %q: not the user's", playlistID)
	case slices.Contains(s.library[i].Songs, songID):
		return "", fmt.Errorf("playlist %q: song %q: %w", playlistID, songID, ErrInPlaylist)
	}
	s.added++
	entryID := playlistID + "/added-" + strconv.Itoa(s.added)
	p := &s.library[i]
	p.Songs, p.EntryIDs = append(p.Songs, songID), append(p.EntryIDs, entryID)
	return entryID, nil
}

// RemoveFromPlaylist implements Source, for the user's playlists.
func (s *PlaceholderSource) RemoveFromPlaylist(ctx context.Context, playlistID, songID, entryID string) error {
	if err := s.wait(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.saved(playlistID)
	if i < 0 || !s.library[i].Editable {
		return fmt.Errorf("playlist %q: not the user's", playlistID)
	}
	p := &s.library[i]
	at := slices.Index(p.EntryIDs, entryID)
	if at < 0 || p.Songs[at] != songID {
		return fmt.Errorf("playlist %q: entry %q of %q: %w", playlistID, entryID, songID, ErrNotFound)
	}
	p.Songs, p.EntryIDs = slices.Delete(p.Songs, at, at+1), slices.Delete(p.EntryIDs, at, at+1)
	return nil
}
