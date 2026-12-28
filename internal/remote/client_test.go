package remote

import (
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/catalog/catalogtest"
	"yt-music-player/internal/ipc"
	"yt-music-player/internal/leakcheck"
	"yt-music-player/internal/notice"

	"github.com/rs/zerolog"
)

func TestMain(m *testing.M) {
	// Only main sets the level: tests would otherwise print every failure
	// they provoke.
	zerolog.SetGlobalLevel(zerolog.Disabled)
	os.Exit(leakcheck.Run(m))
}

// attach connects f's Client to d, as a Supervisor does, until the test
// ends.
func attach(t *testing.T, f *front, d *daemon) {
	t.Helper()
	conn := ipc.NewConn(d.connect(t.Context()))
	h, err := greet(t.Context(), conn, hello(api.RoleTUI, "1.0.0", true))
	if err != nil {
		t.Fatal(err)
	}
	f.client.open(conn, compare(h, "1.0.0"), false)
	t.Cleanup(func() {
		f.client.Close()
		d.exit()
	})
}

func ping(ctx context.Context, c *Client) error {
	_, err := c.Call(ctx, api.Call{Method: api.MethodPing})
	return err
}

func song(id string) catalog.Song { return catalog.Song{ID: id, Title: "Song " + id} }

func TestCallsNumberFromOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		results := catalog.Results{Songs: []catalog.Song{song("a")}}
		d.answer = func(*api.Call) *api.Reply { return &api.Reply{Results: &results} }
		f := newFront()
		attach(t, f, d)
		for range 2 {
			got, err := f.client.Search(t.Context(), "lofi")
			if err != nil || !reflect.DeepEqual(got, results) {
				t.Fatalf("Search = %+v, %v; want %+v", got, err, results)
			}
		}
		var ids []uint32
		for _, fr := range d.received() {
			ids = append(ids, fr.ID)
		}
		if !slices.Equal(ids, []uint32{1, 2}) {
			t.Errorf("IDs %v, want [1 2]", ids)
		}
	})
}

func TestSourceReplies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		album := catalog.Album{ID: "MPREb_a", Title: "Album"}
		songs := []catalog.Song{song("a"), song("b")}
		lyrics := catalog.Lyrics{Lines: []catalog.LyricLine{{Text: "la", Start: 1.5, End: 3}}, Source: "Source: x", IsTimed: true}
		artist := catalog.ArtistPage{Artist: catalog.Artist{ID: "UC1", Name: "Ada"}, Subscribers: "1M", Songs: songs}
		d.answer = func(c *api.Call) *api.Reply {
			switch c.Method {
			case api.MethodAlbum:
				return &api.Reply{Album: &api.AlbumReply{Album: album, Songs: songs}}
			case api.MethodArtist:
				return &api.Reply{Artist: &artist}
			case api.MethodLyrics:
				if c.Ref.ID != "a" {
					return &api.Reply{Err: &api.Error{Code: api.CodeNotFound}}
				}
				return &api.Reply{Lyrics: &lyrics}
			case api.MethodSignIn:
				if c.SignIn.Credentials != "SID=x" {
					return &api.Reply{Err: &api.Error{Code: api.CodeInvalidCredentials, Detail: "no SAPISID"}}
				}
				return &api.Reply{Account: &catalog.Account{Name: "Lan"}}
			case api.MethodStatus:
				return &api.Reply{Status: &api.Status{Version: "1.0.0", Length: 2}}
			}
			return &api.Reply{}
		}
		f := newFront()
		attach(t, f, d)
		ctx := t.Context()

		if al, got, err := f.client.Album(ctx, album.ID); err != nil || al.ID != album.ID || len(got) != 2 {
			t.Errorf("Album = %+v, %d songs, %v", al, len(got), err)
		}
		if got, err := f.client.Artist(ctx, "UC1"); err != nil || !reflect.DeepEqual(got, artist) {
			t.Errorf("Artist = %+v, %v", got, err)
		}
		if got, err := f.client.Lyrics(ctx, "a"); err != nil || !reflect.DeepEqual(got, lyrics) {
			t.Errorf("Lyrics = %+v, %v", got, err)
		}
		if _, err := f.client.Lyrics(ctx, "x"); !errors.Is(err, catalog.ErrNotFound) {
			t.Errorf("Lyrics of an unknown song: %v", err)
		}
		if acct, err := f.client.SignIn(ctx, "SID=x"); err != nil || acct.Name != "Lan" {
			t.Errorf("SignIn = %+v, %v", acct, err)
		}
		_, err := f.client.SignIn(ctx, "nothing")
		if !errors.Is(err, catalog.ErrInvalidCredentials) || err.Error() != "catalog: invalid credentials: no SAPISID" {
			t.Errorf("SignIn with bad credentials: %v", err)
		}
		if st, err := f.client.Status(ctx); err != nil || st.Length != 2 {
			t.Errorf("Status = %+v, %v", st, err)
		}
		// A reply without the result its method gives.
		if _, err := f.client.Home(ctx); !errors.Is(err, api.ErrInvalid) {
			t.Errorf("Home without a result: %v", err)
		}
	})
}

