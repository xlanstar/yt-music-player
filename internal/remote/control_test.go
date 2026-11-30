package remote

import (
	"reflect"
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
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, tc.got, tc.want)
		}
	}
}
