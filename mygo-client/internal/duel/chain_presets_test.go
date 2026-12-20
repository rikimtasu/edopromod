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

	optChain := Prompt{Kind: PromptSelectChain, Cancelable: true}
	forcedChain := Prompt{Kind: PromptSelectChain, Cancelable: false}

	ownTurnOpen := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: optChain}
	ownTurnMidChain := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ChainStack: []ChainLink{{}}, ActivePrompt: optChain}
	oppTurnOpen := &DuelState{LocalPlayer: 0, TurnPlayer: 1, ActivePrompt: optChain}
	ownTurnForced := &DuelState{LocalPlayer: 0, TurnPlayer: 0, ActivePrompt: forcedChain}

	// Off declines all cancelable chains, never forced chains
	if !ShouldAutoDeclineChain(ChainModeOff, ownTurnOpen) || !ShouldAutoDeclineChain(ChainModeOff, oppTurnOpen) {
		t.Fatalf("expected ChainModeOff to auto-decline optional chains on both turns")
	}
	if ShouldAutoDeclineChain(ChainModeOff, ownTurnForced) {
		t.Fatalf("expected ChainModeOff never to auto-decline non-cancelable forced chains")
	}

	// Smart declines own-turn open state only, prompts on opponent turn or active chain
	if !ShouldAutoDeclineChain(ChainModeSmart, ownTurnOpen) {
		t.Fatalf("expected ChainModeSmart to auto-decline optional chain on own open turn")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, ownTurnMidChain) {
		t.Fatalf("expected ChainModeSmart to prompt when a chain is already active")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, oppTurnOpen) {
		t.Fatalf("expected ChainModeSmart to prompt on opponent turn")
	}

	// Going second (LocalPlayer == 1): TurnPlayer is still mapped to local perspective (0 = You, 1 = Opponent)
	secondOwnTurnOpen := &DuelState{LocalPlayer: 1, TurnPlayer: 0, ActivePrompt: optChain}
	secondOppTurnOpen := &DuelState{LocalPlayer: 1, TurnPlayer: 1, ActivePrompt: optChain}
	if !ShouldAutoDeclineChain(ChainModeSmart, secondOwnTurnOpen) {
		t.Fatalf("expected ChainModeSmart to auto-decline optional chain on own open turn when going second")
	}
	if ShouldAutoDeclineChain(ChainModeSmart, secondOppTurnOpen) {
		t.Fatalf("expected ChainModeSmart to prompt on opponent turn when going second")
	}

	// Auto and On never auto-decline
	if ShouldAutoDeclineChain(ChainModeAuto, ownTurnOpen) || ShouldAutoDeclineChain(ChainModeOn, ownTurnOpen) {
		t.Fatalf("expected Auto and On never to auto-decline")
	}
}
