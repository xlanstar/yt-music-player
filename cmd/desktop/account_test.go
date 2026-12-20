package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"yt-music-player/internal/accountcache"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

func signedOutApp(t *testing.T) (catalogtest.Accounts, *app, posts, *ui.Tester) {
	t.Helper()
	src, a, q := accountApp(t)
	return src, a, q, signedOut(t, src.Source, a, q)
}

// signedOut shows a after src answers that no one is signed in.
func signedOut(t *testing.T, src catalogtest.Source, a *app, q posts) *ui.Tester {
	t.Helper()
	tt := newTester(a)
	src.Next(t, tt.Frame, "account", "").Reply <- reply{Err: catalog.ErrSignedOut}
	settleLoads(t, tt, a, q)
	// Signed out, the app fetches no library or likes.
	src.None(t, tt.Frame, 50*time.Millisecond)
	return tt
}

var (
	ada    = catalog.Account{Name: "Ada Lovelace", Handle: "@ada", ID: "ada-sign-in"}
	adaMix = catalog.Playlist{
		ID: "ada-mix", Name: "Engine Notes", Owner: "Ada Lovelace", Songs: []string{"far-1", "far-2"},
	}
	adaLibrary = catalog.Library{
		Playlists: []catalog.Playlist{adaMix}, Albums: []catalog.Album{remoteAlbum}, Songs: remoteTracks,
	}
	adaLikes = catalog.Playlist{ID: catalog.LikedID, Name: "Liked music", Songs: []string{"far-2", "far-1"}}
)

func signedInApp(t *testing.T) (catalogtest.Accounts, *app, posts, *ui.Tester) {
	t.Helper()
	src, a, q := accountApp(t)
	tt := newTester(a)
	answer(t, tt, q, src.Next(t, tt.Frame, "account", ""), reply{Account: ada})
	// Then the app fetches the library and likes, through ytmd.
	calls := src.Take(t, tt.Frame, "library", "playlist LM")
	calls["library"].Reply <- reply{Library: adaLibrary}
	calls["playlist LM"].Reply <- reply{Playlist: adaLikes, Songs: []catalog.Song{remoteTracks[1], remoteTracks[0]}}
	settleLoads(t, tt, a, q)
	return src, a, q, tt
}

// toasted reports whether any announcement, a toast's or not, contains s.
func toasted(tt *ui.Tester, s string) bool {
	return slices.ContainsFunc(tt.Announcements(), func(a string) bool { return strings.Contains(a, s) })
}

// In the minimum window, with the panel open, the top bar's Sign in stays
// clear of the panel, in every language.
func TestSignInFitsNarrowTopBar(t *testing.T) {
	_, a, _, tt := signedOutApp(t)
	const width = 1040
	tt.SetSize(width, 680)
	for _, lang := range locales.Catalog.Languages() {
		inLanguage(t, lang)
		frames(tt, 3)
		if !a.panelOpen() {
			t.Fatal("the panel is shut")
		}
		signIn := locales.In(lang).SignIn()
		button, ok := tt.AccessByRole(ui.RoleButton, signIn)
		if !ok {
			t.Fatalf("no %s in %q", signIn, tt.Texts())
		}
		l := &a.theme.Layout
		if end, panelStart := button.Bounds.X+button.Bounds.W, width-l.Panel-l.Gutter; end > panelStart {
			t.Errorf("%s %v ends at %v, past the panel at %v", signIn, button.Bounds, end, panelStart)
		}
	}
}

func TestSignedOut(t *testing.T) {
	src, a, _, tt := signedOutApp(t)
	if count(tt.Texts(), "Sign in") != 1 || tt.HasText("Ada") {
		t.Fatalf("the top bar does not offer to sign in, texts %q", tt.Texts())
	}
	// The placeholder's playlists are cached but in no one's library.
	if len(a.cat.LibraryPlaylists()) != 0 || tt.HasText("Late Night Drive") {
		t.Errorf("the sidebar lists playlists signed out, texts %q", tt.Texts())
	}
	a.router.Push(libraryPath(tabAlbums))
	tt.Frame()
	if !tt.HasText("Sign in to see your library") || tt.HasText("Velvet Static") {
		t.Errorf("library while signed out, texts %q", tt.Texts())
	}
	a.router.Push(pathLiked)
	tt.Frame()
	if !tt.HasText("Sign in to see your likes") || a.router.Title() != "Liked music" {
		t.Errorf("liked music while signed out, title %q, texts %q", a.router.Title(), tt.Texts())
	}

	// Liking signed out asks to sign in, and never asks the source.
	current := a.currentID()
	click(t, tt, "Like")
	if a.session.IsLiked(current) || !toasted(tt, "Sign in to like songs") {
		t.Errorf("liking signed out left liked %v, announced %q", a.session.IsLiked(current), tt.Announcements())
	}
	src.None(t, tt.Frame, 50*time.Millisecond)

	// The top bar's, the page's and the toast's.
	if count(tt.Texts(), "Sign in") != 3 {
		t.Fatalf("no Sign in on the page, texts %q", tt.Texts())
	}
	window := fakeSignInWindow(a)
	click(t, tt, "Sign in")
	if window.opened != 1 {
		t.Errorf("Sign in opened the sign-in window %d times", window.opened)
	}
}

