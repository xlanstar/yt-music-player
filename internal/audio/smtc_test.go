package audio

import "testing"

func TestNewSMTCTimeline(t *testing.T) {
	song := Info{Title: "Tone", Artist: "ffmpeg"}
	tests := []struct {
		name string
		np   nowPlaying
		want smtcTimeline
	}{
		{"stopped", nowPlaying{Info: song, duration: 3, elapsed: 1}, smtcTimeline{status: smtcClosed}},
		{
			"paused",
			nowPlaying{Info: song, duration: 3, elapsed: 1.5, state: statePaused},
			smtcTimeline{status: smtcPaused, end: 30_000_000, maxSeek: 30_000_000, position: 15_000_000},
		},
		{
			"playing",
			nowPlaying{Info: song, duration: 3, elapsed: 1, state: statePlaying, isAdvancing: true},
			smtcTimeline{status: smtcPlaying, end: 30_000_000, maxSeek: 30_000_000, position: 10_000_000},
		},
		{
			"length unknown, so no seeking",
			nowPlaying{Info: song, elapsed: 1, state: statePlaying},
			smtcTimeline{status: smtcPlaying, position: 10_000_000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newSMTCTimeline(tt.np); got != tt.want {
				t.Errorf("newSMTCTimeline = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSMTCButtonEvent(t *testing.T) {
	tests := []struct {
		button int32
		want   Kind
		ok     bool
	}{
		{smtcButtonPlay, CommandPlay, true},
		{smtcButtonPause, CommandPause, true},
		{smtcButtonStop, CommandPause, true},
		{smtcButtonNext, CommandNext, true},
		{smtcButtonPrevious, CommandPrev, true},
		{3, 0, false}, // Record
		{4, 0, false}, // FastForward
	}
	for _, tt := range tests {
		ev, ok := smtcButtonEvent(tt.button)
		if ok != tt.ok || ok && (ev != Event{Kind: tt.want}) {
			t.Errorf("smtcButtonEvent(%d) = %+v, %v; want %v, %v", tt.button, ev, ok, tt.want, tt.ok)
		}
		if ok && !ev.IsCommand() {
			t.Errorf("smtcButtonEvent(%d) = %+v, not a command", tt.button, ev)
		}
	}
}

func TestSMTCSeekEvent(t *testing.T) {
	for at, want := range map[int64]float64{25_000_000: 2.5, 0: 0, -10: 0} {
		if got := smtcSeekEvent(at); got != (Event{Kind: CommandSeek, At: want}) {
			t.Errorf("smtcSeekEvent(%d) = %+v, want At %v", at, got, want)
		}
	}
}
