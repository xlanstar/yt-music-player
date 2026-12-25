package audio

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/rs/zerolog/log"
)

const (
	// stallMargin: a playing stream with less decoded ahead, its source waiting
	// stallGrace for the network, buffers until resumeAhead is, checked every
	// stallPoll. The grace keeps seeks from stalling; resumeAhead, well above
	// the margin, keeps a stall from ending with every piece of a response.
	stallMargin = 100 * time.Millisecond
	stallGrace  = 200 * time.Millisecond
	resumeAhead = 500 * time.Millisecond
	stallPoll   = 100 * time.Millisecond
)

// output plays a decoder: MyGo's audio.Player, or a fake in tests.
type output interface {
	Play()
	Pause()
	Playing() bool
	Seek(t time.Duration)
	Position() time.Duration
	Duration() time.Duration
	setVolume(v float64)
	// onEnd calls fn on a goroutine of its own each time the output plays
	// to its end.
	onEnd(fn func())
	Close()
}

type mygoOutput struct{ *mygoaudio.Player }

func (o mygoOutput) setVolume(v float64) { o.SetVolume(v) }

func (o mygoOutput) onEnd(fn func()) { o.OnEnd(fn) }

func newMyGoOutput(d mygoaudio.Decoder) output { return mygoOutput{mygoaudio.NewPlayer(d)} }

// engine plays streams through an httpSource, a trackedDecoder and MyGo's
// audio output. Its methods come from one thread (ytmd's loop); its
// goroutines and timers send events holding mu, which keeps them in order (a
// stall's StreamBuffering before its StreamPlaying), never from a method.
type engine struct {
	events    func(Event)
	client    *http.Client
	newOutput func(mygoaudio.Decoder) output
	controls  controls

	// mu guards cur through isClosed, including the loads' mutable fields.
	mu  sync.Mutex
	cur *load
	// prepared is the load Prepare opened, nil without one.
	prepared *load
	// loads counts Loads; opened counts the loads opened, Prepare's too.
	loads, opened uint64
	volume        float64
	info          Info
	// released preserves position and duration while isReleased, until the next Load.
	released   place
	isReleased bool
	isClosed   bool
}

// place is where a stream is, in seconds, and how long it is.
type place struct{ at, seconds float64 }

// load is one Load's or Prepare's stream.
type load struct {
	// n numbers its Load for events, 0 while prepared; id names it to the
	// callbacks of what it opens.
	n, id  uint64
	media  Media
	gain   float64         // scales the volume: loudnessGain(media.LoudnessDB)
	src    *httpSource     // set once opening starts
	stream *trackedDecoder // set with out
	out    output          // nil until ready
	// startAt is where it plays from once ready.
	startAt float64

	wantsPlay, isReady, isStalled, isDone bool
	stallTimer                            *time.Timer
}

// New returns the engine, fetching through client (nil: http.DefaultClient),
// which needs no Timeout. events is called from other goroutines and must
// not call the engine: post them to the caller's loop.
func New(events func(Event), client *http.Client) (Engine, error) {
	if client == nil {
		client = http.DefaultClient
	}
	// Mixing 250 ms ahead plays on through the moments the system keeps
	// ytmd waiting; plays, pauses and seeks are heard that much later.
	mygoaudio.SetLatency(mygoaudio.LatencyPlayback)
	e := newEngine(events, client, newMyGoOutput)
	e.controls = newControls(e.command)
	return e, nil
}

func newEngine(events func(Event), client *http.Client, newOutput func(mygoaudio.Decoder) output) *engine {
	return &engine{events: events, client: client, newOutput: newOutput, controls: noControls{}, volume: 1}
}

func (e *engine) Load(media Media, at float64) {
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return
	}
	e.dropLocked()
	e.isReleased = false
	e.loads++
	l := e.prepared
	e.prepared = nil
	isPrepared := l != nil && l.media.URL == media.URL
	if !isPrepared {
		dropLoad(l)
		l = e.newLoadLocked(media)
	}
	l.n, e.cur = e.loads, l
	isReady := l.isReady
	switch {
	case !isReady:
		l.startAt = max(at, 0)
	case at > 0:
		l.out.Seek(seconds(at))
	}
	e.mu.Unlock()
	e.controls.claim()
	e.publish()
	switch {
	case !isPrepared:
		go e.open(l)
	case isReady:
		go e.announce(l)
	}
}

