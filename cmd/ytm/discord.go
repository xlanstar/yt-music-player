package main

import (
	"context"
	"yt-music-player/internal/api"
	"yt-music-player/locales"
)

// discordCommand is `ytm discord on|off|status`: whether ytmd shows the
// song playing on Discord.
func (e *env) discordCommand(ctx context.Context, args []string) int {
	if len(args) != 1 {
		return e.usage("discord")
	}
	switch args[0] {
	case "on":
		return e.setDiscord(ctx, true)
	case "off":
		return e.setDiscord(ctx, false)
	case "status":
		return e.discordStatus(ctx)
	}
	return e.usage("discord")
}

func (e *env) setDiscord(ctx context.Context, on bool) int {
	what := locales.NoticeDiscordFailed()
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	if _, err := c.Call(ctx, api.Call{Method: api.MethodSetDiscord, Discord: &api.DiscordArgs{On: on}}); err != nil {
		return e.fail(what, err)
	}
	e.tellDiscord(on)
	return exitOK
}

// discordStatus says whether it is on; exitStopped without ytmd, which
// keeps the setting.
func (e *env) discordStatus(ctx context.Context) int {
	what := locales.CliStatusFailed()
	c, code := e.openRunning(ctx, what, e.stdout)
	if code != exitOK {
		return code
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	s, err := c.Status(ctx)
	if err != nil {
		return e.fail(what, err)
	}
	e.tellDiscord(s.State.Discord)
	return exitOK
}

func (e *env) tellDiscord(on bool) {
	if on {
		writeLine(e.stdout, locales.CliDiscordOn())
	} else {
		writeLine(e.stdout, locales.CliDiscordOff())
	}
}
