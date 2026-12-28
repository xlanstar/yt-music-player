//go:build !darwin

package main

// maxProcs caps ytmd's GOMAXPROCS: each P more costs memory and saves no
// CPU; 4 keep MyGo's output fed under 8 busy goroutines, where 2 underrun
// (docs/performance.md).
const maxProcs = 4