// A ytmd whose source signs no one in says so when asked to.
func TestSignedOutWithoutAccounts(t *testing.T) {
	src := catalogtest.New(t)
	a, q := sourceApp(t, src)
	fetchedFeeds(a)
	tt := signedOut(t, src, a, q)
	a.router.Push(pathLibrary)
	tt.Frame()
	if !tt.HasText("Sign in to see your library") {
		t.Errorf("texts %q", tt.Texts())
	}
	fakeSignInWindow(a).signIn(t, tt, q, "SID=any")
	eventually(t, tt, q, "failed to sign in", func() bool { return toasted(tt, ytmdFailed) })
	if a.session.IsSignedIn() {
		t.Errorf("signed in without accounts, texts %q", tt.Texts())
	}
	src.None(t, tt.Frame, 50*time.Millisecond)
}

// fakeSignIn stands in for the sign-in window.
type fakeSignIn struct {
	opened int
	done   func(credentials string)
	err    error
}

func fakeSignInWindow(a *app) *fakeSignIn {
	f := &fakeSignIn{}
	a.signIn.open = func(done func(string)) error {
		f.opened++
		f.done = done
		return f.err
	}
	return f
}

// signIn opens the window and signs in there with credentials.
func (f *fakeSignIn) signIn(t *testing.T, tt *ui.Tester, q posts, credentials string) {
	t.Helper()
	opened := f.opened
	click(t, tt, "Sign in")
	if f.opened != opened+1 {
		t.Fatalf("Sign in did not open the window, texts %q", tt.Texts())
	}
	// done posts to the UI thread, as from the window's goroutine.
	f.done(credentials)
	runPosts(t, tt, q)
}

func TestSignIn(t *testing.T) {
	src, a, q, tt := signedOutApp(t)
	window := fakeSignInWindow(a)
	window.signIn(t, tt, q, `{"cookie":"SID=bad"}`)
	c := src.Next(t, tt.Frame, "signin", `{"cookie":"SID=bad"}`)
	if !tt.HasText("Signing in…") {
		t.Errorf("not signing in, texts %q", tt.Texts())
	}
	// The busy button opens no other window.
	_ = tt.Click("Signing in…")
	if window.opened != 1 {
		t.Errorf("opened %d windows while signing in", window.opened)
	}
	answer(t, tt, q, c, reply{Err: fmt.Errorf("%w: these cookies are signed out", catalog.ErrInvalidCredentials)})
	if !toasted(tt, "these cookies are signed out") {
		t.Fatalf("no error, texts %q, announced %q", tt.Texts(), tt.Announcements())
	}
	if a.session.IsSignedIn() || tt.HasText("Signing in…") {
		t.Errorf("a failed sign-in signed in, texts %q", tt.Texts())
	}

	window.signIn(t, tt, q, "SID=good")
	c = src.Next(t, tt.Frame, "signin", "SID=good")
	answer(t, tt, q, c, reply{Account: ada})
	if !toasted(tt, "Signed in as Ada Lovelace") {
		t.Fatalf("no success told, announced %q", tt.Announcements())
	}
	if _, ok := tt.Find("Ada Lovelace"); !ok || count(tt.Texts(), "Sign in") != 0 {
		t.Errorf("the top bar does not show Ada, texts %q", tt.Texts())
	}
	// Signing in refetches the library, likes and Home; the sign-in told
	// who.
	calls := src.Take(t, tt.Frame, "library", "playlist LM", "home")
	calls["library"].Reply <- reply{Library: adaLibrary}
	calls["playlist LM"].Reply <- reply{Playlist: adaLikes, Songs: remoteTracks}
	calls["home"].Reply <- reply{}
	settleLoads(t, tt, a, q)
	if !tt.HasText("Engine Notes") || !a.session.IsLiked("far-1") || !a.session.IsLiked("far-2") {
		t.Errorf("Ada's library or likes missing, texts %q", tt.Texts())
	}
}

