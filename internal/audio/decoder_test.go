package audio

import (
	"errors"
	"io"
	"testing"
	"time"
)

// scriptedDecoder is mono at 8 kHz: it gives frames, then err.
type scriptedDecoder struct {
	frames  int
	err     error
	seekErr error
}

func (d *scriptedDecoder) SampleRate() int { return 8000 }
func (d *scriptedDecoder) Channels() int   { return 1 }
func (d *scriptedDecoder) Len() int64      { return -1 }

func (d *scriptedDecoder) Read(buf []float32) (int, error) {
	if d.frames == 0 {
		return 0, d.err
	}
	n := min(d.frames, len(buf))
	d.frames -= n
	return n, nil
}

func (d *scriptedDecoder) SetPosition(int64) error { return d.seekErr }

type closeCounter int

func (c *closeCounter) Close() error {
	*c++
	return nil
}

func TestTrackedDecoder(t *testing.T) {
	errRead, errSeek := errors.New("read"), errors.New("seek")
	inner := &scriptedDecoder{frames: 1200, err: io.EOF}
	var closed closeCounter
	var reported []error
	d := newTrackedDecoder(inner, &closed, func(err error) { reported = append(reported, err) })
	buf := make([]float32, 800)
	read := func(wantN int, wantErr error, wantTo time.Duration, wantAtEnd bool) {
		t.Helper()
		n, err := d.Read(buf)
		if n != wantN || !errors.Is(err, wantErr) || d.decodedTo() != wantTo || d.atEnd.Load() != wantAtEnd {
			t.Errorf("read %d, %v; decoded to %v, at the end %v", n, err, d.decodedTo(), d.atEnd.Load())
		}
	}
	read(800, nil, 100*time.Millisecond, false)
	read(400, nil, 150*time.Millisecond, false)
	read(0, io.EOF, 150*time.Millisecond, true)
	if err := d.SetPosition(16000); err != nil || d.decodedTo() != 2*time.Second || d.atEnd.Load() {
		t.Errorf("sought: %v; decoded to %v, at the end %v", err, d.decodedTo(), d.atEnd.Load())
	}
	inner.frames, inner.err = 800, errRead
	read(800, nil, 2100*time.Millisecond, false)
	if len(reported) != 0 {
		t.Errorf("reported %v before an error", reported)
	}
	read(0, errRead, 2100*time.Millisecond, false)
	read(0, errRead, 2100*time.Millisecond, false)
	inner.seekErr = errSeek
	if err := d.SetPosition(0); !errors.Is(err, errSeek) {
		t.Errorf("seek: %v", err)
	}
	if len(reported) != 1 || !errors.Is(reported[0], errRead) {
		t.Errorf("reported %v, want the first error once", reported)
	}
	if err := d.Close(); err != nil || closed != 1 {
		t.Errorf("Close: %v, the source closed %d times", err, closed)
	}
}

// A seek that fails ends the stream at MyGo: the engine hears of it.
func TestTrackedDecoderReportsSeeks(t *testing.T) {
	errSeek := errors.New("seek")
	var got error
	d := newTrackedDecoder(&scriptedDecoder{seekErr: errSeek}, io.NopCloser(nil), func(err error) { got = err })
	if err := d.SetPosition(8000); !errors.Is(err, errSeek) || !errors.Is(got, errSeek) {
		t.Errorf("SetPosition %v, reported %v", err, got)
	}
}
