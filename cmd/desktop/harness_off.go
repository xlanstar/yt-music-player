//go:build !memprof

package main

import "github.com/egoist/mygo"

func harness(*app, *mygo.Window) {
	// Only memprof builds drive the app and measure it.
}
