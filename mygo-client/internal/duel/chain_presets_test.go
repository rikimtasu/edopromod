package duel

import "testing"

func TestChainPresetsAutoDeclineLogic(t *testing.T) {
	// Verify cycle order
	m := ChainModeAuto
	for _, want := range []string{ChainModeOn, ChainModeSmart, ChainModeOff, ChainModeAuto} {
		m = NextChainMode(m)
		if m != want {
			t.Fatalf("expected NextChainMode -> %q, got %q", want, m)
		}
	}

	oneCard := []CardChoice{{Index: 0, Code: 14558127}}
	optTimedChain := Prompt{Kind: PromptSelectChain, Cancelable: true, SpeCount: 1, Cards: oneCard}
	optUntimedChain := Prompt{Kind: PromptSelectChain, Cancelable: true, SpeCount: 0, Cards: oneCard}
	optEmptyChain := Prompt{Kind: PromptSelectChain, Cancelable: true, SpeCount: 0, Cards: nil}
	optTriggerChain := Prompt{Kind: PromptSelectChain, Cancelable: true, SpeCount: 0x7f, Cards: oneCard}
	forcedChain := Prompt{Kind: PromptSelectChain, Cancelable: false, Forced: true, SpeCount: 1, Cards: oneCard}

	ownTurnTimed := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: optTimedChain}
	ownTurnUntimed := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: optUntimedChain}
	ownTurnEmpty := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: optEmptyChain}
	ownTurnTrigger := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: optTriggerChain}
	ownTurnMidChain := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ChainStack: []ChainLink{{}}, ActivePrompt: optTimedChain}
	oppTurnTimed := &DuelState{LocalPlayer: 0, TurnPlayer: 1, ActivePrompt: optTimedChain}
	oppTurnUntimed := &DuelState{LocalPlayer: 0, TurnPlayer: 1, ActivePrompt: optUntimedChain}
	ownTurnForced := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: forcedChain}

	// Empty chain prompts (count == 0) must ALWAYS be auto-declined in every mode
	for _, mode := range []string{ChainModeAuto, ChainModeOn, ChainModeSmart, ChainModeOff} {
		if !ShouldAutoDeclineChain(mode, ownTurnEmpty) {
			t.Fatalf("expected %s to auto-decline empty chain prompt (0 cards)", mode)
		}
	}

	// Off declines all cancelable chains, never forced chains
	if !ShouldAutoDeclineChain(ChainModeOff, ownTurnTimed) || !ShouldAutoDeclineChain(ChainModeOff, oppTurnTimed) {
		t.Fatalf("expected ChainModeOff to auto-decline optional chains on both turns")
	}
	if ShouldAutoDeclineChain(ChainModeOff, ownTurnForced) {
		t.Fatalf("expected ChainModeOff never to auto-decline non-cancelable forced chains")
	}

	// Auto matches vanilla EDOPro: auto-declines untimed (specount == 0) windows, prompts on timed & trigger windows
	if !ShouldAutoDeclineChain(ChainModeAuto, ownTurnUntimed) || !ShouldAutoDeclineChain(ChainModeAuto, oppTurnUntimed) {
		t.Fatalf("expected ChainModeAuto to auto-decline untimed (specount == 0) chain windows")
	}
	if ShouldAutoDeclineChain(ChainModeAuto, ownTurnTimed) || ShouldAutoDeclineChain(ChainModeAuto, oppTurnTimed) {
		t.Fatalf("expected ChainModeAuto to prompt on timed (specount > 0) chain windows")
	}
	if ShouldAutoDeclineChain(ChainModeAuto, ownTurnTrigger) {
		t.Fatalf("expected ChainModeAuto to prompt on trigger selection (specount == 0x7f)")
	}

	// On (Hold) prompts even on untimed (specount == 0) windows as long as >= 1 card can activate
	if ShouldAutoDeclineChain(ChainModeOn, ownTurnUntimed) || ShouldAutoDeclineChain(ChainModeOn, oppTurnUntimed) {
		t.Fatalf("expected ChainModeOn to prompt on untimed windows when a card is activatable")
	}

	// Smart declines untimed windows AND own-turn open state, prompts on triggers, opponent turn, or active chain
	if !ShouldAutoDeclineChain(ChainModeSmart, ownTurnTimed) {
		t.Fatalf("expected ChainModeSmart to auto-decline optional chain on own open turn")
	}
	if !ShouldAutoDeclineChain(ChainModeSmart, oppTurnUntimed) {
		t.Fatalf("expected ChainModeSmart to auto-decline untimed window on opponent turn")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, ownTurnTrigger) {
		t.Fatalf("expected ChainModeSmart to prompt on trigger selection (specount == 0x7f)")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, ownTurnMidChain) {
		t.Fatalf("expected ChainModeSmart to prompt when a chain is already active")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, oppTurnTimed) {
		t.Fatalf("expected ChainModeSmart to prompt on timed opponent turn window")
	}

	// Going second (LocalPlayer == 1): TurnPlayer is still mapped to local perspective (0 = You, 1 = Opponent)
	secondOwnTurnOpen := &DuelState{LocalPlayer: 1, TurnPlayer: 0, ActivePrompt: optTimedChain}
	secondOppTurnOpen := &DuelState{LocalPlayer: 1, TurnPlayer: 1, ActivePrompt: optTimedChain}
	if !ShouldAutoDeclineChain(ChainModeSmart, secondOwnTurnOpen) {
		t.Fatalf("expected ChainModeSmart to auto-decline optional chain on own open turn when going second")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, secondOppTurnOpen) {
		t.Fatalf("expected ChainModeSmart to prompt on timed opponent turn when going second")
	}
}

