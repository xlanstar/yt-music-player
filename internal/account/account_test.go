package account

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
)

// posts stands in for the Account's thread: the test runs queued results
// on its own goroutine.
type posts chan func()

// fixture is an Account over catalogtest.Accounts, which the test answers.
// log has its changes and the done calls, in order.
type fixture struct {
	src catalogtest.Accounts
	a   *Account
	q   posts
	log []any
}

// Done calls in the log.
type (
	liked    struct{ err error }
	signedIn struct {
		account catalog.Account
		err     error
	}
	signedOut struct{ err error }
	created   struct {
		playlist catalog.Playlist
		err      error
	}
	edited struct{ err error }
)

func newFixture(tb testing.TB) *fixture {
	f := &fixture{src: catalogtest.Accounts{Source: catalogtest.New(tb)}, q: make(posts, 16)}
	f.a = New(f.src, func(fn func()) { f.q <- fn }, func(c Change) { f.log = append(f.log, c) })
	return f
}

func (f *fixture) like(id string, isLiked bool) {
	f.a.Like(id, isLiked, nil, func(err error) { f.log = append(f.log, liked{err}) })
}

// add adds song songID to playlist PLnew.
func (f *fixture) add(songID string, song *catalog.Song) {
	f.a.AddToPlaylist("PLnew", songID, song, func(err error) { f.log = append(f.log, edited{err}) })
}

func (f *fixture) signIn(credentials string) {
	f.a.SignIn(credentials, func(account catalog.Account, err error) {
		f.log = append(f.log, signedIn{account, err})
	})
}

func (f *fixture) signOut() { f.a.SignOut(func(err error) { f.log = append(f.log, signedOut{err}) }) }

// run waits for one result and runs it.
func (f *fixture) run(t *testing.T) {
	t.Helper()
	select {
	case fn := <-f.q:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no result came back")
	}
}

func (f *fixture) none(t *testing.T) {
	t.Helper()
	f.src.None(t, nil, 50*time.Millisecond)
	select {
	case <-f.q:
		t.Fatal("a result came back")
	default:
	}
}

// want checks the log since the last call.
func (f *fixture) want(t *testing.T, want ...any) {
	t.Helper()
	if !reflect.DeepEqual(f.log, want) {
		t.Errorf("log %+v, want %+v", f.log, want)
	}
	f.log = nil
}

func status(account catalog.Account, isSwitched bool) Change {
	return Change{Status: &Status{Account: account, SignedIn: true, Switched: isSwitched}}
}

var (
	noOne = Change{Status: &Status{}}
	ada   = catalog.Account{Name: "Ada Lovelace", Handle: "@ada"}
)

func TestFetch(t *testing.T) {
	f := newFixture(t)
	if st, ok := f.a.Status(); ok {
		t.Fatalf("status before any fetch %+v", st)
	}
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, false))
	if st, ok := f.a.Status(); !ok || st != (Status{Account: ada, SignedIn: true}) || f.a.Failed() != nil {
		t.Errorf("status %+v, %v, failed %v", st, ok, f.a.Failed())
	}
	if f.a.IsBusy() || f.a.IsFetching() {
		t.Error("busy after the fetch")
	}
}

func TestFetchFails(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	first := f.src.Next(t, nil, "account", "")
	// Fetching again drops the fetch in flight.
	f.a.Fetch()
	if first.Ctx.Err() == nil || !f.a.IsBusy() || !f.a.IsFetching() {
		t.Error("fetching again left the first fetch running")
	}
	first.Reply <- catalogtest.Reply{Account: ada}
	offline := errors.New("network is down")
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Err: offline}
	f.run(t)
	f.want(t, Change{Failed: offline})
	f.none(t)
	// The failure stays, for front-ends that connect later, until a fetch
	// goes through.
	if _, ok := f.a.Status(); ok || !errors.Is(f.a.Failed(), offline) {
		t.Errorf("failed %v", f.a.Failed())
	}
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, false))
	if f.a.Failed() != nil {
		t.Errorf("failed %v after a fetch went through", f.a.Failed())
	}
}

