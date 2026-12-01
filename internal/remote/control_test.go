package remote

import (
	"reflect"
	"slices"
	"testing"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/notice"
	"yt-music-player/internal/player"
)

func songsOf(ids ...string) []catalog.Song {
	s := make([]catalog.Song, len(ids))
	for i, id := range ids {
		s[i] = catalog.Song{ID: id, Title: "Title " + id}
	}
	return s
}

// unqueued counts what the player's Enqueue at the end adds, which the
// notices say.
func TestUnqueuedAsEnqueue(t *testing.T) {
	for _, tc := range []struct {
		name  string
		queue []string
		songs []catalog.Song
	}{
		{"empty queue", nil, songsOf("a", "b")},
		{"some queued", []string{"a", "c"}, songsOf("a", "b", "c", "d")},
		{"all queued", []string{"a", "b"}, songsOf("b", "a")},
		{"repeated", []string{"a"}, songsOf("b", "b", "a", "c", "c")},
		{"none", []string{"a"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := player.New(tc.queue)
			ids := make([]string, len(tc.songs))
			for i, s := range tc.songs {
				ids[i] = s.ID
			}
			p.Enqueue(ids, false)
			want := p.Len() - len(tc.queue)
			if got := unqueued(tc.queue, tc.songs); got != want {
				t.Errorf("%d unqueued, the player added %d", got, want)
			}
		})
	}
}

// QueuedNextSongsNotice counts what the player's Enqueue next plays next:
// the run of songs after the current one.
func TestQueuedNextAsEnqueue(t *testing.T) {
	for _, tc := range []struct {
		name  string
		queue []string
		songs []catalog.Song
	}{
		{"empty queue", nil, songsOf("a", "b")},
		{"some queued", []string{"a", "b", "c"}, songsOf("c", "d", "a")},
		{"current alone", []string{"a", "b"}, songsOf("a")},
		{"repeated", []string{"a"}, songsOf("b", "b", "a", "c", "c")},
		{"none", []string{"a"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := player.New(tc.queue)
			ids := make([]string, len(tc.songs))
			for i, s := range tc.songs {
				ids[i] = s.ID
			}
			current := p.Current()
			p.Enqueue(ids, true)
			order := p.AppendPlayOrder(nil)
			start := 0 // an empty queue's songs follow none
			if current != "" {
				start = p.Index() + 1
			}
			want := 0
			for _, id := range order[start:] {
				if !slices.Contains(ids, id) {
					break
				}
				want++
			}
			if got := QueuedNextSongsNotice(current, tc.songs).N; got != want {
				t.Errorf("%d play next, the player put %d next in %v", got, want, order)
			}
		})
	}
}

func TestQueueNotices(t *testing.T) {
	queue := []string{"a", "b"}
	songs := songsOf("a", "c", "d")
	info := func(title notice.Code, args []string, n int) notice.Notice {
		return notice.Notice{Kind: notice.KindInfo, Title: title, Args: args, N: n, Topic: notice.TopicQueue}
	}
	for _, tc := range []struct {
		name string
		got  notice.Notice
		want notice.Notice
	}{
		{"song", QueuedNotice(queue, songs[1]), info(notice.Queued, []string{"Title c"}, 0)},
		{"song queued", QueuedNotice(queue, songs[0]), info(notice.AlreadyQueued, []string{"Title a"}, 0)},
		{"songs", QueuedSongsNotice(queue, songs), info(notice.QueuedSongs, nil, 2)},
		{"songs queued", QueuedSongsNotice(queue, songs[:1]), info(notice.AllQueued, nil, 0)},
		{"removed", RemovedNotice(songs[0]), info(notice.Removed, []string{"Title a"}, 0)},
		{"next", QueuedNextNotice("b", songs[0]), info(notice.QueuedNext, []string{"Title a"}, 0)},
		{"next current", QueuedNextNotice("a", songs[0]), info(notice.AlreadyQueued, []string{"Title a"}, 0)},
		{"next songs", QueuedNextSongsNotice("a", songs), info(notice.QueuedNextSongs, nil, 2)},
		{"next songs current", QueuedNextSongsNotice("a", songs[:1]), info(notice.AllQueued, nil, 0)},
		// Into an empty queue, the first becomes current, paused: queued.
		{"next none current", QueuedNextNotice("", songs[1]), info(notice.Queued, []string{"Title c"}, 0)},
		{"next songs none current", QueuedNextSongsNotice("", songs), info(notice.QueuedSongs, nil, 3)},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
}
