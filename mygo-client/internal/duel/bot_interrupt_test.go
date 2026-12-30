package duel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestBotCalledByProtectsCombo(t *testing.T) {
	const calledBy = 24224830
	st := NewDuelState(nil, "", "", "", 8000)
	st.TurnPlayer = 0
	st.Phase = PhaseMain1
	st.Grave[1] = []*FieldCard{{Code: 123}}
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, CanEP: true, Actions: []ActionOption{
		{Code: calledBy, Category: 5, Loc: LocHand}, {Code: 999, Category: 0, Loc: LocHand},
	}}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 0 {
		t.Fatalf("spent Called by before starting combo: %x", got)
	}
	st.ChainStack = []ChainLink{{Code: 999, Loc: LocMZone}, {Code: CardAshBlossom, Con: 1, Loc: LocHand}}
	st.ActivePrompt = Prompt{Kind: PromptSelectChain, Cards: []CardChoice{{Code: calledBy, Loc: LocHand}}}
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("negated a hand trap with no matching monster in the graveyard: %d", got)
	}
	st.Grave[1] = append(st.Grave[1], &FieldCard{Code: CardAshBlossom})
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != 0 {
		t.Fatalf("missed live hand trap: %d", got)
	}
	st.ChainStack[1].Solved = true
	if got := pickSmartChainIndex(st, st.ActivePrompt); got != -1 {
		t.Fatalf("chained to resolved effect: %d", got)
	}
}

func TestBotInterruptTargetsActiveSource(t *testing.T) {
	for _, tc := range []struct {
		code   uint32
		hint   uint64
		compat bool
	}{
		{CardImpermanence, 573, true}, {CardImpermanence, 575, false},
		{CardEffectVeiler, 573, true}, {CardEffectVeiler, 514, false},
		{24224830, 503, true}, {24224830, 503, false},
	} {
		db := &data.CardDB{Cards: map[uint32]*data.Card{
			101: {ID: 101, Type: data.TypeMonster, ATK: 3500},
			102: {ID: 102, Type: data.TypeMonster, ATK: 500},
		}}
		st := NewDuelState(db, "", "", "", 8000)
		st.CompatMode = tc.compat
		st.LocalPlayer = 1
		loc := LocMZone
		st.MZone[0][0] = &FieldCard{Code: 101, Pos: PosFaceUpAttack, ATK: 3500}
		st.MZone[0][1] = &FieldCard{Code: 102, Pos: PosFaceUpAttack, ATK: 500}
		source := ChainLink{Code: 102, Loc: LocMZone, Seq: 1}
		if tc.code == 24224830 {
			loc = LocGrave
			source.Loc, source.Seq = LocHand, 0 // Discarded as cost, now in GY slot 1.
			st.Grave[0] = []*FieldCard{{Code: 101}, {Code: 102}}
		}
		st.ChainStack = []ChainLink{source, {Code: tc.code, Con: 1, Loc: LocSZone}}
		st.ActivePrompt = Prompt{Kind: PromptSelectCard, Player: 0, SelectHint: tc.hint, Min: 1, Max: 1, Cards: []CardChoice{
			{Index: 0, Code: 101, Loc: loc}, {Index: 1, Code: 102, Loc: loc, Seq: 1},
		}}
		want := encodeCardSelection([]int{1}, tc.compat)
		if got := computeBotResponse(st, 0); !bytes.Equal(got, want) {
			t.Errorf("%+v: targeted idle monster, got %x want %x", tc, got, want)
		}
		idle := encodeCardSelection([]int{0}, tc.compat)
		if got := reviewBotInterruptTarget(st, idle); !bytes.Equal(got, want) {
			t.Errorf("%+v: Solo review left an idle target: %x", tc, got)
		}
		cancel := []byte{255, 255, 255, 255}
		if got := reviewBotInterruptTarget(st, cancel); !bytes.Equal(got, cancel) {
			t.Errorf("%+v: overrode cancel: %x", tc, got)
		}
		st.ChainStack = append([]ChainLink{{Code: 101, Loc: loc}}, st.ChainStack...)
		if got := reviewBotInterruptTarget(st, idle); !bytes.Equal(got, idle) {
			t.Errorf("%+v: overrode an earlier live chain target: %x", tc, got)
		}
		st.ChainStack[0].Negated = true
		st.ActivePrompt.Cards[1].Code = 103
		if got := reviewBotInterruptTarget(st, idle); !bytes.Equal(got, idle) {
			t.Errorf("%+v: selected an unavailable source: %x", tc, got)
		}
	}
}

func TestBotUsesSoleStarterBeforeLinkOne(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{
		101: {ID: 101, Type: data.TypeMonster | data.TypeEffect, ATK: 300, DescEN: "Once per turn: You can add 1 card from your Deck to your hand."},
		102: {ID: 102, Type: data.TypeMonster | data.TypeLink, ATK: 1500, LevelRaw: 1},
	}}
	st := NewDuelState(db, "", "", "", 8000)
	st.MZone[0][2] = &FieldCard{Code: 101, Pos: PosFaceUpAttack, ATK: 300}
	st.ActivePrompt = Prompt{Kind: PromptIdleCmd, Actions: []ActionOption{
		{Code: 102, Category: 1, Loc: LocExtra}, {Code: 101, Category: 5, Loc: LocMZone, Seq: 2, Index: 3},
	}}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 3<<16|5 {
		t.Fatalf("linked away the unused starter: %x", got)
	}
	st.MZone[0][2].Disabled = true
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 1 {
		t.Fatalf("delayed Link Summon for a disabled effect: %x", got)
	}
	st.MZone[0][2].Disabled = false
	st.UsedThisTurn = map[uint32]int{101: 1}
	if got := binary.LittleEndian.Uint32(computeBotResponse(st, 0)); got != 1 {
		t.Fatalf("delayed Link Summon after using the starter: %x", got)
	}
}