func TestSignedOut(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, noOne)
	if st, ok := f.a.Status(); !ok || st.SignedIn || f.a.IsBusy() {
		t.Errorf("status %+v, %v", st, ok)
	}
}

// Another request the Source answered with ErrSignedOut signs out too,
// unless made with credentials replaced since.
func TestAnswered(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	fetch := f.src.Next(t, nil, "account", "")
	gen := f.a.Gen()
	f.a.Answered(gen, errors.New("offline"))
	f.a.Answered(gen, nil)
	f.want(t)
	f.a.Answered(gen, fmt.Errorf("ytmusic: library: %w", catalog.ErrSignedOut))
	f.want(t, noOne)
	if fetch.Ctx.Err() == nil || f.a.IsBusy() {
		t.Error("signing out left the account's fetch running")
	}
	fetch.Reply <- catalogtest.Reply{Account: ada}
	// Known signed out, it tells nothing again.
	f.a.Answered(f.a.Gen(), catalog.ErrSignedOut)
	f.none(t)
	f.want(t)

	f.signIn("SID=good")
	f.src.Next(t, nil, "signin", "SID=good").Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, true), signedIn{ada, nil})
	f.a.Answered(gen, catalog.ErrSignedOut)
	f.want(t)
	f.a.Answered(f.a.Gen(), catalog.ErrSignedOut)
	f.want(t, noOne)
}

func TestLike(t *testing.T) {
	f := newFixture(t)
	f.like("far-1", true)
	if !f.a.IsBusy() {
		t.Error("not busy liking")
	}
	f.src.Next(t, nil, "like", "+far-1").Reply <- catalogtest.Reply{}
	f.run(t)
	// The answer comes before the change it causes.
	f.want(t, liked{}, Change{Likes: &Likes{Added: []string{"far-1"}}})
	f.like("far-2", false)
	f.src.Next(t, nil, "like", "-far-2").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, liked{}, Change{Likes: &Likes{Removed: []string{"far-2"}}})

	// What the caller knows of a song liked goes with its change.
	song := catalog.Song{ID: "far-3", Title: "Far 3"}
	f.a.Like("far-3", true, &song, func(err error) { f.log = append(f.log, liked{err}) })
	f.src.Next(t, nil, "like", "+far-3").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, liked{}, Change{Likes: &Likes{Added: []string{"far-3"}, Songs: []catalog.Song{song}}})

	// Only a like that went through changes the likes.
	quota := errors.New("quota exceeded")
	f.like("far-1", false)
	f.src.Next(t, nil, "like", "-far-1").Reply <- catalogtest.Reply{Err: quota}
	f.run(t)
	f.want(t, liked{quota})
	if f.a.IsBusy() {
		t.Error("busy after the likes")
	}
}

func TestLaterLikeDecides(t *testing.T) {
	f := newFixture(t)
	f.like("far-1", false)
	first := f.src.Next(t, nil, "like", "-far-1")
	f.like("far-1", true)
	second := f.src.Next(t, nil, "like", "+far-1")
	second.Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, liked{}, Change{Likes: &Likes{Added: []string{"far-1"}}})
	// The earlier unlike, answered last, is still answered, but changes
	// nothing, nor does its ErrSignedOut sign out.
	first.Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, liked{catalog.ErrSignedOut})
}

func TestLikeSignedOut(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	fetch := f.src.Next(t, nil, "account", "")
	f.like("far-1", true)
	f.src.Next(t, nil, "like", "+far-1").Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, liked{catalog.ErrSignedOut}, noOne)
	if fetch.Ctx.Err() == nil {
		t.Error("signing out left the account's fetch running")
	}
}

