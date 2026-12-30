package duel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func priorityDuel(text string, responses ...uint32) *DuelState {
	db := &data.CardDB{Cards: map[uint32]*data.Card{
		101:      {ID: 101, Type: data.TypeMonster, DescEN: text},
		84815190: {ID: 84815190, Type: data.TypeMonster, DescEN: "Once while face-up on the field: You can negate the activation, and if you do, destroy that card."},
	}}
	st := NewDuelState(db, "", "", "", 8000)
	st.TurnPlayer, st.Phase = 1, PhaseMain1
	st.MZone[1][2] = &FieldCard{Code: 101, Pos: PosFaceUpAttack, ATK: 1000}
	st.ChainStack = []ChainLink{{Con: 1, Code: 101, Loc: LocMZone, Seq: 2}}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Cancelable: true}
	for i, code := range responses {
		loc := LocHand
		switch code {
		case 84815190:
			loc = LocMZone
		case 40605147:
			loc = LocSZone
		}
		st.ActivePrompt.Cards = append(st.ActivePrompt.Cards, CardChoice{Index: i, Code: code, Loc: loc})
	}
	return st
}

func TestBotSavesNegateForFollowUp(t *testing.T) {
	for _, code := range []uint32{84815190, 40605147, CardImpermanence, CardEffectVeiler} {
		st := priorityDuel("Once per turn: You can gain 500 LP.", code)
		if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
			t.Errorf("spent %d on minor LP gain", code)
		}
		st.DB.Cards[101].DescEN = "You can Special Summon 1 monster from your Deck."
		if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
			t.Errorf("missed the extender with %d", code)
		}
	}
}

func TestBotPrioritizesImmediateNegate(t *testing.T) {
	const search = "Add 1 monster from your Deck to your hand."
	for _, codes := range [][]uint32{
		{40605147, CardMaxxC, CardAshBlossom},
		{CardAshBlossom, CardMaxxC, 40605147},
		{CardGhostOgre, 84815190, CardAshBlossom},
	} {
		st := priorityDuel(search, codes...)
		i := pickSmartChainIndex(st, st.ActivePrompt)
		if i < 0 || i >= len(codes) || codes[i] != CardAshBlossom {
			t.Errorf("responses %v: missed Ash window, picked %d", codes, i)
		}
	}
	st := priorityDuel(search, 40605147, CardImpermanence, CardEffectVeiler)
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 2 {
		t.Fatalf("expected Veiler before flexible Imperm or LP cost, got %d", got)
	}
	st.MZone[1][2] = nil
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Fatalf("expected Strike after the monster left, got %d", got)
	}
}

func TestBotAshOnlyAnswersCoveredEffects(t *testing.T) {
	st := priorityDuel("Once per turn: You can gain 500 LP.", CardAshBlossom)
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("used Ash on an effect it cannot stop: %d", got)
	}

	st.ChainStack[0].DescText = "Add 1 monster from your Deck to your hand."
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Fatalf("passed on an Ash-covered active effect: %d", got)
	}

	// The active effect label wins over other effects printed on the same card.
	st.ChainStack[0].DescText = "Gain 500 LP."
	st.DB.Cards[101].DescEN = "You can add 1 card from your Deck to your hand."
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("used Ash based on a different effect on the card: %d", got)
	}
}

func TestBotGhostBelleOnlyAnswersGraveyardEffects(t *testing.T) {
	const ghostBelle = uint32(73642296)
	st := priorityDuel("Once per turn: You can gain 500 LP.", ghostBelle)
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("used Ghost Belle on an effect it cannot stop: %d", got)
	}

	st.ChainStack[0].DescText = "Special Summon 1 monster from your GY."
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Fatalf("passed on a Ghost Belle-covered GY summon: %d", got)
	}

	// Ignore GY effects elsewhere on the card when the active effect is unrelated.
	st.ChainStack[0].DescText = "Gain 500 LP."
	st.DB.Cards[101].DescEN = "You can Special Summon 1 monster from your GY."
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("used Ghost Belle based on another effect on the card: %d", got)
	}
}

func TestBotMinorEffectExceptions(t *testing.T) {
	for _, text := range []string{"", "Gain 500 LP, then draw 1 card.", "Gain 500 LP. You can Special Summon 1 monster from your Deck.", "Inflict 500 damage to your opponent."} {
		st := priorityDuel(text, 84815190)
		st.LP[0] = 400
		if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
			t.Errorf("incorrectly passed on %q", text)
		}
	}
	st := priorityDuel("This card gains 300 ATK until the end of this turn.", 84815190)
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Errorf("spent negate on minor boost: %d", got)
	}
	st.LP[0] = 1200
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Error("ignored a potentially lethal boost")
	}
	st.LP[0], st.Phase = 8000, PhaseDamage
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Error("ignored damage-step boost")
	}
}

func TestSoloInterruptReview(t *testing.T) {
	st := priorityDuel("Gain 500 LP.", 84815190)
	first := binary.LittleEndian.AppendUint32(nil, 0)
	pass := binary.LittleEndian.AppendUint32(nil, ^uint32(0))
	if got := reviewBotChain(st, first); !bytes.Equal(got, pass) {
		t.Fatalf("spent Baronne on LP gain: %x", got)
	}
	st.ActivePrompt.Forced = true
	if got := reviewBotChain(st, first); !bytes.Equal(got, first) {
		t.Fatalf("overrode forced response: %x", got)
	}
	st = priorityDuel("Special Summon 1 monster from your Deck.", 40605147, CardAshBlossom)
	if got := reviewBotChain(st, first); !bytes.Equal(got, binary.LittleEndian.AppendUint32(nil, 1)) {
		t.Fatalf("spent Strike instead of Ash: %x", got)
	}
	for _, keep := range [][]byte{pass, {9, 0, 0, 0}, {0}, {1, 0, 0, 0}} {
		if got := reviewBotChain(st, keep); !bytes.Equal(got, keep) {
			t.Errorf("changed %x to %x", keep, got)
		}
	}
	st.ChainStack[0].Con = 0
	if got := reviewBotChain(st, first); !bytes.Equal(got, first) {
		t.Errorf("overrode a response to own link: %x", got)
	}
}
