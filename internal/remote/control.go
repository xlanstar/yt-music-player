package remote

import (
	"context"
	"slices"
	"yt-music-player/internal/api"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/notice"
)

// Controller is playback and the queue, as a front-end's UI drives them.
// Its methods send at once, in order, and never block; only the daemon's
// events change the Mirror. A request that fails or goes unanswered is
// told as notice.ControlFailed, and a timeout pings the daemon.
type Controller interface {
	// Play plays ids from index start; songs describe them (the daemon
	// knows no song but those queued).
	Play(ids []string, start int, songs []catalog.Song)
	PlayAll(ids []string, songs []catalog.Song)
	Toggle()
	Pause()
	Resume()
	Next()
	Prev()
	Seek(seconds float64)
	// SetVolume sets the volume, 0 to 1.
	SetVolume(volume float64)
	ToggleMute()
	CycleRepeat()
	ToggleShuffle()
	// Enqueue queues ids after the current song if next, else at the end.
	Enqueue(ids []string, next bool, songs []catalog.Song)
	// Remove takes song id out of the queue; index is where the caller saw
	// it in play order, which daemons before IDs go by.
	Remove(index int, id string)
	// Move moves song id to just before song before ("" the end); from and
	// to are where the caller saw it and sees it go in play order, which
	// daemons before IDs go by.
	Move(from, to int, id, before string)
	ClearUpNext()
}

var _ Controller = (*Client)(nil)

// QueuedNotice says what Enqueue of s alone at the end does to queue:
// adds it, or nothing if queued.
func QueuedNotice(queue []string, s catalog.Song) notice.Notice {
	n := notice.Notice{Kind: notice.KindInfo, Title: notice.Queued, Args: []string{s.Title}, Topic: notice.TopicQueue}
	if slices.Contains(queue, s.ID) {
		n.Title = notice.AlreadyQueued
	}
	return n
}

// QueuedSongsNotice says how many of a collection's songs Enqueue at the
// end adds to queue.
func QueuedSongsNotice(queue []string, songs []catalog.Song) notice.Notice {
	n := notice.Notice{Kind: notice.KindInfo, Title: notice.AllQueued, Topic: notice.TopicQueue}
	if n.N = unqueued(queue, songs); n.N > 0 {
		n.Title = notice.QueuedSongs
	}
	return n
}

// QueuedNextNotice says what Enqueue of s alone next does: plays it next,
// queued or not, unless it is current, the song playing. With none
// current, the queue is empty and s becomes current, so it is queued.
func QueuedNextNotice(current string, s catalog.Song) notice.Notice {
	if current == "" {
		return QueuedNotice(nil, s)
	}
	n := notice.Notice{Kind: notice.KindInfo, Title: notice.QueuedNext, Args: []string{s.Title}, Topic: notice.TopicQueue}
	if s.ID == current {
		n.Title = notice.AlreadyQueued
	}
	return n
}

// QueuedNextSongsNotice says how many of a collection's songs Enqueue
// next plays next: each once, queued or not, but current. With none
// current, the first becomes current, so they are queued.
func QueuedNextSongsNotice(current string, songs []catalog.Song) notice.Notice {
	if current == "" {
		return QueuedSongsNotice(nil, songs)
	}
	n := notice.Notice{Kind: notice.KindInfo, Title: notice.AllQueued, Topic: notice.TopicQueue}
	if n.N = unqueued([]string{current}, songs); n.N > 0 {
		n.Title = notice.QueuedNextSongs
	}
	return n
}

// RemovedNotice says that Remove took s out of the queue.
func RemovedNotice(s catalog.Song) notice.Notice {
	return notice.Notice{Kind: notice.KindInfo, Title: notice.Removed, Args: []string{s.Title}, Topic: notice.TopicQueue}
}

// unqueued counts the songs, each once, not in queue: those the daemon
// adds, as the queue holds each song once.
func unqueued(queue []string, songs []catalog.Song) int {
	seen := make(map[string]struct{}, len(queue)+len(songs))
	for _, id := range queue {
		seen[id] = struct{}{}
	}
	n := 0
	for _, s := range songs {
		if _, ok := seen[s.ID]; !ok {
			seen[s.ID] = struct{}{}
			n++
		}
	}
	return n
}

// Play implements Controller.
func (c *Client) Play(ids []string, start int, songs []catalog.Song) {
	c.control(&api.Call{Method: api.MethodPlay, IDs: &api.IDsArgs{IDs: ids, Start: start, Songs: songs}})
}

// PlayAll implements Controller.
func (c *Client) PlayAll(ids []string, songs []catalog.Song) {
	c.control(&api.Call{Method: api.MethodPlayAll, IDs: &api.IDsArgs{IDs: ids, Songs: songs}})
}

// Toggle implements Controller.
func (c *Client) Toggle() { c.control(&api.Call{Method: api.MethodToggle}) }

// Pause implements Controller.
func (c *Client) Pause() { c.control(&api.Call{Method: api.MethodPause}) }

// Resume implements Controller.
func (c *Client) Resume() { c.control(&api.Call{Method: api.MethodResume}) }

// Next implements Controller.
func (c *Client) Next() { c.control(&api.Call{Method: api.MethodNext}) }

// Prev implements Controller.
func (c *Client) Prev() { c.control(&api.Call{Method: api.MethodPrev}) }

// Seek implements Controller.
func (c *Client) Seek(seconds float64) {
	c.control(&api.Call{Method: api.MethodSeek, Seek: &api.SeekArgs{Seconds: seconds}})
}

// SetVolume implements Controller.
func (c *Client) SetVolume(volume float64) {
	c.control(&api.Call{Method: api.MethodSetVolume, Volume: &api.VolumeArgs{Volume: volume}})
}

// ToggleMute implements Controller.
func (c *Client) ToggleMute() { c.control(&api.Call{Method: api.MethodToggleMute}) }

// CycleRepeat implements Controller.
func (c *Client) CycleRepeat() { c.control(&api.Call{Method: api.MethodCycleRepeat}) }

// ToggleShuffle implements Controller.
func (c *Client) ToggleShuffle() { c.control(&api.Call{Method: api.MethodToggleShuffle}) }

// Enqueue implements Controller.
func (c *Client) Enqueue(ids []string, next bool, songs []catalog.Song) {
	c.control(&api.Call{Method: api.MethodEnqueue, IDs: &api.IDsArgs{IDs: ids, Next: next, Songs: songs}})
}

// Remove implements Controller.
func (c *Client) Remove(index int, id string) {
	c.control(&api.Call{Method: api.MethodRemove, Index: &api.IndexArgs{Index: index, ID: id}})
}

// Move implements Controller.
func (c *Client) Move(from, to int, id, before string) {
	c.control(&api.Call{Method: api.MethodMove, Move: &api.MoveArgs{From: from, To: to, ID: id, Before: before}})
}

// ClearUpNext implements Controller.
func (c *Client) ClearUpNext() { c.control(&api.Call{Method: api.MethodClearUpNext}) }

// SetDiscord has ytmd show the song playing on Discord, or not; done gets
// why that failed, or nil.
func (c *Client) SetDiscord(on bool, done func(error)) {
	c.Go(context.Background(), api.Call{Method: api.MethodSetDiscord, Discord: &api.DiscordArgs{On: on}},
		func(_ *api.Reply, err error) { done(err) })
}
