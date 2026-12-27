package remote

import (
	"context"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
)

// Account is what a session asks of ytmd's account, over a Client whose
// Go keeps each answer in its place among the events. Use it on the
// thread the Client posts to.
type Account struct {
	c            *Client
	cancelSignIn context.CancelFunc // the latest sign-in's
}

// NewAccount returns the account over c, whose Handler must give the
// account's events to the session.
func NewAccount(c *Client) *Account { return &Account{c: c} }

// Refresh has who is signed in fetched anew, whose result comes as an
// event; done gets why the request failed, or nil.
func (a *Account) Refresh(done func(error)) {
	a.c.Go(context.Background(), api.Call{Method: api.MethodRefresh}, func(_ *api.Reply, err error) { done(err) })
}

// Like likes or unlikes song id; song, when liked, is what the caller
// knows of it, or nil.
func (a *Account) Like(id string, liked bool, song *catalog.Song, done func(error)) {
	a.c.Go(context.Background(), api.Call{Method: api.MethodLike, Like: &api.LikeArgs{ID: id, Liked: liked, Song: song}},
		func(_ *api.Reply, err error) { done(err) })
}

// CreatePlaylist makes a playlist of the account's holding song songID,
// or none if ""; done gets it, without songs.
func (a *Account) CreatePlaylist(name string, privacy catalog.Privacy, songID string, done func(catalog.Playlist, error)) {
	create := &api.CreatePlaylistArgs{Name: name, SongID: songID, Privacy: privacy}
	a.c.Go(context.Background(), api.Call{Method: api.MethodCreatePlaylist, Create: create},
		func(reply *api.Reply, err error) {
			created, err := resultOf(reply, err, func(r *api.Reply) *api.PlaylistReply { return r.Playlist })
			done(created.Playlist, err)
		})
}

// AddToPlaylist adds song songID at the end of playlist playlistID; song
// is what the caller knows of it, or nil.
func (a *Account) AddToPlaylist(playlistID, songID string, song *catalog.Song, done func(error)) {
	entry := &api.EntryArgs{PlaylistID: playlistID, SongID: songID, Song: song}
	a.c.Go(context.Background(), api.Call{Method: api.MethodAddToPlaylist, Entry: entry},
		func(_ *api.Reply, err error) { done(err) })
}

// RemoveFromPlaylist takes song songID's entry entryID out of playlist
// playlistID.
func (a *Account) RemoveFromPlaylist(playlistID, songID, entryID string, done func(error)) {
	entry := &api.EntryArgs{PlaylistID: playlistID, SongID: songID, EntryID: entryID}
	a.c.Go(context.Background(), api.Call{Method: api.MethodRemoveFromPlaylist, Entry: entry},
		func(_ *api.Reply, err error) { done(err) })
}

// EditLibrary saves edit's album or playlist to the account's library, or
// takes it out.
func (a *Account) EditLibrary(edit api.LibraryEdit, done func(error)) {
	a.c.Go(context.Background(), api.Call{Method: api.MethodEditLibrary, Library: &edit},
		func(_ *api.Reply, err error) { done(err) })
}

// SignIn sends credentials as pasted, canceling the sign-in in flight;
// the daemon drops a sign-in canceled or replaced.
func (a *Account) SignIn(credentials string, done func(catalog.Account, error)) {
	a.CancelSignIn()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelSignIn = cancel
	a.c.Go(ctx, api.Call{Method: api.MethodSignIn, SignIn: &api.SignInArgs{Credentials: credentials}},
		func(reply *api.Reply, err error) {
			cancel()
			done(resultOf(reply, err, accountOf))
		})
}

// CancelSignIn gives up the sign-in in flight.
func (a *Account) CancelSignIn() {
	if a.cancelSignIn != nil {
		a.cancelSignIn()
		a.cancelSignIn = nil
	}
}

// SignOut clears the stored credentials.
func (a *Account) SignOut(done func(error)) {
	a.c.Go(context.Background(), api.Call{Method: api.MethodSignOut}, func(_ *api.Reply, err error) { done(err) })
}
