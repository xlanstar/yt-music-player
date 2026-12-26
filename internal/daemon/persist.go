package daemon

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/atomicfile"
	"yt-music-player/internal/catalog"
	"yt-music-player/internal/player"

	"github.com/rs/zerolog/log"
)

// stateVersion is daemon.json's "v"; a file of another is set aside.
const stateVersion = 1

// savedState is daemon.json, with the queue's songs: the daemon has no
// catalog to describe them on the next start.
type savedState struct {
	V        int           `json:"v"`
	Queue    []string      `json:"queue"`
	Index    int           `json:"index"`
	Order    []int         `json:"order"`
	Position float64       `json:"position"`
	Volume   float64       `json:"volume"`
	Muted    bool          `json:"muted"`
	Repeat   player.Repeat `json:"repeat"`
	Shuffled bool          `json:"shuffled"`
	Discord  bool          `json:"discord,omitzero"`
	// ResumePlaying continues a hand-off if the next daemon starts before ResumeBefore.
	ResumePlaying bool        `json:"resumePlaying,omitzero"`
	Songs         []savedSong `json:"songs,omitzero"`
	ResumeBefore  time.Time   `json:"resumeBefore,omitzero"`
}

// savedSong is a catalog.Song in daemon.json, zero fields left out.
type savedSong struct {
	ID       string      `json:"id"`
	Title    string      `json:"title,omitzero"`
	Artist   string      `json:"artist,omitzero"`
	ArtistID string      `json:"artistId,omitzero"`
	Album    string      `json:"album,omitzero"`
	AlbumID  string      `json:"albumId,omitzero"`
	Seconds  int         `json:"seconds,omitzero"`
	Art      catalog.Art `json:"art,omitzero"`
}

// saveMark is what saves the state a delay after it changes.
type saveMark struct {
	queueGen uint64
	index    int
	volume   float64
	muted    bool
	repeat   player.Repeat
	shuffled bool
	discord  bool
}

func (s *Service) mark() saveMark {
	p := s.player
	return saveMark{p.QueueGen(), p.Index(), p.Volume(), p.IsMuted(), p.Repeat(), p.IsShuffled(), s.isOnDiscord}
}

// saveTracker compares saveMarks: seen is the latest seen, to save after
// a change; saved is what the state file holds.
type saveTracker struct{ seen, saved saveMark }

func (t *saveTracker) reset(m saveMark) { t.seen, t.saved = m, m }

// see takes m as the latest; true if it changed since the last seen and
// differs from the file's.
func (t *saveTracker) see(m saveMark) bool {
	changed := m != t.seen
	t.seen = m
	return changed && m != t.saved
}

// loadState reads daemon.json; ok is false without one. One unreadable is
// kept aside as daemon.json.bad, and st is empty.
func loadState(path string) (st savedState, ok bool) {
	if path == "" {
		return savedState{}, false
	}
	data, err := os.ReadFile(path) //nolint:gosec // Paths.State, not input
	if errors.Is(err, fs.ErrNotExist) {
		return savedState{}, false
	}
	if err == nil {
		err = json.Unmarshal(data, &st)
	}
	if err == nil && st.V != stateVersion {
		err = fmt.Errorf("version %d", st.V)
	}
	if err != nil {
		log.Warn().Err(err).Msg("unreadable state, kept aside")
		if err := os.Rename(path, path+".bad"); err != nil {
			log.Debug().Err(err).Msg("keep the state aside")
		}
		return savedState{}, true
	}
	return st, true
}

// restore makes the player and the catalog from saved, or from seed when
// nothing was saved: paused, unless a hand-off asked to play on in time.
func (s *Service) restore(saved savedState, ok bool, seed []catalog.Song) {
	if ok && saved.V != stateVersion {
		// Unreadable, set aside: nothing queued, at the default volume.
		ok, seed = false, nil
	}
	if !ok {
		ids := make([]string, len(seed))
		for i, song := range seed {
			ids[i] = song.ID
		}
		s.cat = catalog.New(seed, nil, nil)
		s.player = player.New(ids)
		return
	}
	s.isOnDiscord = saved.Discord
	songs := make([]catalog.Song, len(saved.Songs))
	for i, song := range saved.Songs {
		songs[i] = catalog.Song(song)
	}
	catalog.ShareStrings(songs)
	queueFirst(songs, saved.Queue)
	s.cat = catalog.New(songs, nil, nil)
	// One copy of each ID, the songs' and the player's.
	for i, id := range saved.Queue {
		if j, ok := s.cat.SongIndex(id); ok {
			saved.Queue[i] = s.cat.Songs[j].ID
		}
	}
	p := player.Restore(player.Saved{
		Queue:    saved.Queue,
		Order:    saved.Order,
		Index:    saved.Index,
		Position: saved.Position,
		Volume:   saved.Volume,
		Muted:    saved.Muted,
		Repeat:   saved.Repeat,
		Shuffled: saved.Shuffled,
	})
	s.player = p
	s.shouldResume = saved.ResumePlaying && s.now().Before(saved.ResumeBefore) && p.Current() != ""
}

