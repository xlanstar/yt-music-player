package catalog

import (
	"context"
	"errors"
)

// ErrNotFound is returned by a Source for an ID it does not know.
var ErrNotFound = errors.New("catalog: not found")

// ErrSignedOut is returned by a Source for requests that need an account
// while none is signed in.
var ErrSignedOut = errors.New("catalog: signed out")

// ErrInPlaylist is returned by a Source's AddToPlaylist for a song the
// playlist holds already.
var ErrInPlaylist = errors.New("catalog: already in the playlist")

// ErrInvalidCredentials is wrapped by Accounts.SignIn's error for
// credentials that hold no usable session, so a caller tells them from a
// failure to check them without knowing the Source.
var ErrInvalidCredentials = errors.New("catalog: invalid credentials")

// LikedID is YouTube Music's playlist ID for the user's liked songs.
const LikedID = "LM"

// Account is the signed-in user.
type Account struct {
	Name string
	// Handle is the channel handle, e.g. "@lan"; often empty.
	Handle string
	Photo  Art
	// ID tells this sign-in from any other, the same user's again too, as
	// names do not: random, made at sign-in and kept with the credentials.
	ID string
}

// Library is what the user saved, each list in the source's order.
type Library struct {
	Playlists []Playlist // Songs usually empty until fetched
	Albums    []Album
	Artists   []Artist
	Songs     []Song
}

// Results are search results, in the source's order.
type Results struct {
	Songs   []Song
	Albums  []Album
	Artists []Artist
}

// IsEmpty reports whether the search found nothing.
func (r Results) IsEmpty() bool {
	return len(r.Songs) == 0 && len(r.Albums) == 0 && len(r.Artists) == 0
}

// Source is where music comes from: YouTube Music or the placeholder.
// Methods may be slow and are called off the UI thread, so they must be
// safe for concurrent use and honor ctx.
type Source interface {
	Search(ctx context.Context, query string) (Results, error)
	// SearchSuggestions returns the searches that text, still being typed,
	// may go on to, best first.
	SearchSuggestions(ctx context.Context, text string) ([]string, error)
	// Album returns an album with its tracks in order.
	Album(ctx context.Context, id string) (Album, []Song, error)
	// Playlist returns a playlist with its songs in order; the playlist's
	// Songs holds their IDs.
	Playlist(ctx context.Context, id string) (Playlist, []Song, error)
	// Artist returns an artist's page, by the artist's channel.
	Artist(ctx context.Context, id string) (ArtistPage, error)

	Home(ctx context.Context) (Home, error)
	Explore(ctx context.Context) (Explore, error)
	// Mood returns the shelves of one of page's moods, by its ID.
	Mood(ctx context.Context, page MoodPage, id string) ([]Shelf, error)
	// Lyrics returns a song's lyrics; a song without any has none, not
	// an error.
	Lyrics(ctx context.Context, songID string) (Lyrics, error)

	// Account, Library, Like and the library's and playlists' edits return
	// ErrSignedOut when no one is signed in.
	Account(ctx context.Context) (Account, error)
	Library(ctx context.Context) (Library, error)
	Like(ctx context.Context, songID string, liked bool) error
	// SaveAlbum saves an album to the library or takes it out, SavePlaylist
	// another's playlist.
	SaveAlbum(ctx context.Context, id string, saved bool) error
	SavePlaylist(ctx context.Context, id string, saved bool) error
	// CreatePlaylist makes a playlist of the account's holding song songID,
	// or none if "", and returns it, Editable, without its songs.
	CreatePlaylist(ctx context.Context, name string, privacy Privacy, songID string) (Playlist, error)
	// AddToPlaylist adds a song at the end of an editable playlist and
	// returns its entry's ID (Playlist.EntryIDs); ErrInPlaylist if there.
	AddToPlaylist(ctx context.Context, playlistID, songID string) (entryID string, err error)
	// RemoveFromPlaylist takes a song's entry out of an editable playlist.
	RemoveFromPlaylist(ctx context.Context, playlistID, songID, entryID string) error
}

// Accounts signs a Source in and out. Methods are safe for concurrent
// use; credentials persist across launches.
type Accounts interface {
	// SignIn checks credentials (a copied Cookie header), stores them and
	// returns their account. Bad credentials return an error and leave
	// the current account signed in.
	SignIn(ctx context.Context, credentials string) (Account, error)
	SignOut() error
}
