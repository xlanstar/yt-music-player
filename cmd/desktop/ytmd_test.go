package main

import (
	"context"
	"errors"
	"image"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/audio"
	"yt-music-player/internal/budget"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/daemon"
	"yt-music-player/internal/remote"
	"yt-music-player/internal/stream"
	"yt-music-player/internal/version"

	"github.com/egoist/mygo/ui"
)

// Tests run the app over ytmd in this process: a daemon.Service, with no
// saved state, connected to the app's client over net.Pipe. It plays the
// placeholder's queue on audio.Fake when a test gives it a Resolver.

// wait bounds every wait for the daemon, the app's posts or a request: long,
// as only a failing test takes it, and a busy machine slows -race further.
const wait = 30 * time.Second

// posts stand in for Window.Update: what the app and its Client post runs
// on the test's goroutine, the Tester's UI thread. Every build runs the
// Client's first, as a window does before a frame; the app's wait for the
// test, which may hold them.
type posts struct {
	app, client chan func()
	ytmd        *testYtmd
}

// testYtmd is an app's in-process ytmd.
type testYtmd struct {
	svc *daemon.Service
	// engine plays, nil without a Resolver.
	engine *testEngine
	q      posts
	// a is the app connected, nil once closed: a dropped screen must
	// leave nothing that reaches it.
	a *app
}

// ytmdOf returns a's in-process ytmd.
func ytmdOf(a *app) *testYtmd { return a.daemon.ytmd.dialer.(pipeDialer).y }

// ytmdOptions are what a test's ytmd plays with; the zero value plays
// nothing.
type ytmdOptions struct {
	resolver stream.Resolver
	// newPresence is ytmd's; nil refuses to show songs on Discord.
	newPresence func() daemon.Presence
	// signedOut answers the account's fetches at once: no one is signed
	// in, so only pages ask src for music.
	signedOut bool
	// isDetached leaves the app's posts to the test to attach.
	isDetached bool
	// accountCache is the app's, in the test's TempDir; "" keeps none.
	accountCache string
}

// startApp is an app over an in-process ytmd serving src, connected and
// greeted with the daemon's snapshot: the placeholder's queue, whatever
// src is. The daemon stops with the test.
func startApp(tb testing.TB, src catalog.Source, opts ytmdOptions) (*app, posts) {
	tb.Helper()
	if opts.signedOut {
		src = signedOutSource{src}
	}
	y := &testYtmd{}
	dopts := daemon.Options{Source: src, Seed: catalog.Placeholder().Songs, NewPresence: opts.newPresence}
	if opts.resolver != nil {
		y.engine = &testEngine{}
		dopts.Resolver = opts.resolver
		dopts.NewEngine = y.engine.start
	}
	svc := daemon.New(dopts)
	svc.Start()
	y.svc = svc
	// Large: the Client must never wait on its post. The app's funcs post
	// to the channels, not through y, which outlives the app.
	appPosts, clientPosts := make(chan func(), 64), make(chan func(), 1024)
	y.q = posts{app: appPosts, client: clientPosts, ytmd: y}
	a := newDemoApp(func(fn func()) { clientPosts <- fn }, opts.accountCache)
	if !opts.isDetached {
		a.updates.attach(func(fn func()) { appPosts <- fn })
	}
	y.a = a
	a.connect(ytmd{
		dialer: pipeDialer{y}, spawn: errNoSpawn, version: version.Dev, log: testLog,
	})
	tb.Cleanup(y.close)
	y.until(tb, "connected", func() bool {
		return a.daemon.link.Health == remote.Connected && a.mirror.StateGen() > 0
	})
	syncDaemon(tb, y.q)
	return a, y.q
}

func errNoSpawn() error { return errors.New("tests start no ytmd") }

// testLog is the daemon's log as tests name it; nothing writes it.
var testLog = filepath.FromSlash("/logs/ytmd.log")

// close disconnects the app and stops its ytmd.
func (y *testYtmd) close() {
	y.disconnect()
	y.svc.Shutdown()
}

