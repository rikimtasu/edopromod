package duel

import "strings"

const (
	ChainModeAuto  = "auto"  // Standard: prompt on optional chains
	ChainModeOn    = "on"    // Hold: always prompt on every legal window
	ChainModeSmart = "smart" // Smart: auto-skip optional chains on own turn when chain is empty; always prompt on opponent turn or active chain
	ChainModeOff   = "off"   // Off: auto-decline all optional cancelable chains
)

// NormalizeChainMode validates a chain mode string, defaulting to ChainModeAuto.
func NormalizeChainMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ChainModeOn:
		return ChainModeOn
	case ChainModeSmart:
		return ChainModeSmart
	case ChainModeOff:
		return ChainModeOff
	default:
		return ChainModeAuto
	}
}

// NextChainMode cycles Auto -> On -> Smart -> Off -> Auto.
func NextChainMode(mode string) string {
	switch NormalizeChainMode(mode) {
	case ChainModeAuto:
		return ChainModeOn
	case ChainModeOn:
		return ChainModeSmart
	case ChainModeSmart:
		return ChainModeOff
	default:
		return ChainModeAuto
	}
}

// ShouldAutoDeclineChain reports whether an optional chain prompt should be auto-declined
// under the active chain preset without interrupting the player.
func ShouldAutoDeclineChain(mode string, st *DuelState) bool {
	if st == nil || st.ActivePrompt.Kind != PromptSelectChain || !st.ActivePrompt.Cancelable {
		return false
	}
	switch NormalizeChainMode(mode) {
	case ChainModeOff:
		return true
	case ChainModeSmart:
		// TurnPlayer is already mapped to local perspective (0 = You, 1 = Opponent).
		// Skip self-pings during your own open game state, but always prompt on opponent's turn or mid-chain.
		return st.TurnPlayer == 0 && len(st.ChainStack) == 0
	default:
		return false
	}
}
