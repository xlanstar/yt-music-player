package audio

import (
	"io"
	"sync"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/rs/zerolog/log"
)

const (
	// pieceFrames is how much a track decodes at a time, unlocked.
	pieceFrames = 2048
	// endLead is how long before a track is heard to its end onEnd is told:
	// the next, played by then, follows without a gap. The device takes
	// samples up to 340 ms before they are heard.
	endLead = 450 * time.Millisecond
	// startWith is what the queue holds before it starts: starting, the
	// device takes up to 340 ms at once.
	startWith = queueBuffers * bufferTime
	// fadeTime ramps what starts or stops amid a song, which would click.
	fadeTime = 10 * time.Millisecond
	// fadeWait is until a fade out is heard, so that the queue may close.
	fadeWait = 400 * time.Millisecond
	// A queue whose clock stands still stuckAfter is opened anew; one that
	// failed to open, retryOpen later.
	stuckAfter = 3 * time.Second
	retryOpen  = 2 * time.Second
	// asleep is a wait for wake alone.
	asleep = time.Hour
)

// format is how a decoder's samples are laid out.
type format struct{ rate, channels int }

// frames is how many frames last d.
func (f format) frames(d time.Duration) int64 { return int64(f.rate) * int64(d) / int64(time.Second) }

// queue plays samples in the order pushed; its clock counts frames as they
// are heard. The speaker calls start and close unlocked, as they take up
// to 130 ms, and nothing else meanwhile.
type queue interface {
	// buffer is the one to fill next, nil while the queue holds them all.
	buffer() []float32
	// isEmpty reports whether the device took all that was pushed, up to
	// 340 ms before it is heard.
	isEmpty() bool
	// push queues that buffer's first samples and returns the clock's
	// frame they start at, which holds for the first after a flush.
	push(samples int) (int64, error)
	start() error
	// flush drops what is queued, the clock going on.
	flush()
	// now is the clock, false while nothing was heard yet.
	now() (int64, bool)
	setVolume(v float64, ramp time.Duration)
	close()
}

// speaker plays an engine's tracks, one at a time, through one queue, so
// that a track played as another ends follows it to the sample. The queue
// is open only while something plays: run, its goroutine, opens, starts and
// closes it, each track's own fills it.
type speaker struct {
	open func(format) (queue, error)
	// wake has run look again.
	wake chan struct{}

	mu sync.Mutex
	// cond wakes the tracks' goroutines.
	cond      sync.Cond
	isRunning bool
	// cur plays, or last did.
	cur    *track
	volume float64

	q       queue // nil while closed, and while run opens or closes it
	qFormat format
	// isStarted: the queue's clock runs. isFlushing: flushed once start
	// returns.
	isStarted, isFlushing, isStarting bool
	// end is the clock's frame after the last pushed, -1 where the next
	// push tells it; filled, the samples in the buffer not yet pushed.
	end    int64
	filled int
	// fadedAt is when a pause is heard, zero without one.
	fadedAt time.Time
	// heard is the clock when it last moved, at movedAt.
	heard   int64
	movedAt time.Time
}

func newSpeaker(open func(format) (queue, error)) *speaker {
	s := &speaker{open: open, wake: make(chan struct{}, 1), volume: 1, end: -1}
	s.cond.L = &s.mu
	return s
}

// newOutputs returns what makes an engine's outputs, which share a speaker.
func newOutputs() func(mygoaudio.Decoder) output {
	return newSpeaker(openSystemQueue).newTrack
}

// track is one decoder's output. Its fields from gain on are under the
// speaker's mu.
type track struct {
	s      *speaker
	d      mygoaudio.Decoder
	format format
	length int64 // frames, or -1

	gain  float64
	ended func()

	isPlaying, isClosed, isEnded bool
	// atEOF: the decoder gave its last, all of it pushed.
	atEOF bool
	// from is the track's frame at the clock's base, where the first of
	// pushed frames plays; nothing pushed, it is where the track stands.
	from, base, pushed int64
	// seekTo is where the decoder goes next, -1 for on. seeks counts them,
	// to drop what was decoded meanwhile.
	seekTo int64
	seeks  int
	// isStale: what the decoder gave past from was dropped.
	isStale bool
	// fadeIn is the frames left to ramp up.
	fadeIn int
}