// Prepare opens media as Load does, but for later: the output stays
// paused and quiet until a Load of its URL takes it.
func (e *engine) Prepare(media Media) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.isClosed || (e.prepared != nil && e.prepared.media.URL == media.URL) {
		return
	}
	e.dropPreparedLocked()
	if media.URL == "" {
		return
	}
	l := e.newLoadLocked(media)
	e.prepared = l
	go e.open(l)
}

// newLoadLocked returns a load of media, not yet opened; the caller holds
// mu.
func (e *engine) newLoadLocked(media Media) *load {
	e.opened++
	return &load{id: e.opened, media: media, gain: loudnessGain(media.LoudnessDB)}
}

// announce tells that a prepared load, ready before its Load, is.
func (e *engine) announce(l *load) {
	e.mu.Lock()
	if !l.isDone {
		e.emitLocked(l, Event{Kind: StreamReady})
	}
	e.mu.Unlock()
	e.publish()
}

// isWantedLocked reports whether l is current or prepared; the caller holds
// mu.
func (e *engine) isWantedLocked(l *load) bool { return e.cur == l || e.prepared == l }

// open fetches the stream's header, whose first bytes tell its format, and
// makes its output.
func (e *engine) open(l *load) {
	u, err := url.Parse(l.media.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		e.fail(l.id, errors.New("audio: bad stream URL"))
		return
	}
	// What the decoder reaches names l by id: MyGo never frees a player
	// its decoder reaches, and l holds the player.
	id := l.id
	src := newHTTPSource(e.client, l.media.URL, l.media.Header, func(waiting bool) { e.sourceWaits(id, waiting) })
	e.mu.Lock()
	if !e.isWantedLocked(l) {
		e.mu.Unlock()
		_ = src.Close()
		return
	}
	l.src = src
	e.mu.Unlock()

	d, _, err := mygoaudio.NewDecoder(src)
	if err != nil {
		_ = src.Close()
		e.fail(id, err)
		return
	}
	stream := newTrackedDecoder(d, src, func(err error) { e.fail(id, err) })
	out := e.newOutput(stream)
	out.onEnd(func() { e.ended(id) })
	e.mu.Lock()
	if !e.isWantedLocked(l) {
		e.mu.Unlock()
		out.Close()
		_ = stream.Close()
		return
	}
	l.stream, l.out, l.isReady = stream, out, true
	out.setVolume(e.volume * l.gain)
	if l.startAt > 0 {
		out.Seek(seconds(l.startAt))
	}
	if l.wantsPlay {
		e.startLocked(l)
	}
	e.emitLocked(l, Event{Kind: StreamReady})
	e.mu.Unlock()
	e.publish()
}

// loudnessGain scales the volume for a song's loudness, turning it down only
// (docs/architecture.md#music).
func loudnessGain(db float64) float64 {
	if !(db > 0) {
		return 1
	}
	return math.Pow(10, -db/20)
}

// seconds saturates: converting a float out of int64's range gives what
// the architecture gives (arm64 saturates, amd64 goes negative).
func seconds(sec float64) time.Duration {
	ns := sec * float64(time.Second)
	switch {
	case math.IsNaN(ns):
		return 0
	case ns >= math.MaxInt64:
		return math.MaxInt64
	case ns <= math.MinInt64:
		return math.MinInt64
	}
	return time.Duration(ns)
}

// dropLocked stops the current stream; the caller holds mu.
func (e *engine) dropLocked() {
	dropLoad(e.cur)
	e.cur = nil
}

// dropPreparedLocked stops the prepared stream; the caller holds mu.
func (e *engine) dropPreparedLocked() {
	dropLoad(e.prepared)
	e.prepared = nil
}

// dropLoad stops l, if any; the caller holds the engine's mu.
func dropLoad(l *load) {
	if l == nil {
		return
	}
	l.isDone = true
	stopTimer(l.stallTimer)
	if l.out != nil {
		l.out.Close()
	}
	// The output closes the stream only once its decoding goroutine sees
	// it closed, which a read waiting on the network delays: close the
	// source now.
	if l.src != nil {
		_ = l.src.Close()
	}
}

