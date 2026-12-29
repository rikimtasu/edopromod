package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func makeCompatLoc(con, loc, seq, pos uint8) []byte {
	return []byte{con, loc, seq, pos}
}

func makeCompatMovePkt(code uint32, fromCon, fromLoc, fromSeq, fromPos, toCon, toLoc, toSeq, toPos uint8, reason uint32) RawPacket {
	var b [16]byte
	binary.LittleEndian.PutUint32(b[0:4], code)
	copy(b[4:8], makeCompatLoc(fromCon, fromLoc, fromSeq, fromPos))
	copy(b[8:12], makeCompatLoc(toCon, toLoc, toSeq, toPos))
	binary.LittleEndian.PutUint32(b[12:16], reason)
	return RawPacket{Type: MsgMove, Data: b[:]}
}

func makeCompatChainPkt(code uint32, con, loc, seq, pos uint8) RawPacket {
	var b [8]byte
	binary.LittleEndian.PutUint32(b[0:4], code)
	copy(b[4:8], makeCompatLoc(con, loc, seq, pos))
	return RawPacket{Type: MsgChaining, Data: b[:]}
}

func makeCompatSummonPkt(msgType uint8, code uint32, con, loc, seq, pos uint8) RawPacket {
	var b [8]byte
	binary.LittleEndian.PutUint32(b[0:4], code)
	copy(b[4:8], makeCompatLoc(con, loc, seq, pos))
	return RawPacket{Type: msgType, Data: b[:]}
}

func TestAnalyzeReplayHandtrapsChainBlockAndWindows(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			1001: {ID: 1001, Name: "Starter A"},
			1002: {ID: 1002, Name: "Extender B"},
			1003: {ID: 1003, Name: "Search Target C"},
			1004: {ID: 1004, Name: "GY Reborn D"},
			1005: {ID: 1005, Name: "Boss E"},
		},
	}

	var phaseM1 [2]byte
	binary.LittleEndian.PutUint16(phaseM1[:], PhaseMain1)

	pkts := []RawPacket{
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: phaseM1[:]},
		// Normal Summon Starter A -> settled face-up at pkt 3
		makeCompatSummonPkt(MsgSummoning, 1001, 0, uint8(LocMZone), 0, uint8(PosFaceUpAttack)),
		{Type: MsgSummoned},
		// Extra packet so Starter A is settled (>=2 packets) for Ghost Ogre check
		{Type: MsgNewPhase, Data: phaseM1[:]},
		// Self-stacked chain: CL1 Starter A (on-field search), CL2 Extender B (in hand, chain-blocks CL1!)
		makeCompatChainPkt(1001, 0, uint8(LocMZone), 0, uint8(PosFaceUpAttack)),
		makeCompatChainPkt(1002, 0, uint8(LocHand), 0, uint8(PosFaceUpAttack)),
		// Resolve CL2 (GY reborn -> triggers Belle + Impulse)
		{Type: MsgChainSolving, Data: []byte{2}},
		makeCompatMovePkt(1004, 0, uint8(LocGrave), 0, 0, 0, uint8(LocMZone), 1, uint8(PosFaceUpAttack), ReasonEffect),
		{Type: MsgChainSolved, Data: []byte{2}},
		// Resolve CL1 (Deck -> Hand search -> Ash + Droll; Ash is chain-blocked / Dodged!)
		{Type: MsgChainSolving, Data: []byte{1}},
		makeCompatMovePkt(1003, 0, uint8(LocDeck), 0, 0, 0, uint8(LocHand), 0, 0, ReasonEffect),
		{Type: MsgChainSolved, Data: []byte{1}},
		{Type: MsgChainEnd},
		// 4 more confirmed summons to hit Nibiru on the 5th!
		makeCompatSummonPkt(MsgSpSummoning, 1002, 0, uint8(LocMZone), 2, uint8(PosFaceUpAttack)),
		{Type: MsgSpSummoned},
		makeCompatSummonPkt(MsgSpSummoning, 1003, 0, uint8(LocMZone), 3, uint8(PosFaceUpAttack)),
		{Type: MsgSpSummoned},
		makeCompatSummonPkt(MsgSpSummoning, 1004, 0, uint8(LocMZone), 4, uint8(PosFaceUpAttack)),
		{Type: MsgSpSummoned},
		makeCompatSummonPkt(MsgSpSummoning, 1005, 0, uint8(LocMZone), 5, uint8(PosFaceUpAttack)),
		{Type: MsgSpSummoned},
	}

	hits := AnalyzeReplayHandtraps(pkts, true, db)
	found := map[string]ReplayHandtrapHit{}
	for _, h := range hits {
		found[h.ID] = h
	}

	for _, id := range []string{"ash", "imperm", "ghost-ogre", "ghost-belle", "dominus-impulse", "droll", "nibiru"} {
		if _, ok := found[id]; !ok {
			t.Fatalf("expected handtrap window %q in audit, got hits=%+v", id, hits)
		}
	}
	if !found["ash"].Dodged {
		t.Fatalf("expected Ash on CL1 to be marked Dodged (chain-blocked by CL2), got %+v", found["ash"])
	}
	if !found["imperm"].Dodged {
		t.Fatalf("expected Imperm on CL1 to be marked Dodged (chain-blocked by CL2), got %+v", found["imperm"])
	}
	if found["ghost-belle"].Dodged {
		t.Fatalf("expected Ghost Belle on CL2 NOT to be marked Dodged, got %+v", found["ghost-belle"])
	}
	if found["droll"].Scope != "rest-of-turn" {
		t.Fatalf("expected Droll scope=rest-of-turn, got %q", found["droll"].Scope)
	}
}

