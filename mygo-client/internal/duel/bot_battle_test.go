package duel

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func battleReviewState(lp int, attacks ...int32) *DuelState {
	st := NewDuelState(nil, "", "", "", 8000)
	st.LP[1] = lp
	st.ActivePrompt = Prompt{Kind: PromptBattleCmd, CanM2: true}
	for i, atk := range attacks {
		st.MZone[0][i] = &FieldCard{ATK: atk, Pos: PosFaceUpAttack}
		st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, ActionOption{Category: 8, Index: i, Loc: LocMZone, Seq: i})
	}
	return st
}

func TestBotBattleProtectsWinningAttackOrder(t *testing.T) {
	st := battleReviewState(3000, 3000, 1600)
	st.MZone[1][4] = &FieldCard{DEF: 1500, Pos: PosFaceUpDefense}
	var b botAttack
	big := binary.LittleEndian.AppendUint32(nil, 1)
	small := binary.LittleEndian.AppendUint32(nil, 1<<16|1)
	if got := b.review(st, big, true); !bytes.Equal(got, small) {
		t.Fatalf("spent the only lethal attacker on a blocker: %x", got)
	}
	st.LP[1] = 1600 // Either attack order now wins.
	if got := b.review(st, big, true); !bytes.Equal(got, big) {
		t.Fatalf("changed a winning attack order: %x", got)
	}
	st.LP[1] = 3001
	if got := b.review(st, big, true); !bytes.Equal(got, big) {
		t.Fatalf("changed a safe nonlethal attack: %x", got)
	}
	st.LP[1] = 3000
	st.ActivePrompt.Actions = append(st.ActivePrompt.Actions, ActionOption{Category: 5})
	if got := b.review(st, make([]byte, 4), true); binary.LittleEndian.Uint32(got) != 0 {
		t.Fatalf("interrupted effect activation: %x", got)
	}
}

func TestBotBattleKeepsLethalThroughTargetPrompt(t *testing.T) {
	for _, compat := range []bool{false, true} {
		// Only 3000 can clear the wall. Hitting 500 for 2500 now strands
		// the other two attackers. Clearing first yields 1300 + 2500.
		st := battleReviewState(3800, 3000, 1800, 2500)
		st.CompatMode = compat
		st.MZone[1][1] = &FieldCard{ATK: 500, Pos: PosFaceUpAttack}
		st.MZone[1][5] = &FieldCard{DEF: 2600, Pos: PosFaceUpDefense}
		battle := st.ActivePrompt
		battle.Actions[0].Index = 4
		attack := binary.LittleEndian.AppendUint32(nil, 4<<16|1)
		target := Prompt{Kind: PromptSelectCard, SelectHint: 549, Min: 1, Max: 1, Cards: []CardChoice{
			{Index: 0, Con: 1, Loc: LocMZone, Seq: 1}, {Index: 1, Con: 1, Loc: LocMZone, Seq: 5},
		}}
		weak, wall := encodeCardSelection([]int{0}, compat), encodeCardSelection([]int{1}, compat)
		var b botAttack
		for _, sidecar := range []bool{true, false} {
			st.ActivePrompt = battle
			if got := b.review(st, attack, sidecar); !bytes.Equal(got, attack) {
				t.Fatalf("changed a winning first attacker: %x", got)
			}
			st.ActivePrompt = target
			if got := b.review(st, weak, sidecar); !bytes.Equal(got, wall) {
				t.Fatalf("compat=%v sidecar=%v: took damage now and missed lethal: %x", compat, sidecar, got)
			}
		}
		st.ActivePrompt = battle
		b.review(st, attack, true)
		st.ActivePrompt = target
		cancel := []byte{255, 255, 255, 255}
		if got := b.review(st, cancel, true); !bytes.Equal(got, cancel) {
			t.Fatalf("overrode cancel: %x", got)
		}
	}
}

func TestBotBattleDirectAttackQuestion(t *testing.T) {
	for _, tc := range []struct {
		lp           int
		other        int32
		answer, want uint32
	}{
		{3000, 1000, 0, 1}, // Only a direct attack wins.
		{3500, 3500, 1, 0}, // Clear the wall so 3500 can attack directly.
		{2500, 3500, 0, 0}, // Both win; preserve the choice.
		{4000, 3500, 1, 1}, // Neither wins.
	} {
		st := battleReviewState(tc.lp, 3000, tc.other)
		st.ActivePrompt.Actions[0].Direct = true
		st.MZone[1][0] = &FieldCard{Pos: PosFaceUpDefense, DEF: 2000}
		var b botAttack
		b.review(st, binary.LittleEndian.AppendUint32(nil, 1), true)
		st.ActivePrompt = Prompt{Kind: PromptSelectYesNo, Options: []uint64{31}}
		if got := b.review(st, binary.LittleEndian.AppendUint32(nil, tc.answer), true); binary.LittleEndian.Uint32(got) != tc.want {
			t.Fatalf("%+v: got %x", tc, got)
		}
	}
}