// Suggestions come in the order sent, none as none; a ytmd older than
// their method refuses it, and goes on answering.
func TestSearchSuggestions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		want := []string{"周杰倫", "周杰倫精選"}
		reply := &api.Reply{Suggestions: &api.SuggestionsReply{Queries: want}}
		d.answer = func(c *api.Call) *api.Reply {
			if c.Method == api.MethodSearchSuggestions {
				return reply
			}
			return &api.Reply{}
		}
		f := newFront()
		attach(t, f, d)
		if got, err := f.client.SearchSuggestions(t.Context(), "周杰"); err != nil || !slices.Equal(got, want) {
			t.Errorf("suggested %q, %v", got, err)
		}
		if c := d.received()[0].Call; c.Query == nil || c.Query.Query != "周杰" {
			t.Errorf("sent %+v", c)
		}
		reply = &api.Reply{Suggestions: &api.SuggestionsReply{}}
		if got, err := f.client.SearchSuggestions(t.Context(), "zzz"); err != nil || len(got) != 0 {
			t.Errorf("suggested %q, %v, want none", got, err)
		}
		reply = &api.Reply{Err: api.Encode(api.ErrInvalid)}
		if got, err := f.client.SearchSuggestions(t.Context(), "周"); !errors.Is(err, api.ErrInternal) || len(got) != 0 {
			t.Errorf("an older daemon suggested %q, %v", got, err)
		}
		if err := ping(t.Context(), f.client); err != nil {
			t.Error(err)
		}
	})
}

// A reply in parts reaches its caller whole; one canceled or failed
// midway leaves nothing behind.
func TestReplyInParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		songs := []catalog.Song{song("a"), song("b"), song("c"), song("d")}
		playlist := catalog.Playlist{ID: "PL", Songs: []string{"a", "b", "c", "d"}}
		d.answer = func(c *api.Call) *api.Reply {
			switch c.Method {
			case api.MethodPlaylist:
				return &api.Reply{Playlist: &api.PlaylistReply{Playlist: playlist, Songs: songs[3:]}}
			case api.MethodSearch:
				return &api.Reply{Err: &api.Error{Code: api.CodeSignedOut}}
			}
			return nil
		}
		d.ahead = func(c *api.Call) []*api.Ahead {
			if c.Method == api.MethodHome {
				return nil
			}
			return []*api.Ahead{{Songs: songs[:1]}, {Songs: songs[1:3]}}
		}
		f := newFront()
		attach(t, f, d)
		pl, got, err := f.client.Playlist(t.Context(), "PL")
		if err != nil || !reflect.DeepEqual(pl, playlist) || !reflect.DeepEqual(got, songs) {
			t.Errorf("Playlist = %+v, %+v, %v", pl, got, err)
		}
		if _, err := f.client.Search(t.Context(), "q"); !errors.Is(err, catalog.ErrSignedOut) {
			t.Errorf("Search = %v, want its error", err)
		}

		// Canceled after its first part, the call ends; the rest drops.
		ctx, cancel := context.WithCancel(t.Context())
		errs := make(chan error, 1)
		go func() {
			_, err := f.client.Home(ctx)
			errs <- err
		}()
		synctest.Wait()
		home := d.lastCall(api.MethodHome)
		d.send(api.Frame{ID: home, Ahead: &api.Ahead{Songs: songs}})
		synctest.Wait()
		cancel()
		if err := <-errs; !errors.Is(err, context.Canceled) {
			t.Errorf("Home = %v, want canceled", err)
		}
		d.send(api.Frame{ID: home, Ahead: &api.Ahead{Songs: songs}})
		d.send(api.Frame{ID: home, Reply: &api.Reply{Home: &catalog.Home{}}})
		pl, got, err = f.client.Playlist(t.Context(), "PL")
		if err != nil || pl.ID != "PL" || !reflect.DeepEqual(got, songs) {
			t.Errorf("Playlist after = %+v, %+v, %v", pl, got, err)
		}
		noPending(t, f)
	})
}