func TestStaleLikes(t *testing.T) {
	f := newFixture(t)
	f.like("far-1", true)
	like := f.src.Next(t, nil, "like", "+far-1")
	f.signOut()
	f.src.Next(t, nil, "signout", "").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, noOne, signedOut{})
	if f.a.IsBusy() {
		t.Error("the previous credentials' like is in flight")
	}
	// The previous credentials' like changes nothing.
	like.Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, liked{})

	f.like("far-2", true)
	like = f.src.Next(t, nil, "like", "+far-2")
	f.signIn("SID=grace")
	grace := catalog.Account{Name: "Grace Hopper"}
	f.src.Next(t, nil, "signin", "SID=grace").Reply <- catalogtest.Reply{Account: grace}
	f.run(t)
	f.want(t, status(grace, true), signedIn{grace, nil})
	like.Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, liked{catalog.ErrSignedOut})
}

func TestPlaylistEdits(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, false))

	// A playlist created is who is signed in's; its answer comes before
	// the change it causes.
	f.a.CreatePlaylist("Mix", catalog.PrivacyUnlisted, "far-1", func(pl catalog.Playlist, err error) {
		f.log = append(f.log, created{pl, err})
	})
	made := catalog.Playlist{ID: "PLnew", Name: "Mix", Editable: true}
	f.src.Next(t, nil, "create", "Mix/far-1/2").Reply <- catalogtest.Reply{Playlist: made}
	f.run(t)
	made.Owner = ada.Name
	f.want(t, created{made, nil}, Change{Playlist: &PlaylistEdit{Playlist: made, SongID: "far-1", Created: true}})

	// What the caller knows of a song added goes with its change.
	song := catalog.Song{ID: "far-2", Title: "Far 2"}
	f.add("far-2", &song)
	f.src.Next(t, nil, "add", "PLnew/far-2").Reply <- catalogtest.Reply{EntryID: "e2"}
	f.run(t)
	f.want(t, edited{}, Change{Playlist: &PlaylistEdit{
		Playlist: catalog.Playlist{ID: "PLnew"}, SongID: "far-2", EntryID: "e2", Song: &song,
	}})
	f.a.RemoveFromPlaylist("PLnew", "far-2", "e2", func(err error) { f.log = append(f.log, edited{err}) })
	f.src.Next(t, nil, "remove", "PLnew/far-2/e2").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, edited{}, Change{Playlist: &PlaylistEdit{
		Playlist: catalog.Playlist{ID: "PLnew"}, SongID: "far-2", EntryID: "e2", Removed: true,
	}})

	// Only an edit that went through changes anything.
	quota := errors.New("quota exceeded")
	f.add("far-3", nil)
	f.src.Next(t, nil, "add", "PLnew/far-3").Reply <- catalogtest.Reply{Err: quota}
	f.run(t)
	f.want(t, edited{quota})
}

func TestLibraryEdits(t *testing.T) {
	f := newFixture(t)
	album, playlist := &catalog.Album{ID: "MPREb_1", Title: "Far Signals"}, &catalog.Playlist{ID: "PL1", Name: "Mix"}
	quota := errors.New("quota exceeded")
	for _, tc := range []struct {
		edit     LibraryEdit
		kind, id string
		err      error
	}{
		{LibraryEdit{Album: album, Saved: true}, "save album", "+MPREb_1", nil},
		{LibraryEdit{Album: album}, "save album", "-MPREb_1", nil},
		{LibraryEdit{Playlist: playlist, Saved: true}, "save playlist", "+PL1", nil},
		{LibraryEdit{Playlist: playlist}, "save playlist", "-PL1", nil},
		{LibraryEdit{Playlist: playlist, Saved: true}, "save playlist", "+PL1", quota},
	} {
		f.a.EditLibrary(tc.edit, func(err error) { f.log = append(f.log, edited{err}) })
		f.src.Next(t, nil, tc.kind, tc.id).Reply <- catalogtest.Reply{Err: tc.err}
		f.run(t)
		if tc.err != nil {
			f.want(t, edited{tc.err})
			continue
		}
		f.want(t, edited{}, Change{Library: &tc.edit})
	}

	// Answered signed out, it signs out; sent with the previous
	// credentials, it changes nothing.
	f.a.EditLibrary(LibraryEdit{Album: album}, func(err error) { f.log = append(f.log, edited{err}) })
	stale := f.src.Next(t, nil, "save album", "-MPREb_1")
	f.a.EditLibrary(LibraryEdit{Playlist: playlist}, func(err error) { f.log = append(f.log, edited{err}) })
	f.src.Next(t, nil, "save playlist", "-PL1").Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, edited{catalog.ErrSignedOut}, noOne)
	stale.Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, edited{})
}

