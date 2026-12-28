package daemon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"yt-music-player/internal/account"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"

	"github.com/rs/zerolog/log"
)

var (
	errNoSongs         = fmt.Errorf("%w: no songs", api.ErrInvalid)
	errStart           = fmt.Errorf("%w: start out of range", api.ErrInvalid)
	errNoAccounts      = errors.New("daemon: the source signs in no one")
	errNoCookie        = fmt.Errorf("%w: nothing pasted", catalog.ErrInvalidCredentials)
	errSuperseded      = errors.New("daemon: another sign-in followed")
	errSignOutFollowed = errors.New("daemon: a sign-out followed")
	errNoArguments     = fmt.Errorf("%w: no arguments", api.ErrInvalid)
	errLikeSong        = fmt.Errorf("%w: a like describing another song", api.ErrInvalid)
	errNoPlaylistName  = fmt.Errorf("%w: a playlist without a name or privacy", api.ErrInvalid)
	errEntry           = fmt.Errorf("%w: a playlist's entry without its playlist, song or ID", api.ErrInvalid)
	errLibraryEdit     = fmt.Errorf("%w: a library's edit without its album or playlist, or with both", api.ErrInvalid)
	errEntrySong       = fmt.Errorf("%w: an entry describing another song", api.ErrInvalid)
	// errUnknownMethod is a method of this Proto that nothing serves: a bug,
	// failed loudly rather than answered as done.
	errUnknownMethod = errors.New("daemon: unknown method")
)

// dispatch answers a request. A stopping Service answers none: after a
// hand-off, its peers wait for the next daemon.
func (s *Service) dispatch(c *conn, id uint32, cl *api.Call) {
	if s.isStopping {
		return
	}
	if !c.isCompatible {
		s.bootstrap(c, id, cl)
		return
	}
	if err := cl.Validate(); err != nil {
		log.Debug().Stringer("method", cl.Method).Err(err).Msg("invalid call")
		c.fail(id, err)
		return
	}
	switch cl.Method {
	case api.MethodPing, api.MethodHandoff, api.MethodShutdown:
		s.bootstrap(c, id, cl)
	case api.MethodStatus:
		s.pb.Follow()
		st := s.status()
		c.reply(id, &api.Reply{Status: &st})
	case api.MethodSearch, api.MethodAlbum, api.MethodPlaylist, api.MethodArtist, api.MethodHome,
		api.MethodExplore, api.MethodMood, api.MethodAccount, api.MethodLibrary, api.MethodLyrics,
		api.MethodSearchSuggestions:
		s.fetch(c, id, cl)
	case api.MethodLike:
		like := cl.Like
		if like.Song != nil && like.Song.ID != like.ID {
			c.fail(id, errLikeSong)
			return
		}
		s.acct.Like(like.ID, like.Liked, like.Song, func(err error) { c.fail(id, err) })
	case api.MethodCreatePlaylist, api.MethodAddToPlaylist, api.MethodRemoveFromPlaylist:
		s.editPlaylist(c, id, cl)
	case api.MethodEditLibrary:
		s.editLibrary(c, id, cl.Library)
	case api.MethodSignIn:
		s.signInFor(c, id, cl.SignIn.Credentials)
	case api.MethodSignOut:
		s.signOutFor(c, id)
	case api.MethodRefresh:
		s.acct.Fetch()
		c.reply(id, &api.Reply{})
	case api.MethodPlay, api.MethodPlayAll, api.MethodEnqueue, api.MethodToggle,
		api.MethodPause, api.MethodResume, api.MethodNext, api.MethodPrev,
		api.MethodSeek, api.MethodSetVolume, api.MethodToggleMute,
		api.MethodCycleRepeat, api.MethodToggleShuffle, api.MethodRemove,
		api.MethodMove, api.MethodClearUpNext, api.MethodSetDiscord:
		if err := s.control(cl); err != nil {
			log.Debug().Stringer("method", cl.Method).Err(err).Msg("invalid call")
			c.fail(id, err)
			return
		}
		c.reply(id, &api.Reply{})
	default:
		log.Debug().Stringer("method", cl.Method).Msg("unknown method")
		c.fail(id, errUnknownMethod)
	}
}

// editPlaylist has the account edit its playlists for c; the edit that
// went through follows the reply as an event.
func (s *Service) editPlaylist(c *conn, id uint32, cl *api.Call) {
	if cl.Method == api.MethodCreatePlaylist {
		create := cl.Create
		if strings.TrimSpace(create.Name) == "" || !create.Privacy.IsValid() {
			c.fail(id, errNoPlaylistName)
			return
		}
		s.acct.CreatePlaylist(create.Name, create.Privacy, create.SongID, func(created catalog.Playlist, err error) {
			if err != nil {
				c.fail(id, err)
				return
			}
			c.reply(id, &api.Reply{Playlist: &api.PlaylistReply{Playlist: created}})
		})
		return
	}
	entry := cl.Entry
	isRemove := cl.Method == api.MethodRemoveFromPlaylist
	switch {
	case entry.PlaylistID == "" || entry.SongID == "" || isRemove && entry.EntryID == "":
		c.fail(id, errEntry)
	case entry.Song != nil && entry.Song.ID != entry.SongID:
		c.fail(id, errEntrySong)
	case isRemove:
		s.acct.RemoveFromPlaylist(entry.PlaylistID, entry.SongID, entry.EntryID, func(err error) { c.fail(id, err) })
	default:
		s.acct.AddToPlaylist(entry.PlaylistID, entry.SongID, entry.Song, func(err error) { c.fail(id, err) })
	}
}