// noPending fails t if f's Client has calls pending.
func noPending(t *testing.T, f *front) {
	t.Helper()
	l := f.client.current()
	f.client.mu.Lock()
	defer f.client.mu.Unlock()
	if len(l.pending) > 0 {
		t.Errorf("%d calls pending", len(l.pending))
	}
}

// A call's songs too many for one frame go ahead of it, in parts of its
// ID; the daemon gets the call whole, the caller's arguments unchanged.
func TestCallInParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		f := newFront()
		attach(t, f, d)
		songs := catalogtest.Decoded(5000)
		ids := make([]string, len(songs))
		for i, s := range songs {
			ids[i] = s.ID
		}
		whole := slices.Clone(songs)
		f.client.Enqueue(ids, true, songs)
		synctest.Wait()
		got := d.received()
		if len(got) != api.MaxParts+1 {
			t.Fatalf("daemon got %d frames, want %d parts and the call", len(got), api.MaxParts)
		}
		call := got[api.MaxParts]
		for _, part := range got[:api.MaxParts] {
			if part.Ahead == nil || part.ID != call.ID {
				t.Errorf("frame %+v, want a part of call %d", part, call.ID)
			}
		}
		want := &api.Call{Method: api.MethodEnqueue, IDs: &api.IDsArgs{IDs: ids, Songs: songs, Next: true}}
		if !reflect.DeepEqual(call.Call, want) {
			t.Errorf("call of %d songs, want %d", len(call.Call.IDs.Songs), len(songs))
		}
		if !reflect.DeepEqual(songs, whole) {
			t.Error("the caller's songs changed")
		}
		f.ui.run()
		if len(f.notices) > 0 {
			t.Errorf("notices %+v", f.notices)
		}
	})
}

// A call in parts canceled leaves nothing pending; the daemon gets its
// parts, the call and the Cancel, in order.
func TestCallInPartsCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		songs := catalogtest.Decoded(1000)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		call := api.Call{Method: api.MethodPlayAll, IDs: &api.IDsArgs{IDs: []string{songs[0].ID}, Songs: songs}}
		if _, err := f.client.Call(ctx, call); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Call = %v, want the ctx's error", err)
		}
		synctest.Wait()
		var kinds []string
		for _, f := range d.received() {
			switch {
			case f.Ahead != nil:
				kinds = append(kinds, "part")
			case f.Call != nil:
				kinds = append(kinds, "call")
			case f.Cancel:
				kinds = append(kinds, "cancel")
			}
		}
		if want := []string{"part", "part", "part", "part", "call", "cancel"}; !slices.Equal(kinds, want) {
			t.Errorf("daemon got %q, want %q", kinds, want)
		}
		if len(call.IDs.Songs) != len(songs) {
			t.Errorf("the caller's IDsArgs hold %d songs, want %d", len(call.IDs.Songs), len(songs))
		}
		noPending(t, f)
	})
}

func TestCallCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := f.client.Search(ctx, "lofi"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Search = %v, want the ctx's error", err)
		}
		synctest.Wait()
		got := d.received()
		if len(got) != 2 || got[1].ID != 1 || !got[1].Cancel {
			t.Errorf("daemon got %+v, want the call then its Cancel", got)
		}
	})
}

func TestDisconnectFailsPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		errs := make(chan error, 2)
		go func() {
			_, err := f.client.Home(t.Context())
			errs <- err
		}()
		go func() {
			_, err := f.client.Search(t.Context(), "lofi")
			errs <- err
		}()
		synctest.Wait()
		d.exit()
		for range 2 {
			if err := <-errs; !errors.Is(err, api.ErrDisconnected) {
				t.Errorf("pending call = %v, want ErrDisconnected", err)
			}
		}
		if _, err := f.client.Explore(t.Context()); !errors.Is(err, api.ErrDisconnected) {
			t.Errorf("call after = %v, want ErrDisconnected", err)
		}
	})
}

// Go's callback runs before the events that followed its reply, and in
// order with them.
func TestGoKeepsOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply {
			return &api.Reply{Err: &api.Error{Code: api.CodeSignedOut}}
		}
		d.then = func(conn *ipc.Conn, _ *api.Call) {
			_ = conn.Send(api.Frame{Event: &api.Event{Account: &api.AccountEvent{}}})
		}
		f := newFront()
		attach(t, f, d)
		f.client.Go(t.Context(), api.Call{Method: api.MethodLike, Like: &api.LikeArgs{ID: "a"}}, func(_ *api.Reply, err error) {
			if !errors.Is(err, catalog.ErrSignedOut) {
				t.Errorf("Like = %v, want ErrSignedOut", err)
			}
			f.events = append(f.events, "like")
		})
		synctest.Wait()
		f.ui.run()
		if want := []string{"like", "account"}; !slices.Equal(f.events, want) {
			t.Errorf("ran %v, want %v", f.events, want)
		}
	})
}

func TestGoCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		ctx, cancel := context.WithCancel(t.Context())
		var got []error
		f.client.Go(ctx, api.Call{Method: api.MethodHome}, func(_ *api.Reply, err error) { got = append(got, err) })
		synctest.Wait()
		cancel()
		synctest.Wait()
		f.ui.run()
		if len(got) != 1 || !errors.Is(got[0], context.Canceled) {
			t.Errorf("done got %v, want one context.Canceled", got)
		}
		if fr := d.received(); len(fr) != 2 || !fr[1].Cancel {
			t.Errorf("daemon got %+v, want the call then its Cancel", fr)
		}
		// Without a connection, done hears of it.
		f.client.Close()
		f.client.Go(t.Context(), api.Call{Method: api.MethodHome}, func(_ *api.Reply, err error) { got = append(got, err) })
		f.ui.run()
		if len(got) != 2 || !errors.Is(got[1], api.ErrDisconnected) {
			t.Errorf("done got %v, want ErrDisconnected last", got)
		}
	})
}

func TestControls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		f := newFront()
		attach(t, f, d)
		songs := []catalog.Song{song("a"), song("b")}
		c := f.client
		c.Play([]string{"a", "b"}, 1, songs)
		c.Next()
		c.Seek(12.5)
		c.SetVolume(0.5)
		c.Enqueue([]string{"b"}, true, songs[1:])
		c.Move(1, 0, "b", "a")
		c.Remove(1, "a")
		synctest.Wait()
		f.ui.run()
		if len(f.notices) != 0 {
			t.Errorf("notices %+v, want none", f.notices)
		}
		want := []api.Method{
			api.MethodPlay, api.MethodNext, api.MethodSeek, api.MethodSetVolume,
			api.MethodEnqueue, api.MethodMove, api.MethodRemove,
		}
		if got := d.calls(); !slices.Equal(got, want) {
			t.Fatalf("daemon got %v, want %v (in order)", got, want)
		}
		frames := d.received()
		play := frames[0].Call.IDs
		if play.Start != 1 || !reflect.DeepEqual(play.Songs, songs) {
			t.Errorf("Play's args %+v", play)
		}
		if enq := frames[4].Call.IDs; !enq.Next || len(enq.Songs) != 1 {
			t.Errorf("Enqueue's args %+v", enq)
		}
		// Indexes for daemons before IDs, and the songs for those after.
		if mv := frames[5].Call.Move; *mv != (api.MoveArgs{From: 1, To: 0, ID: "b", Before: "a"}) {
			t.Errorf("Move's args %+v", mv)
		}
		if rm := frames[6].Call.Index; *rm != (api.IndexArgs{Index: 1, ID: "a"}) {
			t.Errorf("Remove's args %+v", rm)
		}
	})
}

