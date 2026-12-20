package playback

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"yt-music-player/internal/audio"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/notice"
	"yt-music-player/internal/player"
	"yt-music-player/internal/stream"
)

// posts stands in for the UI thread: playback queues results and the test
// runs them on its own goroutine.
type posts chan func()

// instantResolver answers at once with a stream named after the song, or
// with err.
type instantResolver struct {
	mu         sync.Mutex
	asked      []string
	err        error
	expires    time.Time
	loudnessDB float64
	forgot     []string
}

func (r *instantResolver) Resolve(_ context.Context, id string) (stream.Stream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, id)
	if r.err != nil {
		return stream.Stream{}, r.err
	}
	return stream.Stream{URL: "https://audio/" + id, Expires: r.expires, LoudnessDB: r.loudnessDB}, nil
}

func (r *instantResolver) Forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forgot = append(r.forgot, id)
}

func (r *instantResolver) Asked() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.asked)
}

// fixture is a Playback on a fake engine following a player over the
// placeholder's songs, part-way into the first, as the app starts.
type fixture struct {
	pb     *Playback
	player *player.Player
	cat    *catalog.Catalog
	f      *audio.Fake
	q      posts
	// releases counts Options.Released's calls.
	releases int
}

func newFixture(res stream.Resolver) *fixture {
	cat := catalog.Placeholder()
	x := &fixture{cat: cat, player: player.New(cat.SongIDs()), q: make(posts, 64)}
	x.player.Seek(84)
	var events func(audio.Event)
	x.f = audio.NewFake(func(ev audio.Event) { events(ev) })
	x.pb = New(x.cat, x.player, func(fn func()) { x.q <- fn }, Options{
		Resolver: res,
		NewEngine: func(ev func(audio.Event)) (audio.Engine, error) {
			events = ev
			return x.f, nil
		},
		Released: func() { x.releases++ },
	})
	return x
}

// setRepeat cycles p's repeat mode to r, as a front-end does.
func setRepeat(p *player.Player, r player.Repeat) {
	for p.Repeat() != r {
		p.CycleRepeat()
	}
}

func (x *fixture) run(t testing.TB) {
	t.Helper()
	select {
	case fn := <-x.q:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("nothing posted")
	}
}

func (x *fixture) noPost(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case <-x.q:
		t.Fatal("posted, want nothing")
	case <-time.After(d):
	}
}

func (x *fixture) wantCalls(t *testing.T, want ...string) {
	t.Helper()
	if got := x.f.TakeCalls(); !slices.Equal(got, want) {
		t.Errorf("engine calls %q, want %q", got, want)
	}
}

// startPlaying plays the current song from the start until it is ready.
func (x *fixture) startPlaying(t testing.TB) {
	t.Helper()
	x.player.Seek(0)
	x.player.Resume()
	x.pb.Follow()
	x.run(t)
	x.f.Dur = 200
	x.f.Emit(audio.StreamReady)
	x.run(t)
	x.f.TakeCalls()
}

// turn moves the engine to pos and has Follow read it, as the next
// request or event does.
func (x *fixture) turn(pos float64) {
	x.f.Pos = pos
	x.pb.Follow()
}

func TestLoadsAndPlays(t *testing.T) {
	res := &instantResolver{}
	x := newFixture(res)
	first := x.player.Current()
	x.pb.Follow()
	if len(res.Asked()) != 0 {
		t.Fatalf("resolved %q while paused", res.Asked())
	}
	x.player.Resume()
	x.pb.Follow()
	x.run(t)
	// The mock starts part-way into the song.
	x.wantCalls(t, "volume 0.7", "load https://audio/"+first+" at 84", "play")
	// The placeholder's covers are generated, so it gives none.
	if x.f.Info.Title == "" || x.f.Info.Seconds == 0 || x.f.Info.ArtURL != "" {
		t.Errorf("info %+v", x.f.Info)
	}
	x.turn(90)
	if x.player.Position() != 84 {
		t.Errorf("at %v before the stream is ready, want 84", x.player.Position())
	}
	x.f.Dur, x.f.Pos = 201.5, 84.25
	x.f.Emit(audio.StreamReady)
	x.run(t)
	song, _ := x.cat.Song(first)
	if got := x.pb.SongLength(song); got != 201.5 {
		t.Errorf("length %v, want the engine's 201.5", got)
	}
	if x.pb.Follow(); x.player.Position() != 84.25 {
		t.Errorf("at %v once ready, want the engine's 84.25", x.player.Position())
	}

	x.player.Next()
	x.pb.Follow()
	x.run(t)
	second := x.player.Current()
	x.wantCalls(t, "pause", "load https://audio/"+second+" at 0", "play")
	if got := res.Asked(); !slices.Equal(got, []string{first, second}) {
		t.Errorf("resolved %q", got)
	}
	// The song left is as long as the catalog says.
	if got := x.pb.SongLength(song); got != float64(song.Seconds) {
		t.Errorf("length of the song left %v, want the catalog's %d", got, song.Seconds)
	}
}

