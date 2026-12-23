package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func putNativeLoc(buf []byte, con uint8, loc uint8, seq uint32, pos uint32) []byte {
	var tmp [10]byte
	tmp[0] = con
	tmp[1] = loc
	binary.LittleEndian.PutUint32(tmp[2:6], seq)
	binary.LittleEndian.PutUint32(tmp[6:10], pos)
	return append(buf, tmp[:]...)
}

func makeNativeMove(code uint32, fromCon, fromLoc uint8, fromSeq, fromPos uint32, toCon, toLoc uint8, toSeq, toPos, reason uint32) []byte {
	var b []byte
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], code)
	b = append(b, u32[:]...)
	b = putNativeLoc(b, fromCon, fromLoc, fromSeq, fromPos)
	b = putNativeLoc(b, toCon, toLoc, toSeq, toPos)
	binary.LittleEndian.PutUint32(u32[:], reason)
	b = append(b, u32[:]...)
	return b
}

func makeNativeSpSummoning(code uint32, con, loc uint8, seq, pos uint32) []byte {
	var b []byte
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], code)
	b = append(b, u32[:]...)
	b = putNativeLoc(b, con, loc, seq, pos)
	return b
}

func makeNewPhase(ph uint16) []byte {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], ph)
	return b[:]
}

func TestNestedSummonMaterialsInDuelLog(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			1001: {ID: 1001, Name: "Material Alpha", Type: data.TypeMonster},
			1002: {ID: 1002, Name: "Material Beta", Type: data.TypeMonster},
			2001: {ID: 2001, Name: "S:P Little Knight", Type: data.TypeMonster | data.TypeLink},
			3001: {ID: 3001, Name: "Divine Arsenal AA-ZEUS", Type: data.TypeMonster | data.TypeXyz},
		},
	}
	st := NewDuelState(db, "Test", "You", "Opponent", 8000)
	st.Turn = 1
	st.Phase = PhaseMain1
	st.MZone[0][0] = &FieldCard{Code: 1001, Con: 0, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{Code: 1002, Con: 0, Loc: LocMZone, Seq: 1, Pos: PosFaceUpAttack}

	// 1. Link Summon: two materials sent to GY with ReasonMaterial|ReasonLink, then SpSummoning.
	st.ApplyMessage(MsgMove, makeNativeMove(1001, 0, uint8(LocMZone), 0, PosFaceUpAttack, 0, uint8(LocGrave), 0, PosFaceUpAttack, ReasonMaterial|ReasonLink), false)
	st.ApplyMessage(MsgMove, makeNativeMove(1002, 0, uint8(LocMZone), 1, PosFaceUpAttack, 0, uint8(LocGrave), 1, PosFaceUpAttack, ReasonMaterial|ReasonLink), false)
	st.ApplyMessage(MsgMove, makeNativeMove(2001, 0, uint8(LocExtra), 0, PosFaceDownDefense, 0, uint8(LocMZone), 5, PosFaceUpAttack, ReasonSummon|ReasonLink), false)
	st.ApplyMessage(MsgSpSummoning, makeNativeSpSummoning(2001, 0, uint8(LocMZone), 5, PosFaceUpAttack), false)

	var linkEntry *LogEntry
	for i := range st.LogEntries {
		if st.LogEntries[i].Kind == LogSummon && st.LogEntries[i].CardCode == 2001 {
			linkEntry = &st.LogEntries[i]
		}
	}
	if linkEntry == nil {
		t.Fatalf("expected LogSummon entry for Link monster 2001, got %+v", st.LogEntries)
	}
	if linkEntry.SummonMethod != "Link" {
		t.Fatalf("expected SummonMethod=Link, got %q", linkEntry.SummonMethod)
	}
	if len(linkEntry.Materials) != 2 || linkEntry.Materials[0].Code != 1001 || linkEntry.Materials[1].Code != 1002 {
		t.Fatalf("expected 2 nested materials [1001, 1002], got %+v", linkEntry.Materials)
	}

	// 2. Xyz Summon: monster lands on MZone, material attached as overlay, then SpSummoning.
	st.MZone[0][2] = &FieldCard{Code: 1001, Con: 0, Loc: LocMZone, Seq: 2, Pos: PosFaceUpAttack}
	st.ApplyMessage(MsgMove, makeNativeMove(3001, 0, uint8(LocExtra), 0, PosFaceDownDefense, 0, uint8(LocMZone), 3, PosFaceUpAttack, ReasonSummon|ReasonXyz), false)
	st.ApplyMessage(MsgMove, makeNativeMove(1001, 0, uint8(LocMZone), 2, PosFaceUpAttack, 0, uint8(LocMZone|LocOverlay), 3, 0, ReasonMaterial|ReasonXyz), false)
	st.ApplyMessage(MsgSpSummoning, makeNativeSpSummoning(3001, 0, uint8(LocMZone), 3, PosFaceUpAttack), false)

	var xyzEntry *LogEntry
	for i := range st.LogEntries {
		if st.LogEntries[i].Kind == LogSummon && st.LogEntries[i].CardCode == 3001 {
			xyzEntry = &st.LogEntries[i]
		}
	}
	if xyzEntry == nil {
		t.Fatalf("expected LogSummon entry for Xyz monster 3001")
	}
	if xyzEntry.SummonMethod != "Xyz" {
		t.Fatalf("expected SummonMethod=Xyz, got %q", xyzEntry.SummonMethod)
	}
	if len(xyzEntry.Materials) != 1 || xyzEntry.Materials[0].Code != 1001 {
		t.Fatalf("expected 1 nested Xyz material [1001], got %+v", xyzEntry.Materials)
	}
}