func TestBotBattleFullFieldLethal(t *testing.T) {
	st := battleReviewState(3000, 3000, 1800, 1800, 1800, 1800, 1800, 1800)
	for i := 0; i < 6; i++ {
		st.MZone[1][i] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1700}
	}
	if p := planBattleSequence(st, 0, 1, st.ActivePrompt.Actions); !p.Lethal || p.FirstAttacker.Index == 0 || p.TotalDamage != 3000 {
		t.Fatalf("missed full-field lethal: %+v", p)
	}
}

func TestBotBattleTradeAndHiddenBlocker(t *testing.T) {
	st := battleReviewState(3000, 1200, 3000)
	st.MZone[1][2] = &FieldCard{ATK: 1200, Pos: PosFaceUpAttack}
	// Trading 1200 for 1200 is a winning line even though rankBattle
	// normally discourages a crash with a small monster.
	var b botAttack
	pass := binary.LittleEndian.AppendUint32(nil, 2)
	if got := b.review(st, pass, true); binary.LittleEndian.Uint32(got) != 1 {
		t.Fatalf("missed trade followed by direct lethal: %x", got)
	}
	st.MZone[1][2].Pos = PosFaceDownDefense
	for _, def := range []int32{0, 5000} {
		st.MZone[1][2].DEF = def
		if got := b.review(st, pass, true); !bytes.Equal(got, pass) {
			t.Fatalf("assumed a set monster could be cleared: %x", got)
		}
	}
	st.ActivePrompt.Actions[1].Direct = true
	if got := b.review(st, pass, true); binary.LittleEndian.Uint32(got) != 1<<16|1 {
		t.Fatalf("missed direct lethal past a set monster: %x", got)
	}
}

func TestBotBattleRespectsOfferedTargets(t *testing.T) {
	st := battleReviewState(4400, 3000, 1800, 2500, 2400)
	st.MZone[1][0] = &FieldCard{Pos: PosFaceUpAttack, ATK: 500}
	st.MZone[1][1] = &FieldCard{Pos: PosFaceUpDefense, DEF: 2600}
	st.MZone[1][2] = &FieldCard{Pos: PosFaceUpDefense, DEF: 1600}
	// The 3000 attacker can win only by clearing zone 1. The core can
	// restrict its target list; never send a choice outside that list.
	var b botAttack
	b.review(st, binary.LittleEndian.AppendUint32(nil, 1), true)
	if b.winning.monsters != 1<<1 {
		t.Fatalf("expected only zone 1 to preserve lethal: %+v", b.winning)
	}
	st.ActivePrompt = Prompt{Kind: PromptSelectCard, SelectHint: 549, Min: 1, Max: 1, Cards: []CardChoice{
		{Index: 0, Con: 1, Loc: LocMZone, Seq: 2}, {Index: 1, Con: 1, Loc: LocMZone, Seq: 0},
	}}
	safe := encodeCardSelection([]int{0}, false)
	if got := b.review(st, safe, true); !bytes.Equal(got, safe) {
		t.Fatalf("overrode a safe choice when the planned target was unavailable: %x", got)
	}
}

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

func TestBotBattleReviewMultiAttackerLethalAndSingleBlockerSuicide(t *testing.T) {
	// 1. Open board multi-attacker lethal: 2000 + 2500 >= 4200 LP -> must not pass Battle Phase.
	st := NewDuelState(nil, "", "", "", 8000)
	st.LP[1] = 4200
	st.MZone[0][0] = &FieldCard{ATK: 2000, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{ATK: 2500, Pos: PosFaceUpAttack}
	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		CanM2:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Con: 0, Loc: LocMZone, Seq: 0, Direct: true},
			{Category: 8, Index: 1, Con: 0, Loc: LocMZone, Seq: 1, Direct: true},
		},
	}
	var b botAttack
	passM2 := binary.LittleEndian.AppendUint32(nil, 2)
	got := b.review(st, passM2, true)
	if binary.LittleEndian.Uint32(got) != (1<<16 | 1) {
		t.Fatalf("expected multi-attacker lethal to attack with highest-ATK direct attacker (index 1), got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// 2. Single-blocker suicide: bot picks 800 ATK into opponent's sole 3000 ATK monster while 3500 ATK exists.
	st.MZone[0][0] = &FieldCard{ATK: 800, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{ATK: 3500, Pos: PosFaceUpAttack}
	st.MZone[1][0] = &FieldCard{ATK: 3000, Pos: PosFaceUpAttack}
	st.ActivePrompt.Actions[0].Direct = false
	st.ActivePrompt.Actions[1].Direct = false
	suicideCmd := binary.LittleEndian.AppendUint32(nil, 0<<16|1)
	got = b.review(st, suicideCmd, true)
	if binary.LittleEndian.Uint32(got) != (1<<16 | 1) {
		t.Fatalf("expected suicide guard to switch to 3500 ATK attacker (index 1), got 0x%x", binary.LittleEndian.Uint32(got))
	}

	// 3. Single-blocker suicide with no winning attacker -> pass to M2.
	st.MZone[0][1] = &FieldCard{ATK: 1200, Pos: PosFaceUpAttack}
	got = b.review(st, suicideCmd, true)
	if binary.LittleEndian.Uint32(got) != 2 {
		t.Fatalf("expected suicide guard with no winner to pass to M2 (2), got 0x%x", binary.LittleEndian.Uint32(got))
	}
}