// The engine turns the song down; the player's volume stays the user's.
func TestPassesTheLoudnessOn(t *testing.T) {
	x := newFixture(&instantResolver{loudnessDB: 5.71})
	x.player.Resume()
	x.pb.Follow()
	x.run(t)
	if x.f.Media.LoudnessDB != 5.71 || x.f.Volume != 0.7 || x.player.Volume() != 0.7 {
		t.Errorf("loudness %v, engine volume %v, player volume %v; want 5.71, 0.7, 0.7",
			x.f.Media.LoudnessDB, x.f.Volume, x.player.Volume())
	}
}

func TestGivesTheCover(t *testing.T) {
	x := newFixture(&instantResolver{})
	song, _ := x.cat.Song(x.player.Current())
	song.Art = "https://lh3.googleusercontent.com/cover=w120-h120-l90-rj"
	x.cat.Add([]catalog.Song{song}, nil, nil)
	x.player.Resume()
	x.pb.Follow()
	x.run(t)
	if want := "https://lh3.googleusercontent.com/cover=w544-h544-rj"; x.f.Info.ArtURL != want {
		t.Errorf("cover %q, want %q", x.f.Info.ArtURL, want)
	}
}

func TestSongLength(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	song, _ := x.cat.Song(x.player.Current())
	if got := x.pb.SongLength(song); got != 200 {
		t.Errorf("ready: length %v, want the engine's 200", got)
	}
	// Before the engine knows, a song the catalog has no length for is
	// as long as its stream says.
	x.pb.seconds, x.pb.stream.Seconds = 0, 187
	if got := x.pb.SongLength(song); got != float64(song.Seconds) {
		t.Errorf("loading: length %v, want the catalog's %d", got, song.Seconds)
	}
	song.Seconds = 0
	if got := x.pb.SongLength(song); got != 187 {
		t.Errorf("loading, no length in the catalog: %v, want the stream's 187", got)
	}
	if got := x.pb.SongLength(catalog.Song{}); got != 0 {
		t.Errorf("no song: length %v", got)
	}
}

// gatedResolver answers only when the test says, ignoring the context, as
// a source may.
type gatedResolver struct{ reqs chan gatedReq }

type gatedReq struct {
	id    string
	reply chan stream.Stream
}

func (gatedResolver) Forget(string) {}

func (r gatedResolver) Resolve(_ context.Context, id string) (stream.Stream, error) {
	req := gatedReq{id, make(chan stream.Stream, 1)}
	r.reqs <- req
	return <-req.reply, nil
}

func TestStaleResolveIsDropped(t *testing.T) {
	res := gatedResolver{make(chan gatedReq, 4)}
	x := newFixture(res)
	x.player.Resume()
	x.pb.Follow()
	first := <-res.reqs
	x.player.Next()
	x.pb.Follow()
	second := <-res.reqs
	second.reply <- stream.Stream{URL: "https://audio/" + second.id}
	x.run(t)
	first.reply <- stream.Stream{URL: "https://audio/" + first.id}
	// Canceled, the first resolve posts nothing.
	x.noPost(t, 50*time.Millisecond)
	if got := x.f.TakeCalls(); slices.ContainsFunc(got, func(c string) bool { return strings.Contains(c, first.id) }) {
		t.Errorf("a stale stream loaded: %q", got)
	}
	if !strings.HasSuffix(x.f.Media.URL, second.id) {
		t.Errorf("loaded %q, want %q", x.f.Media.URL, second.id)
	}
}

func TestEndedMovesOnOrRepeats(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	first := x.player.Current()
	x.f.Emit(audio.StreamEnded)
	x.run(t)
	x.run(t)
	if x.player.Current() == first || !x.player.IsPlaying() {
		t.Fatalf("after the end at %q (playing %v)", x.player.Current(), x.player.IsPlaying())
	}
	// The engine already paused at the end; pausing again is harmless.
	x.wantCalls(t, "pause", "load https://audio/"+x.player.Current()+" at 0", "play")

	x.f.Emit(audio.StreamReady)
	x.run(t)
	setRepeat(x.player, player.RepeatOne)
	x.f.Pos = 200
	x.f.Emit(audio.StreamEnded)
	x.run(t)
	x.wantCalls(t, "seek 0", "play")
	if x.player.Position() != 0 || !x.player.IsPlaying() {
		t.Errorf("repeat one at %v playing %v", x.player.Position(), x.player.IsPlaying())
	}
	// Events of a stream replaced since are stale.
	setRepeat(x.player, player.RepeatOff)
	x.pb.audioEvent(audio.Event{Kind: audio.StreamEnded, Load: x.f.Loads - 1})
	x.wantCalls(t)
}

// end has the song end, as the engine does at its last second.
func (x *fixture) end(t *testing.T) {
	t.Helper()
	x.f.Pos = x.f.Dur
	x.f.Emit(audio.StreamEnded)
	x.run(t)
}

