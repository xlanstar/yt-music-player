package main

import (
	"strings"
	"testing"
	"yt-music-player/internal/api"
)

func TestDiscord(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.answer = func(call *api.Call) *api.Reply {
		if call.Method == api.MethodSetDiscord {
			d.status.State.Discord = call.Discord.On
		}
		return nil
	}
	w := newWorld(d)
	for _, s := range []struct{ arg, want string }{
		{"status", "doesn’t show"},
		{"on", "shows on your"},
		{"status", "shows on your"},
		{"off", "doesn’t show"},
		{"status", "doesn’t show"},
	} {
		w.stdout.Reset()
		if code := w.run(t, "discord", s.arg); code != exitOK {
			t.Fatalf("discord %s: exit %d; stderr %q", s.arg, code, w.stderr)
		}
		if !strings.Contains(w.stdout.String(), s.want) {
			t.Errorf("discord %s: stdout %q, want %q", s.arg, w.stdout, s.want)
		}
	}
}

func TestDiscordRefused(t *testing.T) {
	d := newDaemon("1.0.0", 7)
	d.answer = func(*api.Call) *api.Reply { return &api.Reply{Err: &api.Error{Code: api.CodeInternal}} }
	w := newWorld(d)
	if code := w.run(t, "discord", "on"); code != exitFailed {
		t.Errorf("exit %d, want %d", code, exitFailed)
	}
	if !strings.Contains(w.stderr.String(), "Couldn’t change showing songs on Discord") {
		t.Errorf("stderr %q", w.stderr)
	}
}