func stopTimer(t *time.Timer) {
	if t != nil {
		t.Stop()
	}
}

func (e *engine) Play() {
	e.mu.Lock()
	if l := e.cur; l != nil && !l.wantsPlay {
		l.wantsPlay = true
		if l.isReady {
			e.startLocked(l)
		}
	}
	e.mu.Unlock()
	e.publish()
}

// startLocked plays a ready stream; the caller holds mu.
func (e *engine) startLocked(l *load) {
	l.out.Play()
	switch {
	case l.isStalled:
		e.armStallLocked(l, 0)
	case l.src.isWaiting():
		e.watchStallLocked(l)
	}
}

func (e *engine) Pause() {
	e.mu.Lock()
	if l := e.cur; l != nil {
		l.wantsPlay = false
		if l.out != nil {
			l.out.Pause()
		}
		stopTimer(l.stallTimer)
	}
	e.mu.Unlock()
	e.publish()
}

func (e *engine) Seek(sec float64) {
	sec = max(sec, 0)
	e.mu.Lock()
	if e.isReleased {
		e.released.at = sec
	}
	if l := e.cur; l != nil {
		if !l.isReady {
			l.startAt = sec
		} else {
			l.out.Seek(seconds(sec))
		}
	}
	e.mu.Unlock()
	e.publish()
}

func (e *engine) SetVolume(v float64) {
	e.mu.Lock()
	e.volume = min(max(v, 0), 1)
	for _, l := range [...]*load{e.cur, e.prepared} {
		if l != nil && l.out != nil {
			l.out.setVolume(e.volume * l.gain)
		}
	}
	e.mu.Unlock()
}

func (e *engine) Release() {
	e.mu.Lock()
	l := e.cur
	if l == nil || l.wantsPlay {
		e.mu.Unlock()
		return
	}
	e.released, e.isReleased = place{at: e.positionLocked(), seconds: e.durationLocked()}, true
	e.dropLocked()
	e.dropPreparedLocked()
	e.mu.Unlock()
	e.publish()
}

func (e *engine) SetInfo(info Info) {
	e.mu.Lock()
	e.info = info
	e.mu.Unlock()
	e.publish()
}

func (e *engine) Position() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.positionLocked()
}

func (e *engine) positionLocked() float64 {
	switch l := e.cur; {
	case e.isReleased:
		return e.released.at
	case l == nil:
		return 0
	case !l.isReady:
		return l.startAt
	default:
		return l.out.Position().Seconds()
	}
}

func (e *engine) Duration() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.durationLocked()
}

// durationLocked is the file's length, else the resolver's; 0 until
// ready.
func (e *engine) durationLocked() float64 {
	if e.isReleased {
		return e.released.seconds
	}
	l := e.cur
	if l == nil || !l.isReady {
		return 0
	}
	if d := l.out.Duration(); d > 0 {
		return d.Seconds()
	}
	return l.media.Seconds
}

func (e *engine) Close() {
	e.mu.Lock()
	if e.isClosed {
		e.mu.Unlock()
		return
	}
	e.isClosed = true
	e.dropLocked()
	e.dropPreparedLocked()
	e.isReleased = false
	e.mu.Unlock()
	e.publish()
	e.controls.close()
}

// ended hears from the output of the load with id, on a goroutine of
// MyGo's, that it mixed its end, which is heard up to the output's latency
// later. The end pauses, as the system players do.
func (e *engine) ended(id uint64) {
	e.mu.Lock()
	l := e.liveLocked(id)
	if l == nil || !l.wantsPlay || l.out.Playing() {
		// Paused, or played again since.
		e.mu.Unlock()
		return
	}
	l.wantsPlay = false
	stopTimer(l.stallTimer)
	e.emitLocked(l, Event{Kind: StreamEnded})
	e.mu.Unlock()
	e.publish()
}

