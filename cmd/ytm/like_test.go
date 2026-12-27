package main

import (
	"testing"
	"yt-music-player/internal/api"
)

func TestLike(t *testing.T) {
	for _, tc := range []struct {
		command string
		liked   bool
		want    string
	}{
		{"like", true, "Liked: Paper Moons by Ivy Calder\n"},
		{"unlike", false, "Unliked: Paper Moons by Ivy Calder\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			d := newDaemon("1.0.0", 7)
			d.status = playingStatus()
			// As a ytmd just started says, before it knows.
			d.status.SignedIn = false
			w := newWorld(d)
			if code := w.run(t, tc.command); code != exitOK {
				t.Fatalf("exit %d; stderr %q", code, w.stderr)
			}
			if got := w.stdout.String(); got != tc.want {
				t.Errorf("stdout %q, want %q", got, tc.want)
			}
			call := d.last(t)
			if call.Method != api.MethodLike || call.Like.ID != "dQw4w9WgXcQ" || call.Like.Liked != tc.liked {
				t.Fatalf("sent %v %+v", call.Method, call.Like)
			}
			// Only a like describes its song (api.LikeArgs).
			if song := call.Like.Song; (song != nil) != tc.liked || (song != nil && *song != d.status.Song) {
				t.Errorf("described %+v", song)
			}
		})
	}
}

func TestLikeFailed(t *testing.T) {
	signedOut := func(call *api.Call) *api.Reply {
		if call.Method == api.MethodLike {
			return &api.Reply{Err: &api.Error{Code: api.CodeSignedOut}}
		}
		return nil
	}
	for _, tc := range []struct {
		name, command string
		status        api.Status
		want          string
	}{
		{"signed out", "like", playingStatus(), "Couldn’t like the song: you’re not signed in\n"},
		{"signed out, unlike", "unlike", playingStatus(), "Couldn’t unlike the song: you’re not signed in\n"},
		{"idle", "like", api.Status{}, "Nothing is playing: the queue is empty.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDaemon("1.0.0", 7)
			d.status, d.answer = tc.status, signedOut
			w := newWorld(d)
			if code := w.run(t, tc.command); code != exitFailed {
				t.Errorf("exit %d, want %d", code, exitFailed)
			}
			if got := w.stderr.String(); got != tc.want {
				t.Errorf("stderr %q, want %q", got, tc.want)
			}
			if w.stdout.Len() > 0 {
				t.Errorf("stdout %q", w.stdout)
			}
		})
	}
}
