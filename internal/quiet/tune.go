package quiet

import (
	"os"
	"runtime"
	"runtime/debug"
)

// Tune sets GOGC to gcPercent, unless 0, and lowers GOMAXPROCS to
// maxProcs, each unless the environment sets it, to compare. Called first
// in main: the Ps the runtime made before stay allocated.
func Tune(gcPercent, maxProcs int) {
	if gcPercent > 0 && os.Getenv("GOGC") == "" {
		debug.SetGCPercent(gcPercent)
	}
	if n := procs(os.Getenv("GOMAXPROCS"), runtime.GOMAXPROCS(0), maxProcs); n > 0 {
		runtime.GOMAXPROCS(n)
	}
}

// procs is the GOMAXPROCS to set, 0 for none: setting one ends the
// runtime's updates to its default, so only to lower it, unless the
// environment set one.
func procs(env string, current, maxProcs int) int {
	if env != "" || current <= maxProcs {
		return 0
	}
	return maxProcs
}
