package views

import (
	"testing"

	"edopromod/mygo-client/internal/duel"
)

func TestStablePromptChoicesKeepEngineIndicesInVisualOrder(t *testing.T) {
	choices := []duel.CardChoice{
		{Index: 1, Code: 20, Seq: 6},
		{Index: 0, Code: 10, Seq: 5},
	}
	got := stablePromptChoices(choices)
	if got[0].Index != 0 || got[0].Code != 10 || got[1].Index != 1 || got[1].Code != 20 {
		t.Fatalf("choices not ordered by stable engine index: %+v", got)
	}
	if choices[0].Index != 1 {
		t.Fatalf("stablePromptChoices mutated prompt choices: %+v", choices)
	}
}

func TestSelectedAttackActionUsesChosenAttacker(t *testing.T) {
	st := duel.NewDuelState(nil, "test", "You", "Opponent", 8000)
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptBattleCmd, Actions: []duel.ActionOption{
		{Category: 8, Con: 0, Loc: duel.LocMZone, Seq: 2, Index: 4},
		{Category: 8, Con: 0, Loc: duel.LocMZone, Seq: 3, Index: 5},
		{Category: 7, Con: 0, Loc: duel.LocMZone, Seq: 2, Index: 1},
	}}

	got, ok := selectedAttackAction(st, "0:4:3")
	if !ok || got.Seq != 3 || got.Index != 5 || got.Category != 8 {
		t.Fatalf("selected attack = %+v, %v; want attack from MZone 3", got, ok)
	}
	for _, key := range []string{"", "1:4:3", "0:2:3", "bad"} {
		if _, ok := selectedAttackAction(st, key); ok {
			t.Errorf("selectedAttackAction(%q) unexpectedly returned an action", key)
		}
	}
	st.ActivePrompt.Kind = duel.PromptIdleCmd
	if _, ok := selectedAttackAction(st, "0:4:3"); ok {
		t.Fatal("selectedAttackAction returned an attack outside Battle Phase")
	}
}
