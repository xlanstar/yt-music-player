package main

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/ipc"
)

// watching is a `ytm watch --json` running on a fake daemon.
type watching struct {
	t *testing.T
	// conn is the daemon's end; closing it is ytmd gone.
	conn  *ipc.Conn
	stop  context.CancelFunc
	lines *bufio.Scanner
	code  chan int
}

// watch runs it in a synctest bubble and sends it first as the snapshot.
func watch(t *testing.T, first ...api.Event) *watching {
	t.Helper()
	conns := make(chan *ipc.Conn, 1)
	d := newDaemon("0.3.0", 7)
	d.greeted = func(c *ipc.Conn) { conns <- c }
	w := newWorld(d)
	r, stdout := io.Pipe()
	w.env.stdout, w.env.version = stdout, "0.3.0"
	ctx, stop := context.WithCancel(t.Context())
	h := &watching{t: t, stop: stop, lines: bufio.NewScanner(r), code: make(chan int, 1)}
	go func() {
		h.code <- run(ctx, []string{"watch", "--json"}, w.env)
		_ = stdout.Close()
	}()
	h.conn = <-conns
	h.send(first...)
	return h
}

func (h *watching) send(evs ...api.Event) {
	h.t.Helper()
	for _, ev := range evs {
		if err := h.conn.Send(api.Frame{Event: &ev}); err != nil {
			h.t.Fatal(err)
		}
	}
}

// line returns the next line written.
func (h *watching) line() string {
	h.t.Helper()
	if !h.lines.Scan() {
		h.t.Fatal("no line")
	}
	return h.lines.Text()
}

func (h *watching) status() statusJSON {
	h.t.Helper()
	var s statusJSON
	if err := json.Unmarshal([]byte(h.line()), &s); err != nil {
		h.t.Fatal(err)
	}
	return s
}

// ended checks that nothing more was written and the exit code.
func (h *watching) ended(want int) {
	h.t.Helper()
	if h.lines.Scan() {
		h.t.Errorf("wrote %s, want nothing", h.lines.Text())
	}
	if code := <-h.code; code != want {
		h.t.Errorf("exit %d, want %d", code, want)
	}
}

// playingEvent is playingStatus as a subscriber's snapshot tells it.
func playingEvent() api.Event {
	s := playingStatus()
	ids := make([]string, s.Length)
	ids[s.State.Index] = s.Song.ID
	return api.Event{
		State: &s.State, Queue: &api.Queue{IDs: ids}, Songs: []catalog.Song{s.Song},
		Account: &api.AccountEvent{SignedIn: s.SignedIn, Account: s.Account},
	}
}

// The first line is what status --json writes.
func TestWatchIsStatusJSON(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		h := watch(t, playingEvent())
		if got := h.line() + "\n"; got != string(want) {
			t.Errorf("wrote %s, want %s", got, want)
		}
		h.stop()
		h.ended(exitOK)
	})
}

// Each change writes a line, its position the one at that time; what the
// JSON lacks writes none.
func TestWatchChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := watch(t, playingEvent())
		h.line()

		time.Sleep(10 * time.Second)
		h.send(
			api.Event{Likes: &api.Likes{Added: []string{"a"}}},
			api.Event{Songs: []catalog.Song{{ID: "b", Title: "Low Tide"}}},
		)
		synctest.Wait()
		h.send(api.Event{Account: &api.AccountEvent{}})
		if s := h.status(); s.Account.SignedIn || s.Position != 91.5 {
			t.Errorf("signed out: %+v, want position 91.5", s)
		}

		h.send(api.Event{
			State: &api.State{Current: "b", Volume: 0.4, Repeat: api.RepeatOne},
			Queue: &api.Queue{IDs: []string{"b"}},
		})
		s := h.status()
		if s.State != "paused" || s.Volume != 40 || s.Repeat != "one" || s.Queue.Length != 1 || s.Song == nil || s.Song.Title != "Low Tide" {
			t.Errorf("another song, paused: %+v", s)
		}

		h.send(api.Event{State: &api.State{Repeat: api.RepeatOff}, Queue: &api.Queue{}})
		if s := h.status(); s.State != "idle" || s.Song != nil {
			t.Errorf("queue emptied: %+v", s)
		}
		h.stop()
		h.ended(exitOK)
	})
}

// A reader that falls behind gets the latest state, not every one missed.
func TestWatchSlowReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := watch(t, playingEvent())
		synctest.Wait() // writing the first line
		for v := range 10 {
			h.send(api.Event{State: &api.State{Volume: float64(v) / 10}})
		}
		synctest.Wait()
		h.line()
		if s := h.status(); s.Volume != 90 {
			t.Errorf("volume %d, want the last, 90", s.Volume)
		}
		h.stop()
		h.ended(exitOK)
	})
}

func TestWatchDaemonGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := watch(t, playingEvent())
		h.line()
		_ = h.conn.Close()
		if got, want := h.line(), `{"running":false}`; got != want {
			t.Errorf("wrote %s, want %s", got, want)
		}
		h.ended(exitStopped)
	})
}

func TestWatchIncompatible(t *testing.T) {
	d := newDaemon("2.0.0", 7)
	d.hello.Proto = api.Proto + 1
	w := newWorld(d)
	if code := w.run(t, "watch", "--json"); code != exitFailed {
		t.Errorf("exit %d, want %d", code, exitFailed)
	}
	if got, want := w.stdout.String(), `{"running":true,"version":"2.0.0","proto":3,"compatible":false}`+"\n"; got != want {
		t.Errorf("wrote %s, want %s", got, want)
	}
}
