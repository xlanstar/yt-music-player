package session

import (
	"errors"
	"slices"
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/fetchstate"
	"yt-music-player/internal/notice"
)

var (
	farAlbum  = catalog.Album{ID: "MPREb_far", Title: "Far Signals", Artist: "Nova Static"}
	nearAlbum = catalog.Album{ID: "MPREb_near", Title: "Near Field", Artist: "Nova Static"}
	hours     = catalog.Playlist{ID: "PLhours", Name: "Static Hours", Songs: []string{"far-1"}}

	farRes   = fetchstate.Resource{Kind: fetchstate.Album, ID: farAlbum.ID}
	nearRes  = fetchstate.Resource{Kind: fetchstate.Album, ID: nearAlbum.ID}
	hoursRes = playlistRes(hours.ID)
	mixRes   = playlistRes(adaMix.ID)
)

// albumLibrary is Ada's with two albums saved, far the second.
func albumLibrary() catalog.Library {
	lib := adaLibrary()
	lib.Albums = []catalog.Album{nearAlbum, farAlbum}
	return lib
}

// withAlbums is signed in as Ada, albumLibrary fetched and hours known.
func withAlbums(t *testing.T) *fixture {
	t.Helper()
	f := signedIn(t)
	f.cat.Add(nil, nil, []catalog.Playlist{hours})
	f.s.Retry(LibraryRes)
	f.answer(t, "library", "", catalogtest.Reply{Library: albumLibrary()})
	return f
}

