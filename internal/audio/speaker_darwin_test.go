package audio

import (
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"yt-music-player/internal/budget"
)

// testFormat has few frames, whose samples name them.
var testFormat = format{rate: 48000, channels: 1}

// countingDecoder gives length samples, frame i's being first+i; a read
// at stallAt waits for resume.
type countingDecoder struct {
	first, length, next int64
	stallAt             int64
	resume              chan struct{}
	isClosed            chan struct{}
}

func newCounting(first int64, length time.Duration) *countingDecoder {
	return &countingDecoder{first: first, length: testFormat.frames(length), stallAt: -1, isClosed: make(chan struct{})}
}

func (d *countingDecoder) SampleRate() int { return testFormat.rate }
func (d *countingDecoder) Channels() int   { return testFormat.channels }
func (d *countingDecoder) Len() int64      { return d.length }
func (d *countingDecoder) Close() error    { close(d.isClosed); return nil }

func (d *countingDecoder) SetPosition(frame int64) error {
	d.next = frame
	return nil
}

func (d *countingDecoder) Read(buf []float32) (int, error) {
	if d.stallAt >= 0 && d.next >= d.stallAt {
		<-d.resume
		d.stallAt = -1
	}
	n := int(min(int64(len(buf)), d.length-d.next))
	for i := range n {
		buf[i] = float32(d.first + d.next + int64(i))
	}
	d.next += int64(n)
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

const (
	// fakeStart is how long a fakeQueue takes to start, fakeLead how far
	// ahead of what is heard it takes samples: a device's.
	fakeStart = 100 * time.Millisecond
	fakeLead  = 250 * time.Millisecond
)

// fakeQueue plays on the bubble's clock.
type fakeQueue struct {
	bufs [queueBuffers][]float32
	next int
	// ends are the clock's frames after each buffer held; heard is what
	// each frame of the clock sounded.
	ends      []int64
	heard     map[int64]float32
	end       int64
	isFlushed bool
	startedAt time.Time
	stoppedAt time.Time // the clock stands still from here on
	volume    float64
	isClosed  bool
}

func (q *fakeQueue) clock() int64 {
	if q.startedAt.IsZero() {
		return -testFormat.frames(fakeLead)
	}
	d := time.Since(q.startedAt)
	if !q.stoppedAt.IsZero() {
		d = q.stoppedAt.Sub(q.startedAt)
	}
	return testFormat.frames(d - fakeLead)
}

func (q *fakeQueue) now() (int64, bool) { return q.clock(), !q.startedAt.IsZero() }

func (q *fakeQueue) held() int {
	if !q.startedAt.IsZero() {
		taken := q.clock() + testFormat.frames(fakeLead)
		q.ends = slices.DeleteFunc(q.ends, func(end int64) bool { return end <= taken })
	}
	return len(q.ends)
}

func (q *fakeQueue) isEmpty() bool { return q.held() == 0 }

func (q *fakeQueue) buffer() []float32 {
	if q.held() == queueBuffers {
		return nil
	}
	if q.bufs[q.next] == nil {
		q.bufs[q.next] = make([]float32, testFormat.frames(bufferTime))
	}
	return q.bufs[q.next]
}

func (q *fakeQueue) push(samples int) (int64, error) {
	if taken := q.clock() + testFormat.frames(fakeLead); q.isFlushed {
		q.end, q.isFlushed = max(taken, 0), false
	} else if !q.startedAt.IsZero() && taken > q.end {
		return 0, errors.New("pushed to a queue run dry")
	}
	at := q.end
	for i, v := range q.bufs[q.next][:samples] {
		q.heard[at+int64(i)] = v
	}
	q.end += int64(samples)
	q.ends = append(q.ends, q.end)
	q.next = (q.next + 1) % queueBuffers
	return at, nil
}

func (q *fakeQueue) start() error {
	time.Sleep(fakeStart)
	q.startedAt = time.Now()
	return nil
}

func (q *fakeQueue) flush() {
	taken := max(q.clock()+testFormat.frames(fakeLead), 0)
	for f := taken; f < q.end; f++ {
		delete(q.heard, f)
	}
	q.ends, q.isFlushed = nil, true
}

func (q *fakeQueue) setVolume(v float64, _ time.Duration) { q.volume = v }
func (q *fakeQueue) close()                               { q.isClosed = true }

// speakerFixture is a speaker on fakeQueues, the last of which is queue's.
type speakerFixture struct {
	*speaker
	mu     sync.Mutex
	queues []*fakeQueue
	errs   int // opens left to fail
}

func newSpeakerFixture() *speakerFixture {
	x := &speakerFixture{}
	x.speaker = newSpeaker(func(format) (queue, error) {
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.errs > 0 {
			x.errs--
			return nil, errors.New("no output")
		}
		q := &fakeQueue{heard: map[int64]float32{}}
		x.queues = append(x.queues, q)
		return q, nil
	})
	return x
}

func (x *speakerFixture) queue() *fakeQueue {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.queues[len(x.queues)-1]
}

func (x *speakerFixture) track(t *testing.T, d *countingDecoder) (out *track, ended chan time.Time) {
	t.Helper()
	ended = make(chan time.Time, 1)
	out = x.newTrack(d).(*track)
	out.onEnd(func() { ended <- time.Now() })
	t.Cleanup(func() {
		out.Close()
		time.Sleep(time.Second) // It fades out.
	})
	return out, ended
}

// isAt fails unless out is where want says, within a millisecond.
func isAt(t *testing.T, out *track, want time.Duration) {
	t.Helper()
	if got := out.Position(); (got - want).Abs() > time.Millisecond {
		t.Errorf("at %v, want %v", got, want)
	}
}

// sounded fails unless q sounded frames from first on, n of them, from the
// clock's frame at.
func sounded(t *testing.T, q *fakeQueue, at, first, n int64) {
	t.Helper()
	for i := range n {
		if got, ok := q.heard[at+i]; !ok || got != float32(first+i) {
			t.Fatalf("frame %d of the queue sounded %v (%v), want %d", at+i, got, ok, first+i)
		}
	}
}

const heardAfter = fakeStart + fakeLead

func TestSpeakerPlaysToTheEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		d := newCounting(0, 3300*time.Millisecond)
		out, ended := x.track(t, d)
		start := time.Now()
		out.Play()
		time.Sleep(heardAfter + 2*time.Second)
		isAt(t, out, 2*time.Second)
		at := <-ended
		early := start.Add(heardAfter + 3300*time.Millisecond).Sub(at)
		if early > endLead || early < fakeLead+50*time.Millisecond {
			t.Errorf("the end told %v before it is heard, want %v", early, endLead)
		}
		if out.Playing() {
			t.Error("plays on past its end")
		}
		time.Sleep(time.Second)
		isAt(t, out, out.Duration())
		q := x.queue()
		sounded(t, q, 0, 0, d.length)
		if !q.isClosed || x.isRunning {
			t.Errorf("after the end: queue closed %v, goroutine running %v", q.isClosed, x.isRunning)
		}
		// Played again, it starts over.
		out.Play()
		time.Sleep(heardAfter + time.Second)
		isAt(t, out, time.Second)
	})
}