func (s *speaker) newTrack(d mygoaudio.Decoder) output {
	t := &track{s: s, d: d, format: format{d.SampleRate(), d.Channels()}, length: d.Len(), gain: 1, seekTo: -1}
	go t.decode()
	return t
}

func (t *track) Play() {
	s := t.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.isClosed || t.isPlaying {
		return
	}
	if t.isEnded {
		t.isEnded, t.isStale = false, true
		t.from, t.pushed = 0, 0
	}
	if s.cur != t && s.cur != nil && s.cur.isPlaying {
		s.cur.pauseLocked()
	}
	if !s.fadedAt.IsZero() {
		// What fades out was not played to its end: drop it.
		s.fadedAt = time.Time{}
		s.dropLocked(0)
		s.setVolumeLocked()
	}
	s.cur, t.isPlaying = t, true
	if t.isStale {
		t.seekLocked(t.from)
	}
	if !s.isRunning {
		s.isRunning = true
		go s.run()
	}
	s.changedLocked()
}

func (t *track) Pause() {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.pauseLocked()
}

// pauseLocked leaves the track where it is heard, what was decoded past it
// to be decoded again: the queue closes meanwhile.
func (t *track) pauseLocked() {
	if !t.isPlaying {
		return
	}
	s := t.s
	t.from, t.pushed = t.heardLocked(), 0
	t.isPlaying, t.isStale = false, true
	t.seeks++
	if s.isStarted {
		s.q.setVolume(0, fadeTime)
		s.fadedAt = time.Now().Add(fadeWait)
	} else {
		s.dropLocked(0)
	}
	s.changedLocked()
}

func (t *track) Playing() bool {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	return t.isPlaying
}

func (t *track) Seek(to time.Duration) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	f := int64(max(to, 0).Seconds() * float64(t.format.rate))
	if t.length >= 0 {
		f = min(f, t.length)
	}
	if t.s.cur == t && (t.isPlaying || t.isEnded) {
		t.s.dropLocked(0)
	}
	t.isEnded = false
	t.seekLocked(f)
	t.s.changedLocked()
}

func (t *track) seekLocked(f int64) {
	t.from, t.pushed, t.seekTo = f, 0, f
	t.atEOF, t.isStale = false, false
	t.seeks++
	t.fadeIn = 0
	if f > 0 {
		t.fadeIn = int(t.format.frames(fadeTime))
	}
}

func (t *track) Position() time.Duration {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	return seconds(float64(t.heardLocked()) / float64(t.format.rate))
}

// heardLocked is the track's frame heard now.
func (t *track) heardLocked() int64 {
	if t.pushed == 0 || t.s.q == nil || !t.s.isStarted {
		return t.from
	}
	now, ok := t.s.q.now()
	if !ok {
		return t.from
	}
	return t.from + min(max(now-t.base, 0), t.pushed)
}

func (t *track) Duration() time.Duration {
	return seconds(float64(max(t.length, 0)) / float64(t.format.rate))
}

// setVolume sets the speaker's volume, heard at once, and the track's gain,
// which its samples carry: a track's end keeps its own as the next follows.
func (t *track) setVolume(volume, gain float64) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.gain = gain
	if t.s.volume != volume {
		t.s.volume = volume
		if t.s.fadedAt.IsZero() {
			t.s.setVolumeLocked()
		}
	}
}

func (t *track) onEnd(fn func()) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.ended = fn
}

// Close drops the track, but for what is still to be heard of one that
// ended.
func (t *track) Close() {
	s := t.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.isClosed {
		return
	}
	t.pauseLocked()
	t.isClosed = true
	if s.cur == t {
		s.cur = nil
	}
	s.changedLocked()
}