func TestHoldBluffOverridesAndRandomDelayChain(t *testing.T) {
	// EffectiveChainMode: Hold A (force) overrides Auto/Smart/Off -> On; Hold S (suppress) overrides Auto/On/Smart -> Off.
	for _, base := range []string{ChainModeAuto, ChainModeOn, ChainModeSmart, ChainModeOff} {
		if got := EffectiveChainMode(base, ChainHoldForce); got != ChainModeOn {
			t.Fatalf("EffectiveChainMode(%q, force) = %q, want %q", base, got, ChainModeOn)
		}
		if got := EffectiveChainMode(base, ChainHoldSuppress); got != ChainModeOff {
			t.Fatalf("EffectiveChainMode(%q, suppress) = %q, want %q", base, got, ChainModeOff)
		}
		if got := EffectiveChainMode(base, ChainHoldNone); got != base {
			t.Fatalf("EffectiveChainMode(%q, none) = %q, want %q", base, got, base)
		}
	}

	// RandomChainDelay stays within [500ms, 2500ms] and varies across samples.
	seen := map[int64]bool{}
	for i := 0; i < 32; i++ {
		d := RandomChainDelay()
		ms := d.Milliseconds()
		if ms < DelayChainMinMs || ms > DelayChainMaxMs {
			t.Fatalf("RandomChainDelay() = %dms, out of [%d, %d]", ms, DelayChainMinMs, DelayChainMaxMs)
		}
		seen[ms] = true
	}
	if len(seen) < 8 {
		t.Fatalf("expected randomized chain delays across 32 draws, got only %d unique values", len(seen))
	}

	// ShouldApplyDelayChain: respects enabled flag, Hold S suppression, and online low-timer safety guard.
	chainState := &DuelState{
		IsOnline:     true,
		TurnTimer:    [2]int{120, 120},
		ActivePrompt: Prompt{Kind: PromptSelectChain, Cancelable: true},
	}
	if !ShouldApplyDelayChain(true, ChainHoldNone, chainState) {
		t.Fatalf("expected delay chain to apply when enabled on online SelectChain with healthy timer")
	}
	if ShouldApplyDelayChain(false, ChainHoldNone, chainState) {
		t.Fatalf("expected delay chain NOT to apply when disabled")
	}
	if ShouldApplyDelayChain(true, ChainHoldSuppress, chainState) {
		t.Fatalf("expected Hold S (suppress) to bypass delay chain for instant silent pass")
	}
	lowTimerState := &DuelState{
		IsOnline:     true,
		TurnTimer:    [2]int{12, 120},
		ActivePrompt: Prompt{Kind: PromptSelectChain, Cancelable: true},
	}
	if ShouldApplyDelayChain(true, ChainHoldNone, lowTimerState) {
		t.Fatalf("expected delay chain to skip when online timer <= 15s to prevent timeout")
	}
	nonChainState := &DuelState{
		IsOnline:     true,
		TurnTimer:    [2]int{120, 120},
		ActivePrompt: Prompt{Kind: PromptSelectPosition},
	}
	if ShouldApplyDelayChain(true, ChainHoldNone, nonChainState) {
		t.Fatalf("expected delay chain NOT to apply on non-chain prompts")
	}

	// Session programmatic controls
	sess := &Session{ChainMode: ChainModeAuto}
	sess.SetDelayChain(true)
	if !sess.GetDelayChain() {
		t.Fatalf("expected GetDelayChain() == true")
	}
	sess.SetChainHoldMode(ChainHoldForce)
	if got := sess.ActiveChainHold(); got != ChainHoldForce {
		t.Fatalf("expected ActiveChainHold() == %q, got %q", ChainHoldForce, got)
	}
	sess.SetChainHoldMode(ChainHoldSuppress)
	if got := sess.ActiveChainHold(); got != ChainHoldSuppress {
		t.Fatalf("expected ActiveChainHold() == %q, got %q", ChainHoldSuppress, got)
	}
	sess.SetChainHoldMode(ChainHoldNone)
	sess.SetChainHoldInputPaused(true)
	if got := sess.ActiveChainHold(); got != ChainHoldNone {
		t.Fatalf("expected paused input to return ChainHoldNone, got %q", got)
	}
}

