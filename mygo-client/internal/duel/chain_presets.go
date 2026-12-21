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
// Mirrors official EDOPro's MSG_SELECT_CHAIN timing logic (specount == 0 or count == 0).
func ShouldAutoDeclineChain(mode string, st *DuelState) bool {
	if st == nil || st.ActivePrompt.Kind != PromptSelectChain || !st.ActivePrompt.Cancelable || st.ActivePrompt.Forced {
		return false
	}
	count := len(st.ActivePrompt.Cards)
	speCount := st.ActivePrompt.SpeCount
	selectTrigger := speCount == 0x7f

	// Never pop up an empty "Activate a card effect in Chain?" modal with 0 activatable cards.
	if count == 0 {
		return true
	}

	switch NormalizeChainMode(mode) {
	case ChainModeOff:
		return true
	case ChainModeOn:
		// Hold / Always Chain: prompt on every legal timing window with at least 1 card.
		return false
	case ChainModeAuto:
		// Official EDOPro Auto behavior: auto-decline non-timed priority windows (specount == 0)
		// unless selecting triggers (specount == 0x7f) or forced.
		return !selectTrigger && speCount == 0
	case ChainModeSmart:
		// Auto-decline non-timed windows AND own-turn open game state (no active chain),
		// while always prompting on triggers, opponent turn, or active chain.
		if !selectTrigger && speCount == 0 {
			return true
		}
		return !selectTrigger && st.TurnPlayer == 0 && len(st.ChainStack) == 0
	default:
		return false
	}
}