// decode fills the speaker's queue while the track plays, until closed.
func (t *track) decode() {
	s := t.s
	piece := make([]float32, pieceFrames*t.format.channels)
	// left is what the queue had no room for yet; isLast, the decoder's.
	var left []float32
	isLast := false
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		switch {
		case t.isClosed:
			if c, ok := t.d.(io.Closer); ok {
				_ = c.Close()
			}
			return
		case t.seekTo >= 0:
			to, seeks := t.seekTo, t.seeks
			t.seekTo, left = -1, nil
			s.mu.Unlock()
			err := t.d.SetPosition(to)
			s.mu.Lock()
			// Where it cannot go, the track ends.
			isLast = err != nil && seeks == t.seeks
		case !t.hasRoomLocked():
			s.cond.Wait()
		case len(left) > 0:
			left = left[s.fillLocked(t, left):]
		case isLast:
			s.pushLocked(t)
			t.atEOF = true
			s.changedLocked()
		default:
			seeks := t.seeks
			s.mu.Unlock()
			n, err := t.d.Read(piece)
			s.mu.Lock()
			if seeks == t.seeks {
				left, isLast = piece[:n-n%t.format.channels], err != nil || n == 0
			}
		}
	}
}

// hasRoomLocked reports whether the queue takes the track's samples now.
func (t *track) hasRoomLocked() bool {
	s := t.s
	return s.cur == t && t.isPlaying && !t.atEOF && !t.isStale &&
		s.q != nil && s.qFormat == t.format && !s.isStarting && s.q.buffer() != nil
}

// fillLocked copies samples of t into the queue's buffer, pushes it once
// full, and returns how many it took.
func (s *speaker) fillLocked(t *track, samples []float32) int {
	b := s.q.buffer()
	dst := b[s.filled:]
	n := min(len(dst), len(samples))
	if t.gain == 1 && t.fadeIn == 0 {
		copy(dst, samples[:n])
	} else {
		t.scale(dst, samples[:n])
	}
	s.filled += n
	if s.filled == len(b) {
		s.pushLocked(t)
	}
	return n
}

// scale copies samples into dst at the track's gain, ramping up what
// starts amid the song.
func (t *track) scale(dst, samples []float32) {
	gain, ramp := float32(t.gain), t.format.frames(fadeTime)
	for i, v := range samples {
		g := gain
		if t.fadeIn > 0 {
			g *= 1 - float32(t.fadeIn)/float32(ramp)
			if (i+1)%t.format.channels == 0 {
				t.fadeIn--
			}
		}
		dst[i] = v * g
	}
}

// pushLocked queues what was filled of t's.
func (s *speaker) pushLocked(t *track) {
	if s.filled == 0 {
		return
	}
	if s.isStarted && s.end >= 0 && s.q.isEmpty() {
		// The device ran dry: only a queue flushed says when it plays on.
		t.from, t.pushed = t.from+t.pushed, 0
		s.dropLocked(s.filled)
	}
	at, err := s.q.push(s.filled)
	if err != nil {
		// The clock, standing still, has run open another queue.
		log.Debug().Err(err).Msg("queue audio")
		s.filled = 0
		return
	}
	if s.end < 0 {
		s.end = at
	}
	if t.pushed == 0 {
		t.base = s.end
	}
	frames := int64(s.filled / t.format.channels)
	s.filled = 0
	s.end += frames
	t.pushed += frames
	if !s.isStarted {
		s.changedLocked()
	}
}

// dropLocked empties the queue, keeping the samples filled for the next push.
func (s *speaker) dropLocked(filled int) {
	s.filled = filled
	switch {
	case s.isStarting:
		s.isFlushing = true
	case s.q != nil:
		s.q.flush()
		s.end = s.emptyEnd()
	}
}

// emptyEnd is where the next push of an empty queue starts: at 0 before the
// clock runs, then wherever that push says.
func (s *speaker) emptyEnd() int64 {
	if s.isStarted {
		return -1
	}
	return 0
}

func (s *speaker) setVolumeLocked() {
	// Starting, the queue may keep its callers waiting; started, it is set.
	if s.q != nil && !s.isStarting {
		s.q.setVolume(s.volume, fadeTime)
	}
}

// changedLocked has run and the tracks look again.
func (s *speaker) changedLocked() {
	s.cond.Broadcast()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// run keeps the queue while a track plays, or is still heard.
func (s *speaker) run() {
	timer := time.NewTimer(asleep)
	defer timer.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		wait := s.stepLocked()
		if wait < 0 {
			s.isRunning = false
			return
		}
		timer.Reset(wait)
		s.mu.Unlock()
		select {
		case <-s.wake:
		case <-timer.C:
		}
		s.mu.Lock()
	}
}