func TestEndOfQueueStops(t *testing.T) {
	x := newFixture(&instantResolver{})
	ids := x.cat.SongIDs()[:2]
	x.player.PlayAll(ids, 1)
	x.startPlaying(t)
	x.end(t)
	if x.player.Current() != ids[1] || x.player.IsPlaying() || x.player.Position() != 0 {
		t.Errorf("past the end at %q playing %v at %v, want the last song paused at its start",
			x.player.Current(), x.player.IsPlaying(), x.player.Position())
	}
	x.wantCalls(t, "seek 0")

	x.player.PlayAll(ids[:1], 0)
	setRepeat(x.player, player.RepeatAll)
	x.startPlaying(t)
	x.end(t)
	x.wantCalls(t, "seek 0", "play")
}

// A song replayed with a stream about to expire resolves it anew, as
// playing it after a pause does.
func TestRepeatOneResolvesAnExpiringStream(t *testing.T) {
	res := &instantResolver{expires: time.Now().Add(30 * time.Second)}
	x := newFixture(res)
	x.startPlaying(t)
	setRepeat(x.player, player.RepeatOne)
	x.turn(185)
	x.run(t) // prefetched, too close to expiry to prepare
	x.end(t)
	x.run(t)
	cur := x.player.Current()
	x.wantCalls(t, "seek 0", "load https://audio/"+cur+" at 0", "play")
	// To play, to prefetch, and anew.
	if n := countOf(res.Asked(), cur); n != 3 {
		t.Errorf("resolved %q %d times, want 3", cur, n)
	}
}

func countOf(s []string, v string) (n int) {
	for _, e := range s {
		if e == v {
			n++
		}
	}
	return n
}

// A last song that cannot play stops there, and says so.
func TestLastSongFailsStops(t *testing.T) {
	res := &instantResolver{err: stream.ErrUnplayable}
	x := newFixture(res)
	ids := x.cat.SongIDs()[:3]
	x.player.PlayAll(ids, 2)
	x.pb.Follow()
	x.failAll()
	n, _ := x.pb.TakeNotice()
	if x.player.Current() != ids[2] || x.player.IsPlaying() || n.Detail != notice.PlaybackStopped {
		t.Errorf("at %q playing %v, notice %+v", x.player.Current(), x.player.IsPlaying(), n)
	}
}

// A stream failing partway resolves anew from where it failed, not from
// where the last request found it.
func TestRetryFromWhereItFailed(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	x.turn(10)
	x.f.Pos = 120
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.run(t)
	x.wantCalls(t, "load https://audio/"+x.player.Current()+" at 120", "play")
}

// failAll runs posted failures, following each, until none comes.
func (x *fixture) failAll() {
	for {
		select {
		case fn := <-x.q:
			fn()
			x.pb.Follow()
			continue
		case <-time.After(200 * time.Millisecond):
		}
		return
	}
}

func TestFailuresSkipThenStop(t *testing.T) {
	res := &instantResolver{err: stream.ErrUnplayable}
	x := newFixture(res)
	setRepeat(x.player, player.RepeatAll)
	x.player.Resume()
	x.pb.Follow()
	x.failAll()
	if n := len(res.Asked()); n != maxSkips {
		t.Errorf("tried %d songs, want %d", n, maxSkips)
	}
	last, _ := x.cat.Song(x.player.Current())
	want := notice.Notice{
		Kind: notice.KindFailure, Title: notice.Unplayable, Detail: notice.PlaybackStoppedAfter,
		Args: []string{last.Title}, N: maxSkips, Topic: notice.TopicPlayback,
	}
	if n, ok := x.pb.TakeNotice(); x.player.IsPlaying() || !ok || !reflect.DeepEqual(n, want) {
		t.Errorf("playing %v, notice %+v, want %+v", x.player.IsPlaying(), n, want)
	}
	if _, ok := x.pb.TakeNotice(); ok {
		t.Error("a notice told twice")
	}
	if len(x.f.Calls) != 0 {
		t.Errorf("engine calls %q for unplayable songs", x.f.Calls)
	}

	// A stream failing as it plays resolves anew once, then skips too,
	// and a song that plays clears the count.
	res.err = nil
	x.startPlaying(t)
	cur := x.player.Current()
	song, _ := x.cat.Song(cur)
	x.f.Fail(errors.New("decoder broke"))
	x.run(t)
	x.run(t)
	x.f.Fail(errors.New("decoder broke"))
	x.run(t)
	n, _ := x.pb.TakeNotice()
	isSkipNotice := n.Title == notice.PlayFailed && n.Detail == notice.Skipped && slices.Equal(n.Args, []string{song.Title})
	if x.player.Current() == cur || !isSkipNotice {
		t.Errorf("a failed stream left %q, notice %+v", x.player.Current(), n)
	}
	x.run(t)
	x.f.Emit(audio.StreamReady)
	x.run(t)
	if x.pb.failures != 0 {
		t.Errorf("%d failures after a song played", x.pb.failures)
	}
}