func TestControlFailed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(c *api.Call) *api.Reply {
			if c.Method == api.MethodPause {
				return &api.Reply{Err: &api.Error{Code: api.CodeInternal}}
			}
			return &api.Reply{Err: &api.Error{Code: api.CodeNotFound, Detail: "no such song"}}
		}
		f := newFront()
		attach(t, f, d)
		f.client.Pause()
		f.client.Play([]string{"x"}, 0, nil)
		synctest.Wait()
		if len(f.notices) != 0 {
			t.Fatal("told before the front-end's thread ran")
		}
		f.ui.run()
		want := []notice.Notice{
			{Kind: notice.KindFailure, Title: notice.ControlFailed, Topic: notice.TopicControl},
			{
				Kind: notice.KindFailure, Title: notice.ControlFailed, Detail: notice.Reason,
				Args: []string{"no such song"}, Topic: notice.TopicControl,
			},
		}
		if !reflect.DeepEqual(f.notices, want) {
			t.Errorf("notices %+v, want %+v", f.notices, want)
		}
	})
}

func TestControlTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		f.client.Next()
		time.Sleep(controlTimeout - time.Millisecond)
		synctest.Wait()
		f.ui.run()
		if len(f.notices) != 0 {
			t.Fatalf("told before %v", controlTimeout)
		}
		time.Sleep(time.Millisecond)
		synctest.Wait()
		f.ui.run()
		if len(f.notices) != 1 || f.notices[0].Title != notice.ControlFailed {
			t.Errorf("notices %+v, want ControlFailed", f.notices)
		}
		if got := d.received(); len(got) != 2 || !got[1].Cancel || got[1].ID != 1 {
			t.Errorf("daemon got %+v, want Next then its Cancel", got)
		}
	})
}

func TestControlDisconnected(t *testing.T) {
	f := newFront()
	f.client.Toggle()
	f.ui.run()
	if len(f.notices) != 1 || f.notices[0].Title != notice.ControlFailed {
		t.Errorf("notices %+v, want ControlFailed", f.notices)
	}
}

// A burst of events costs one post; the Mirror and the Handler get them
// in order, the account before what it replaces.
func TestEventsBatched(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		f := newFront()
		attach(t, f, d)
		d.send(api.Frame{Event: &api.Event{
			State: &api.State{Current: "a", Playing: true},
			Queue: &api.Queue{IDs: []string{"a", "b"}},
			Songs: []catalog.Song{song("a"), song("b")},
		}})
		d.send(api.Frame{Event: &api.Event{
			Likes:   &api.Likes{Added: []string{"a"}},
			Account: &api.AccountEvent{SignedIn: true},
		}})
		d.send(api.Frame{Event: &api.Event{Playlist: &api.PlaylistEdit{SongID: "a"}}})
		d.send(api.Frame{Event: &api.Event{Failed: &api.FailedEvent{}}})
		d.send(api.Frame{Event: &api.Event{Notice: &notice.Notice{Title: notice.Skipped}}})
		d.send(api.Frame{Event: &api.Event{State: &api.State{Current: "b", Index: 1}}})
		synctest.Wait()
		if f.ui.posts != 1 {
			t.Errorf("%d posts, want 1", f.ui.posts)
		}
		f.ui.run()
		m := f.client.Mirror()
		if st := m.State(); st.Current != "b" || st.Playing {
			t.Errorf("State %+v, want the last", st)
		}
		if _, ok := m.Song("b"); !ok || !slices.Equal(m.Queue(), []string{"a", "b"}) {
			t.Errorf("queue %v, without song b", m.Queue())
		}
		if want := []string{"account", "likes", "playlist", "failed"}; !slices.Equal(f.events, want) {
			t.Errorf("handler got %v, want %v", f.events, want)
		}
		if len(f.notices) != 1 || f.notices[0].Title != notice.Skipped {
			t.Errorf("notices %+v", f.notices)
		}
	})
}