func TestAnalyzeReplayCardFlowsAttribution(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			2001: {ID: 2001, Name: "Cost Discard Fodder"},
			2002: {ID: 2002, Name: "Searcher Spell"},
			2003: {ID: 2003, Name: "Searched Starter"},
			2004: {ID: 2004, Name: "Link Material"},
			2005: {ID: 2005, Name: "Link Boss"},
		},
	}

	pkts := []RawPacket{
		// 1. Pre-chain cost: discard 2001 from Hand -> GY, claimed by 2002 activation
		makeCompatMovePkt(2001, 0, uint8(LocHand), 0, 0, 0, uint8(LocGrave), 0, 0, ReasonCost),
		makeCompatChainPkt(2002, 0, uint8(LocSZone), 0, uint8(PosFaceUpAttack)),
		// 2. Chain resolution: 2002 adds 2003 from Deck -> Hand
		{Type: MsgChainSolving, Data: []byte{1}},
		makeCompatMovePkt(2003, 0, uint8(LocDeck), 0, 0, 0, uint8(LocHand), 0, 0, ReasonEffect),
		{Type: MsgChainSolved, Data: []byte{1}},
		{Type: MsgChainEnd},
		// 3. Pre-summon material: 2004 MZone -> GY as material, claimed by 2005 Link Summon
		makeCompatMovePkt(2004, 0, uint8(LocMZone), 0, uint8(PosFaceUpAttack), 0, uint8(LocGrave), 1, 0, ReasonMaterial),
		makeCompatSummonPkt(MsgSpSummoning, 2005, 0, uint8(LocMZone), 5, uint8(PosFaceUpAttack)),
		{Type: MsgSpSummoned},
		// 4. Pure rule move should be ignored
		makeCompatMovePkt(2003, 0, uint8(LocHand), 0, 0, 0, uint8(LocDeck), 0, 0, ReasonRule),
	}

	flows := AnalyzeReplayCardFlows(pkts, true, db)
	if len(flows) != 3 {
		t.Fatalf("expected 3 attributed card flows (cost, search, material), got %d: %+v", len(flows), flows)
	}
	hasEdge := func(src, tgt uint32, fromLbl, toLbl string) bool {
		for _, f := range flows {
			if f.SourceCode == src && f.TargetCode == tgt && f.FromLabel == fromLbl && f.ToLabel == toLbl {
				return true
			}
		}
		return false
	}
	if !hasEdge(2002, 2001, "Hand", "GY") {
		t.Fatalf("missing cost edge 2002->2001 (Hand->GY) in %+v", flows)
	}
	if !hasEdge(2002, 2003, "Deck", "Hand") {
		t.Fatalf("missing effect search edge 2002->2003 (Deck->Hand) in %+v", flows)
	}
	if !hasEdge(2005, 2004, "MZone", "GY") {
		t.Fatalf("missing material edge 2005->2004 (MZone->GY) in %+v", flows)
	}
}