func TestFailuresStopWithinTheQueue(t *testing.T) {
	res := &instantResolver{err: stream.ErrUnplayable}
	x := newFixture(res)
	ids := x.cat.SongIDs()[:3]
	x.player.PlayAll(ids, 0)
	setRepeat(x.player, player.RepeatAll)
	x.player.Resume()
	x.pb.Follow()
	x.failAll()
	// A queue shorter than maxSkips stops once each song failed.
	if n := len(res.Asked()); n != len(ids) {
		t.Errorf("tried %d songs, want %d", n, len(ids))
	}
	if n, _ := x.pb.TakeNotice(); x.player.IsPlaying() || n.Detail != notice.PlaybackStoppedAfter || n.N != 3 {
		t.Errorf("playing %v, notice %+v", x.player.IsPlaying(), n)
	}
}

func TestEngineFails(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.pb.newEngine = func(func(audio.Event)) (audio.Engine, error) { return nil, errNoAudio }
	x.player.Resume()
	x.pb.Follow()
	x.run(t)
	if n, ok := x.pb.TakeNotice(); !ok || n.Title != notice.NoAudio || !slices.Equal(n.Args, []string{errNoAudio.Error()}) {
		t.Errorf("notice %+v", n)
	}
	// The player goes on as a mock.
	x.player.Next()
	if x.pb.Follow(); len(x.q) != 0 {
		t.Errorf("without an engine: %d posts", len(x.q))
	}
}

func TestSeekAndVolumeAreForwarded(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	x.player.Seek(42)
	x.player.SetVolume(0.3)
	x.pb.Follow()
	x.wantCalls(t, "volume 0.3", "seek 42")
	x.player.ToggleMute()
	x.pb.Follow()
	x.wantCalls(t, "volume 0")
	x.player.ToggleMute()
	x.pb.Follow()
	x.wantCalls(t, "volume 0.3")
	x.pb.audioEvent(audio.Event{Kind: audio.CommandSeek, At: 100})
	x.wantCalls(t, "seek 100")
}

// A system's seek is checked as the player's own: Now Playing may send
// any number.
func TestSystemSeekIsChecked(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	x.turn(42)
	x.pb.audioEvent(audio.Event{Kind: audio.CommandSeek, At: math.NaN()})
	if x.player.Position() != 42 {
		t.Errorf("NaN moved to %v, want 42", x.player.Position())
	}
	x.wantCalls(t)
	x.pb.audioEvent(audio.Event{Kind: audio.CommandSeek, At: -5})
	if x.player.Position() != 0 {
		t.Errorf("-5 moved to %v, want 0", x.player.Position())
	}
	x.wantCalls(t, "seek 0")
	x.player.Clear()
	x.pb.Follow()
	x.f.TakeCalls()
	x.pb.audioEvent(audio.Event{Kind: audio.CommandSeek, At: 30})
	if x.player.Position() != 0 {
		t.Errorf("an empty queue moved to %v, want 0", x.player.Position())
	}
	x.wantCalls(t)
}

// Paused or stalled, the position stands still, whatever the engine says.
func TestPositionStandsStill(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	if x.turn(10.5); x.player.Position() != 10.5 {
		t.Fatalf("playing at %v, want 10.5", x.player.Position())
	}
	x.player.TogglePlay()
	x.pb.Follow()
	x.wantCalls(t, "pause")
	if x.turn(30); x.player.Position() != 10.5 {
		t.Errorf("paused at %v, want 10.5", x.player.Position())
	}
	x.noPost(t, 1200*time.Millisecond)

	x.player.TogglePlay()
	x.pb.Follow()
	x.f.Emit(audio.StreamBuffering)
	x.run(t)
	if x.turn(40); x.player.Position() != 30 {
		t.Errorf("buffering at %v, want 30", x.player.Position())
	}
	x.f.Emit(audio.StreamPlaying)
	x.run(t)
	if x.turn(41); x.player.Position() != 41 {
		t.Errorf("playing on at %v, want 41", x.player.Position())
	}
	// A stall stops it where it got to since the last request.
	x.f.Pos = 60
	x.f.Emit(audio.StreamBuffering)
	x.run(t)
	if x.turn(70); x.player.Position() != 60 {
		t.Errorf("stalled at %v, want 60", x.player.Position())
	}
}

func TestExpiredStreamResolvesAnew(t *testing.T) {
	res := &instantResolver{expires: time.Now().Add(30 * time.Second)}
	x := newFixture(res)
	x.startPlaying(t)
	cur := x.player.Current()
	x.f.Pos = 50
	x.player.TogglePlay()
	x.pb.Follow()
	x.player.TogglePlay()
	x.pb.Follow()
	x.run(t)
	x.wantCalls(t, "pause", "load https://audio/"+cur+" at 50", "play")

	// A stream failing once expired resolves anew, once, then skips.
	x.f.Emit(audio.StreamReady)
	x.run(t)
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.run(t)
	if n, ok := x.pb.TakeNotice(); x.player.Current() != cur || ok {
		t.Errorf("an expired stream skipped to %q, notice %+v", x.player.Current(), n)
	}
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.run(t)
	if x.player.Current() == cur {
		t.Error("a stream failing again did not skip")
	}
	if n := len(res.Asked()); n != 4 {
		t.Errorf("resolved %d times, want 4", n)
	}
	res.mu.Lock()
	defer res.mu.Unlock()
	if !slices.Equal(res.forgot, []string{cur}) {
		t.Errorf("forgot %v, want the failed song once", res.forgot)
	}
}

