package audio

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	// queueBuffers of bufferTime each are what the system holds: a wake-up
	// each, where MyGo's take one every 10.7 ms (docs/performance.md#the-output-on-macos).
	queueBuffers = 4
	bufferTime   = 250 * time.Millisecond

	formatLinearPCM    = 0x6C70636D // 'lpcm'
	formatFlagIsFloat  = 1
	paramVolume        = 1
	paramVolumeRamp    = 4
	systemObject       = 1
	propertyPowerHint  = 0x706F7768 // 'powh'
	propertyScopeGlob  = 0x676C6F62 // 'glob'
	favorSavingPower   = 1
	bytesPerSample     = 4
	timeStampHasSample = 1
)

// systemQueue is an Audio Queue on the default output, which it follows.
// Its callback is dispatch_semaphore_signal, the semaphore its user data,
// so no Go runs on the system's threads: the queue plays buffers in order,
// and each signal frees the oldest.
type systemQueue struct {
	ref, played uintptr
	buffers     [queueBuffers]*queueBuffer
	// next is the buffer to fill, isFree once its last signal came; queued
	// counts the pushes not yet known played.
	next, queued int

	// args, stamp and start are what C reads and writes, here so that no
	// call allocates.
	args         [10]uintptr
	stamp, begin timeStamp
}

// queueBuffer is AudioQueueBuffer.
type queueBuffer struct {
	capacity uint32
	data     unsafe.Pointer
	byteSize uint32
	_        uintptr
	_        uint32
	_        uintptr
	_        uint32
}

// timeStamp is AudioTimeStamp.
type timeStamp struct {
	sampleTime float64
	_          [6]uint64
	flags, _   uint32
}

// streamFormat is AudioStreamBasicDescription.
type streamFormat struct {
	sampleRate                                       float64
	id, flags, packetBytes, packetFrames, frameBytes uint32
	channels, sampleBits, _                          uint32
}

var (
	queueNew       func(format *streamFormat, callback, user, runLoop, mode uintptr, flags uint32, out *uintptr) int32
	queueAllocate  func(q uintptr, size uint32, out **queueBuffer) int32
	queueStart     func(q, at uintptr) int32
	queueStop      func(q uintptr, isImmediate bool) int32
	queueDispose   func(q uintptr, isImmediate bool) int32
	queueParameter func(q uintptr, id uint32, value float32) int32
	setProperty    func(object uint32, address *[3]uint32, qualifierSize uint32, qualifier uintptr, size uint32, data *uint32) int32

	// Called while a song plays, without allocating (call).
	queueEnqueue, queueTime, queueReset             uintptr
	semaphoreCreate, semaphoreWait, semaphoreSignal uintptr
	dispatchRelease                                 uintptr
)

var loadAudioToolbox = sync.OnceValue(func() error {
	toolbox, err := purego.Dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	coreAudio, err := purego.Dlopen("/System/Library/Frameworks/CoreAudio.framework/CoreAudio", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		lib  uintptr
		name string
		fn   any
		at   *uintptr
	}{
		{lib: toolbox, name: "AudioQueueNewOutput", fn: &queueNew},
		{lib: toolbox, name: "AudioQueueAllocateBuffer", fn: &queueAllocate},
		{lib: toolbox, name: "AudioQueueStart", fn: &queueStart},
		{lib: toolbox, name: "AudioQueueStop", fn: &queueStop},
		{lib: toolbox, name: "AudioQueueDispose", fn: &queueDispose},
		{lib: toolbox, name: "AudioQueueSetParameter", fn: &queueParameter},
		{lib: coreAudio, name: "AudioObjectSetPropertyData", fn: &setProperty},
		{lib: toolbox, name: "AudioQueueEnqueueBufferWithParameters", at: &queueEnqueue},
		{lib: toolbox, name: "AudioQueueGetCurrentTime", at: &queueTime},
		{lib: toolbox, name: "AudioQueueReset", at: &queueReset},
		{lib: purego.RTLD_DEFAULT, name: "dispatch_semaphore_create", at: &semaphoreCreate},
		{lib: purego.RTLD_DEFAULT, name: "dispatch_semaphore_wait", at: &semaphoreWait},
		{lib: purego.RTLD_DEFAULT, name: "dispatch_semaphore_signal", at: &semaphoreSignal},
		{lib: purego.RTLD_DEFAULT, name: "dispatch_release", at: &dispatchRelease},
	} {
		sym, err := purego.Dlsym(f.lib, f.name)
		if err != nil {
			return err
		}
		if f.fn != nil {
			purego.RegisterFunc(f.fn, sym)
		} else {
			*f.at = sym
		}
	}
	// The device then asks for 85 ms at a time, not 11: a third of the
	// output's CPU. Refused, it only costs more.
	hint := uint32(favorSavingPower)
	setProperty(systemObject, &[3]uint32{propertyPowerHint, propertyScopeGlob, 0}, 0, 0, uint32(unsafe.Sizeof(hint)), &hint)
	return nil
})

