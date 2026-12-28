//go:build !darwin

package audio

import mygoaudio "github.com/egoist/mygo/audio"

// mygoOutput mixes through MyGo's audio, on PulseAudio, ALSA or WASAPI.
type mygoOutput struct{ *mygoaudio.Player }

func (o mygoOutput) setVolume(volume, gain float64) { o.SetVolume(volume * gain) }

func (o mygoOutput) onEnd(fn func()) { o.OnEnd(fn) }

// newOutputs returns what makes an engine's outputs.
func newOutputs() func(mygoaudio.Decoder) output {
	// Mixing 250 ms ahead plays on through the moments the system keeps
	// ytmd waiting; plays, pauses and seeks are heard that much later.
	mygoaudio.SetLatency(mygoaudio.LatencyPlayback)
	return func(d mygoaudio.Decoder) output { return mygoOutput{mygoaudio.NewPlayer(d)} }
}