func TestFailedStreamResolvesAnewOnce(t *testing.T) {
	// Fresh, but its session lost its token mid-song: googlevideo 403s.
	res := &instantResolver{expires: time.Now().Add(5 * time.Hour)}
	x := newFixture(res)
	x.startPlaying(t)
	cur := x.player.Current()
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.run(t)
	if x.player.Current() != cur {
		t.Fatalf("a failed stream skipped to %q before resolving anew", x.player.Current())
	}
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.run(t)
	if x.player.Current() == cur {
		t.Error("a stream failing again did not skip")
	}
}

// TestPrefetchesTheNextSong: near the end the next song resolves and the
// engine prepares it, so at the end it loads at once, as prepared.
func TestPrefetchesTheNextSong(t *testing.T) {
	res := &instantResolver{}
	x := newFixture(res)
	x.startPlaying(t)
	next := x.player.AppendUpNext(nil, 1)[0]
	x.turn(150)
	x.noPost(t, 50*time.Millisecond)
	x.turn(185)
	x.run(t)
	if got := res.Asked(); got[len(got)-1] != next {
		t.Fatalf("resolved %q, want %q prefetched", got, next)
	}
	x.wantCalls(t, "prepare https://audio/"+next)
	asked := len(res.Asked())
	x.turn(190)
	x.wantCalls(t)
	x.f.Emit(audio.StreamEnded)
	x.run(t)
	// Prefetched, the next song loads with no post.
	x.wantCalls(t, "pause", "load https://audio/"+next+" at 0", "play")
	if len(res.Asked()) != asked {
		t.Error("the prefetched song resolved again")
	}
}

// prepare plays the current song into its last seconds, where the engine
// prepares the song that follows, and returns that song.
func (x *fixture) prepare(t *testing.T) string {
	t.Helper()
	x.startPlaying(t)
	x.turn(185)
	x.run(t)
	next := x.player.AfterFinished()
	x.wantCalls(t, "prepare https://audio/"+next)
	return next
}

// A song that plays again at its end plays from the stream prepared for it,
// as the next song would, not sought back.
func TestPreparesTheSongRepeating(t *testing.T) {
	for _, tc := range []struct {
		name   string
		repeat player.Repeat
		songs  int
	}{
		{"RepeatOne", player.RepeatOne, 3},
		{"a queue of one repeating", player.RepeatAll, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newFixture(&instantResolver{})
			x.player.PlayAll(x.cat.SongIDs()[:tc.songs], 0)
			setRepeat(x.player, tc.repeat)
			cur := x.player.Current()
			if next := x.prepare(t); next != cur {
				t.Fatalf("prepared %q, want %q again", next, cur)
			}
			x.end(t)
			x.wantCalls(t, "load https://audio/"+cur+" at 0", "play")
			if x.player.Current() != cur || x.player.Position() != 0 || !x.player.IsPlaying() {
				t.Errorf("at %q, %v, playing %v", x.player.Current(), x.player.Position(), x.player.IsPlaying())
			}
		})
	}
}

// Skipped to, the prepared song plays as at the end; any other drops it.
func TestSkipToThePreparedSong(t *testing.T) {
	x := newFixture(&instantResolver{})
	next := x.prepare(t)
	x.player.Next()
	x.pb.Follow()
	x.wantCalls(t, "pause", "load https://audio/"+next+" at 0", "play")

	x.f.Dur = 200
	x.f.Emit(audio.StreamReady)
	x.run(t)
	x.turn(185)
	x.run(t)
	x.wantCalls(t, "prepare https://audio/"+x.player.AfterFinished())
	x.player.Play(x.cat.SongIDs()[0])
	x.pb.Follow()
	x.wantCalls(t, "pause", "drop prepared")
}

// A Load of another song drops the prepared one in the engine, though it
// may still follow: it is prepared again in that song's last seconds.
func TestPreparesAgainAfterAnotherLoad(t *testing.T) {
	for _, tc := range []struct {
		name string
		load func(x *fixture)
	}{
		{"a song played from outside the queue", func(x *fixture) {
			x.player.Play("another")
			x.pb.Follow()
			x.run(t)
		}},
		{"a retry", func(x *fixture) {
			x.f.Fail(errors.New("403"))
			x.run(t)
			x.run(t)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := &instantResolver{}
			x := newFixture(res)
			next := x.prepare(t)
			tc.load(x)
			if got := x.f.TakeCalls(); !slices.Contains(got, "drop prepared") || x.player.AfterFinished() != next {
				t.Fatalf("engine calls %q, %q follows; want %q, dropped", got, x.player.AfterFinished(), next)
			}
			asked := len(res.Asked())
			x.f.Dur = 200
			x.f.Emit(audio.StreamReady)
			x.run(t)
			x.turn(185)
			x.wantCalls(t, "prepare https://audio/"+next)
			if len(res.Asked()) != asked {
				t.Error("resolved the song prefetched again")
			}
		})
	}
}

