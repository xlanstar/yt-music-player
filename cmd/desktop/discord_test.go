package main

import (
	"testing"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/daemon"
	"yt-music-player/internal/discord"
)

// noPresence shows songs nowhere.
type noPresence struct{}

func (noPresence) Show(discord.Activity) {}
func (noPresence) Clear()                {}
func (noPresence) Close()                {}

// The switch turns ytmd's on and off, and follows another front-end's.
func TestDiscordSwitch(t *testing.T) {
	a, q := startApp(t, catalog.NewPlaceholderSource(0), ytmdOptions{
		signedOut: true, newPresence: func() daemon.Presence { return noPresence{} },
	})
	tt := newTester(a)
	openLookSwitches(t, tt, q, a)
	const label = "Show songs on Discord"
	for _, want := range []bool{true, false} {
		click(t, tt, label)
		if got := state(t, a).Discord; got != want {
			t.Fatalf("ytmd's is %v after a click, want %v", got, want)
		}
		frames(tt, 1)
		if a.discord.isOn != want {
			t.Errorf("the switch shows %v, want %v", a.discord.isOn, want)
		}
	}
	call(t, peer(t, q), api.Call{Method: api.MethodSetDiscord, Discord: &api.DiscordArgs{On: true}})
	eventually(t, tt, q, "followed another front-end", func() bool { return a.discord.isOn })
}

// ytmd refusing, the switch turns back and says so.
func TestDiscordSwitchRefused(t *testing.T) {
	a, q := testApp(t)
	tt := newTester(a)
	openLookSwitches(t, tt, q, a)
	click(t, tt, "Show songs on Discord")
	eventually(t, tt, q, "told", func() bool { return toasted(tt, "Couldn’t change showing songs on Discord") })
	if a.discord.isOn {
		t.Error("the switch stays on")
	}
}
