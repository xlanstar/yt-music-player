package main

import (
	"context"
	"errors"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/remote"
	"yt-music-player/locales"
)

// watchCommand is `ytm watch --json`: status --json's line now and at
// every change, until ytmd stops or a signal ends it (docs/cli.md#watch---json).
func (e *env) watchCommand(ctx context.Context, args []string) int {
	if len(args) != 1 || args[0] != "--json" {
		return e.usage("watch")
	}
	// The Client posts one flush at a time, so post never blocks.
	posts := make(chan func(), 1)
	var account watchedAccount
	c, peer, err := remote.Subscribe(ctx, e.dialer, api.RoleCLI, e.version,
		func(fn func()) { posts <- fn }, remote.Handler{Account: &account})
	err = dialError(ctx, err)
	switch {
	case errors.Is(err, errNotRunning):
		return e.writeJSON(stoppedJSON{}, exitStopped)
	case err != nil:
		return e.fail(locales.CliStatusFailed(), err)
	}
	defer c.Close()
	if !e.checkPeer(peer) {
		return e.writeJSON(peerStatus(peer.Hello, false), exitFailed)
	}
	mirror, gone := c.Mirror(), c.Gone()
	var (
		stateGen uint64
		told     api.AccountEvent
	)
	for {
		select {
		case <-ctx.Done():
			return exitOK
		case <-gone:
			return e.writeJSON(stoppedJSON{}, exitStopped)
		case flush := <-posts:
			flush()
		}
		// Likes, or a long queue's songs ahead of it, change neither.
		if mirror.StateGen() == stateGen && account.AccountEvent == told {
			continue
		}
		stateGen, told = mirror.StateGen(), account.AccountEvent
		s := mirroredStatus(mirror, &peer.Hello, &told, time.Now())
		if code := e.writeJSON(statusOf(&s), exitOK); code != exitOK {
			return code
		}
	}
}

// mirroredStatus is what ytmd, which greeted as h, would answer Status
// with at now.
func mirroredStatus(m *remote.Mirror, h *api.Hello, account *api.AccountEvent, now time.Time) api.Status {
	st := m.State()
	st.Position = m.Position(now)
	song, ok := m.Song(st.Current)
	if !ok {
		song.ID = st.Current
	}
	return api.Status{
		Version: h.Version, Proto: h.Proto, State: st, Song: song, Length: len(m.Queue()),
		SignedIn: account.SignedIn, Account: account.Account,
	}
}

// watchedAccount keeps who is signed in, as ytmd last told.
type watchedAccount struct{ api.AccountEvent }

// ApplyAccount implements remote.AccountEvents.
func (a *watchedAccount) ApplyAccount(ev api.AccountEvent) { a.AccountEvent = ev }

// ApplyLikes implements remote.AccountEvents; the JSON has no likes.
func (*watchedAccount) ApplyLikes(api.Likes) {}

// ApplyPlaylistEdit implements remote.AccountEvents; the JSON has no
// playlists.
func (*watchedAccount) ApplyPlaylistEdit(api.PlaylistEdit) {}

// ApplyLibraryEdit implements remote.AccountEvents; the JSON has no
// library.
func (*watchedAccount) ApplyLibraryEdit(api.LibraryEdit) {}

// ApplyFailed implements remote.AccountEvents; status tells no failure
// either.
func (*watchedAccount) ApplyFailed(api.FailedEvent) {}