// Where the system has no web view, Sign in says what to install.
func TestSignInWithoutWebView(t *testing.T) {
	src, a, _, tt := signedOutApp(t)
	window := fakeSignInWindow(a)
	window.err = errNoWebView
	click(t, tt, "Sign in")
	if !tt.HasText(locales.NoticeSignInFailed()) || !tt.HasText(signInError(errNoWebView)) {
		t.Errorf("not told, texts %q", tt.Texts())
	}
	src.None(t, tt.Frame, 50*time.Millisecond)
}

func TestSignOut(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	if !tt.HasText("Engine Notes") || !a.session.IsLiked("far-2") {
		t.Fatalf("not signed in, texts %q", tt.Texts())
	}
	click(t, tt, "Ada Lovelace")
	// Texts are only what the window draws; a system menu is not among them.
	if !tt.HasText("Signed in as Ada Lovelace (@ada)") || !tt.HasText("Sign out") {
		t.Fatalf("account menu not drawn in the window, texts %q", tt.Texts())
	}
	click(t, tt, "Sign out")
	if tt.HasText("Signed in as Ada Lovelace (@ada)") {
		t.Error("the account menu stayed open")
	}
	c := src.Next(t, tt.Frame, "signout", "")
	// Ada stays signed in until the source dropped the credentials.
	if !a.session.IsSignedIn() {
		t.Error("signed out before the source did")
	}
	answer(t, tt, q, c, reply{})
	src.Next(t, tt.Frame, "home", "").Reply <- reply{}
	settleLoads(t, tt, a, q)
	if a.session.IsSignedIn() || tt.HasText("Ada") || tt.HasText("Engine Notes") || count(tt.Texts(), "Sign in") != 1 {
		t.Errorf("Ada's account shows after signing out, texts %q", tt.Texts())
	}
	if a.session.IsLiked("far-2") || len(a.cat.LibraryPlaylists()) != 0 || len(a.session.Library().Songs) != 0 {
		t.Error("signing out kept likes or the library")
	}
	if !toasted(tt, "Signed out") {
		t.Errorf("announced %q", tt.Announcements())
	}
}

func TestSignOutFails(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	click(t, tt, "Ada Lovelace")
	click(t, tt, "Sign out")
	answer(t, tt, q, src.Next(t, tt.Frame, "signout", ""), reply{Err: errors.New("keychain locked")})
	if !a.session.IsSignedIn() || !tt.HasText("Engine Notes") || !toasted(tt, ytmdFailed) {
		t.Errorf("a failed sign-out, texts %q, announced %q", tt.Texts(), tt.Announcements())
	}
}

func TestLibraryLoadsFailsAndRetries(t *testing.T) {
	src, a, q := accountApp(t)
	tt := newTester(a)
	a.router.Push(libraryPath(tabAlbums))
	answer(t, tt, q, src.Next(t, tt.Frame, "account", ""), reply{Account: ada})
	calls := src.Take(t, tt.Frame, "library", "playlist LM")
	answer(t, tt, q, calls["playlist LM"], reply{Playlist: adaLikes, Songs: remoteTracks})
	if !tt.HasText("Loading…") || !tt.HasText("Albums") || tt.HasText("Velvet Static") {
		t.Fatalf("library not loading, texts %q", tt.Texts())
	}
	answer(t, tt, q, calls["library"], reply{Err: errors.New("network is down")})
	if !tt.HasText("Couldn’t load your library") || !tt.HasText(ytmdFailed) {
		t.Fatalf("no error, texts %q", tt.Texts())
	}
	// A failure is not retried behind the user's back.
	src.None(t, tt.Frame, 50*time.Millisecond)
	click(t, tt, "Retry")
	c := src.Next(t, tt.Frame, "library", "")
	if !tt.HasText("Loading…") {
		t.Errorf("retry not loading, texts %q", tt.Texts())
	}
	answer(t, tt, q, c, reply{Library: adaLibrary})
	// Only the library's albums: the placeholder's are cached, not saved.
	if !tt.HasText("Far Signals") || tt.HasText("Velvet Static") {
		t.Errorf("library albums wrong, texts %q", tt.Texts())
	}
	click(t, tt, "Songs")
	if !tt.HasText("Carrier Wave by Nova Static") || tt.HasText("Rewind by Kasette") {
		t.Errorf("library songs wrong, texts %q", tt.Texts())
	}
	// Fetched once per session.
	click(t, tt, "Home")
	click(t, tt, "Library")
	src.None(t, tt.Frame, 50*time.Millisecond)
}

