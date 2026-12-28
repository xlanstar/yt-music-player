// Package audio plays a song's stream and tells the system what plays, so
// media keys and Now Playing control it, the same on every system: the
// stream is fetched over HTTP (source.go), decoded in Go by the format its
// first bytes tell (docs/architecture.md#music; opus.go registers Opus in
// WebM), and an Audio Queue on macOS (speaker_darwin.go), MyGo's audio
// output elsewhere, plays it (engine.go). The system's media
// controls are per system: MediaPlayer on macOS, MPRIS on Linux,
// SystemMediaTransportControls on Windows.
//
// On macOS, New waits on the main dispatch queue, which only a main thread
// running its run loop serves: MyGo's App, or ytmd's CFRunLoopRun
// (daemon.RunMain). A process whose main thread is locked but runs no run
// loop never gets New back; one that calls New on the main thread plays,
// but never shows in Now Playing. So ytmd makes the engine on its loop,
// only once the run loop runs.
package audio

import "net/http"

// Media is what an Engine plays; it keeps audio independent of any resolver.
type Media struct {
	URL string
	// Seconds is the song's length, 0 when unknown, for a file that does
	// not say.
	Seconds float64
	// Header is sent when fetching URL (e.g. User-Agent).
	Header http.Header
	// LoudnessDB is how much louder than YouTube's target the song is, 0
	// when unknown (docs/architecture.md#music).
	LoudnessDB float64
}

// Engine plays one stream at a time. Call its methods from one goroutine,
// ytmd's loop. It reports through the events function given to New, never
// from within one of its own methods.
type Engine interface {
	// Load replaces the stream, starting at seconds, paused until Play.
	// Loads are numbered from 1; their events carry that number.
	Load(s Media, at float64)
	// Prepare opens m ahead, paused, for the next Load of its URL to play
	// at once; one at most, about 2 MB. Another Prepare, a Load of another
	// URL, Release and Close drop it, Prepare(Media{}) only that; failing,
	// it is dropped, and its Load opens it anew.
	Prepare(m Media)
	Play()
	Pause()
	Seek(sec float64)
	// SetVolume sets the user's volume, 0 to 1, which the engine scales by
	// the song's loudness.
	SetVolume(v float64)
	// SetInfo describes what plays to Now Playing.
	SetInfo(Info)
	// Release lets go of a paused stream's memory: its download, decoder
	// and output. Position, Duration and Now Playing stay where it was,
	// paused, Seek moving them, until a Load plays on; Play does nothing
	// until then. A stream that plays is kept.
	Release()
	// Position and Duration are in seconds; Duration is 0 until known.
	Position() float64
	Duration() float64
	Close()
}

// Info describes the song playing.
type Info struct {
	Title, Artist, Album string
	// Seconds is the catalog's length, used until the stream reports one.
	Seconds float64
	// ArtURL is the cover's, for MPRIS and Windows' controls; empty
	// without one.
	ArtURL string
}

// Kind is the kind of an Event.
type Kind uint8

// Stream events, then the system's commands (media keys, Now Playing).
// Commands must stay last: IsCommand compares against CommandPlay.
const (
	// StreamReady means the stream loaded: Duration is known and Seek works.
	StreamReady Kind = iota
	// StreamBuffering means playback waits for data; StreamPlaying that it
	// resumed.
	StreamBuffering
	StreamPlaying
	StreamEnded
	// StreamFailed means the stream cannot play; Err says why.
	StreamFailed

	CommandPlay
	CommandPause
	CommandToggle
	CommandNext
	CommandPrev
	// CommandSeek asks to play from At.
	CommandSeek
)

// Event is something an Engine reports.
type Event struct {
	Kind Kind
	// Load numbers the Load the event is about, so events of a replaced
	// stream can be dropped; 0 for a command.
	Load uint64
	Err  error
	// At is CommandSeek's target, in seconds.
	At float64
}

// IsCommand reports whether e is a system command rather than news of the
// stream.
func (e Event) IsCommand() bool { return e.Kind >= CommandPlay }
