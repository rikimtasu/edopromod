package duel

import (
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

const (
	ChainModeAuto  = "auto"  // Standard: prompt on optional chains
	ChainModeOn    = "on"    // Hold: always prompt on every legal window
	ChainModeSmart = "smart" // Smart: auto-skip optional chains on own turn when chain is empty; always prompt on opponent turn or active chain
	ChainModeOff   = "off"   // Off: auto-decline all optional cancelable chains

	ChainHoldNone     = ""
	ChainHoldForce    = "force"    // Hold A: temporarily force ChainModeOn (or bluff pause when no response)
	ChainHoldSuppress = "suppress" // Hold S: temporarily force ChainModeOff (silently pass without delay)

	DelayChainMinMs = 500
	DelayChainMaxMs = 2500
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

// NormalizeChainHoldMode validates a temporary hold override ("", "force", "suppress").
func NormalizeChainHoldMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ChainHoldForce:
		return ChainHoldForce
	case ChainHoldSuppress:
		return ChainHoldSuppress
	default:
		return ChainHoldNone
	}
}

// EffectiveChainMode resolves the active chain mode after applying Hold A (force) / Hold S (suppress).
func EffectiveChainMode(baseMode, holdMode string) string {
	switch NormalizeChainHoldMode(holdMode) {
	case ChainHoldForce:
		return ChainModeOn
	case ChainHoldSuppress:
		return ChainModeOff
	default:
		return NormalizeChainMode(baseMode)
	}
}

// RandomChainDelay returns a human-like randomized delay in [500ms, 2500ms] matching YGO Omega's Delay Chain.
func RandomChainDelay() time.Duration {
	span := DelayChainMaxMs - DelayChainMinMs + 1
	return time.Duration(DelayChainMinMs+rand.IntN(span)) * time.Millisecond
}

