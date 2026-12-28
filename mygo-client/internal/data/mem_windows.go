//go:build windows

package data

import (
	"runtime/debug"
	"syscall"
)

var (
	modKernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess    = modKernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSet = modKernel32.NewProc("SetProcessWorkingSetSize")
)

// ReleaseUnusedMemory returns freed Go heap spans to the OS and issues a one-shot
// Windows working-set trim after heavy transient loads (CardDB SQLite load, bulk art download)
// so idle RAM reflects live heap usage without polling or GC thrashing.
func ReleaseUnusedMemory() {
	debug.FreeOSMemory()
	h, _, _ := procGetCurrentProcess.Call()
	if h != 0 {
		allOnes := ^uintptr(0)
		_, _, _ = procSetProcessWorkingSet.Call(h, allOnes, allOnes)
	}
}
