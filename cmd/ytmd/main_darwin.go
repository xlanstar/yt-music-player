package main

import "runtime"

// maxProcs caps ytmd's GOMAXPROCS: each P more costs memory and saves no
// CPU, and 2 keep the audio's second fed (docs/performance.md).
const maxProcs = 2

// init keeps main on the main thread, whose run loop the media controls
// need (daemon.RunMain).
func init() { runtime.LockOSThread() }