// TestSpeakerFollows: a track played as another ends sounds right after its
// last sample, at its own gain.
func TestSpeakerFollows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		a, b := newCounting(1, 1300*time.Millisecond), newCounting(100, time.Minute)
		first, ended := x.track(t, a)
		second, _ := x.track(t, b)
		second.setVolume(0.5, 0.25)
		first.Play()
		<-ended
		first.Close()
		second.Play()
		isAt(t, second, 0)
		time.Sleep(endLead + time.Second)
		if p := second.Position(); p < 900*time.Millisecond || p > time.Second+time.Millisecond {
			t.Errorf("the second at %v, a second after the first's end", p)
		}
		q := x.queue()
		sounded(t, q, 0, 1, a.length)
		if got := q.heard[a.length+4]; got != 26 {
			t.Errorf("the second's fifth sample sounded %v, want 104 at a quarter", got)
		}
		if len(x.queues) != 1 || q.volume != 0.5 {
			t.Errorf("%d queues at volume %v, want 1 at 0.5", len(x.queues), q.volume)
		}
		<-a.isClosed
	})
}

func TestSpeakerPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		out, _ := x.track(t, newCounting(0, time.Minute))
		out.Play()
		time.Sleep(heardAfter + 1500*time.Millisecond)
		out.Pause()
		isAt(t, out, 1500*time.Millisecond)
		if q := x.queue(); q.volume != 0 {
			t.Errorf("paused, volume %v, want it faded out", q.volume)
		}
		time.Sleep(time.Second)
		isAt(t, out, 1500*time.Millisecond)
		if q := x.queue(); !q.isClosed || x.isRunning {
			t.Fatalf("paused: queue closed %v, goroutine running %v", q.isClosed, x.isRunning)
		}
		out.Play()
		time.Sleep(heardAfter + 500*time.Millisecond)
		isAt(t, out, 2*time.Second)
		if q := x.queue(); len(x.queues) != 2 || q.volume != 1 || q.heard[testFormat.frames(fadeTime)] != float32(testFormat.frames(1510*time.Millisecond)) {
			t.Errorf("played on in %d queues, volume %v, sounding %v", len(x.queues), q.volume, q.heard[testFormat.frames(fadeTime)])
		}
	})
}

// TestSpeakerPlayWhileFading: played again, or another in its stead, before
// the pause is heard, the queue stays and drops what faded.
func TestSpeakerPlayWhileFading(t *testing.T) {
	for _, isOther := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			x := newSpeakerFixture()
			out, _ := x.track(t, newCounting(0, time.Minute))
			next, _ := x.track(t, newCounting(5000, time.Minute))
			out.Play()
			time.Sleep(heardAfter + time.Second)
			at := time.Second
			if isOther {
				out.Close()
				out, at = next, 0
			} else {
				out.Pause()
			}
			time.Sleep(20 * time.Millisecond)
			out.Play()
			isAt(t, out, at)
			time.Sleep(fakeLead + time.Second)
			isAt(t, out, at+time.Second)
			if q := x.queue(); len(x.queues) != 1 || q.volume != 1 {
				t.Errorf("other %v: %d queues, volume %v", isOther, len(x.queues), q.volume)
			}
		})
	}
}