// editLibrary has the account save an album or playlist for c, or take it
// out; the edit that went through follows the reply as an event.
func (s *Service) editLibrary(c *conn, id uint32, edit *api.LibraryEdit) {
	isAlbum := edit.Album != nil && edit.Album.ID != ""
	isPlaylist := edit.Playlist != nil && edit.Playlist.ID != ""
	if isAlbum == isPlaylist {
		c.fail(id, errLibraryEdit)
		return
	}
	s.acct.EditLibrary(account.LibraryEdit(*edit), func(err error) { c.fail(id, err) })
}

// bootstrap answers the methods of every Proto, and only those.
func (s *Service) bootstrap(c *conn, id uint32, cl *api.Call) {
	switch cl.Method {
	case api.MethodPing:
		c.reply(id, &api.Reply{})
	case api.MethodShutdown:
		c.reply(id, &api.Reply{})
		s.stop(time.Time{})
	case api.MethodHandoff:
		if cl.Hand == nil {
			c.fail(id, errNoArguments)
			return
		}
		s.handoff(c, id, cl.Hand.Wait)
	default:
		c.reply(id, &api.Reply{Err: errProto})
	}
}

// handoff tells the other connections, answers, then stops, saving with
// resumePlaying.
func (s *Service) handoff(c *conn, id uint32, wait time.Duration) {
	ev := &api.Event{Handoff: &api.HandoffEvent{By: c.hello.PID, Wait: wait}}
	for o := range s.conns {
		if o != c {
			o.send(api.Frame{Event: ev})
		}
	}
	c.reply(id, &api.Reply{})
	s.stop(s.now().Add(wait + resumeSlack))
}

// control changes the player; the engine follows as the batch settles.
func (s *Service) control(cl *api.Call) error {
	p := s.player
	// Prev and the rest act on where the song is now.
	s.pb.Follow()
	switch cl.Method {
	case api.MethodPlay, api.MethodPlayAll, api.MethodEnqueue:
		ids := cl.IDs.IDs
		if len(ids) == 0 {
			return errNoSongs
		}
		start := cl.IDs.Start
		if start < 0 || start >= len(ids) {
			return errStart
		}
		// Decoded for this call, so the daemon's own to edit; kept until
		// they leave the queue, the IDs in the player's too.
		catalog.ShareStrings(cl.IDs.Songs)
		catalog.ShareIDs(ids, cl.IDs.Songs)
		s.cat.Add(cl.IDs.Songs, nil, nil)
		switch cl.Method {
		case api.MethodPlay:
			p.Play(ids[start])
		case api.MethodPlayAll:
			p.PlayAll(ids, start)
		default:
			p.Enqueue(ids, cl.IDs.Next)
		}
	case api.MethodToggle:
		p.TogglePlay()
	case api.MethodPause:
		p.Pause()
	case api.MethodResume:
		p.Resume()
	case api.MethodNext:
		p.Next()
	case api.MethodPrev:
		p.Prev()
	case api.MethodSeek:
		p.Seek(cl.Seek.Seconds)
	case api.MethodSetVolume:
		p.SetVolume(cl.Volume.Volume)
	case api.MethodToggleMute:
		p.ToggleMute()
	case api.MethodCycleRepeat:
		p.CycleRepeat()
	case api.MethodToggleShuffle:
		p.ToggleShuffle()
	case api.MethodRemove:
		if id := cl.Index.ID; id != "" {
			p.RemoveSong(id)
		} else {
			p.Remove(cl.Index.Index)
		}
	case api.MethodMove:
		if m := cl.Move; m.ID != "" {
			p.MoveSong(m.ID, m.Before)
		} else {
			p.Move(m.From, m.To)
		}
	case api.MethodClearUpNext:
		p.ClearUpNext()
	case api.MethodSetDiscord:
		return s.setDiscord(cl.Discord.On)
	default:
		return errUnknownMethod
	}
	return nil
}

// fetch asks the source off the loop; a request canceled meanwhile gets
// no reply. A long one goes in parts (api.Reply.Split). Its ErrSignedOut
// signs out after the reply, as the account's own requests do.
func (s *Service) fetch(c *conn, id uint32, cl *api.Call) {
	s.cancelCall(c, id)
	ctx, cancel := context.WithCancel(s.ctx)
	c.calls[id] = cancel
	src, gen := s.src, s.acct.Gen()
	go func() {
		r := ask(catalog.WithLanguage(ctx, cl.Language), src, cl)
		if ctx.Err() != nil {
			return
		}
		ahead := r.Split()
		s.post(func() {
			if ctx.Err() != nil {
				return
			}
			delete(c.calls, id)
			cancel()
			c.replyAhead(id, ahead, r)
			s.acct.Answered(gen, r.Err.Err())
		})
	}()
}

