//go:build !windows

package data

import "runtime/debug"

// ReleaseUnusedMemory returns freed Go heap spans to the OS after heavy transient loads.
func ReleaseUnusedMemory() {
	debug.FreeOSMemory()
}