func TestStartDuelChainModeAndAutoReset(t *testing.T) {
	sess := &Session{ChainMode: ChainModeAuto, State: NewDuelState(nil, "Test", "You", "Opp", 8000)}
	if got := sess.SetStartDuelChainMode(ChainModeOff); got != ChainModeOff {
		t.Fatalf("expected StartDuelChainMode=off, got %q", got)
	}
	if got := sess.GetChainMode(); got != ChainModeOff {
		t.Fatalf("expected initial ChainMode=off before turn 2, got %q", got)
	}

	// Enable Auto-Reset Chain ON: manually toggling ON then triggering reset returns to StartDuelChainMode (off).
	sess.SetAutoResetChainOn(true)
	sess.SetChainMode(ChainModeOn)
	sess.maybeAutoResetChainOnLocked()
	if got := sess.GetChainMode(); got != ChainModeOff {
		t.Fatalf("expected Auto-Reset to return ChainMode to off, got %q", got)
	}

	// When StartDuelChainMode is "on" or "auto", Auto-Reset falls back to "auto" (never loops back to "on").
	sess.SetStartDuelChainMode(ChainModeOn)
	sess.SetChainMode(ChainModeOn)
	sess.maybeAutoResetChainOnLocked()
	if got := sess.GetChainMode(); got != ChainModeAuto {
		t.Fatalf("expected Auto-Reset fallback to auto when StartDuelChainMode=on, got %q", got)
	}

	// When Auto-Reset is disabled, ChainModeOn remains sticky.
	sess.SetAutoResetChainOn(false)
	sess.SetChainMode(ChainModeOn)
	sess.maybeAutoResetChainOnLocked()
	if got := sess.GetChainMode(); got != ChainModeOn {
		t.Fatalf("expected ChainMode to stay on when AutoResetChainOn=false, got %q", got)
	}
}