func TestSidebarListsTheLibraryOnly(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	// Playlists opened, searched or seen in a feed are cached, not saved.
	a.router.Push(playlistPath("remote-list"))
	answer(t, tt, q,
		src.Next(t, tt.Frame, "playlist", "remote-list"),
		reply{Playlist: remoteList, Songs: remoteTracks[:1]},
	)
	a.router.Push(albumPath("remote"))
	answer(t, tt, q, src.Next(t, tt.Frame, "album", "remote"), reply{Album: remoteAlbum, Songs: remoteTracks})
	if sidebar := libraryIDs(a.cat); !slices.Equal(sidebar, []string{"ada-mix"}) {
		t.Errorf("sidebar lists %q", sidebar)
	}
	a.router.Push(libraryPath(tabPlaylists))
	tt.Frame()
	// Label and text, in both the sidebar and the page.
	if count(tt.Texts(), "Static Hours") != 0 || count(tt.Texts(), "Engine Notes") != 4 {
		t.Errorf("library playlists wrong, texts %q", tt.Texts())
	}
	if !tt.HasText("Auto playlist · 2 songs") {
		t.Errorf("Liked music's count wrong, texts %q", tt.Texts())
	}
}

func TestLikedMusicSeedsLikes(t *testing.T) {
	src, a, q := accountApp(t)
	tt := newTester(a)
	a.router.Push(pathLiked)
	answer(t, tt, q, src.Next(t, tt.Frame, "account", ""), reply{Account: ada})
	calls := src.Take(t, tt.Frame, "library", "playlist LM")
	if !tt.HasText("Loading…") || a.session.IsLiked("far-2") {
		t.Fatalf("liked music not loading, texts %q", tt.Texts())
	}
	// A like sent meanwhile is newer than the fetched list, so it stays.
	a.session.SetLiked("midnight-arcade", true)
	like := src.Next(t, tt.Frame, "like", "+midnight-arcade")
	answer(t, tt, q, calls["playlist LM"], reply{
		Playlist: adaLikes,
		Songs:    []catalog.Song{remoteTracks[1], remoteTracks[0]},
	})
	if !a.session.IsLiked("far-1") || !a.session.IsLiked("far-2") || !a.session.IsLiked("midnight-arcade") {
		t.Fatal("likes not seeded from Liked music")
	}
	if a.router.Title() != "Liked music" || !tt.HasText("Ada Lovelace") {
		t.Errorf("liked music's owner missing, texts %q", tt.Texts())
	}
	texts := tt.Texts()
	order := []int{
		slices.Index(texts, "Midnight Arcade by Lumen Drive"),
		slices.Index(texts, "Dead Air by Nova Static"),
		slices.Index(texts, "Carrier Wave by Nova Static"),
	}
	if order[0] < 0 || !slices.IsSorted(order) {
		t.Errorf("liked music not newest first, texts %q", texts)
	}
	like.Reply <- reply{}
	calls["library"].Reply <- reply{}
	settleLoads(t, tt, a, q)
	if !a.session.IsLiked("midnight-arcade") {
		t.Error("a like that went through was undone")
	}
}

func TestLikeRevertsOnError(t *testing.T) {
	src, a, q, tt := signedInApp(t)
	a.router.Push(pathLiked)
	tt.Frame()
	// Unliking removes the song from Liked music before the source answers.
	r := songButton(t, tt, "Dead Air by Nova Static")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	r = songButton(t, tt, "Dead Air by Nova Static")
	tt.ClickAt(r.X+r.W+16+18, r.Y+r.H/2)
	c := src.Next(t, tt.Frame, "like", "-far-2")
	if a.session.IsLiked("far-2") || tt.HasText("Dead Air by Nova Static") {
		t.Fatalf("unliking waited for the source, texts %q", tt.Texts())
	}
	answer(t, tt, q, c, reply{Err: errors.New("quota exceeded")})
	frames(tt, 2)
	if !a.session.IsLiked("far-2") || !tt.HasText("Dead Air by Nova Static") {
		t.Errorf("a failed unlike stayed, texts %q", tt.Texts())
	}
	if !toasted(tt, "Couldn’t unlike “Dead Air”") || !tt.HasText(ytmdFailed) {
		t.Errorf("no error, texts %q, announced %q", tt.Texts(), tt.Announcements())
	}
	// Restored in its place, first.
	texts := tt.Texts()
	if slices.Index(texts, "Dead Air by Nova Static") > slices.Index(texts, "Carrier Wave by Nova Static") {
		t.Errorf("Dead Air moved, texts %q", texts)
	}
}

