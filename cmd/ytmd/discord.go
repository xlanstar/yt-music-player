package main

import (
	"yt-music-player/internal/daemon"
	"yt-music-player/internal/discord"
)

// discordAppID is the player's application on Discord, public
// (docs/daemon.md#discord); without one, ytmd refuses to show songs there.
var discordAppID = "1586411949405634673"

func newPresence() func() daemon.Presence {
	if discordAppID == "" {
		return nil
	}
	return func() daemon.Presence { return discord.New(discordAppID) }
}
