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
