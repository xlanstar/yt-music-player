package session

import (
	"errors"
	"slices"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/notice"
)

// pendingSave is an album or playlist whose edit is not answered yet. One
// edit of it is sent at a time, the next once answered: saving an album
// looks it up first, so a removal sent meanwhile would overtake it.
type pendingSave struct {
	// edit is the latest asked, which shows.
	edit api.LibraryEdit
	// wasSaved is whether the account's library holds it, as last heard,
	// and at its place there, or where it goes: what a failure goes back to.
	wasSaved bool
	at       int
}

// IsSaved reports whether the library holds res, an album or playlist, as
// far as it was fetched: LibraryRes says whether it was.
func (s *Session) IsSaved(res fetchstate.Resource) bool { return s.savedAt(res) >= 0 }

// savedAt is res's place in the library, or -1.
func (s *Session) savedAt(res fetchstate.Resource) int {
	if res.Kind == fetchstate.Album {
		return slices.IndexFunc(s.library.Albums, func(al catalog.Album) bool { return al.ID == res.ID })
	}
	return slices.IndexFunc(s.cat.LibraryPlaylists(), func(pl catalog.Playlist) bool { return pl.ID == res.ID })
}

// SetSaved saves res, an album or another's playlist the catalog knows, to
// the library at once, or takes it out, then has the daemon do it; on
// failure it is undone and a notice tells why. Until the library is
// fetched, which says what there is to do, it does nothing.
func (s *Session) SetSaved(res fetchstate.Resource, saved bool) {
	if s.fetches.Get(AccountRes).State == fetchstate.SignedOut {
		s.notify(signInToSave())
		return
	}
	if s.fetches.Get(LibraryRes).State != fetchstate.Loaded || s.IsSaved(res) == saved {
		return
	}
	edit, ok := s.libraryEdit(res, saved)
	if !ok {
		return
	}
	p := s.saving[res]
	isFirst := p == nil
	if isFirst {
		p = &pendingSave{wasSaved: !saved, at: max(s.savedAt(res), 0)}
		s.saving[res] = p
	}
	p.edit = edit
	s.place(p.edit, p.at)
	if isFirst {
		s.sendSave(res, p)
	}
}

// libraryEdit describes res from the catalog, a playlist without its
// songs; the account's own playlists are in its library for good.
func (s *Session) libraryEdit(res fetchstate.Resource, saved bool) (api.LibraryEdit, bool) {
	switch res.Kind {
	case fetchstate.Album:
		al, ok := s.cat.Album(res.ID)
		return api.LibraryEdit{Album: &al, Saved: saved}, ok
	case fetchstate.Playlist:
		pl, ok := s.cat.Playlist(res.ID)
		pl.Songs, pl.EntryIDs = nil, nil
		return api.LibraryEdit{Playlist: &pl, Saved: saved}, ok && !pl.Editable
	}
	return api.LibraryEdit{}, false
}

func (s *Session) sendSave(res fetchstate.Resource, p *pendingSave) {
	sent := p.edit.Saved
	s.daemon.EditLibrary(p.edit, func(err error) { s.finishSave(res, p, sent, err) })
}

func (s *Session) finishSave(res fetchstate.Resource, p *pendingSave, sent bool, err error) {
	// The account changed meanwhile.
	if s.saving[res] != p {
		return
	}
	if err == nil {
		p.wasSaved = sent
	}
	asked := p.edit.Saved
	isDone := asked == p.wasSaved
	switch {
	case errors.Is(err, catalog.ErrSignedOut):
		// The Account event of the sign-out comes next.
		delete(s.saving, res)
		s.notify(signInToSave())
		return
	case !isDone && asked != sent:
		s.sendSave(res, p)
		return
	}
	delete(s.saving, res)
	if !isDone {
		p.edit.Saved = p.wasSaved
		s.place(p.edit, p.at)
		s.notify(saveFailed(p.edit, asked, err))
	}
	if err != nil {
		// Saved meanwhile, the cache may hold what failed; what went
		// through comes as an event, which saves it.
		s.saveCache()
	}
}

// ApplyLibraryEdit keeps an edit of the library that went through
// (remote.AccountEvents): an album or playlist saved goes first. The
// user's own, not answered yet, stays over it.
func (s *Session) ApplyLibraryEdit(edit api.LibraryEdit) {
	if !s.isSignedIn {
		return
	}
	var res fetchstate.Resource
	switch {
	case edit.Album != nil:
		res = fetchstate.Resource{Kind: fetchstate.Album, ID: edit.Album.ID}
	case edit.Playlist != nil:
		res = playlistRes(edit.Playlist.ID)
	default:
		return
	}
	if p := s.saving[res]; p != nil {
		p.wasSaved = edit.Saved
	} else if s.IsSaved(res) != edit.Saved {
		if edit.Album != nil {
			s.cat.Add(nil, []catalog.Album{*edit.Album}, nil)
		} else {
			s.cat.Add(nil, nil, []catalog.Playlist{*edit.Playlist})
		}
		s.place(edit, 0)
	}
	s.libraryEdited()
}

// reapplySaves shows the edits not answered yet over a library fetched,
// which may be from before or after they went through.
func (s *Session) reapplySaves() {
	for res, p := range s.saving {
		at := s.savedAt(res)
		p.wasSaved, p.at = at >= 0, max(at, 0)
		s.place(p.edit, p.at)
	}
}

// place shows edit: its album or playlist at place at of the library, or
// not there.
func (s *Session) place(edit api.LibraryEdit, at int) {
	if edit.Playlist != nil {
		s.placePlaylist(edit.Playlist.ID, edit.Saved, at)
		return
	}
	// New slices, as the UI may hold the old one.
	albums := slices.DeleteFunc(slices.Clone(s.library.Albums), func(al catalog.Album) bool { return al.ID == edit.Album.ID })
	if edit.Saved {
		albums = slices.Insert(albums, min(at, len(albums)), *edit.Album)
	}
	s.library.Albums = albums
}

func (s *Session) placePlaylist(id string, saved bool, at int) {
	playlists := s.cat.LibraryPlaylists()
	ids := make([]string, 0, len(playlists)+1)
	for _, pl := range playlists {
		if pl.ID != id {
			ids = append(ids, pl.ID)
		}
	}
	if saved {
		ids = slices.Insert(ids, min(at, len(ids)), id)
	}
	s.cat.SetLibrary(ids)
}

// libraryEdited keeps the library after an edit that went through; a fetch
// in flight, maybe answered before it, is made again.
func (s *Session) libraryEdited() {
	if s.libraryJob.IsRunning() {
		s.libraryJob.Stop()
		s.fetchLibrary()
		return
	}
	s.saveCache()
}

func saveFailed(edit api.LibraryEdit, saved bool, err error) notice.Notice {
	title := notice.SaveFailed
	if !saved {
		title = notice.UnsaveFailed
	}
	if edit.Album != nil {
		return failed(notice.KindFailure, title, err, edit.Album.Title)
	}
	return failed(notice.KindFailure, title, err, edit.Playlist.Name)
}

func signInToSave() notice.Notice {
	return notice.Notice{Kind: notice.KindNeedsAccount, Title: notice.SignInToSave, Topic: notice.TopicSignIn}
}