// TestDropsWhatNoLongerFollows: whatever changes the song that follows
// drops the one prepared; what leaves it as it is keeps it.
func TestDropsWhatNoLongerFollows(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(x *fixture, next string)
		drops  bool
	}{
		{"another song queued next", func(x *fixture, _ string) { x.player.Enqueue([]string{x.lastSong()}, true) }, true},
		{"a song queued last", func(x *fixture, _ string) { x.player.Enqueue([]string{"another"}, false) }, false},
		{"the prepared song removed", func(x *fixture, next string) { x.player.RemoveSong(next) }, true},
		{"the prepared song moved", func(x *fixture, next string) { x.player.MoveSong(next, "") }, true},
		{"up next cleared", func(x *fixture, _ string) { x.player.ClearUpNext() }, true},
		{"shuffled", func(x *fixture, next string) {
			// Shuffled anew while the same song would follow.
			x.player.ToggleShuffle()
			for x.player.AfterFinished() == next {
				x.player.ToggleShuffle()
				x.player.ToggleShuffle()
			}
		}, true},
		{"repeating one", func(x *fixture, _ string) { setRepeat(x.player, player.RepeatOne) }, true},
		{"repeating all", func(x *fixture, _ string) { setRepeat(x.player, player.RepeatAll) }, false},
		{"another account's queue", func(x *fixture, _ string) { x.player.Clear() }, true},
		{"paused", func(x *fixture, _ string) { x.player.Pause() }, false},
		{"sought in the last seconds", func(x *fixture, _ string) { x.player.Seek(190) }, false},
		{"sought back", func(x *fixture, _ string) { x.player.Seek(100) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newFixture(&instantResolver{})
			next := x.prepare(t)
			tc.change(x, next)
			x.pb.Follow()
			if got := x.f.TakeCalls(); slices.Contains(got, "drop prepared") != tc.drops {
				t.Errorf("engine calls %q, want the prepared song dropped: %v", got, tc.drops)
			}
			if wasReleased := x.releases == 1; wasReleased != tc.drops {
				t.Errorf("Released ran %d times", x.releases)
			}
		})
	}
}

// Dropped, the song that follows is prepared again in the last seconds.
func TestPreparesAgain(t *testing.T) {
	x := newFixture(&instantResolver{})
	next := x.prepare(t)
	x.player.Seek(100)
	x.pb.Follow()
	x.wantCalls(t, "seek 100", "drop prepared")
	x.turn(150)
	x.noPost(t, 50*time.Millisecond)
	x.turn(185)
	x.run(t)
	x.wantCalls(t, "prepare https://audio/"+next)

	// The queue changed: the new song that follows is prepared at once.
	last := x.lastSong()
	x.player.Enqueue([]string{last}, true)
	x.pb.Follow()
	x.wantCalls(t, "drop prepared")
	x.turn(186)
	x.run(t)
	x.wantCalls(t, "prepare https://audio/"+last)
}

// lastSong is the queue's last song, which follows none but the last but one.
func (x *fixture) lastSong() string {
	ids := x.cat.SongIDs()
	return ids[len(ids)-1]
}

// A stream paused long enough to be released takes the prepared one with
// it; playing on near the end prepares it again, resolved already.
func TestReleaseDropsThePrepared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		res := &instantResolver{}
		x := newFixture(res)
		next := x.prepare(t)
		x.player.Pause()
		x.pb.Follow()
		x.released(t)
		x.wantCalls(t, "pause", "release")
		x.player.Resume()
		x.pb.Follow()
		asked := len(res.Asked())
		x.f.Dur = 200
		x.f.Emit(audio.StreamReady)
		x.posted(t)
		x.wantCalls(t, "load https://audio/"+x.player.Current()+" at 185", "play", "prepare https://audio/"+next)
		if len(res.Asked()) != asked {
			t.Error("resolved the song prepared again")
		}
	})
}

// A prepared stream that expires is dropped as the song ends, and the next
// song resolved anew.
func TestPreparedStreamExpires(t *testing.T) {
	res := &instantResolver{}
	x := newFixture(res)
	next := x.prepare(t)
	x.pb.prefetch.next.stream.Expires = time.Now().Add(expirySlack / 2)
	res.expires = time.Now().Add(time.Hour)
	x.end(t)
	x.run(t)
	x.wantCalls(t, "pause", "drop prepared", "load https://audio/"+next+" at 0", "play")
	if got := res.Asked(); got[len(got)-1] != next || countOf(got, next) != 2 {
		t.Errorf("resolved %q, want %q anew", got, next)
	}
}

