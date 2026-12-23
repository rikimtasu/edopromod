//go:build !windows

package duel

// PollPhysicalChainHold is a no-op on non-Windows platforms; use Session.SetChainHoldMode.
func PollPhysicalChainHold() string {
	return ChainHoldNone
}

// PollPhysicalChainHoldWithMouse is a no-op on non-Windows platforms; use Session.SetChainHoldMode.
func PollPhysicalChainHoldWithMouse(mouseEnabled bool) string {
	return ChainHoldNone
}
