package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestExtractTurnLocksENAndJP(t *testing.T) {
	brandedFusion := &data.Card{
		ID:   44362883,
		Name: "Branded Fusion",
		Desc: "Fusion Summon 1 Fusion Monster that mentions Fallen of Albaz as material. You cannot Special Summon monsters from the Extra Deck, except Fusion Monsters, the turn you activate this card.",
	}
	locks := ExtractTurnLocks(0, brandedFusion)
	if len(locks) != 1 || locks[0].Label != "Fusion Only (ED)" {
		t.Fatalf("branded fusion locks = %+v, want [Fusion Only (ED)]", locks)
	}

	welcomeLab := &data.Card{
		ID:   56003780,
		Name: "Welcome Labrynth",
		Desc: "Special Summon 1 Labrynth monster from your Deck, also until the end of the next turn after this card resolves, you cannot Special Summon monsters from the Deck or Extra Deck, except Fiend monsters.",
	}
	locks2 := ExtractTurnLocks(0, welcomeLab)
	if len(locks2) != 1 || locks2[0].Label != "Fiend Lock" {
		t.Fatalf("welcome labrynth locks = %+v, want [Fiend Lock]", locks2)
	}

	jpDark := &data.Card{
		ID:   999001,
		Name: "JP Dark Lock",
		Desc: "この効果の発動後、ターン終了時まで自分は闇属性モンスターしか特殊召喚できない。また、このターン自分はバトルフェイズを行えない。",
	}
	locks3 := ExtractTurnLocks(1, jpDark)
	if len(locks3) != 2 || locks3[0].Label != "DARK Lock" || locks3[1].Label != "No Battle Phase" {
		t.Fatalf("JP locks = %+v, want [DARK Lock, No Battle Phase]", locks3)
	}
}

func TestDuelStateTurnLockLifecycleAndNegation(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			44362883: {
				ID:   44362883,
				Name: "Branded Fusion",
				Desc: "You cannot Special Summon monsters from the Extra Deck, except Fusion Monsters, the turn you activate this card.",
			},
		},
	}
	st := NewDuelState(db, "Test", "You", "Opponent", 8000)

	// Resolved (non-negated) chain link records the lock
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: 44362883, Con: 0, Loc: LocSZone, Seq: 0}}
	st.ApplyMessage(MsgChainSolved, []byte{1}, false)
	if len(st.ActiveTurnLocks) != 1 || st.ActiveTurnLocks[0].Label != "Fusion Only (ED)" {
		t.Fatalf("expected Fusion Only (ED) after MsgChainSolved, got %+v", st.ActiveTurnLocks)
	}

	// New turn clears ActiveTurnLocks
	st.ApplyMessage(MsgNewTurn, []byte{1}, false)
	if len(st.ActiveTurnLocks) != 0 {
		t.Fatalf("expected ActiveTurnLocks cleared on MsgNewTurn, got %+v", st.ActiveTurnLocks)
	}

	// Negated chain link should NOT record the lock
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: 44362883, Con: 0, Loc: LocSZone, Seq: 0, Negated: true}}
	st.ApplyMessage(MsgChainSolved, []byte{1}, false)
	if len(st.ActiveTurnLocks) != 0 {
		t.Fatalf("negated chain link should not record lock, got %+v", st.ActiveTurnLocks)
	}
}