func TestDetailedDamageStepSubPhaseProgression(t *testing.T) {
	st := NewDuelState(nil, "DamageStepTest", "You", "Opponent", 8000)
	st.Turn = 2

	expectSub := func(wantShort, wantFull string) {
		t.Helper()
		gotShort, gotFull := st.BattleSubPhaseLabel()
		if gotShort != wantShort || gotFull != wantFull {
			t.Fatalf("BattleSubPhaseLabel() = (%q, %q), want (%q, %q)", gotShort, gotFull, wantShort, wantFull)
		}
		if st.PhaseLabel() != "BP" {
			t.Fatalf("PhaseLabel() = %q, want BP during battle phase 0x%x", st.PhaseLabel(), st.Phase)
		}
	}

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseBattleSt), false)
	expectSub("START", "Start of Battle Phase")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseBattle), false)
	expectSub("B-STEP", "Battle Step")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseDamage), false)
	expectSub("DMG ST", "Start of Damage Step")

	// Flip face-down defender face-up advances Start -> Before Damage Calc.
	st.MZone[1][0] = &FieldCard{Code: 0, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceDownDefense}
	posPayload := make([]byte, 9)
	binary.LittleEndian.PutUint32(posPayload[0:4], 89631139)
	posPayload[4] = 1
	posPayload[5] = uint8(LocMZone)
	posPayload[6] = 0
	posPayload[7] = uint8(PosFaceDownDefense)
	posPayload[8] = uint8(PosFaceUpDefense)
	st.ApplyMessage(MsgPosChange, posPayload, false)
	expectSub("PRE-CAL", "Before Damage Calc")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseDamageCal), false)
	expectSub("DMG CAL", "Damage Calculation")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseDamage), false)
	expectSub("POST-CAL", "After Damage Calc")

	// Battle damage resolved -> End of Damage Step.
	dmgPayload := make([]byte, 5)
	dmgPayload[0] = 1
	binary.LittleEndian.PutUint32(dmgPayload[1:5], 1200)
	st.ApplyMessage(MsgDamage, dmgPayload, false)
	expectSub("DMG END", "End of Damage Step")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseBattleEnd), false)
	expectSub("B-END", "End of Battle Phase")

	st.ApplyMessage(MsgNewPhase, makeNewPhase(PhaseMain2), false)
	if st.IsBattlePhase() {
		t.Fatalf("expected IsBattlePhase()=false in Main Phase 2")
	}
	if sh, fl := st.BattleSubPhaseLabel(); sh != "" || fl != "" {
		t.Fatalf("expected empty BattleSubPhaseLabel outside BP, got (%q, %q)", sh, fl)
	}
}