// Signing in switches accounts: ytmd empties its queue, the previous
// account's, and stops. Nothing of it stays on screen, and rows play
// again.
func TestSignInEmptiesTheQueue(t *testing.T) {
	src, a, q, tt := signedOutApp(t)
	a.panel.isShown, a.panel.tab = true, tabQueue
	click(t, tt, "Play")
	settled(t, a)
	frames(tt, 2)
	before := append([]catalog.Song{a.currentSong()}, a.upNext()...)
	if !a.isPlaying() || len(before) < 2 || !tt.HasText(before[0].Title) || !tt.HasText(before[1].Title) {
		t.Fatalf("not playing the placeholder's queue, texts %q", tt.Texts())
	}

	fakeSignInWindow(a).signIn(t, tt, q, "SID=good")
	answer(t, tt, q, src.Next(t, tt.Frame, "signin", "SID=good"), reply{Account: ada})
	calls := src.Take(t, tt.Frame, "library", "playlist LM", "home")
	calls["library"].Reply <- reply{Library: adaLibrary}
	calls["playlist LM"].Reply <- reply{Playlist: adaLikes, Songs: remoteTracks}
	calls["home"].Reply <- reply{}
	settleLoads(t, tt, a, q)

	st := a.mirror.State()
	if st.Playing || st.Current != "" || len(a.mirror.Queue()) != 0 || a.currentID() != "" || len(a.upNext()) != 0 {
		t.Fatalf("after switching accounts: state %+v, queue %q, up next %+v", st, a.mirror.Queue(), a.upNext())
	}
	for _, s := range before {
		if tt.HasText(s.Title) {
			t.Errorf("%q still shows, texts %q", s.Title, tt.Texts())
		}
	}
	if _, ok := tt.Find("Play"); !ok || a.bar.pos.v != 0 || a.progress.nextFrame(&st, a.mirror.Position(time.Now()), 0, true) != 0 {
		t.Errorf("the player bar plays on: position %v, texts %q", a.bar.pos.v, tt.Texts())
	}

	a.router.Push(pathLiked)
	tt.Frame()
	click(t, tt, "Carrier Wave by Nova Static")
	wantPlaying(t, a, "far-1")
	tt.Frame()
	if !tt.HasText("Carrier Wave") || len(a.mirror.Queue()) != 1 {
		t.Errorf("queue %q, texts %q", a.mirror.Queue(), tt.Texts())
	}
}

// The library and likes a previous run kept show as soon as ytmd tells
// whose they are, before the fetch ends, which they are kept from in turn;
// signing out removes them.
func TestAccountCached(t *testing.T) {
	file := accountcache.File(filepath.Join(t.TempDir(), "account.json"))
	err := file.Save(&accountcache.Saved{
		Account: ada, Library: catalog.Library{Playlists: []catalog.Playlist{adaMix}},
		Liked: []string{"far-1"}, LikedSongs: remoteTracks[:1],
	})
	if err != nil {
		t.Fatal(err)
	}
	src := catalogtest.Accounts{Source: catalogtest.New(t)}
	a, q := startApp(t, src, ytmdOptions{accountCache: string(file)})
	fetchedFeeds(a)
	tt := newTester(a)
	a.router.Push(pathLiked)
	answer(t, tt, q, src.Next(t, tt.Frame, "account", ""), reply{Account: ada})
	calls := src.Take(t, tt.Frame, "library", "playlist LM")
	eventually(t, tt, q, "showed the cache", func() bool { return tt.HasText("Carrier Wave by Nova Static") })
	if !tt.HasText("Engine Notes") || tt.HasText("Loading…") {
		t.Errorf("the cached library not shown, texts %q", tt.Texts())
	}

	calls["library"].Reply <- reply{Library: adaLibrary}
	calls["playlist LM"].Reply <- reply{Playlist: adaLikes, Songs: []catalog.Song{remoteTracks[1], remoteTracks[0]}}
	settleLoads(t, tt, a, q)
	if !tt.HasText("Dead Air by Nova Static") {
		t.Errorf("the fetch did not replace the cache, texts %q", tt.Texts())
	}
	if saved, err := file.Load(); err != nil || !slices.Equal(saved.Liked, []string{"far-2", "far-1"}) {
		t.Errorf("kept %q, %v", saved.Liked, err)
	}

	click(t, tt, "Ada Lovelace")
	click(t, tt, "Sign out")
	answer(t, tt, q, src.Next(t, tt.Frame, "signout", ""), reply{})
	settleLoads(t, tt, a, q)
	if _, err := file.Load(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("signed out, the cache stayed: %v", err)
	}
}