func wantAlbums(t *testing.T, f *fixture, want ...string) {
	t.Helper()
	got := []string{}
	for _, al := range f.s.Library().Albums {
		got = append(got, al.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("albums %q, want %q", got, want)
	}
}

func wantPlaylists(t *testing.T, f *fixture, want ...string) {
	t.Helper()
	if got := libraryIDs(f.cat); !slices.Equal(got, want) {
		t.Errorf("playlists %q, want %q", got, want)
	}
}

func saveNotice(title notice.Code, name string) notice.Notice {
	return notice.Notice{Kind: notice.KindFailure, Title: title, Detail: notice.Reason, Args: []string{name, "refused"}}
}

func TestSaveAlbum(t *testing.T) {
	f := withAlbums(t)
	held := f.s.Library().Albums
	f.s.SetSaved(farRes, false)
	// Gone at once.
	wantAlbums(t, f, nearAlbum.ID)
	if f.s.IsSaved(farRes) || !f.s.IsBusy() || len(held) != 2 || held[1] != farAlbum {
		t.Errorf("while removing: saved %v, the slice held before %+v", f.s.IsSaved(farRes), held)
	}
	remove := f.d.next(t, "save -"+farAlbum.ID)
	if *remove.edit.Album != farAlbum {
		t.Errorf("described %+v", remove.edit.Album)
	}
	remove.done(nil)
	f.s.ApplyLibraryEdit(remove.edit)
	wantAlbums(t, f, nearAlbum.ID)
	if f.s.IsBusy() {
		t.Error("busy once removed")
	}

	f.s.SetSaved(farRes, true)
	f.s.SetSaved(farRes, true)
	wantAlbums(t, f, farAlbum.ID, nearAlbum.ID)
	f.d.next(t, "save +"+farAlbum.ID).done(nil)
	wantAlbums(t, f, farAlbum.ID, nearAlbum.ID)
	wantNotices(t, f)
}

func TestSavePlaylist(t *testing.T) {
	f := withAlbums(t)
	f.s.SetSaved(hoursRes, true)
	wantPlaylists(t, f, hours.ID, adaMix.ID)
	save := f.d.next(t, "save +"+hours.ID)
	if pl := save.edit.Playlist; pl.Name != hours.Name || pl.Songs != nil {
		t.Errorf("described %+v", pl)
	}
	save.done(nil)
	f.s.ApplyLibraryEdit(save.edit)
	wantPlaylists(t, f, hours.ID, adaMix.ID)
	if pl := playlistOf(t, f, hours.ID); !slices.Equal(pl.Songs, hours.Songs) {
		t.Errorf("its songs fetched became %q", pl.Songs)
	}
	f.s.SetSaved(hoursRes, false)
	wantPlaylists(t, f, adaMix.ID)
	f.d.next(t, "save -"+hours.ID).done(nil)
	wantPlaylists(t, f, adaMix.ID)
	wantNotices(t, f)
}

// A failure, as a ytmd too old for the method answers too, puts it back
// where it was and says why.
func TestSaveFails(t *testing.T) {
	refused := errors.New("refused")
	f := withAlbums(t)
	f.s.SetSaved(farRes, false)
	f.d.next(t, "save -"+farAlbum.ID).done(refused)
	wantAlbums(t, f, nearAlbum.ID, farAlbum.ID)
	wantNotices(t, f, saveNotice(notice.UnsaveFailed, farAlbum.Title))
	f.s.SetSaved(hoursRes, true)
	f.d.next(t, "save +"+hours.ID).done(refused)
	wantPlaylists(t, f, adaMix.ID)
	wantNotices(t, f, saveNotice(notice.SaveFailed, hours.Name))
	f.s.SetSaved(mixRes, false)
	f.d.next(t, "save -"+adaMix.ID).done((&api.Error{Code: api.CodeInternal}).Err())
	wantPlaylists(t, f, adaMix.ID)
	if n := f.s.TakeNotices(); len(n) != 1 || n[0].Title != notice.UnsaveFailed || f.s.IsBusy() {
		t.Errorf("notices %+v, busy %v", n, f.s.IsBusy())
	}
}

// Quick clicks send one edit at a time, so none overtakes another, and
// end in the last state asked, or what the library holds if that failed.
func TestSaveLastClickWins(t *testing.T) {
	refused := errors.New("refused")
	for _, tc := range []struct {
		name   string
		clicks []bool
		// answers are the edits' sent, in turn.
		answers []error
		saved   bool
		notices []notice.Notice
	}{
		{"back", []bool{false, true}, []error{nil, nil}, true, nil},
		{"back again", []bool{false, true, false}, []error{nil}, false, nil},
		{"back after a failure", []bool{false, true}, []error{refused}, true, nil},
		{
			"back fails",
			[]bool{false, true},
			[]error{nil, refused},
			false,
			[]notice.Notice{saveNotice(notice.SaveFailed, farAlbum.Title)},
		},
		{
			"back again fails",
			[]bool{false, true, false},
			[]error{refused},
			true,
			[]notice.Notice{saveNotice(notice.UnsaveFailed, farAlbum.Title)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := withAlbums(t)
			for _, saved := range tc.clicks {
				f.s.SetSaved(farRes, saved)
				if f.s.IsSaved(farRes) != saved {
					t.Fatalf("asked %v, shows %v", saved, !saved)
				}
			}
			for i, err := range tc.answers {
				sent := f.d.take(t, []string{"save -" + farAlbum.ID, "save +" + farAlbum.ID}[i])[0]
				sent.done(err)
				if err == nil {
					// The event of each that went through changes nothing newer.
					f.s.ApplyLibraryEdit(sent.edit)
				}
			}
			f.d.take(t)
			if f.s.IsSaved(farRes) != tc.saved || f.s.IsBusy() {
				t.Errorf("saved %v, want %v; busy %v", f.s.IsSaved(farRes), tc.saved, f.s.IsBusy())
			}
			wantNotices(t, f, tc.notices...)
		})
	}
}

// Another front-end's edit shows, its album or playlist never seen here
// too, but under the user's own not answered yet.
func TestApplyLibraryEdit(t *testing.T) {
	f := withAlbums(t)
	other := catalog.Album{ID: "MPREb_other", Title: "Other"}
	f.s.ApplyLibraryEdit(api.LibraryEdit{Album: &other, Saved: true})
	wantAlbums(t, f, other.ID, nearAlbum.ID, farAlbum.ID)
	if al, ok := f.cat.Album(other.ID); !ok || al != other {
		t.Errorf("album %+v, %v", al, ok)
	}
	f.s.ApplyLibraryEdit(api.LibraryEdit{Album: &other})
	wantAlbums(t, f, nearAlbum.ID, farAlbum.ID)
	theirs := catalog.Playlist{ID: "PLtheirs", Name: "Theirs"}
	f.s.ApplyLibraryEdit(api.LibraryEdit{Playlist: &theirs, Saved: true})
	wantPlaylists(t, f, theirs.ID, adaMix.ID)
	f.s.ApplyLibraryEdit(api.LibraryEdit{Playlist: &theirs})
	f.s.ApplyLibraryEdit(api.LibraryEdit{})
	wantPlaylists(t, f, adaMix.ID)

	// Ours fails once theirs went through: theirs shows.
	f.s.SetSaved(farRes, false)
	ours := f.d.next(t, "save -"+farAlbum.ID)
	f.s.ApplyLibraryEdit(api.LibraryEdit{Album: &farAlbum, Saved: true})
	if f.s.IsSaved(farRes) {
		t.Error("another's edit shows over the user's")
	}
	ours.done(errors.New("refused"))
	wantAlbums(t, f, nearAlbum.ID, farAlbum.ID)
	wantNotices(t, f, saveNotice(notice.UnsaveFailed, farAlbum.Title))
}

// A library fetched while an edit waits shows it, and a failure goes back
// to what that library holds; one in flight as the edit goes through, maybe
// answered before it, is fetched again.
func TestSaveWhileFetching(t *testing.T) {
	f := withAlbums(t)
	f.s.Retry(LibraryRes)
	f.s.SetSaved(nearRes, false)
	f.s.SetSaved(hoursRes, true)
	edits := f.d.take(t, "save -"+nearAlbum.ID, "save +"+hours.ID)
	f.answer(t, "library", "", catalogtest.Reply{Library: albumLibrary()})
	wantAlbums(t, f, farAlbum.ID)
	wantPlaylists(t, f, hours.ID, adaMix.ID)
	edits[0].done(errors.New("refused"))
	wantAlbums(t, f, nearAlbum.ID, farAlbum.ID)
	f.s.TakeNotices()

	f.s.Retry(LibraryRes)
	stale := f.src.Next(t, nil, "library", "")
	edits[1].done(nil)
	f.s.ApplyLibraryEdit(edits[1].edit)
	if stale.Ctx.Err() == nil {
		t.Error("the fetch in flight goes on")
	}
	lib := albumLibrary()
	lib.Playlists = []catalog.Playlist{hours, adaMix}
	f.answer(t, "library", "", catalogtest.Reply{Library: lib})
	stale.Reply <- catalogtest.Reply{}
	wantPlaylists(t, f, hours.ID, adaMix.ID)
	if f.s.IsBusy() {
		t.Error("busy once fetched")
	}
}

// Signed out, an edit says to sign in; before the library is fetched, of
// what it does not know or of the account's own playlist, it does nothing.
func TestSaveRefused(t *testing.T) {
	f := signedOut(t)
	f.cat.Add(nil, []catalog.Album{farAlbum}, nil)
	f.s.SetSaved(farRes, true)
	f.d.take(t)
	wantNotices(t, f, signInToSave())
	f.s.ApplyLibraryEdit(api.LibraryEdit{Album: &farAlbum, Saved: true})
	wantAlbums(t, f)

	f.s.ApplyAccount(api.AccountEvent{Account: ada, SignedIn: true})
	f.s.SetSaved(farRes, true)
	library, liked := f.takeFetches(t)
	library.Reply <- catalogtest.Reply{Err: errors.New("network is down")}
	liked.Reply <- adaLiked()
	f.run(t)
	f.run(t)
	f.s.SetSaved(farRes, true)
	f.d.take(t)

	f = withOwnPlaylist(t)
	f.s.SetSaved(playlistRes(adaOwn.ID), true)
	f.s.SetSaved(fetchstate.Resource{Kind: fetchstate.Album, ID: "MPREb_unknown"}, true)
	f.s.SetSaved(fetchstate.Resource{Kind: fetchstate.Artist, ID: "UCnova"}, true)
	f.d.take(t)
	wantNotices(t, f)
}

// An edit answered signed out says to sign in; the account gone, late
// answers change nothing.
func TestSaveSignedOutMeanwhile(t *testing.T) {
	f := withAlbums(t)
	f.s.SetSaved(farRes, false)
	f.s.SetSaved(hoursRes, true)
	edits := f.d.take(t, "save -"+farAlbum.ID, "save +"+hours.ID)
	edits[0].done(catalog.ErrSignedOut)
	wantNotices(t, f, signInToSave())
	f.s.ApplyAccount(api.AccountEvent{})
	edits[1].done(errors.New("refused"))
	wantAlbums(t, f)
	wantPlaylists(t, f)
	wantNotices(t, f)
	if f.s.IsBusy() {
		t.Error("busy signed out")
	}
}

// The cache keeps the library as edited, and as put back.
func TestCacheAfterSave(t *testing.T) {
	c := &fakeCache{}
	f, library, liked := cachedFixture(t, c)
	library.Reply <- catalogtest.Reply{Library: albumLibrary()}
	liked.Reply <- adaLiked()
	for f.s.IsBusy() {
		f.run(t)
	}
	kept := func() []catalog.Album {
		for f.s.IsBusy() {
			f.run(t)
		}
		return c.kept().Library.Albums
	}
	f.s.SetSaved(farRes, false)
	remove := f.d.next(t, "save -"+farAlbum.ID)
	remove.done(nil)
	f.s.ApplyLibraryEdit(remove.edit)
	if got := kept(); !slices.Equal(got, []catalog.Album{nearAlbum}) {
		t.Errorf("the cache keeps %+v", got)
	}
	f.s.SetSaved(nearRes, false)
	f.d.next(t, "save -"+nearAlbum.ID).done(errors.New("refused"))
	if got := kept(); !slices.Equal(got, []catalog.Album{nearAlbum}) {
		t.Errorf("after a failure, the cache keeps %+v", got)
	}
}