// disconnect disconnects the app, once, and forgets it and its posts:
// one may still come, as a search's after its debounce.
func (y *testYtmd) disconnect() {
	if y.a == nil {
		return
	}
	y.a.disconnect()
	y.a, y.q.app, y.q.client = nil, nil, nil
}

// pipeDialer connects to an in-process ytmd over net.Pipe.
type pipeDialer struct{ y *testYtmd }

func (d pipeDialer) Dial(context.Context) (net.Conn, error) {
	ours, theirs := net.Pipe()
	go d.y.svc.Serve(theirs) //nolint:contextcheck // the Service's end outlives the dial, as a socket's does
	return ours, nil
}

func (d pipeDialer) Wait(ctx context.Context) (net.Conn, error)        { return d.Dial(ctx) }
func (d pipeDialer) DialOrSpawn(ctx context.Context) (net.Conn, error) { return d.Dial(ctx) }

// runClient runs what a's Client posted, as a window does before a frame.
func (y *testYtmd) runClient() {
	for {
		select {
		case fn := <-y.q.client:
			fn()
		default:
			return
		}
	}
}

// until runs the Client's posts until cond holds, checking it after each
// and every millisecond, for what changes elsewhere.
func (y *testYtmd) until(tb testing.TB, what string, cond func() bool) {
	tb.Helper()
	timeout := time.After(wait)
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for !cond() {
		select {
		case fn := <-y.q.client:
			fn()
		case <-tick.C:
		case <-timeout:
			tb.Fatalf("never %s", what)
		}
	}
}

// syncDaemon returns once every event caused before it, by a control or by
// ytmd's own loop, has been applied. Two Pings: the first's reply may come
// before its batch's events; the second's comes in a later batch.
func syncDaemon(tb testing.TB, q posts) {
	tb.Helper()
	y := q.ytmd
	for range 2 {
		isDone := false
		y.a.client.Go(context.Background(), api.Call{Method: api.MethodPing}, func(_ *api.Reply, err error) {
			if err != nil {
				tb.Errorf("ping: %v", err)
			}
			isDone = true
		})
		y.until(tb, "pinged", func() bool { return isDone })
	}
}

// signedOutSource has no one signed in: it answers the account's fetches
// at once, and passes the rest on.
type signedOutSource struct{ catalog.Source }

func (signedOutSource) Account(context.Context) (catalog.Account, error) {
	return catalog.Account{}, catalog.ErrSignedOut
}

func (signedOutSource) Library(context.Context) (catalog.Library, error) {
	return catalog.Library{}, catalog.ErrSignedOut
}

func (s signedOutSource) Playlist(ctx context.Context, id string) (catalog.Playlist, []catalog.Song, error) {
	if id == catalog.LikedID {
		return catalog.Playlist{}, nil, catalog.ErrSignedOut
	}
	return s.Source.Playlist(ctx, id)
}

// testEngine is the daemon's engine, an audio.Fake that the daemon's loop
// and the test share under a lock.
type testEngine struct {
	mu   sync.Mutex
	fake *audio.Fake
}

func (e *testEngine) start(events func(audio.Event)) (audio.Engine, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fake = audio.NewFake(events)
	return e, nil
}

// do runs fn on the fake, once the daemon made it.
func (e *testEngine) do(fn func(f *audio.Fake)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.fake != nil {
		fn(e.fake)
	}
}

func (e *testEngine) Load(s audio.Media, at float64) { e.do(func(f *audio.Fake) { f.Load(s, at) }) }
func (e *testEngine) Prepare(s audio.Media)          { e.do(func(f *audio.Fake) { f.Prepare(s) }) }
func (e *testEngine) Play()                          { e.do(func(f *audio.Fake) { f.Play() }) }
func (e *testEngine) Pause()                         { e.do(func(f *audio.Fake) { f.Pause() }) }
func (e *testEngine) Seek(sec float64)               { e.do(func(f *audio.Fake) { f.Seek(sec) }) }
func (e *testEngine) SetVolume(v float64)            { e.do(func(f *audio.Fake) { f.SetVolume(v) }) }

