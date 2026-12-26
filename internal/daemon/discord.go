package daemon

import (
	"errors"
	"time"
	"yt-music-player/internal/api"
	"yt-music-player/internal/discord"
	"yt-music-player/internal/playback"
)

var errNoDiscord = errors.New("daemon: built without a Discord application")

// Presence shows the song playing on Discord (discord.Presence); its
// methods never block.
type Presence interface {
	Show(a discord.Activity)
	Clear()
	Close()
}

// songPage is a song's page, before its ID.
const songPage = "https://music.youtube.com/watch?v="

// setDiscord shows the song playing on Discord, or stops: settle, seeing
// the State changed, shows it.
func (s *Service) setDiscord(on bool) error {
	if on && s.newPresence == nil {
		return errNoDiscord
	}
	s.isOnDiscord = on
	s.openPresence()
	return nil
}

// openPresence opens or closes the Presence as isOnDiscord says.
func (s *Service) openPresence() {
	switch {
	case s.isOnDiscord && s.presence == nil && s.newPresence != nil:
		s.presence = s.newPresence()
	case !s.isOnDiscord && s.presence != nil:
		s.closePresence()
	}
}

func (s *Service) closePresence() {
	if s.presence != nil {
		s.presence.Close()
		s.presence = nil
	}
}

// present has Discord show st's song, as of now, while it plays. One
// loading leaves what shows until its sound starts, when Position counts.
func (s *Service) present(st *api.State, now time.Time) {
	if s.presence == nil || st.Playing && st.Waiting {
		return
	}
	song, _ := s.cat.Song(st.Current)
	if !st.Playing || song.Title == "" {
		s.presence.Clear()
		return
	}
	s.presence.Show(discord.Activity{
		Title: song.Title, Artist: song.Artist, Album: song.Album,
		URL: songPage + song.ID, Cover: playback.CoverURL(song.Art),
		Start: now.Add(-seconds(st.Position)), Duration: seconds(st.Duration),
	})
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