// TestSpeakerWhileStarting: what comes while the system starts the queue
// waits for it.
func TestSpeakerWhileStarting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		out, _ := x.track(t, newCounting(0, time.Minute))
		out.Play()
		time.Sleep(fakeStart / 2)
		out.Seek(30 * time.Second)
		isAt(t, out, 30*time.Second)
		time.Sleep(heardAfter + time.Second)
		if p := out.Position(); p < 30900*time.Millisecond || p > 31200*time.Millisecond {
			t.Errorf("sought while starting, at %v", p)
		}
		out.Pause()
		time.Sleep(time.Second)
		out.Play()
		time.Sleep(fakeStart / 2)
		at := out.Position()
		out.Pause()
		time.Sleep(time.Second)
		isAt(t, out, at)
		if q := x.queue(); !q.isClosed || x.isRunning {
			t.Errorf("paused while starting: queue closed %v, goroutine running %v", q.isClosed, x.isRunning)
		}
	})
}

func TestSpeakerSeek(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		out, ended := x.track(t, newCounting(0, time.Minute))
		out.Seek(10 * time.Second)
		isAt(t, out, 10*time.Second)
		out.Play()
		time.Sleep(heardAfter + time.Second)
		isAt(t, out, 11*time.Second)
		out.Seek(40 * time.Second)
		isAt(t, out, 40*time.Second)
		time.Sleep(fakeLead + time.Second)
		isAt(t, out, 41*time.Second)
		// Past the end, it ends.
		out.Seek(time.Hour)
		<-ended
		isAt(t, out, time.Minute)
		// Back from there, its tail is not heard.
		out.Seek(5 * time.Second)
		out.Play()
		time.Sleep(heardAfter + time.Second)
		if p := out.Position(); p < 6*time.Second-time.Millisecond || p > 6*time.Second+fakeStart+time.Millisecond {
			t.Errorf("back from the end, at %v, want about 6s", p)
		}
	})
}

// TestSpeakerStall: a decoder waiting for the network leaves the position
// where the sound stopped, and goes on from there.
func TestSpeakerStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		d := newCounting(0, time.Minute)
		d.stallAt, d.resume = pieceFrames*40, make(chan struct{})
		stalled := time.Duration(d.stallAt) * time.Second / time.Duration(testFormat.rate)
		out, _ := x.track(t, d)
		out.Play()
		time.Sleep(10 * time.Second)
		isAt(t, out, stalled)
		close(d.resume)
		time.Sleep(time.Second)
		if p := out.Position() - stalled; p < 500*time.Millisecond || p > 800*time.Millisecond {
			t.Errorf("a second after the stall, %v on, want about %v", p, time.Second-fakeLead)
		}
		if len(x.queues) != 1 {
			t.Errorf("%d queues, want the one", len(x.queues))
		}
	})
}

// TestSpeakerReopens: a queue whose clock stops is replaced where it
// stopped, one that does not open is tried again.
func TestSpeakerReopens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		x := newSpeakerFixture()
		x.errs = 2
		out, _ := x.track(t, newCounting(0, time.Minute))
		out.Play()
		time.Sleep(2*retryOpen + heardAfter + time.Second)
		stood := out.Position()
		if stood < time.Second-time.Millisecond {
			t.Fatalf("two failures to open later, at %v", stood)
		}
		x.speaker.mu.Lock()
		x.queue().stoppedAt = time.Now()
		x.speaker.mu.Unlock()
		time.Sleep(stuckAfter + time.Second + heardAfter)
		if on := out.Position() - stood; len(x.queues) != 2 || on < 500*time.Millisecond || on > time.Second+time.Millisecond {
			t.Errorf("a second after the clock stood still: %d queues, %v on", len(x.queues), on)
		}
	})
}

// endlessQueue takes all it is given at once.
type endlessQueue struct {
	fakeQueue
	buf []float32
}

func (q *endlessQueue) buffer() []float32       { return q.buf }
func (q *endlessQueue) isEmpty() bool           { return false }
func (q *endlessQueue) push(int) (int64, error) { return 0, nil }

// TestBudgetSpeakerFill: a song playing allocates nothing.
func TestBudgetSpeakerFill(t *testing.T) {
	s := newSpeaker(nil)
	s.q, s.isStarted = &endlessQueue{buf: make([]float32, testFormat.frames(bufferTime))}, true
	tr := &track{s: s, format: testFormat, gain: 0.5}
	piece := make([]float32, pieceFrames)
	budget.Allocs(t, 0, 100, func() {
		for range 10 {
			s.fillLocked(tr, piece)
		}
	})
}