// After a reconnection, the snapshot replaces the Mirror.
func TestMirrorReplacedAfterReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFront()
		first := newDaemon("1.0.0")
		attach(t, f, first)
		first.send(api.Frame{Event: &api.Event{
			Queue: &api.Queue{IDs: []string{"a", "b"}},
			Songs: []catalog.Song{song("a"), song("b")},
		}})
		synctest.Wait()
		f.ui.run()
		first.exit()
		synctest.Wait()

		second := newDaemon("1.0.0")
		attach(t, f, second)
		second.send(api.Frame{Event: &api.Event{State: &api.State{Current: "c"}}})
		second.send(api.Frame{Event: &api.Event{
			Queue: &api.Queue{IDs: []string{"c"}},
			Songs: []catalog.Song{song("c")},
		}})
		synctest.Wait()
		gen := f.client.Mirror().QueueGen()
		f.ui.run()
		m := f.client.Mirror()
		if _, ok := m.Song("a"); ok {
			t.Error("the first daemon's song stays")
		}
		if _, ok := m.Song("c"); !ok || m.State().Current != "c" || !slices.Equal(m.Queue(), []string{"c"}) {
			t.Errorf("State %+v, queue %v", m.State(), m.Queue())
		}
		if m.QueueGen() == gen {
			t.Error("QueueGen unchanged")
		}
	})
}

// A reconnection's songs come ahead of its queue, in events of their own:
// till the queue, the one before shows with its songs.
func TestMirrorSongsAhead(t *testing.T) {
	var m Mirror
	at := time.Now()
	m.apply(&api.Event{Queue: &api.Queue{IDs: []string{"a"}}, Songs: []catalog.Song{song("a")}}, 1, at)
	m.apply(&api.Event{Songs: []catalog.Song{song("b")}}, 2, at)
	m.apply(&api.Event{Songs: []catalog.Song{song("c")}}, 2, at)
	if _, ok := m.Song("a"); !ok || !slices.Equal(m.Queue(), []string{"a"}) {
		t.Errorf("queue %v, song a gone before the next queue", m.Queue())
	}
	m.apply(&api.Event{Queue: &api.Queue{IDs: []string{"b", "c"}}}, 2, at)
	if _, ok := m.Song("a"); ok {
		t.Error("the first link's song stays")
	}
	for _, id := range m.Queue() {
		if _, ok := m.Song(id); !ok {
			t.Errorf("song %s missing", id)
		}
	}

	// The same queue again, a song described anew.
	retitled := catalog.Song{ID: "b", Title: "New"}
	m.apply(&api.Event{Songs: []catalog.Song{retitled, song("c")}}, 3, at)
	m.apply(&api.Event{Queue: &api.Queue{IDs: []string{"b", "c"}}}, 3, at)
	if b, _ := m.Song("b"); b != retitled || len(m.songs) != 2 {
		t.Errorf("song b %+v, %d songs", b, len(m.songs))
	}
}

func TestMirrorPrunes(t *testing.T) {
	var m Mirror
	at := time.Now()
	for i := range 200 {
		id := string(rune('a'+i%26)) + string(rune('0'+i/26))
		m.apply(&api.Event{Queue: &api.Queue{IDs: []string{id}}, Songs: []catalog.Song{song(id)}}, 1, at)
	}
	if len(m.songs) > 2*1+64 {
		t.Errorf("%d songs kept for a queue of 1", len(m.songs))
	}
	if _, ok := m.Song(m.Queue()[0]); !ok {
		t.Error("the queued song is gone")
	}
}

