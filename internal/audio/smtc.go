package audio

// What Windows' SystemMediaTransportControls (smtc_windows.go) show and
// send, apart so that any system tests it.

// smtcStatus is a MediaPlaybackStatus.
type smtcStatus uint32

const (
	smtcClosed  smtcStatus = 0
	smtcPlaying smtcStatus = 3
	smtcPaused  smtcStatus = 4
)

// SystemMediaTransportControlsButton values.
const (
	smtcButtonPlay     = 0
	smtcButtonPause    = 1
	smtcButtonStop     = 2
	smtcButtonNext     = 6
	smtcButtonPrevious = 7
)

// smtcTimeline is np as the controls take it; times are TimeSpans, in
// 100 ns from a start of 0, as the calls pass them.
type smtcTimeline struct {
	status                 smtcStatus
	end, maxSeek, position uintptr
}

func newSMTCTimeline(np nowPlaying) smtcTimeline {
	if np.state == stateStopped {
		return smtcTimeline{status: smtcClosed}
	}
	t := smtcTimeline{status: smtcPaused, end: timeSpan(np.duration), position: timeSpan(np.elapsed)}
	if np.state == statePlaying {
		t.status = smtcPlaying
	}
	if np.duration > 0 {
		t.maxSeek = t.end
	}
	return t
}

func timeSpan(sec float64) uintptr { return uintptr(max(sec, 0) * 1e7) }

// smtcButtonEvent is the command of a button; Stop pauses, as MPRIS's
// does. The play/pause key presses Play or Pause, by the status shown.
func smtcButtonEvent(button int32) (Event, bool) {
	var k Kind
	switch button {
	case smtcButtonPlay:
		k = CommandPlay
	case smtcButtonPause, smtcButtonStop:
		k = CommandPause
	case smtcButtonNext:
		k = CommandNext
	case smtcButtonPrevious:
		k = CommandPrev
	default:
		return Event{}, false
	}
	return Event{Kind: k}, true
}

// smtcSeekEvent asks to play from a TimeSpan.
func smtcSeekEvent(at int64) Event {
	return Event{Kind: CommandSeek, At: max(float64(at)/1e7, 0)}
}