// A song prepared to play again that fails is resolved anew, not from the
// stream prepared for it.
func TestRetryDropsThePrepared(t *testing.T) {
	res := &instantResolver{}
	x := newFixture(res)
	setRepeat(x.player, player.RepeatOne)
	cur := x.prepare(t)
	x.f.Pos = 186
	x.f.Fail(errors.New("403"))
	x.run(t)
	x.wantCalls(t, "drop prepared")
	x.run(t)
	x.wantCalls(t, "load https://audio/"+cur+" at 186", "play")
}

// Paused when the prefetch comes back, the song that follows is prepared
// only once it plays.
func TestPreparesOnlyWhilePlaying(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	next := x.player.AfterFinished()
	x.turn(185)
	x.player.Pause()
	x.pb.Follow()
	x.run(t)
	x.wantCalls(t, "pause")
	x.player.Resume()
	x.pb.Follow()
	x.wantCalls(t, "play", "prepare https://audio/"+next)
}

func TestStopDropsThePrepared(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.prepare(t)
	x.pb.Stop()
	x.wantCalls(t, "close")
	x.player.Next()
	if x.pb.Follow(); len(x.q) != 0 || len(x.f.Calls) != 0 {
		t.Errorf("stopped: %d posts, calls %q", len(x.q), x.f.Calls)
	}
}

func TestExpiringPrefetchResolvesAnew(t *testing.T) {
	res := &instantResolver{expires: time.Now().Add(30 * time.Second)}
	x := newFixture(res)
	x.startPlaying(t)
	next := x.player.AppendUpNext(nil, 1)[0]
	x.turn(185)
	x.run(t)
	if !x.pb.prefetch.next.isResolved {
		t.Fatal("the prefetched stream was not kept")
	}
	asked := len(res.Asked())
	x.f.Emit(audio.StreamEnded)
	x.run(t)
	x.run(t)
	if got := res.Asked(); len(got) != asked+1 || got[asked] != next {
		t.Errorf("resolved %q, want %q anew", got, next)
	}
}

func TestSystemCommands(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	first := x.player.Current()
	x.f.Command(audio.CommandToggle, 0)
	x.run(t)
	if x.player.IsPlaying() {
		t.Error("toggle did not pause")
	}
	x.f.Command(audio.CommandPlay, 0)
	x.run(t)
	if !x.player.IsPlaying() {
		t.Error("play did not play")
	}
	x.wantCalls(t, "pause", "play")
	// Prev 30 s into the song restarts it, reading where the engine is.
	x.f.Pos = 30
	x.pb.audioEvent(audio.Event{Kind: audio.CommandPrev})
	if x.player.Current() != first || x.player.Position() != 0 {
		t.Errorf("prev 30 s in went to %q at %v", x.player.Current(), x.player.Position())
	}
	x.pb.audioEvent(audio.Event{Kind: audio.CommandNext})
	x.run(t)
	if x.player.Current() == first {
		t.Error("next stayed")
	}
}

// A command after a request changed the song, in the same batch, acts on
// the new song, as a request does, not at where the old one was.
func TestCommandAfterSongChange(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	x.f.Pos = 50
	x.player.Next()
	x.pb.audioEvent(audio.Event{Kind: audio.CommandPause})
	if x.player.IsPlaying() || x.player.Position() != 0 {
		t.Errorf("paused %v at %v, want the next song paused at 0", !x.player.IsPlaying(), x.player.Position())
	}
}

func TestNoPlaybackWithoutResolver(t *testing.T) {
	x := newFixture(nil)
	x.pb.newEngine = func(func(audio.Event)) (audio.Engine, error) {
		t.Error("made an engine with no resolver")
		return nil, errNoAudio
	}
	x.player.Resume()
	if x.pb.Follow(); len(x.q) != 0 || x.pb.state != unloaded {
		t.Errorf("no resolver: %d posts, state %v", len(x.q), x.pb.state)
	}
}

func TestStop(t *testing.T) {
	x := newFixture(&instantResolver{})
	x.startPlaying(t)
	x.pb.Stop()
	x.wantCalls(t, "close")
	x.player.Next()
	if x.pb.Follow(); len(x.q) != 0 {
		t.Errorf("stopped: %d posts", len(x.q))
	}
}

// The prefetch comes on a timer: playing, nothing else wakes the loop.
func TestPrefetchesOnItsTimer(t *testing.T) {
	res := &instantResolver{}
	x := newFixture(res)
	x.startPlaying(t)
	next := x.player.AppendUpNext(nil, 1)[0]
	// 100 ms before the prefetch is due.
	x.turn(200 - prefetchLead - 0.1)
	x.f.Pos = 200 - prefetchLead + 1
	if len(x.q) != 0 {
		t.Fatalf("%d posts before the timer's", len(x.q))
	}
	select {
	case fn := <-x.q:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("the prefetch timer never woke")
	}
	x.run(t) // the resolve
	if got := res.Asked(); got[len(got)-1] != next {
		t.Fatalf("resolved %q, want %q prefetched", got, next)
	}
	if !x.pb.prefetch.next.isResolved {
		t.Error("the prefetched stream was not kept")
	}
}