// queueFirst moves, in place, the songs of queue ahead of the others, as
// sentState takes the catalog's first songs as told; a save between a
// call's songs and its settle may hold songs not queued.
func queueFirst(songs []catalog.Song, queue []string) {
	queued := make(map[string]struct{}, len(queue))
	for _, id := range queue {
		queued[id] = struct{}{}
	}
	rank := func(s catalog.Song) int {
		if _, ok := queued[s.ID]; ok {
			return 0
		}
		return 1
	}
	byRank := func(a, b catalog.Song) int { return rank(a) - rank(b) }
	if !slices.IsSortedFunc(songs, byRank) {
		slices.SortStableFunc(songs, byRank)
	}
}

// saved is the state now, in slices of its own: it is written off the
// loop.
func (s *Service) saved() *savedState {
	p := s.player
	songs := make([]savedSong, len(s.cat.Songs))
	for i, song := range s.cat.Songs {
		songs[i] = savedSong(song)
	}
	return &savedState{
		V:        stateVersion,
		Queue:    p.Queued(),
		Index:    p.Index(),
		Order:    p.Order(),
		Position: p.Position(),
		Volume:   p.Volume(),
		Muted:    p.IsMuted(),
		Repeat:   p.Repeat(),
		Shuffled: p.IsShuffled(),
		Discord:  s.isOnDiscord,
		Songs:    songs,
	}
}

// persist saves at once on a pause, seek or new song since last, the
// State told before, and a delay after a change of the saveMark.
func (s *Service) persist(st, last api.State, jumped bool) {
	if s.store == nil {
		return
	}
	paused := last.Playing && !st.Playing
	newSong := st.Current != last.Current
	changed := s.saves.see(s.mark())
	if paused || newSong || jumped {
		s.save()
		return
	}
	if changed {
		s.store.arm(s.post, s.saveDue)
	}
}

func (s *Service) saveDue() {
	if !s.isStopping && s.mark() != s.saves.saved {
		s.save()
	}
}

func (s *Service) save() {
	if s.store == nil {
		return
	}
	s.saves.saved = s.mark()
	s.store.save(s.saved())
}

// store writes the latest daemon.json it is given, whole or not at all, on
// a goroutine of its own while there is something to write.
type store struct {
	path  string
	delay time.Duration
	timer *time.Timer // the delay after a change; nil until one

	mu        sync.Mutex
	pending   *savedState
	isRunning bool
	idle      *sync.Cond // signaled when the writer returns
}

func newStore(path string, delay time.Duration) *store {
	w := &store{path: path, delay: delay}
	w.idle = sync.NewCond(&w.mu)
	return w
}

// arm has due run on the loop after the delay, from the latest arm.
func (w *store) arm(post func(func()), due func()) {
	if w.timer == nil {
		w.timer = time.AfterFunc(w.delay, func() { post(due) })
		return
	}
	w.timer.Reset(w.delay)
}

func (w *store) save(st *savedState) {
	if w.timer != nil {
		w.timer.Stop()
	}
	w.mu.Lock()
	w.pending = st
	if w.isRunning {
		w.mu.Unlock()
		return
	}
	w.isRunning = true
	w.mu.Unlock()
	go w.drain()
}

func (w *store) drain() {
	for {
		w.mu.Lock()
		st := w.pending
		w.pending = nil
		if st == nil {
			w.isRunning = false
			w.idle.Broadcast()
			w.mu.Unlock()
			return
		}
		w.mu.Unlock()
		w.write(st)
	}
}

// wait returns once no write is under way.
func (w *store) wait() {
	w.mu.Lock()
	for w.isRunning {
		w.idle.Wait()
	}
	w.mu.Unlock()
}

func (w *store) write(st *savedState) {
	// Encoded into the file, not to bytes first: a long queue's state runs
	// to hundreds of KB (BenchmarkWrite).
	err := atomicfile.Write(w.path, atomicfile.Options{Sync: true}, func(f io.Writer) error { return json.MarshalWrite(f, st) })
	if err != nil {
		log.Warn().Err(err).Msg("save state")
	}
}
