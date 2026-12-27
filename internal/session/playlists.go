package session

import (
	"errors"
	"slices"
	"strings"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/notice"
)

// removal is an entry RemoveFromPlaylist took out at once: what to put
// back where if the daemon says it failed.
type removal struct {
	playlistID, songID string
	at                 int
}

// playlistRes is the loader's fetch of playlist id's page.
func playlistRes(id string) fetchstate.Resource {
	return fetchstate.Resource{Kind: fetchstate.Playlist, ID: id}
}

// isFetched reports whether the catalog holds playlist id's songs as its
// page's fetch brought them, edits since applied.
func (s *Session) isFetched(id string) bool {
	return s.fetches.Get(playlistRes(id)).State == fetchstate.Loaded
}

// CreatePlaylist has the daemon make a playlist of the account's, named
// name, holding song songID, or none if ""; a notice tells how it went,
// and its event adds it to the library.
func (s *Session) CreatePlaylist(name string, privacy catalog.Privacy, songID string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if !s.isSignedIn {
		s.notify(signInForPlaylists())
		return
	}
	s.editing++
	s.daemon.CreatePlaylist(name, privacy, songID, func(_ catalog.Playlist, err error) {
		s.editing--
		done := notice.PlaylistAdded
		if songID == "" {
			done = notice.PlaylistCreated
		}
		s.finishEdit(done, notice.PlaylistCreateFailed, name, err)
	})
}

// AddToPlaylist has the daemon add song songID at the end of playlist
// playlistID, one of the account's; a notice tells how it went, and its
// event adds it to the playlist fetched. A song the playlist holds already,
// fetched or not, is not added again.
func (s *Session) AddToPlaylist(playlistID, songID string) {
	if playlistID == "" || songID == "" {
		return
	}
	if !s.isSignedIn {
		s.notify(signInForPlaylists())
		return
	}
	pl, _ := s.cat.Playlist(playlistID)
	if s.isFetched(playlistID) && slices.Contains(pl.Songs, songID) {
		s.notify(playlistNotice(notice.KindInfo, notice.PlaylistHasSong, pl.Name))
		return
	}
	var song *catalog.Song
	if known, ok := s.cat.Song(songID); ok {
		song = &known
	}
	s.editing++
	s.daemon.AddToPlaylist(playlistID, songID, song, func(err error) {
		s.editing--
		if errors.Is(err, catalog.ErrInPlaylist) {
			s.notify(playlistNotice(notice.KindInfo, notice.PlaylistHasSong, pl.Name))
			return
		}
		s.finishEdit(notice.PlaylistAdded, notice.PlaylistAddFailed, pl.Name, err)
	})
}

// finishEdit tells how an edit of playlist name went: done's notice, or
// why not, failed's.
func (s *Session) finishEdit(done, failed notice.Code, name string, err error) {
	switch {
	case errors.Is(err, catalog.ErrSignedOut):
		// The Account event of the sign-out comes next.
		s.notify(signInForPlaylists())
	case err != nil:
		s.notify(failedPlaylist(failed, name, err))
	default:
		s.notify(playlistNotice(notice.KindInfo, done, name))
	}
}

// RemoveFromPlaylist takes song songID out of playlist playlistID, one of
// the account's, at once, then has the daemon remove it; on failure it
// is put back and a notice tells why. at is the song's place in the
// playlist, which tells its entry from another of the same song's.
func (s *Session) RemoveFromPlaylist(playlistID, songID string, at int) {
	pl, ok := s.cat.Playlist(playlistID)
	if !ok || !pl.Editable {
		return
	}
	if !s.isSignedIn {
		s.notify(signInForPlaylists())
		return
	}
	if at < 0 || at >= len(pl.Songs) || pl.Songs[at] != songID {
		at = slices.Index(pl.Songs, songID)
	}
	if at < 0 || at >= len(pl.EntryIDs) {
		return
	}
	entryID := pl.EntryIDs[at]
	if _, ok := s.removing[entryID]; ok {
		return
	}
	s.cat.RemovePlaylistEntry(playlistID, entryID)
	if s.removing == nil {
		s.removing = map[string]removal{}
	}
	s.removing[entryID] = removal{playlistID: playlistID, songID: songID, at: at}
	s.editing++
	s.daemon.RemoveFromPlaylist(playlistID, songID, entryID, func(err error) {
		s.editing--
		s.finishRemove(entryID, pl.Name, err)
	})
}

func (s *Session) finishRemove(entryID, name string, err error) {
	r, ok := s.removing[entryID]
	// The account changed meanwhile.
	if !ok {
		return
	}
	delete(s.removing, entryID)
	switch {
	case errors.Is(err, catalog.ErrSignedOut):
		s.notify(signInForPlaylists())
	case err != nil:
		if pl, ok := s.cat.Playlist(r.playlistID); ok && !slices.Contains(pl.EntryIDs, entryID) {
			s.cat.InsertPlaylistEntry(r.playlistID, min(r.at, len(pl.Songs)), r.songID, entryID)
		}
		s.notify(failedPlaylist(notice.PlaylistRemoveFailed, name, err))
	}
}

// ApplyPlaylistEdit keeps an edit that went through (remote.AccountEvents):
// a playlist created goes first in the library, a song added at the end of
// the playlist fetched, a song removed goes. A fetch in flight of either,
// maybe answered before the edit, is made again.
func (s *Session) ApplyPlaylistEdit(edit api.PlaylistEdit) {
	if !s.isSignedIn {
		return
	}
	id := edit.Playlist.ID
	switch {
	case edit.Created:
		s.cat.Add(nil, nil, []catalog.Playlist{edit.Playlist})
		s.addToLibrary(id)
	case edit.Removed:
		s.cat.RemovePlaylistEntry(id, edit.EntryID)
	case s.isFetched(id):
		if edit.Song != nil {
			s.cat.Add([]catalog.Song{*edit.Song}, nil, nil)
		}
		if pl, _ := s.cat.Playlist(id); !slices.Contains(pl.EntryIDs, edit.EntryID) {
			s.cat.InsertPlaylistEntry(id, len(pl.Songs), edit.SongID, edit.EntryID)
		}
	}
	if res := playlistRes(id); s.fetches.Get(res).State == fetchstate.Loading {
		s.loader.Forget(res)
	}
}

// addToLibrary puts playlist id first in the library, as YouTube Music
// lists a playlist just made.
func (s *Session) addToLibrary(id string) {
	saved := s.cat.LibraryPlaylists()
	ids := make([]string, 0, len(saved)+1)
	ids = append(ids, id)
	for _, pl := range saved {
		if pl.ID != id {
			ids = append(ids, pl.ID)
		}
	}
	s.cat.SetLibrary(ids)
	if s.libraryJob.IsRunning() {
		s.libraryJob.Stop()
		s.fetchLibrary()
		return
	}
	s.saveCache()
}

func playlistNotice(kind notice.Kind, title notice.Code, name string) notice.Notice {
	return notice.Notice{Kind: kind, Title: title, Args: []string{name}, Topic: notice.TopicPlaylist}
}

func failedPlaylist(title notice.Code, name string, err error) notice.Notice {
	n := failed(notice.KindFailure, title, err, name)
	n.Topic = notice.TopicPlaylist
	return n
}

func signInForPlaylists() notice.Notice {
	return notice.Notice{Kind: notice.KindNeedsAccount, Title: notice.SignInForPlaylists, Topic: notice.TopicSignIn}
}
