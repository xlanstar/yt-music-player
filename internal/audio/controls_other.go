//go:build !darwin && !linux && !(windows && (amd64 || arm64))

package audio

// newControls has no media controls to give here.
func newControls(func(Event)) controls { return noControls{} }