// An edit answered signed out signs out, as a like does.
func TestPlaylistEditSignedOut(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	fetch := f.src.Next(t, nil, "account", "")
	f.add("far-1", nil)
	f.src.Next(t, nil, "add", "PLnew/far-1").Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, edited{catalog.ErrSignedOut}, noOne)
	if fetch.Ctx.Err() == nil {
		t.Error("signing out left the account's fetch running")
	}
}

// An edit sent with the previous credentials changes nothing, nor signs
// the next ones out.
func TestStalePlaylistEdit(t *testing.T) {
	f := newFixture(t)
	f.add("far-1", nil)
	add := f.src.Next(t, nil, "add", "PLnew/far-1")
	f.signOut()
	f.src.Next(t, nil, "signout", "").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, noOne, signedOut{})
	add.Reply <- catalogtest.Reply{EntryID: "e1"}
	f.run(t)
	f.want(t, edited{})

	f.add("far-2", nil)
	add = f.src.Next(t, nil, "add", "PLnew/far-2")
	f.signIn("SID=grace")
	grace := catalog.Account{Name: "Grace Hopper"}
	f.src.Next(t, nil, "signin", "SID=grace").Reply <- catalogtest.Reply{Account: grace}
	f.run(t)
	f.want(t, status(grace, true), signedIn{grace, nil})
	add.Reply <- catalogtest.Reply{Err: catalog.ErrSignedOut}
	f.run(t)
	f.want(t, edited{catalog.ErrSignedOut})
}

func TestSignIn(t *testing.T) {
	f := newFixture(t)
	if !f.a.CanSignIn() {
		t.Fatal("Accounts cannot sign in")
	}
	// Blank credentials send nothing.
	f.signIn(" \n ")
	f.none(t)
	f.signIn("Cookie: SID=bad;\n HSID=worse")
	signIn := f.src.Next(t, nil, "signin", "Cookie: SID=bad;\n HSID=worse")
	if !f.a.IsSigningIn() || !f.a.IsBusy() {
		t.Error("not signing in")
	}
	bad := errors.New("these cookies are signed out")
	signIn.Reply <- catalogtest.Reply{Err: bad}
	f.run(t)
	f.want(t, signedIn{err: bad})
	if f.a.IsSigningIn() {
		t.Error("still signing in")
	}

	// A block of headers reaches the source whole, its lines kept.
	const block = "POST /youtubei/v1/browse HTTP/2\nX-Goog-AuthUser: 2\nCookie: SID=good\nTE: trailers\n"
	f.signIn(block)
	f.src.Next(t, nil, "signin", block).Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, true), signedIn{ada, nil})
	// The sign-in brings the account: nothing more is fetched.
	f.none(t)
	if f.a.IsBusy() {
		t.Error("busy once signed in")
	}
}

func TestSignInCanceled(t *testing.T) {
	f := newFixture(t)
	f.signIn("SID=slow")
	signIn := f.src.Next(t, nil, "signin", "SID=slow")
	f.a.CancelSignIn()
	if signIn.Ctx.Err() == nil || f.a.IsSigningIn() {
		t.Fatal("canceling left it signing in")
	}
	signIn.Reply <- catalogtest.Reply{Err: signIn.Ctx.Err()}
	f.none(t)
	f.want(t)

	// A sign-in cancels the one in flight.
	f.signIn("SID=raced")
	raced := f.src.Next(t, nil, "signin", "SID=raced")
	f.signIn("SID=later")
	later := f.src.Next(t, nil, "signin", "SID=later")
	if raced.Ctx.Err() == nil {
		t.Fatal("signing in again left the first sign-in running")
	}
	// Credentials stored despite the cancellation still sign in, and the
	// later sign-in stays in flight.
	raced.Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	f.want(t, status(ada, true), signedIn{ada, nil})
	if !f.a.IsSigningIn() {
		t.Error("the later sign-in was given up")
	}
	bad := errors.New("these cookies are signed out")
	later.Reply <- catalogtest.Reply{Err: bad}
	f.run(t)
	f.want(t, signedIn{err: bad})
	if f.a.IsSigningIn() {
		t.Error("still signing in")
	}
}