func (e *testEngine) SetInfo(info audio.Info) { e.do(func(f *audio.Fake) { f.SetInfo(info) }) }
func (e *testEngine) Release()                { e.do(func(f *audio.Fake) { f.Release() }) }
func (e *testEngine) Close()                  { e.do(func(f *audio.Fake) { f.Close() }) }

func (e *testEngine) Position() (pos float64) {
	e.do(func(f *audio.Fake) { pos = f.Position() })
	return pos
}

func (e *testEngine) Duration() (dur float64) {
	e.do(func(f *audio.Fake) { dur = f.Duration() })
	return dur
}

// emit reports k about the last load; the daemon posts it to its loop.
func (e *testEngine) emit(k audio.Kind) { e.do(func(f *audio.Fake) { f.Emit(k) }) }

// loads returns how many streams the engine loaded, 0 before it was made.
func (e *testEngine) loads() (n uint64) {
	e.do(func(f *audio.Fake) { n = f.Loads })
	return n
}

// isPlaying reports whether the engine plays.
func (e *testEngine) isPlaying() (playing bool) {
	e.do(func(f *audio.Fake) { playing = f.Playing })
	return playing
}

// raceScale is the scale Testers draw at under -race, whose cost is mostly
// the rasterizer's, by the pixel (docs/testing.md#race-detector).
const raceScale = 0.1

// viewTester shows view on a Tester of a window of width×height. Under
// -race it draws few of its pixels: a test that looks at them takes
// wholeFrame.
func viewTester(view func(*ui.Context), width, height int) *ui.Tester {
	if !budget.Race {
		return ui.NewTester(view, width, height)
	}
	// NewTester draws at scale 1: nothing yet, so the view's first build
	// is at raceScale.
	isScaled := false
	tt := ui.NewTester(func(c *ui.Context) {
		if isScaled {
			view(c)
		}
	}, width, height)
	isScaled = true
	tt.SetScale(raceScale)
	return tt
}

// wholeFrame is tt's last frame at scale 1, at which it draws from then on.
func wholeFrame(tt *ui.Tester) *image.RGBA {
	if budget.Race {
		tt.SetScale(1)
	}
	return tt.Image()
}

// newTester shows a on a Tester that runs the Client's posts before every
// build.
func newTester(a *app) *ui.Tester {
	y := ytmdOf(a)
	tt := viewTester(func(c *ui.Context) {
		y.runClient()
		a.view(c)
	}, 1360, 860)
	tt.SetTitleBar(ui.TitleBar{Height: a.theme.Layout.TitleBar, Left: 78})
	tt.Frame()
	return tt
}

// eventually draws frames and runs posts until cond holds: for what the
// daemon does on its own goroutines, as resolving a stream.
func eventually(t testing.TB, tt *ui.Tester, q posts, what string, cond func() bool) {
	t.Helper()
	timeout := time.After(wait)
	for !cond() {
		select {
		case fn := <-q.app:
			fn()
		case fn := <-q.client:
			fn()
		case <-time.After(time.Millisecond):
		case <-timeout:
			t.Fatalf("never %s, texts %q", what, tt.Texts())
		}
		tt.Frame()
	}
}

// peer connects another front-end to q's ytmd, as `ytm` would: it greets
// without subscribing, and calls what it likes.
func peer(tb testing.TB, q posts) *remote.Client {
	tb.Helper()
	c, _, err := remote.Connect(tb.Context(), pipeDialer{q.ytmd}, false, api.RoleCLI, version.Dev)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(c.Close)
	return c
}

// call has c's daemon answer cl, failing tb otherwise.
func call(tb testing.TB, c *remote.Client, cl api.Call) {
	tb.Helper()
	if _, err := c.Call(tb.Context(), cl); err != nil {
		tb.Fatalf("%s: %v", cl.Method, err)
	}
}
