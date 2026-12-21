package duel

import "testing"

func TestComputeBoardLethal(t *testing.T) {
	st := &DuelState{
		LP: [2]int{8000, 5000},
	}
	st.MZone[0][0] = &FieldCard{Code: 1, Pos: PosFaceUpAttack, ATK: 3000}
	st.MZone[0][1] = &FieldCard{Code: 2, Pos: PosFaceUpAttack, ATK: 2500}
	st.MZone[0][2] = &FieldCard{Code: 3, Pos: PosFaceUpDefense, ATK: 4000} // ignored

	sum := ComputeBoardLethal(st)
	if sum.TotalATK != 5500 || sum.AttackerCount != 2 {
		t.Fatalf("unexpected TotalATK=%d AttackerCount=%d", sum.TotalATK, sum.AttackerCount)
	}
	if !sum.HasOpenLethal || !sum.HasRawLethal {
		t.Fatalf("expected lethal on open board, got %+v", sum)
	}

	st.MZone[1][0] = &FieldCard{Code: 4, Pos: PosFaceUpAttack, ATK: 1000}
	sum2 := ComputeBoardLethal(st)
	if sum2.HasOpenLethal || !sum2.HasRawLethal || sum2.OppMonsters != 1 {
		t.Fatalf("expected raw lethal only with 1 blocker, got %+v", sum2)
	}
}

func TestPreviewBattleDamage(t *testing.T) {
	atk3k := &FieldCard{Pos: PosFaceUpAttack, ATK: 3000}
	atk2k := &FieldCard{Pos: PosFaceUpAttack, ATK: 2000}
	def4k := &FieldCard{Pos: PosFaceUpDefense, DEF: 4000}

	direct := PreviewBattleDamage(atk3k, nil)
	if !direct.Direct || direct.OppDamage != 3000 {
		t.Fatalf("unexpected direct preview: %+v", direct)
	}
	over := PreviewBattleDamage(atk3k, atk2k)
	if over.OppDamage != 1000 || !over.DestroyDefender || over.DestroyAttacker {
		t.Fatalf("unexpected ATK>ATK preview: %+v", over)
	}
	wall := PreviewBattleDamage(atk3k, def4k)
	if wall.SelfDamage != 1000 || wall.DestroyDefender {
		t.Fatalf("unexpected ATK<DEF preview: %+v", wall)
	}
}

func TestShouldAutoPassMutedCard(t *testing.T) {
	st := &DuelState{
		ActivePrompt: Prompt{
			Kind:       PromptSelectChain,
			Cancelable: true,
			Forced:     false,
			Cards:      []CardChoice{{Code: 14558127}},
		},
	}
	if !ShouldAutoPassMutedCard(st, map[uint32]bool{14558127: true}) {
		t.Fatal("expected muted Ash Blossom chain to auto-pass")
	}
	st.ActivePrompt.Cards = append(st.ActivePrompt.Cards, CardChoice{Code: 23434538})
	if ShouldAutoPassMutedCard(st, map[uint32]bool{14558127: true}) {
		t.Fatal("should NOT auto-pass when an unmuted card is also activatable")
	}
}
