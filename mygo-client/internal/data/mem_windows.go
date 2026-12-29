//go:build windows

package data

import "runtime/debug"

// ReleaseUnusedMemory returns freed Go heap spans to the OS after heavy transient loads
// (CardDB SQLite load, bulk art download) without evicting active UI/code pages via
// SetProcessWorkingSetSize (which caused soft page-fault stutter on startup).
func ReleaseUnusedMemory() {
	debug.FreeOSMemory()
}
