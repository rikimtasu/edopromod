//go:build windows

package duel

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	user32HoldDLL           = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState    = user32HoldDLL.NewProc("GetAsyncKeyState")
	procGetForegroundWindow = user32HoldDLL.NewProc("GetForegroundWindow")
	procGetWindowThreadPID  = user32HoldDLL.NewProc("GetWindowThreadProcessId")
	currentProcessIDCached  = uint32(os.Getpid())
)

const (
	vkRButton  = 0x02 // Right Mouse Button (hold to suppress chains)
	vkMButton  = 0x04 // Middle Mouse Button (hold to force chains)
	vkXButton1 = 0x05 // Side Mouse Button 1 (hold to force chains)
	vkKeyA     = 0x41
	vkKeyS     = 0x53
	vkControl  = 0x11
	vkMenu     = 0x12 // Alt
)

func isKeyHeldWin(vk uintptr) bool {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	return (uint16(r) & 0x8000) != 0
}

func isCurrentProcessForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var pid uint32
	_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid == currentProcessIDCached
}

// PollPhysicalChainHold checks whether the user is physically holding A (force chain / bluff)
// or S (suppress optional chains) while this application window is focused.
// Modifier combos (Ctrl+A, Ctrl+S, Alt+A/S) are ignored.
func PollPhysicalChainHold() string {
	return PollPhysicalChainHoldWithMouse(false)
}

// PollPhysicalChainHoldWithMouse checks keyboard A/S holds and, when mouseEnabled is true,
// Right Mouse Button (suppress optional chains) and Middle/Side Mouse Button (force/bluff chain).
func PollPhysicalChainHoldWithMouse(mouseEnabled bool) string {
	if !isCurrentProcessForeground() {
		return ChainHoldNone
	}
	if isKeyHeldWin(vkControl) || isKeyHeldWin(vkMenu) {
		return ChainHoldNone
	}
	if isKeyHeldWin(vkKeyA) {
		return ChainHoldForce
	}
	if isKeyHeldWin(vkKeyS) {
		return ChainHoldSuppress
	}
	if mouseEnabled {
		if isKeyHeldWin(vkMButton) || isKeyHeldWin(vkXButton1) {
			return ChainHoldForce
		}
		if isKeyHeldWin(vkRButton) {
			return ChainHoldSuppress
		}
	}
	return ChainHoldNone
}