// stepLocked does what is due and returns how long until more may be, or
// -1 once nothing plays and the queue is closed.
func (s *speaker) stepLocked() time.Duration {
	isPlaying := s.cur != nil && s.cur.isPlaying
	switch {
	case s.q == nil && !isPlaying:
		return -1
	case s.q == nil:
		return s.openLocked(s.cur.format)
	case !s.isStarted && !isPlaying:
		s.closeLocked()
		return 0
	case !s.isStarted && s.cur.atEOF && s.end == 0:
		s.cur.endLocked()
		return 0
	case !s.isStarted && !s.cur.atEOF && s.end < s.qFormat.frames(startWith):
		return asleep // Until a push makes it enough.
	case !s.isStarted:
		return s.startLocked()
	}
	now, ok := s.q.now()
	if ok && now != s.heard {
		s.heard, s.movedAt = now, time.Now()
	}
	// Nothing is left to hear, -1 being an empty queue's.
	isDry := now >= s.end
	switch {
	case !s.fadedAt.IsZero():
		if left := time.Until(s.fadedAt); left > 0 {
			return left
		}
		s.closeLocked()
		return 0
	case !isPlaying && isDry, isPlaying && s.cur.format != s.qFormat && isDry:
		s.closeLocked()
		return 0
	case time.Since(s.movedAt) > stuckAfter:
		log.Debug().Msg("audio queue stands still")
		if isPlaying {
			s.cur.seekLocked(s.cur.heardLocked())
		}
		s.closeLocked()
		return 0
	case !isPlaying || s.cur.format != s.qFormat:
		return s.untilLocked(s.end - now)
	}
	return s.feedLocked(now)
}

// feedLocked follows the current track through the queue.
func (s *speaker) feedLocked(now int64) time.Duration {
	t := s.cur
	if t.atEOF {
		left := s.end - now - s.qFormat.frames(endLead)
		if left > 0 && s.end >= 0 {
			return s.untilLocked(left)
		}
		t.endLocked()
		return 0
	}
	if s.end >= 0 && s.end-now < s.qFormat.frames(bufferTime) && s.filled > 0 {
		// The decoder waits for the network: play what there is.
		s.pushLocked(t)
	}
	if s.q.buffer() != nil {
		s.cond.Broadcast()
	}
	return bufferTime
}

// endLocked reports the track's end, its last samples yet to be heard.
func (t *track) endLocked() {
	t.isPlaying, t.isEnded = false, true
	if t.ended != nil {
		go t.ended()
	}
}

// untilLocked is how long the queue plays n frames.
func (s *speaker) untilLocked(n int64) time.Duration {
	d := time.Duration(max(n, 0)) * time.Second / time.Duration(s.qFormat.rate)
	return min(d, bufferTime) + time.Millisecond
}

func (s *speaker) openLocked(f format) time.Duration {
	s.mu.Unlock()
	q, err := s.open(f)
	s.mu.Lock()
	if err != nil {
		log.Debug().Err(err).Msg("open audio queue")
		return retryOpen
	}
	s.q, s.qFormat = q, f
	s.end, s.filled, s.fadedAt = 0, 0, time.Time{}
	s.q.setVolume(s.volume, 0)
	s.cond.Broadcast()
	return 0
}

func (s *speaker) startLocked() time.Duration {
	s.isStarting = true
	s.mu.Unlock()
	err := s.q.start()
	s.mu.Lock()
	s.isStarting = false
	if err != nil {
		log.Debug().Err(err).Msg("start audio queue")
		if s.cur != nil {
			s.cur.seekLocked(s.cur.from)
		}
		s.closeLocked()
		return retryOpen
	}
	s.isStarted, s.movedAt = true, time.Now()
	if s.isFlushing {
		s.isFlushing = false
		s.dropLocked(0)
	}
	s.setVolumeLocked()
	s.cond.Broadcast()
	return 0
}

func (s *speaker) closeLocked() {
	if t := s.cur; t != nil {
		t.from, t.pushed = t.heardLocked(), 0
	}
	q := s.q
	s.q, s.isStarted, s.isFlushing, s.fadedAt = nil, false, false, time.Time{}
	s.mu.Unlock()
	q.close()
	s.mu.Lock()
}