// openSystemQueue returns a queue of f's samples, silent until started.
func openSystemQueue(f format) (queue, error) {
	if err := loadAudioToolbox(); err != nil {
		return nil, err
	}
	channels := uint32(f.channels) //nolint:gosec // one or two
	frameBytes := channels * bytesPerSample
	desc := streamFormat{
		sampleRate: float64(f.rate), id: formatLinearPCM, flags: formatFlagIsFloat,
		packetBytes: frameBytes, packetFrames: 1, frameBytes: frameBytes,
		channels: channels, sampleBits: 8 * bytesPerSample,
	}
	q := &systemQueue{}
	q.played = q.call(semaphoreCreate, 0)
	if st := queueNew(&desc, semaphoreSignal, q.played, 0, 0, 0, &q.ref); st != 0 {
		q.call(dispatchRelease, q.played)
		return nil, osError("AudioQueueNewOutput", st)
	}
	size := uint32(f.frames(bufferTime)) * frameBytes //nolint:gosec // 96 KB of stereo at 48 kHz
	for i := range q.buffers {
		if st := queueAllocate(q.ref, size, &q.buffers[i]); st != 0 {
			q.close()
			return nil, osError("AudioQueueAllocateBuffer", st)
		}
	}
	return q, nil
}

// osError is a call the system refused.
func osError(name string, status int32) error {
	return fmt.Errorf("audio: %s: OSStatus %d", name, status)
}

// call calls C without allocating, as functions RegisterFunc made do;
// pointers among args are to C's memory or into q.
func (q *systemQueue) call(fn uintptr, args ...uintptr) uintptr {
	n := copy(q.args[:], args)
	r, _, _ := purego.SyscallN(fn, q.args[:n]...)
	return r
}

// status is call for functions returning an OSStatus.
func (q *systemQueue) status(fn uintptr, args ...uintptr) int32 {
	return int32(q.call(fn, args...)) //nolint:gosec // its 32 bits
}

// held counts the buffers the device has yet to take.
func (q *systemQueue) held() int {
	for q.queued > 0 && q.call(semaphoreWait, q.played, 0) == 0 {
		q.queued--
	}
	return q.queued
}

func (q *systemQueue) isEmpty() bool { return q.held() == 0 }

func (q *systemQueue) buffer() []float32 {
	if q.held() == queueBuffers {
		return nil
	}
	b := q.buffers[q.next]
	return unsafe.Slice((*float32)(b.data), b.capacity/bytesPerSample)
}

func (q *systemQueue) push(samples int) (int64, error) {
	b := q.buffers[q.next]
	b.byteSize = uint32(samples * bytesPerSample) //nolint:gosec // within the buffer's capacity
	q.begin = timeStamp{}
	if st := q.status(queueEnqueue, q.ref, uintptr(unsafe.Pointer(b)), 0, 0, 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&q.begin))); st != 0 {
		return 0, osError("AudioQueueEnqueueBuffer", st)
	}
	q.next = (q.next + 1) % queueBuffers
	q.queued++
	return int64(q.begin.sampleTime), nil
}

func (q *systemQueue) start() error {
	if st := queueStart(q.ref, 0); st != 0 {
		return osError("AudioQueueStart", st)
	}
	return nil
}

func (q *systemQueue) flush() { q.call(queueReset, q.ref) }

func (q *systemQueue) now() (int64, bool) {
	st := q.status(queueTime, q.ref, 0, uintptr(unsafe.Pointer(&q.stamp)), 0)
	return int64(q.stamp.sampleTime), st == 0 && q.stamp.flags&timeStampHasSample != 0
}

func (q *systemQueue) setVolume(v float64, ramp time.Duration) {
	queueParameter(q.ref, paramVolumeRamp, float32(ramp.Seconds()))
	queueParameter(q.ref, paramVolume, float32(v))
}

// close is synchronous: no callback runs once it returns.
func (q *systemQueue) close() {
	queueStop(q.ref, true)
	queueDispose(q.ref, true)
	q.call(dispatchRelease, q.played)
}
