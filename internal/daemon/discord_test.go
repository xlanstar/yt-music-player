package daemon

import (
	"path/filepath"
	"testing"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/discord"
)

// fakePresence records what the loop shows; touch it through harness.do.
type fakePresence struct {
	shown    *discord.Activity
	isClosed bool
}

func (p *fakePresence) Show(a discord.Activity) { p.shown = &a }
func (p *fakePresence) Clear()                  { p.shown = nil }
func (p *fakePresence) Close()                  { p.isClosed = true }

// presences are the Presences a Service made.
type presences struct{ made []*fakePresence }

func (ps *presences) make() Presence {
	p := &fakePresence{}
	ps.made = append(ps.made, p)
	return p
}

func setDiscord(on bool) api.Call {
	return api.Call{Method: api.MethodSetDiscord, Discord: &api.DiscordArgs{On: on}}
}

func TestDiscord(t *testing.T) {
	var ps presences
	h := newHarness(t, Options{NewPresence: ps.make})
	c := h.connect(false)
	queue := songs(2)
	queue[1].Album, queue[1].Art = "Album", "https://lh3.googleusercontent.com/x=w60-h60-l90-rj"
	c.call(playAll(queue, 0))
	h.ready()

	// want checks what shows once the loop did what came before.
	want := func(when string, want *discord.Activity) {
		t.Helper()
		c.ping()
		h.do(func() {
			got := ps.made[len(ps.made)-1].shown
			if got == nil || want == nil {
				if got != want {
					t.Errorf("%s: shows %+v, want %+v", when, got, want)
				}
				return
			}
			if *got != *want {
				t.Errorf("%s: shows %+v, want %+v", when, *got, *want)
			}
		})
	}
	h.do(func() {
		if len(ps.made) != 0 {
			t.Error("made a Presence while off")
		}
	})

	h.do(func() { h.fake.Pos = 30 })
	c.call(setDiscord(true))
	first := &discord.Activity{
		Title: "Song s0", Artist: "Artist", URL: "https://music.youtube.com/watch?v=s0",
		Start: h.clock.Now().Add(-30 * time.Second), Duration: 200 * time.Second,
	}
	want("turned on", first)

	c.call(api.Call{Method: api.MethodPause})
	want("paused", nil)
	c.call(api.Call{Method: api.MethodResume})
	want("resumed", first)

	// The next song shows once its sound starts.
	c.call(api.Call{Method: api.MethodNext})
	want("loading", first)
	h.until("loaded the next", func() bool { return h.fake.Loads > 1 })
	h.do(func() { h.fake.Pos = 0 })
	h.ready()
	want("next", &discord.Activity{
		Title: "Song s1", Artist: "Artist", Album: "Album", URL: "https://music.youtube.com/watch?v=s1",
		Cover: "https://lh3.googleusercontent.com/x=w544-h544-rj",
		Start: h.clock.Now(), Duration: 200 * time.Second,
	})

	c.call(setDiscord(false))
	h.do(func() {
		if !ps.made[0].isClosed || h.svc.presence != nil {
			t.Error("not closed once off")
		}
	})
}

// The switch is saved, and holds from the next Start on.
func TestDiscordSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.json")
	var ps presences
	h := newHarness(t, Options{State: path, NewPresence: ps.make})
	h.connect(false).call(setDiscord(true))
	h.close()
	if !ps.made[0].isClosed {
		t.Error("not closed as ytmd stopped")
	}
	if !h.readState().Discord {
		t.Error("not saved")
	}

	h = newHarness(t, Options{State: path, NewPresence: ps.make})
	if !h.connect(true).event().State.Discord {
		t.Error("not restored")
	}
	h.signedIn()
	h.do(func() {
		if len(ps.made) != 2 {
			t.Errorf("made %d Presences, want one more", len(ps.made))
		}
	})
}

// A build without a Discord application refuses, and stays off.
func TestDiscordMissing(t *testing.T) {
	h := newHarness(t, Options{})
	c := h.connect(false)
	if r := c.reply(c.send(setDiscord(true))); r.Err == nil {
		t.Error("turned on")
	}
	if r := c.call(api.Call{Method: api.MethodStatus}); r.Status.State.Discord {
		t.Error("on after refusing")
	}
	c.call(setDiscord(false))
}
