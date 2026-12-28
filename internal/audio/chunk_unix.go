//go:build unix

package audio

import "golang.org/x/sys/unix"

// newChunk maps a chunk outside the Go heap, which would grow by half as
// much again, and keep it on macOS (docs/performance.md#what-macos-keeps).
func newChunk() []byte {
	b, err := unix.Mmap(-1, 0, chunkSize, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
	if err != nil {
		return make([]byte, 0, chunkSize)
	}
	return b[:0]
}

// freeChunk returns c to the system: nothing may read it after.
func freeChunk(c []byte) {
	// It fails only for a chunk newChunk made on the heap.
	_ = unix.Munmap(c[:chunkSize])
}
