package main

import (
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/notice"
	"yt-music-player/internal/noticetext"
	"yt-music-player/internal/remote"
	"yt-music-player/internal/session"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
	"github.com/rs/zerolog/log"
)

// signInState is the sign-in window's: open is signInWindow.open in the
// app, a fake in tests; done hands the session it got to ytmd.
type signInState struct {
	open func(done func(credentials string)) error
	done func(credentials string)
	// err is why the window did not open, told at the next build.
	err error
}

// connectAccount makes the session before the client connects, giving it
// the account's events; the session fetches the library and likes through
// ytmd once it tells who is signed in, keeping them in accountCache. post
// is the Client's: the fetches answer through ytmd, as its events do.
func (a *app) connectAccount(cat *catalog.Catalog, post func(func()), accountCache string) {
	a.session = session.New(session.Options{
		Daemon: remote.NewAccount(a.client), Source: a.client,
		Post: post, Fetches: &a.fetches, Loader: a.loader, Catalog: cat, AccountCache: accountCache,
	})
	a.client.SetAccountEvents(a.session)
	a.signIn.done = func(credentials string) { a.post(func() { a.session.SignIn(credentials) }) }
}

func (a *app) syncAccount(c *ui.Context) {
	for _, n := range a.session.TakeNotices() {
		a.tell(c, n)
	}
	if err := a.signIn.err; err != nil {
		a.signIn.err = nil
		c.AddToast(ui.Toast{
			ID: string(notice.TopicSignIn), Type: "error",
			Title: locales.NoticeSignInFailed(), Description: signInError(err),
		})
	}
}

// tell is the one path for every notice: a toast.
func (a *app) tell(c *ui.Context, n notice.Notice) {
	title, detail := noticetext.Render(n)
	t := ui.Toast{ID: string(n.Topic), Title: title, Description: detail}
	switch n.Kind {
	case notice.KindFailure:
		t.Type = "error"
	case notice.KindSignInError:
		t.Type = "error"
		t.Action, t.OnAction = locales.SignIn(), a.openSignIn
	case notice.KindNeedsAccount:
		t.Action, t.OnAction = locales.SignIn(), a.openSignIn
	}
	c.AddToast(t)
}

func (a *app) likedCount() int {
	m := &a.memo.liked
	if m.stale(a.session.LikesGen()) {
		m.v = a.session.LikedCount()
	}
	return m.v
}

// openSignIn opens the sign-in window, or brings it forward.
func (a *app) openSignIn() {
	if a.signIn.open == nil || a.session.IsSigningIn() {
		return
	}
	if err := a.signIn.open(a.signIn.done); err != nil {
		log.Debug().Err(err).Msg("opening the sign-in window")
		a.signIn.err = err
	}
}
