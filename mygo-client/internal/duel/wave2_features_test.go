package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestTrimCompetitiveStaples(t *testing.T) {
	deck := &data.Deck{Name: "Test"}
	for i := 0; i < 3; i++ {
		deck.Main = append(deck.Main, CardAshBlossom, CardMaxxC, CardImpermanence)
	}
	for i := 0; i < 31; i++ {
		deck.Main = append(deck.Main, uint32(1000+i))
	}
	trimmed, removed := TrimCompetitiveStaples(deck, nil)
	if removed != 9 {
		t.Fatalf("removed = %d, want 9", removed)
	}
	if len(trimmed.Main) < 40 {
		t.Fatalf("trimmed deck size = %d, want >= 40", len(trimmed.Main))
	}
	for _, c := range trimmed.Main {
		if IsCompetitiveStaple(c) {
			t.Fatalf("found unstripped staple %d in trimmed deck", c)
		}
	}
}

func TestSelfChainBlacklistAndSingleTargetAutoSkip(t *testing.T) {
	st := &DuelState{
		ChainStack: []ChainLink{{LinkNo: 1, Code: 1111, Con: 0}},
		ActivePrompt: Prompt{
			Kind:       PromptSelectChain,
			Cancelable: true,
			Cards:      []CardChoice{{Code: CardMaxxC}},
		},
	}
	bl := map[uint32]bool{CardMaxxC: true}
	if !ShouldAutoPassSelfChain(st, bl) {
		t.Fatalf("expected ShouldAutoPassSelfChain=true when chaining blacklisted card to own chain link")
	}
	// When opponent is top of chain, never auto-pass
	st.ChainStack[0].Con = 1
	if ShouldAutoPassSelfChain(st, bl) {
		t.Fatalf("expected ShouldAutoPassSelfChain=false when opponent owns top chain link")
	}

	// 1-Target Auto-Skip
	st.ActivePrompt = Prompt{
		Kind:       PromptSelectCard,
		Cancelable: false,
		Min:        1,
		Max:        1,
		Cards:      []CardChoice{{Code: 89631139}},
	}
	idxs, ok := PickSingleTargetAutoSkip(true, st)
	if !ok || len(idxs) != 1 || idxs[0] != 0 {
		t.Fatalf("PickSingleTargetAutoSkip failed: ok=%v idxs=%v", ok, idxs)
	}
	// Multiple choices -> do NOT skip
	st.ActivePrompt.Cards = append(st.ActivePrompt.Cards, CardChoice{Code: 46986414})
	if _, ok := PickSingleTargetAutoSkip(true, st); ok {
		t.Fatalf("expected PickSingleTargetAutoSkip=false when multiple choices exist")
	}
}

func TestOCGOPTBadgesAndExpandedTracker(t *testing.T) {
	cHOPT := &data.Card{ID: 100, Name: "Test HOPT", Type: data.TypeMonster | data.TypeEffect, DescEN: "You can only use this effect of \"Test HOPT\" once per turn."}
	if got := ExtractCardOPTKind(cHOPT); got != "HOPT" {
		t.Fatalf("ExtractCardOPTKind(HOPT) = %q", got)
	}
	cOPD := &data.Card{ID: 101, Name: "Test OPD", DescJA: "この効果はデュエル中に1度しか使用できない。"}
	if got := ExtractCardOPTKind(cOPD); got != "OPD" {
		t.Fatalf("ExtractCardOPTKind(OPD) = %q", got)
	}
	cCNLock := &data.Card{ID: 102, Name: "CN Lock", Desc: "这个回合，自己只能特殊召唤暗属性怪兽。"}
	locks := ExtractTurnLocks(0, cCNLock)
	if len(locks) == 0 || locks[0].Label != "DARK Lock" {
		t.Fatalf("expected DARK Lock from CN text, got %+v", locks)
	}

	db := &data.CardDB{Cards: map[uint32]*data.Card{100: cHOPT, 200: {ID: 200, Name: "Extra Boss", Type: data.TypeMonster | data.TypeLink}}}
	st := &DuelState{
		DB:           db,
		DeckCount:    [2]int{1, 40},
		ExtraCount:   [2]int{1, 15},
		UsedThisTurn: map[uint32]int{100: 1},
	}
	snap := ComputeDeckTrackerFull(st, []uint32{100}, []uint32{200}, db)
	if snap.MonsterProb != 1.0 || snap.ExtraRemaining != 1 || len(snap.MyCards) != 1 || snap.MyCards[0].OPTKind != "HOPT" {
		t.Fatalf("unexpected expanded tracker snapshot: %+v", snap)
	}
}

func TestBuildReplayComboRoadmap(t *testing.T) {
	mkCardPkt := func(tp uint8, code uint32, player uint8) RawPacket {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint32(b[0:4], code)
		b[4] = player
		return RawPacket{Type: tp, Data: b}
	}
	pkts := []RawPacket{
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: []byte{byte(PhaseMain1), 0}},
		mkCardPkt(MsgSummoning, 10209545, 0),
		mkCardPkt(MsgChaining, 10209545, 0),
		mkCardPkt(MsgChaining, CardAshBlossom, 1),
		{Type: MsgChainEnd},
		mkCardPkt(MsgSpSummoning, 86066372, 0),
	}
	db := &data.CardDB{Cards: map[uint32]*data.Card{
		10209545:       {ID: 10209545, Name: "Snake-Eyes Poplar"},
		CardAshBlossom: {ID: CardAshBlossom, Name: "Ash Blossom"},
		86066372:       {ID: 86066372, Name: "Accesscode Talker"},
	}}
	turns := BuildReplayComboRoadmap(pkts, db)
	if len(turns) != 1 {
		t.Fatalf("expected 1 turn roadmap, got %d", len(turns))
	}
	if turns[0].SummonCount != 2 || turns[0].PeakChain != 2 || len(turns[0].Steps) != 4 {
		t.Fatalf("unexpected roadmap turn summary: %+v", turns[0])
	}
}
