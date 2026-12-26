package duel

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBotBattleCoreAttackEntriesAndLegalCommands(t *testing.T) {
	for _, compat := range []bool{false, true} {
		st := NewDuelState(nil, "", "", "", 8000)
		st.LocalPlayer = 1
		st.LP[0] = 1600
		st.MZone[0][1] = &FieldCard{ATK: 4000, Pos: PosFaceUpAttack}
		st.MZone[1][2] = &FieldCard{ATK: 900, Pos: PosFaceUpAttack}
		st.MZone[1][5] = &FieldCard{ATK: 1600, Pos: PosFaceUpAttack}
		p := []byte{0, 0, 0, 0, 0, 2, 0, 0, 0}
		if compat {
			p = []byte{0, 0, 2}
		}
		p = append(p, 1, 0, 0, 0, 0, byte(LocMZone), 2, 0, 2, 0, 0, 0, 0, byte(LocMZone), 5, 1, 1, 0)
		st.ApplyMessage(MsgSelectBattleCmd, p, compat)
		pr := st.ActivePrompt
		if len(pr.Actions) != 2 || !pr.Actions[1].Direct || pr.Actions[1].Seq != 5 || !pr.CanM2 || pr.CanEP {
			t.Fatalf("compat=%v: %+v", compat, pr)
		}
		var b botAttack
		for _, cmd := range []uint32{2, 3, 17<<16 | 1} {
			got := b.review(st, binary.LittleEndian.AppendUint32(nil, cmd), true)
			if binary.LittleEndian.Uint32(got) != 1<<16|1 {
				t.Fatalf("missed direct lethal: %x", got)
			}
		}
		st.ActivePrompt.Actions[1].Direct = false
		if got := botBattleCommand(st); got != 2 {
			t.Fatalf("should pass: %d", got)
		}
		st.ActivePrompt.CanM2 = false
		if got := botBattleCommand(st); got != 1<<16|1 {
			t.Fatalf("forced attack must use smaller loss: %d", got)
		}
	}
}

func TestBotAttackTargetFollowsActualPrompt(t *testing.T) {
	for _, compat := range []bool{false, true} {
		st := NewDuelState(nil, "", "", "", 8000)
		st.CompatMode = compat
		st.MZone[1][0] = &FieldCard{ATK: 2000, Pos: PosFaceUpAttack}
		st.MZone[0][3] = &FieldCard{ATK: 3000, Pos: PosFaceUpAttack}
		st.MZone[0][4] = &FieldCard{ATK: 500, Pos: PosFaceUpAttack}
		att := ActionOption{Category: 8, Con: 1, Loc: LocMZone}
		st.ActivePrompt = Prompt{Kind: PromptBattleCmd, Player: 1, Actions: []ActionOption{att}}
		var b botAttack
		b.review(st, []byte{1, 0, 0, 0}, true)
		st.ApplyMessage(MsgHint, []byte{3, 1, 0x25, 2, 0, 0, 0, 0, 0, 0}, compat)
		p := []byte{1, 1, 1, 1, 2}
		if !compat {
			p = []byte{1, 1, 1, 0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0}
		}
		for _, seq := range []byte{3, 4} {
			p = append(p, 1, 0, 0, 0, 0, byte(LocMZone), seq)
			if !compat {
				p = append(p, 0, 0, 0, 1, 0, 0, 0)
			} else {
				p = append(p, 1)
			}
		}
		st.ApplyMessage(MsgSelectCard, p, compat)
		bad, good := encodeCardSelection([]int{0}, compat), encodeCardSelection([]int{1}, compat)
		if got := b.review(st, bad, true); !bytes.Equal(got, good) {
			t.Fatalf("compat %v: expected safe target, got %x", compat, got)
		}
		if got := b.review(st, bad, true); !bytes.Equal(got, bad) {
			t.Fatal("stale attacker reused")
		}
		b.attacker = &att
		cancel := []byte{255, 255, 255, 255}
		if !bytes.Equal(b.review(st, cancel, true), cancel) {
			t.Fatal("overrode cancel")
		}
		st.ApplyMessage(MsgSelectCard, p, compat)
		b.attacker = &att
		if !bytes.Equal(b.review(st, bad, false), bad) {
			t.Fatal("consumed hint leaked to unrelated selection")
		}
	}
}

func TestBotBattleIgnoresSetStatsAndSavesStrongAttacker(t *testing.T) {
	st := NewDuelState(nil, "", "", "", 8000)
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1400}
	st.MZone[0][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 3000}
	st.MZone[0][1] = &FieldCard{Pos: PosFaceUpAttack, ATK: 1500}
	st.ActivePrompt = Prompt{Kind: PromptBattleCmd, CanEP: true, Actions: []ActionOption{{Category: 8, Loc: LocMZone}, {Category: 8, Loc: LocMZone, Index: 1, Seq: 1}}}
	if got := botBattleCommand(st); got != 1<<16|1 {
		t.Fatalf("wasted stronger attacker: %d", got)
	}
	st.MZone[1][0].Pos = PosFaceDownDefense
	before := botBattleCommand(st)
	st.MZone[1][0].DEF = 5000
	if botBattleCommand(st) != before {
		t.Fatal("read hidden defense")
	}
}