// ShouldApplyDelayChain reports whether an auto-declined chain prompt should wait a randomized
// anti-tell delay before responding. Suppressed immediately by Hold S or low online turn timer.
func ShouldApplyDelayChain(delayEnabled bool, holdMode string, st *DuelState) bool {
	if !delayEnabled || NormalizeChainHoldMode(holdMode) == ChainHoldSuppress || st == nil {
		return false
	}
	if st.ActivePrompt.Kind != PromptSelectChain {
		return false
	}
	// Never risk timing out in an online match when turn timer is critically low.
	if st.IsOnline && st.TurnTimer[0] > 0 && st.TurnTimer[0] <= 15 {
		return false
	}
	return true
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

// AutoResetTargetChainMode returns the fallback ChainMode when Auto-Reset returns from Chain ON.
func AutoResetTargetChainMode(startMode string) string {
	switch NormalizeChainMode(startMode) {
	case ChainModeOff:
		return ChainModeOff
	case ChainModeSmart:
		return ChainModeSmart
	default:
		return ChainModeAuto
	}
}

// PickBlindFacedownIndices returns randomly selected, sorted card indices when the active prompt
// is a blind face-down pick (all candidate cards hidden and not in KnownZoneCards, non-cancelable,
// exact Min == Max > 0). Returns (nil, false) whenever the player has meaningful visible information.
func PickBlindFacedownIndices(enabled bool, st *DuelState) ([]int, bool) {
	if !enabled || st == nil {
		return nil, false
	}
	pr := st.ActivePrompt
	if pr.Kind != PromptSelectCard || pr.Cancelable || pr.Min <= 0 || pr.Min != pr.Max {
		return nil, false
	}
	if len(pr.Cards) < pr.Min {
		return nil, false
	}
	for _, c := range pr.Cards {
		if c.Code != 0 && st.IsCardVisibleToLocal(c.Con, c.Loc, c.Seq, c.Pos) {
			return nil, false
		}
		if st.KnownZoneCard(c.Con, c.Loc, c.Seq) != 0 {
			return nil, false
		}
	}
	perm := rand.Perm(len(pr.Cards))[:pr.Min]
	sort.Ints(perm)
	return perm, true
}

// PickAutoPlaceChoices selects legal open board zone(s) for PromptSelectPlace when AutoMonsterPlace
// and/or AutoSTPlace are enabled. Never triggers for MsgSelectDisfield or opponent field placements.
func PickAutoPlaceChoices(autoMonster, autoST, randomize bool, st *DuelState) ([]PlaceChoice, bool) {
	if (!autoMonster && !autoST) || st == nil {
		return nil, false
	}
	pr := st.ActivePrompt
	if pr.Kind != PromptSelectPlace || pr.IsDisfield || pr.Min <= 0 {
		return nil, false
	}
	mask := pr.PlaceMask
	// Never auto-place onto opponent zones (e.g. Kaiju / Lava Golem / Iblee).
	if mask&0xFFFF0000 != 0 {
		return nil, false
	}
	mzMask := mask & 0x007F        // bits 0..4 MMZ, 5..6 EMZ
	szMask := (mask >> 8) & 0x003F // bits 0..4 STZ, 5 Field
	if mzMask == 0 && szMask == 0 {
		return nil, false
	}
	if mzMask != 0 && !autoMonster {
		return nil, false
	}
	if szMask != 0 && !autoST {
		return nil, false
	}

	var candidates []PlaceChoice
	if mzMask != 0 {
		// Center-out order for Main Monster Zones, then EMZ.
		for _, seq := range []int{2, 1, 3, 0, 4, 5, 6} {
			if mzMask&(1<<uint(seq)) != 0 {
				candidates = append(candidates, PlaceChoice{Con: 0, Loc: LocMZone, Seq: seq})
			}
		}
	}
	if szMask != 0 {
		// Center-out order for Spell/Trap Zones, then Field Zone.
		for _, seq := range []int{2, 1, 3, 0, 4, 5} {
			if szMask&(1<<uint(seq)) != 0 {
				candidates = append(candidates, PlaceChoice{Con: 0, Loc: LocSZone, Seq: seq})
			}
		}
	}
	if len(candidates) < pr.Min {
		return nil, false
	}
	if randomize && len(candidates) > 1 {
		rand.Shuffle(len(candidates), func(i, j int) {
			candidates[i], candidates[j] = candidates[j], candidates[i]
		})
	}
	return candidates[:pr.Min], true
}

// ShouldAutoPassSelfChain reports whether an optional chain prompt should be auto-declined
// because the current top chain link belongs to the local player (self-chaining) and every
// activatable card in the prompt is in the player's Per-Card Self-Chain Blacklist.
func ShouldAutoPassSelfChain(st *DuelState, blacklist map[uint32]bool) bool {
	if st == nil || len(blacklist) == 0 {
		return false
	}
	pr := st.ActivePrompt
	if pr.Kind != PromptSelectChain || !pr.Cancelable || pr.Forced || len(pr.Cards) == 0 {
		return false
	}
	if len(st.ChainStack) == 0 {
		return false
	}
	top := st.ChainStack[len(st.ChainStack)-1]
	// Only suppress chaining to our own chain link (Con == 0 in local perspective).
	if top.Con != 0 {
		return false
	}
	for _, c := range pr.Cards {
		if c.Code == 0 || !blacklist[c.Code] {
			return false
		}
	}
	return true
}

// PickSingleTargetAutoSkip returns [0..Min-1] when 1-Target Auto-Skip is enabled and the active
// prompt is a mandatory (non-cancelable) card or tribute selection with exact Min == Max == len(Cards)
// (i.e. zero player choice because only 1 exact legal target set exists).
func PickSingleTargetAutoSkip(enabled bool, st *DuelState) ([]int, bool) {
	if !enabled || st == nil {
		return nil, false
	}
	pr := st.ActivePrompt
	if pr.Cancelable || pr.Min <= 0 || pr.Min != pr.Max {
		return nil, false
	}
	if pr.Kind != PromptSelectCard && pr.Kind != PromptSelectTribute {
		return nil, false
	}
	if len(pr.Cards) != pr.Min {
		return nil, false
	}
	idxs := make([]int, pr.Min)
	for i := range idxs {
		idxs[i] = i
	}
	return idxs, true
}