func TestPickBlindFacedownIndices(t *testing.T) {
	st := NewDuelState(nil, "BlindPick", "You", "Opp", 8000)
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Cancelable: false,
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: 0, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDownAttack},
			{Index: 1, Code: 0, Con: 1, Loc: LocHand, Seq: 1, Pos: PosFaceDownAttack},
			{Index: 2, Code: 0, Con: 1, Loc: LocHand, Seq: 2, Pos: PosFaceDownAttack},
		},
	}
	if _, ok := PickBlindFacedownIndices(false, st); ok {
		t.Fatalf("expected disabled AutoPickBlindFacedown to return false")
	}
	idxs, ok := PickBlindFacedownIndices(true, st)
	if !ok || len(idxs) != 1 || idxs[0] < 0 || idxs[0] > 2 {
		t.Fatalf("expected 1 blind random index in [0..2], got (%v, %v)", idxs, ok)
	}

	// If one card is remembered via KnownZoneCards, do NOT auto-pick blindly!
	st.SetKnownZoneCard(1, LocHand, 1, 10045474)
	if _, ok := PickBlindFacedownIndices(true, st); ok {
		t.Fatalf("expected KnownZoneCard to prevent blind auto-pick")
	}
	st.ClearKnownLocCards(1, LocHand)

	// If any card is visible (Code != 0 and visible), do NOT auto-pick!
	st.ActivePrompt.Cards[0].Code = 89631139
	st.ActivePrompt.Cards[0].Pos = PosFaceUpAttack
	if _, ok := PickBlindFacedownIndices(true, st); ok {
		t.Fatalf("expected visible card to prevent blind auto-pick")
	}

	// Cancelable prompt must never auto-pick.
	st.ActivePrompt.Cards[0].Code = 0
	st.ActivePrompt.Cards[0].Pos = PosFaceDownAttack
	st.ActivePrompt.Cancelable = true
	if _, ok := PickBlindFacedownIndices(true, st); ok {
		t.Fatalf("expected cancelable prompt to prevent blind auto-pick")
	}
}

func TestPickAutoPlaceChoices(t *testing.T) {
	st := NewDuelState(nil, "AutoPlace", "You", "Opp", 8000)
	// MMZ 0..4 all open (bits 0..4 = 0x1F)
	st.ActivePrompt = Prompt{
		Kind:      PromptSelectPlace,
		Min:       1,
		Max:       1,
		PlaceMask: 0x0000001F,
	}
	if _, ok := PickAutoPlaceChoices(false, true, false, st); ok {
		t.Fatalf("expected autoMonster=false to skip MMZ placement")
	}
	choices, ok := PickAutoPlaceChoices(true, false, false, st)
	if !ok || len(choices) != 1 || choices[0].Loc != LocMZone || choices[0].Seq != 2 {
		t.Fatalf("expected center MMZ (seq=2), got (%+v, %v)", choices, ok)
	}

	// STZ 0..4 open (bits 8..12 = 0x1F00)
	st.ActivePrompt.PlaceMask = 0x00001F00
	choices, ok = PickAutoPlaceChoices(false, true, false, st)
	if !ok || len(choices) != 1 || choices[0].Loc != LocSZone || choices[0].Seq != 2 {
		t.Fatalf("expected center STZ (seq=2), got (%+v, %v)", choices, ok)
	}

	// Disfield (zone lock) must NEVER auto-place.
	st.ActivePrompt.IsDisfield = true
	if _, ok := PickAutoPlaceChoices(true, true, false, st); ok {
		t.Fatalf("expected IsDisfield=true to block auto-placement")
	}
	st.ActivePrompt.IsDisfield = false

	// Opponent zone mask (bits 16..31) must NEVER auto-place.
	st.ActivePrompt.PlaceMask = 0x001F0000
	if _, ok := PickAutoPlaceChoices(true, true, false, st); ok {
		t.Fatalf("expected opponent zone mask to block auto-placement")
	}

	// Session setters round-trip.
	sess := &Session{}
	sess.SetMouseHoldChain(true)
	sess.SetAutoPickBlindFacedown(true)
	sess.SetAutoPlace(true, false, true)
	m, sz, r := sess.GetAutoPlace()
	if !m || sz || !r {
		t.Fatalf("expected GetAutoPlace()=(true, false, true), got (%v, %v, %v)", m, sz, r)
	}
}