// sourceWaits hears from the source of the load with id, on the decoding
// goroutine, as it starts waiting for the network; the stall timer looks at
// the rest.
func (e *engine) sourceWaits(id uint64, waiting bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if l := e.liveLocked(id); waiting && l != nil && l.isReady && l.wantsPlay && !l.isStalled {
		e.watchStallLocked(l)
	}
}

// watchStallLocked has the stall timer look again once the output may
// have played what was decoded before the source began waiting; the
// caller holds mu.
func (e *engine) watchStallLocked(l *load) {
	e.armStallLocked(l, max(e.aheadLocked(l)-stallMargin, stallGrace))
}

func (e *engine) armStallLocked(l *load, wait time.Duration) {
	if l.stallTimer == nil {
		l.stallTimer = time.AfterFunc(wait, func() { e.checkStall(l) })
		return
	}
	l.stallTimer.Reset(wait)
}

// aheadLocked is how much was decoded past what is heard.
func (e *engine) aheadLocked(l *load) time.Duration {
	return l.stream.decodedTo() - l.out.Position()
}

// checkStall runs on the stall timer: it reports a stall that began, or
// one that ended.
func (e *engine) checkStall(l *load) {
	e.mu.Lock()
	if l.isDone || !l.wantsPlay {
		e.mu.Unlock()
		return
	}
	ahead := e.aheadLocked(l)
	switch {
	case l.isStalled && (ahead >= resumeAhead || l.stream.atEnd.Load()):
		l.isStalled = false
		e.emitLocked(l, Event{Kind: StreamPlaying})
	case l.isStalled:
		e.armStallLocked(l, stallPoll)
		e.mu.Unlock()
		return
	case !l.src.isWaiting():
		e.mu.Unlock()
		return
	case ahead > stallMargin:
		// The output was slower than the clock.
		e.watchStallLocked(l)
		e.mu.Unlock()
		return
	default:
		l.isStalled = true
		e.armStallLocked(l, stallPoll)
		e.emitLocked(l, Event{Kind: StreamBuffering})
	}
	e.mu.Unlock()
	e.publish()
}

// fail reports that the stream of the load with id cannot go on, once; a
// prepared one is dropped, for its Load to open anew.
func (e *engine) fail(id uint64, err error) {
	e.mu.Lock()
	l := e.liveLocked(id)
	if l == nil {
		if p := e.prepared; p != nil && p.id == id {
			log.Debug().Err(err).Msg("prepared stream failed")
			e.dropPreparedLocked()
		}
		e.mu.Unlock()
		return
	}
	l.isDone, l.wantsPlay = true, false
	if l.out != nil {
		// The output would play what it decoded before the failure, on
		// through the next song's resolving.
		l.out.Pause()
	}
	stopTimer(l.stallTimer)
	e.emitLocked(l, Event{Kind: StreamFailed, Err: err})
	e.mu.Unlock()
	e.publish()
}

// liveLocked returns the load with id if it is current and not done, else
// nil; the caller holds mu.
func (e *engine) liveLocked(id uint64) *load {
	if l := e.cur; l != nil && l.id == id && !l.isDone {
		return l
	}
	return nil
}

// emitLocked sends ev about l, unless the engine moved on; the caller
// holds mu.
func (e *engine) emitLocked(l *load, ev Event) {
	if e.cur == l && !e.isClosed {
		ev.Load = l.n
		e.events(ev)
	}
}

// command passes on a system command.
func (e *engine) command(ev Event) {
	e.mu.Lock()
	isClosed := e.isClosed
	e.mu.Unlock()
	if !isClosed {
		e.events(ev)
	}
}

// publish tells the system's media controls what plays.
func (e *engine) publish() {
	e.mu.Lock()
	np := nowPlaying{Info: e.info, state: stateStopped}
	if l := e.cur; (l != nil || e.isReleased) && !e.isClosed {
		np.duration = e.durationLocked()
		if np.duration == 0 {
			np.duration = e.info.Seconds
		}
		np.elapsed = e.positionLocked()
		np.state = statePaused
		if l != nil && l.wantsPlay {
			np.state = statePlaying
			np.isAdvancing = l.isReady && !l.isStalled
		}
	}
	e.mu.Unlock()
	e.controls.publish(np)
}