func TestPosition(t *testing.T) {
	at := time.Now()
	later := at.Add(10 * time.Second)
	for _, tc := range []struct {
		name  string
		state api.State
		want  float64
	}{
		{"playing", api.State{Playing: true, Position: 5, Duration: 200}, 15},
		{"paused", api.State{Position: 5, Duration: 200}, 5},
		{"waiting", api.State{Playing: true, Waiting: true, Position: 5, Duration: 200}, 5},
		{"at the end", api.State{Playing: true, Position: 195, Duration: 200}, 200},
		{"no duration", api.State{Playing: true, Position: 5}, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Position(tc.state, at, later); got != tc.want {
				t.Errorf("Position = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestConnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDaemon("1.0.0")
		dl := &dialer{}
		if _, _, err := Connect(t.Context(), dl, false, api.RoleCLI, "1.2.0"); err == nil {
			t.Fatal("Connect without a daemon succeeded")
		}
		if dl.count("spawn") != 0 {
			t.Error("Connect without spawn started ytmd")
		}
		dl.next = []*daemon{d}
		c, peer, err := Connect(t.Context(), dl, true, api.RoleCLI, "1.2.0")
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		defer d.exit()
		if !peer.IsOlder || peer.IsNewer || !peer.IsCompatible || peer.Hello.PID != daemonPID {
			t.Errorf("peer %+v, want an older, compatible daemon", peer)
		}
		if h := d.greetings(); len(h) != 1 || h[0].Subscribe || h[0].Role != api.RoleCLI {
			t.Errorf("hello %+v, want a CLI's, not subscribing", h)
		}
		if err := ping(t.Context(), c); err != nil {
			t.Error(err)
		}
		if err := c.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
		if got := d.calls(); !slices.Equal(got, []api.Method{api.MethodPing, api.MethodShutdown}) {
			t.Errorf("calls %v; never a hand-off", got)
		}
	})
}

// Subscribe asks for events, never starts ytmd, and Gone tells of its end.
func TestSubscribe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dl := &dialer{}
		f := newFront()
		subscribe := func() (*Client, Peer, error) {
			return Subscribe(t.Context(), dl, api.RoleCLI, "1.0.0", f.ui.post, Handler{Account: f})
		}
		if _, _, err := subscribe(); err == nil {
			t.Fatal("Subscribe without a daemon succeeded")
		}
		if dl.count("spawn") != 0 {
			t.Error("Subscribe started ytmd")
		}
		d := newDaemon("1.0.0")
		dl.running = d
		c, _, err := subscribe()
		if err != nil {
			t.Fatal(err)
		}
		if h := d.greetings(); len(h) != 1 || !h[0].Subscribe || h[0].Role != api.RoleCLI {
			t.Errorf("hello %+v, want a CLI's, subscribing", h)
		}
		d.send(api.Frame{Event: &api.Event{State: &api.State{Current: "a"}}})
		synctest.Wait()
		f.ui.run()
		if got := c.Mirror().State().Current; got != "a" {
			t.Errorf("current %q, want a", got)
		}
		gone := c.Gone()
		select {
		case <-gone:
			t.Error("gone while connected")
		default:
		}
		d.exit()
		<-gone
		<-c.Gone()
	})
}

// A Go sent as the connection closes ends once: the reader's failing it
// and send's own failure must not both tell done.
func TestGoDoneOnceOnClose(t *testing.T) {
	for range 300 {
		d := newDaemon("1.0.0")
		d.answer = func(*api.Call) *api.Reply { return nil }
		f := newFront()
		attach(t, f, d)
		l := f.client.current()
		var mu sync.Mutex
		var counts []int
		sent := make(chan struct{})
		go func() {
			defer close(sent)
			for i := 0; ; i++ {
				mu.Lock()
				counts = append(counts, 0)
				mu.Unlock()
				f.client.Go(t.Context(), api.Call{Method: api.MethodHome}, func(*api.Reply, error) {
					mu.Lock()
					counts[i]++
					mu.Unlock()
				})
				select {
				case <-l.closed:
					return
				default:
				}
			}
		}()
		d.exit()
		<-sent
		f.client.Close()
		f.ui.run()
		mu.Lock()
		for i, n := range counts {
			if n != 1 {
				t.Fatalf("Go %d of %d: done ran %d times, want 1", i, len(counts), n)
			}
		}
		mu.Unlock()
	}
}
