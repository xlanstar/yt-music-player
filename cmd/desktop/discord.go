package main

import (
	"yt-music-player/internal/notice"
	"yt-music-player/locales"

	"github.com/egoist/mygo/ui"
)

// discordState is the settings' switch for showing the song playing on
// Discord, ytmd's: it shows the Mirror's, or the user's until the next
// State.
type discordState struct {
	isOn bool
	gen  uint64 // the StateGen isOn is of
}

func (a *app) discordSwitch(c *ui.Context) {
	d := &a.discord
	if gen := a.mirror.StateGen(); gen != d.gen {
		d.gen, d.isOn = gen, a.mirror.State().Discord
	}
	if settingSwitch(c, "discord", &d.isOn, locales.DiscordPresence(), locales.DiscordPresenceHint(), d.gen == 0) {
		a.setDiscord(d.isOn)
	}
}

func (a *app) setDiscord(on bool) {
	a.client.SetDiscord(on, func(err error) {
		if err != nil {
			a.discord = discordState{} // back to the Mirror's
			a.tellLater(switchFailed(notice.DiscordFailed, err))
		}
	})
}