func TestSignInWithoutAccounts(t *testing.T) {
	src := catalogtest.New(t)
	a := New(src, nil, nil)
	if a.CanSignIn() {
		t.Error("a source without accounts signs in")
	}
	a.SignIn("SID=good", nil)
	a.SignOut(nil)
	src.None(t, nil, 50*time.Millisecond)
}

func TestSignOut(t *testing.T) {
	f := newFixture(t)
	f.signIn("SID=slow")
	signIn := f.src.Next(t, nil, "signin", "SID=slow")
	f.signOut()
	signOut := f.src.Next(t, nil, "signout", "")
	// A second SignOut while one is in flight asks nothing.
	f.signOut()
	f.none(t)
	if !f.a.IsSigningOut() {
		t.Error("not signing out")
	}
	keychain := errors.New("keychain locked")
	signOut.Reply <- catalogtest.Reply{Err: keychain}
	f.run(t)
	f.want(t, signedOut{keychain})
	if !f.a.IsSigningIn() {
		t.Error("a failed sign-out gave up the sign-in")
	}

	f.signOut()
	f.src.Next(t, nil, "signout", "").Reply <- catalogtest.Reply{}
	f.run(t)
	f.want(t, noOne, signedOut{})
	if f.a.IsSigningOut() || f.a.IsSigningIn() || signIn.Ctx.Err() == nil {
		t.Error("signing out left a sign-in or sign-out in flight")
	}
	signIn.Reply <- catalogtest.Reply{Err: signIn.Ctx.Err()}
	f.none(t)
}

func TestStop(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	calls := f.src.Take(t, nil, "account")
	f.signIn("SID=slow")
	signIn := f.src.Next(t, nil, "signin", "SID=slow")
	f.like("far-1", true)
	like := f.src.Next(t, nil, "like", "+far-1")
	f.a.Stop()
	calls["signin"], calls["like"] = signIn, like
	for name, call := range calls {
		if call.Ctx.Err() == nil {
			t.Errorf("%s still running", name)
		}
		call.Reply <- catalogtest.Reply{Err: call.Ctx.Err()}
	}
	if f.a.IsBusy() {
		t.Error("stopping left work running")
	}
	f.none(t)
	f.want(t)
}

// A sign-in or sign-out drops the previous credentials' failure.
func TestStatusSwitched(t *testing.T) {
	f := newFixture(t)
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	f.run(t)
	f.signIn("SID=good")
	f.src.Next(t, nil, "signin", "SID=good").Reply <- catalogtest.Reply{Account: ada}
	f.run(t)
	// Switched is news only to those connected then.
	if st, ok := f.a.Status(); !ok || st != (Status{Account: ada, SignedIn: true}) || f.a.Failed() != nil {
		t.Errorf("signed in, status %+v, failed %v", st, f.a.Failed())
	}
	f.a.Fetch()
	f.src.Next(t, nil, "account", "").Reply <- catalogtest.Reply{Err: errors.New("offline")}
	f.run(t)
	f.signOut()
	f.src.Next(t, nil, "signout", "").Reply <- catalogtest.Reply{}
	f.run(t)
	if st, ok := f.a.Status(); !ok || st != (Status{}) || f.a.Failed() != nil {
		t.Errorf("signed out, status %+v, failed %v", st, f.a.Failed())
	}
}