// ask runs a catalog request off the loop: it touches nothing but src.
func ask(ctx context.Context, src catalog.Source, cl *api.Call) *api.Reply {
	var (
		r   api.Reply
		err error
	)
	switch cl.Method {
	case api.MethodSearch:
		var results catalog.Results
		results, err = src.Search(ctx, cl.Query.Query)
		r.Results = &results
	case api.MethodSearchSuggestions:
		var s api.SuggestionsReply
		s.Queries, err = src.SearchSuggestions(ctx, cl.Query.Query)
		r.Suggestions = &s
	case api.MethodAlbum:
		var a api.AlbumReply
		a.Album, a.Songs, err = src.Album(ctx, cl.Ref.ID)
		r.Album = &a
	case api.MethodPlaylist:
		var p api.PlaylistReply
		p.Playlist, p.Songs, err = src.Playlist(ctx, cl.Ref.ID)
		r.Playlist = &p
	case api.MethodArtist:
		var page catalog.ArtistPage
		page, err = src.Artist(ctx, cl.Ref.ID)
		r.Artist = &page
	case api.MethodHome:
		var home catalog.Home
		home, err = src.Home(ctx)
		r.Home = &home
	case api.MethodMood:
		var home catalog.Home
		home.Shelves, err = src.Mood(ctx, cl.Mood.Page, cl.Mood.ID)
		r.Home = &home
	case api.MethodExplore:
		var explore catalog.Explore
		explore, err = src.Explore(ctx)
		r.Explore = &explore
	case api.MethodAccount:
		var a catalog.Account
		a, err = src.Account(ctx)
		r.Account = &a
	case api.MethodLibrary:
		var lib catalog.Library
		lib, err = src.Library(ctx)
		r.Library = &lib
	case api.MethodLyrics:
		var lyrics catalog.Lyrics
		lyrics, err = src.Lyrics(ctx, cl.Ref.ID)
		r.Lyrics = &lyrics
	default:
		err = errUnknownMethod
	}
	if err != nil {
		log.Debug().Stringer("method", cl.Method).Err(err).Msg("catalog request failed")
		return &api.Reply{Err: api.Encode(err)}
	}
	return &r
}

// pendingReply is a request answered later.
type pendingReply struct {
	c  *conn
	id uint32
}

// pendingSignIn is a SignIn in flight, answered once.
type pendingSignIn struct {
	pendingReply
	isAnswered bool
}

// settle marks p answered and drops it from its connection's calls; false
// if it was already.
func (p *pendingSignIn) settle() bool {
	if p.isAnswered {
		return false
	}
	p.isAnswered = true
	delete(p.c.calls, p.id)
	return true
}

func (p *pendingSignIn) fail(err error) {
	if p.settle() {
		p.c.fail(p.id, err)
	}
}

// signInFor signs in for c. A sign-in replaces the one in flight, whose
// caller hears so now, as the account never answers a sign-in canceled.
// A Cancel of the request, or the end of its connection, cancels the
// account's sign-in unless another replaced it; it gets no reply.
func (s *Service) signInFor(c *conn, id uint32, credentials string) {
	switch {
	case !s.acct.CanSignIn():
		c.fail(id, errNoAccounts)
		return
	case api.CleanCredentials(credentials) == "":
		c.fail(id, errNoCookie)
		return
	}
	if s.signIn != nil {
		s.signIn.fail(errSuperseded)
	}
	s.cancelCall(c, id)
	p := &pendingSignIn{pendingReply: pendingReply{c, id}}
	s.signIn = p
	c.calls[id] = func() { s.cancelSignIn(p) }
	s.acct.SignIn(credentials, func(user catalog.Account, err error) {
		if s.signIn == p {
			s.signIn = nil
		}
		if err != nil {
			p.fail(err)
			return
		}
		if p.settle() {
			c.reply(id, &api.Reply{Account: &user})
		}
	})
}

// cancelSignIn drops p's reply and, if p is still in flight, cancels the
// account's sign-in.
func (s *Service) cancelSignIn(p *pendingSignIn) {
	p.isAnswered = true
	if s.signIn != p {
		return
	}
	s.signIn = nil
	s.acct.CancelSignIn()
}

// signOutFor signs out for c; a SignOut in flight answers it too. One
// that went through fails the sign-in in flight.
func (s *Service) signOutFor(c *conn, id uint32) {
	if !s.acct.CanSignIn() {
		c.fail(id, errNoAccounts)
		return
	}
	s.signOuts = append(s.signOuts, pendingReply{c, id})
	if s.acct.IsSigningOut() {
		return
	}
	s.acct.SignOut(func(err error) {
		waiting := s.signOuts
		s.signOuts = nil
		// A successful sign-out canceled the account's sign-in, which
		// never answers.
		if err == nil && s.signIn != nil {
			s.signIn.fail(errSignOutFollowed)
			s.signIn = nil
		}
		for _, p := range waiting {
			p.c.fail(p.id, err)
		}
	})
}
