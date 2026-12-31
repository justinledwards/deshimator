package solver

import "runtime"

// A browser worker runs the solver synchronously and WASM linear memory
// cannot shrink. Collect dead stage-local maps and trees before starting
// another large stage. This compiles away in native builds.
func sourceWorkingSetBoundary() {
	if runtime.GOARCH != "wasm" {
		return
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	if stats.HeapAlloc > 64<<20 {
		runtime.GC()
	}
}
