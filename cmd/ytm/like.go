package main

import (
	"context"
	"yt-music-player/internal/api"
	"yt-music-player/locales"
)

// like runs `ytm like` or `ytm unlike`, on the current song.
func like(liked bool) func(*env, context.Context) int {
	return func(e *env, ctx context.Context) int { return e.setLiked(ctx, liked) }
}

func (e *env) setLiked(ctx context.Context, liked bool) int {
	what, done := locales.NoticeUnlikeFailedSong(), locales.CliUnlikedSong
	if liked {
		what, done = locales.NoticeLikeFailedSong(), locales.CliLikedSong
	}
	c, ok := e.open(ctx, what)
	if !ok {
		return exitFailed
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	s, err := c.Status(ctx)
	if err != nil {
		return e.fail(what, err)
	}
	if s.Length == 0 {
		writeLine(e.stderr, locales.CliQueueEmpty())
		return exitFailed
	}
	args := &api.LikeArgs{ID: s.State.Current, Liked: liked}
	if liked && s.Song.ID == args.ID {
		args.Song = &s.Song
	}
	// Not s.SignedIn: a ytmd just started doesn't know yet, but answers
	// signed out.
	if _, err := c.Call(ctx, api.Call{Method: api.MethodLike, Like: args}); err != nil {
		return e.fail(what, err)
	}
	writeLine(e.stdout, done(songName(&s.Song)))
	return exitOK
}
