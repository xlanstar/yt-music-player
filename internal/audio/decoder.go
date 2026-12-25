package audio

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"
)

// trackedDecoder is a decoder of any format as the engine plays it: it tracks
// how far it decoded, reports its first error and closes its source. MyGo calls
// Read, SetPosition and Close from one goroutine at a time; decodedTo and
// atEnd are read from others.
type trackedDecoder struct {
	mygoaudio.Decoder
	src            io.Closer
	rate, channels int

	// decoded is the frame after the last Read gave, counted on from where
	// SetPosition moved, as MyGo counts its position, even where the first
	// frame decoded lies past it; atEnd, that Read gave the last.
	decoded atomic.Int64
	atEnd   atomic.Bool
	errOnce sync.Once
	onErr   func(error)
}

// newTrackedDecoder wraps d, which reads src; onErr hears of the first error
// that ends the stream early, from MyGo's decoding goroutine.
func newTrackedDecoder(d mygoaudio.Decoder, src io.Closer, onErr func(error)) *trackedDecoder {
	return &trackedDecoder{Decoder: d, src: src, rate: d.SampleRate(), channels: d.Channels(), onErr: onErr}
}

// decodedTo is the position after the last frame Read gave.
func (d *trackedDecoder) decodedTo() time.Duration {
	return seconds(float64(d.decoded.Load()) / float64(d.rate))
}

func (d *trackedDecoder) Read(buf []float32) (int, error) {
	n, err := d.Decoder.Read(buf)
	d.decoded.Add(int64(n / d.channels))
	switch {
	case errors.Is(err, io.EOF):
		d.atEnd.Store(true)
	case err != nil:
		d.reportErr(err)
	}
	return n, err
}

func (d *trackedDecoder) SetPosition(frame int64) error {
	if err := d.Decoder.SetPosition(frame); err != nil {
		// MyGo ends the stream where it cannot seek: as an error, not an
		// end.
		d.reportErr(err)
		return err
	}
	d.decoded.Store(frame)
	d.atEnd.Store(false)
	return nil
}

func (d *trackedDecoder) reportErr(err error) {
	d.errOnce.Do(func() { d.onErr(err) })
}

// Close closes the source, so that a read waiting on it returns.
func (d *trackedDecoder) Close() error { return d.src.Close() }
