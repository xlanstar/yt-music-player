// Package discord shows the song playing on the user's Discord profile
// (Rich Presence), through the Discord app on this computer: its local
// socket, or named pipe on Windows. No sign-in, no request of its own:
// Discord fetches the cover (docs/daemon.md#discord).
package discord

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

const (
	// minGap keeps under Discord's limit, 5 updates in 20 seconds.
	minGap = 4 * time.Second
	// ioTimeout bounds a write and the greeting, for a Discord that hangs.
	ioTimeout = 5 * time.Second
	// slack is how far a song's start and length may stray and still be
	// what Discord shows: they are measured anew at each change.
	slack = time.Second
)

// Activity is a song playing.
type Activity struct {
	Title, Artist, Album string
	// URL is the song's page and Cover its cover, for Discord to fetch.
	URL, Cover string
	// Start is when the song would have started, had it played through.
	Start    time.Time
	Duration time.Duration // 0 when unknown
}

// isNear reports whether a and b show the same.
func (a Activity) isNear(b Activity) bool {
	moved, stretched := a.Start.Sub(b.Start).Abs(), (a.Duration - b.Duration).Abs()
	a.Start, a.Duration = b.Start, b.Duration
	return a == b && moved < slack && stretched < slack
}

// Presence shows an Activity on Discord. Its methods never block. It looks
// for Discord only when told of a new Activity, never on a timer: one
// opened later shows the next.
type Presence struct {
	cancel context.CancelFunc
	wake   chan struct{} // want changed

	mu   sync.Mutex
	want *Activity // nil shows nothing
}

// New returns a Presence of the Discord application appID, showing nothing.
func New(appID string) *Presence { return start(appID, dial) }

func start(appID string, dial dialer) *Presence {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Presence{cancel: cancel, wake: make(chan struct{}, 1)}
	go p.run(ctx, &worker{appID: appID, dial: dial})
	return p
}

// Show shows a; what shows it already stays.
func (p *Presence) Show(a Activity) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.want == nil || !p.want.isNear(a) {
		p.set(new(a))
	}
}

// Clear shows nothing.
func (p *Presence) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.want != nil {
		p.set(nil)
	}
}

// Close shows nothing from now on: Discord drops the activity of a
// connection closed.
func (p *Presence) Close() { p.cancel() }

// set changes want, with p.mu held.
func (p *Presence) set(a *Activity) {
	p.want = a
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Presence) wanted() *Activity {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.want
}

func same(a, b *Activity) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.isNear(*b)
}

func (p *Presence) run(ctx context.Context, w *worker) {
	defer w.drop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-w.due:
		case f, ok := <-w.frames:
			if !ok {
				w.drop() // Discord quit
				continue
			}
			if err := w.receive(f); err != nil {
				w.fail(err)
			}
			continue
		}
		if err := w.update(ctx, p.wanted()); err != nil {
			w.fail(err)
		}
	}
}

// worker is the connection to Discord, run's alone.
type worker struct {
	appID string
	dial  dialer

	// conn is nil while disconnected, as is frames, which its reader sends
	// and closes; done ends the reader.
	conn   conn
	frames chan frame
	done   chan struct{}

	shown  *Activity
	sentAt time.Time
	// due fires when an update held back by minGap may go.
	due   <-chan time.Time
	nonce uint64
}

// update has Discord show want: at once, or once minGap allows, by when
// want may have changed again.
func (w *worker) update(ctx context.Context, want *Activity) error {
	w.due = nil
	if same(want, w.shown) {
		return nil
	}
	if w.conn == nil {
		if err := w.connect(ctx); err != nil {
			return err
		}
	}
	if wait := minGap - time.Since(w.sentAt); wait > 0 {
		w.due = time.After(wait)
		return nil
	}
	w.nonce++
	body, err := setActivity(want, strconv.FormatUint(w.nonce, 10))
	if err != nil {
		return err
	}
	if err := w.send(opFrame, body); err != nil {
		return err
	}
	w.shown, w.sentAt = want, time.Now()
	return nil
}

func (w *worker) connect(ctx context.Context) error {
	c, err := w.dial(ctx)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if err := greet(c, w.appID); err != nil {
		_ = c.Close()
		return fmt.Errorf("greet: %w", err)
	}
	w.conn, w.frames, w.done = c, make(chan frame), make(chan struct{})
	go read(c, w.frames, w.done)
	return nil
}

func (w *worker) send(op uint32, body []byte) error {
	if err := w.conn.SetWriteDeadline(time.Now().Add(ioTimeout)); err != nil {
		return err
	}
	return writeFrame(w.conn, op, body)
}

// receive answers a ping and logs an update refused.
func (w *worker) receive(f frame) error {
	switch f.op {
	case opPing:
		return w.send(opPong, f.body)
	case opClose:
		return refusal(f.body)
	case opFrame:
		if r := parseReply(f.body); r.Evt == evtError {
			log.Debug().Err(r.err()).Msg("discord: activity refused")
		}
	}
	return nil
}

func (w *worker) fail(err error) {
	log.Debug().Err(err).Msg("discord")
	w.drop()
}

// drop disconnects; what showed is gone from Discord.
func (w *worker) drop() {
	if w.conn == nil {
		return
	}
	close(w.done)
	_ = w.conn.Close()
	w.conn, w.frames, w.done, w.shown = nil, nil, nil, nil
}

// read sends c's frames until it fails, or done closes.
func read(c conn, frames chan<- frame, done <-chan struct{}) {
	defer close(frames)
	for {
		f, err := readFrame(c)
		if err != nil {
			return
		}
		select {
		case frames <- f:
		case <-done:
			return
		}
	}
}