var errNoAudio = errors.New("no audio here")

func TestWaiting(t *testing.T) {
	x := newFixture(&instantResolver{})
	if x.pb.IsWaiting() {
		t.Error("waiting while paused")
	}
	x.player.Resume()
	x.pb.Follow()
	if !x.pb.IsWaiting() {
		t.Error("not waiting while resolving")
	}
	x.run(t)
	if !x.pb.IsWaiting() {
		t.Error("not waiting while loading")
	}
	x.f.Dur = 200
	x.f.Emit(audio.StreamReady)
	x.run(t)
	if x.pb.IsWaiting() {
		t.Error("waiting once ready")
	}
	x.f.Emit(audio.StreamBuffering)
	x.run(t)
	if !x.pb.IsWaiting() {
		t.Error("not waiting while stalled")
	}
	x.f.Emit(audio.StreamPlaying)
	x.run(t)
	if x.pb.IsWaiting() {
		t.Error("waiting after the stall")
	}

	silent := newFixture(nil)
	silent.player.Resume()
	if !silent.pb.IsWaiting() {
		t.Error("playing without a Resolver moves on")
	}
}

// released advances the bubble's clock to the release and runs its post.
func (x *fixture) released(t *testing.T) {
	t.Helper()
	synctest.Sleep(releaseAfter)
	x.posted(t)
}

// posted runs the post made once the bubble's goroutines are blocked.
func (x *fixture) posted(t *testing.T) {
	t.Helper()
	synctest.Wait()
	select {
	case fn := <-x.q:
		fn()
	default:
		t.Fatal("nothing posted")
	}
}

// none fails if anything was posted once the bubble's goroutines are
// blocked.
func (x *fixture) none(t *testing.T) {
	t.Helper()
	synctest.Wait()
	select {
	case <-x.q:
		t.Fatal("posted, want nothing")
	default:
	}
}

func TestReleasesAPausedStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		res := &instantResolver{}
		x := newFixture(res)
		song := x.player.Current()
		x.startPlaying(t)
		x.turn(50)
		x.player.Pause()
		x.pb.Follow()
		x.released(t)
		x.pb.Follow()
		x.wantCalls(t, "pause", "release")
		if x.releases != 1 {
			t.Errorf("Released ran %d times, want once", x.releases)
		}
		if x.pb.IsWaiting() || x.player.Position() != 50 {
			t.Errorf("released: waiting %v, at %v", x.pb.IsWaiting(), x.player.Position())
		}
		// Seeks move Now Playing.
		x.player.Seek(60)
		x.pb.Follow()
		x.wantCalls(t, "seek 60")

		// Play loads the same stream again, where the song was.
		x.player.Resume()
		x.pb.Follow()
		x.wantCalls(t, "load https://audio/"+song+" at 60", "play")
		if got := res.Asked(); len(got) != 1 {
			t.Errorf("resolved %q, want the released stream", got)
		}
		if !x.pb.IsWaiting() {
			t.Error("not waiting while it loads again")
		}
		x.f.Emit(audio.StreamReady)
		x.posted(t)
		if x.pb.IsWaiting() {
			t.Error("waiting once ready")
		}
		x.none(t)
	})
}

func TestReleaseWaitsForThePause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newFixture(&instantResolver{})
		x.startPlaying(t)
		synctest.Sleep(releaseAfter + time.Second)
		x.none(t)
		// Played again a second before it is due.
		x.player.Pause()
		x.pb.Follow()
		synctest.Sleep(releaseAfter - time.Second)
		x.player.Resume()
		x.pb.Follow()
		synctest.Sleep(2 * time.Second)
		x.none(t)
		x.wantCalls(t, "pause", "play")
		if x.releases != 0 {
			t.Errorf("Released ran %d times, want never", x.releases)
		}
	})
}

func TestStoppedPausedNeverReleases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newFixture(&instantResolver{})
		x.startPlaying(t)
		x.player.Pause()
		x.pb.Follow()
		x.pb.Stop()
		synctest.Sleep(2 * releaseAfter)
		x.none(t)
		x.wantCalls(t, "pause", "close")
		if x.releases != 0 {
			t.Errorf("Released ran %d times, want never", x.releases)
		}
	})
}

func TestReleasedStreamThatExpiresResolvesAnew(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		res := &instantResolver{expires: time.Now().Add(expirySlack / 2)}
		x := newFixture(res)
		song := x.player.Current()
		x.startPlaying(t)
		x.player.Pause()
		x.pb.Follow()
		x.released(t)
		x.player.Resume()
		x.pb.Follow()
		x.posted(t) // the resolve
		x.wantCalls(t, "pause", "release", "load https://audio/"+song+" at 0", "play")
		if got := res.Asked(); len(got) != 2 {
			t.Errorf("resolved %q, want the song again", got)
		}
	})
}