func TestKnownCardZoneMemoryLifecycle(t *testing.T) {
	st := NewDuelState(nil, "ZoneMemoryTest", "You", "Opponent", 8000)
	st.Turn = 1
	st.Phase = PhaseMain1
	// Opponent has 2 hidden cards in hand (seq 0 and seq 1).
	st.Hand[1] = []*FieldCard{
		{Code: 0, Con: 1, Loc: LocHand, Seq: 0, Pos: PosFaceDownAttack},
		{Code: 0, Con: 1, Loc: LocHand, Seq: 1, Pos: PosFaceDownAttack},
	}

	// 1. Opponent reveals searched card (Infinite Impermanence = 10045474) at Hand seq 1 to local player (p=0).
	var conf []byte
	conf = append(conf, 0) // viewer = local player 0
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], 1) // count = 1 (native)
	conf = append(conf, u32[:]...)
	binary.LittleEndian.PutUint32(u32[:], 10045474)
	conf = append(conf, u32[:]...)
	conf = append(conf, 1, uint8(LocHand))
	binary.LittleEndian.PutUint32(u32[:], 1) // seq = 1
	conf = append(conf, u32[:]...)
	st.ApplyMessage(MsgConfirmCards, conf, false)

	if got := st.KnownZoneCard(1, LocHand, 1); got != 10045474 {
		t.Fatalf("expected KnownZoneCard(1, Hand, 1)=10045474, got %d", got)
	}

	// 2. Opponent plays another card from Hand seq 0 -> remembered card shifts to Hand seq 0.
	st.ApplyMessage(MsgMove, makeNativeMove(0, 1, uint8(LocHand), 0, PosFaceDownAttack, 1, uint8(LocGrave), 0, PosFaceUpAttack, 0), false)
	if got := st.KnownZoneCard(1, LocHand, 0); got != 10045474 {
		t.Fatalf("expected remembered hand card to shift to seq 0, got %d", got)
	}

	// 3. Opponent Sets Hand seq 0 into SZone seq 2 face-down -> memory transfers to SZone 2, while FieldCard.Code stays 0!
	st.ApplyMessage(MsgMove, makeNativeMove(0, 1, uint8(LocHand), 0, PosFaceDownAttack, 1, uint8(LocSZone), 2, PosFaceDownAttack, 0), false)
	if st.SZone[1][2] == nil {
		t.Fatalf("expected opponent Set card in SZone 2")
	}
	if st.SZone[1][2].Code != 0 {
		t.Fatalf("hidden-info violation: Set card FieldCard.Code must remain 0, got %d", st.SZone[1][2].Code)
	}
	if got := st.KnownZoneCard(1, LocSZone, 2); got != 10045474 {
		t.Fatalf("expected KnownZoneCard(1, SZone, 2)=10045474, got %d", got)
	}

	// 4. MsgShuffleSetCard on SZone invalidates memory so we never show stale info after shuffling.
	var shuf []byte
	shuf = append(shuf, uint8(LocSZone), 1)
	shuf = putNativeLoc(shuf, 1, uint8(LocSZone), 2, PosFaceDownAttack)
	shuf = putNativeLoc(shuf, 1, uint8(LocSZone), 2, PosFaceDownAttack)
	st.ApplyMessage(MsgShuffleSetCard, shuf, false)
	if got := st.KnownZoneCard(1, LocSZone, 2); got != 0 {
		t.Fatalf("expected KnownZoneCard cleared after MsgShuffleSetCard, got %d", got)
	}

	// 5. Book of Moon (face-up opponent monster flipped face-down) remembers identity, then clears when flipped face-up.
	st.MZone[1][0] = &FieldCard{Code: 89631139, Con: 1, Loc: LocMZone, Seq: 0, Pos: PosFaceUpAttack}
	flipDown := make([]byte, 9)
	binary.LittleEndian.PutUint32(flipDown[0:4], 89631139)
	flipDown[4] = 1
	flipDown[5] = uint8(LocMZone)
	flipDown[6] = 0
	flipDown[7] = uint8(PosFaceUpAttack)
	flipDown[8] = uint8(PosFaceDownDefense)
	st.ApplyMessage(MsgPosChange, flipDown, false)

	if st.MZone[1][0].Code != 0 {
		t.Fatalf("expected masked FieldCard.Code=0 after flip-down, got %d", st.MZone[1][0].Code)
	}
	if got := st.KnownZoneCard(1, LocMZone, 0); got != 89631139 {
		t.Fatalf("expected KnownZoneCard(1, MZone, 0)=89631139 after Book of Moon, got %d", got)
	}

	flipUp := make([]byte, 9)
	binary.LittleEndian.PutUint32(flipUp[0:4], 89631139)
	flipUp[4] = 1
	flipUp[5] = uint8(LocMZone)
	flipUp[6] = 0
	flipUp[7] = uint8(PosFaceDownDefense)
	flipUp[8] = uint8(PosFaceUpAttack)
	st.ApplyMessage(MsgPosChange, flipUp, false)
	if got := st.KnownZoneCard(1, LocMZone, 0); got != 0 {
		t.Fatalf("expected KnownZoneCard cleared once flipped face-up, got %d", got)
	}
}
