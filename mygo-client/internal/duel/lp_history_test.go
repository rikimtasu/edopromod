package duel

import (
	"encoding/binary"
	"testing"
)

func TestDuelStateLPHistory(t *testing.T) {
	st := NewDuelState(nil, "Test Duel", "Yugi", "Kaiba", 8000)
	st.RecordLP("Start")

	// Turn 1
	st.ApplyMessage(MsgNewTurn, []byte{0}, false)

	// Player 0 pays 2000 LP
	pay := make([]byte, 5)
	pay[0] = 0
	binary.LittleEndian.PutUint32(pay[1:5], 2000)
	st.ApplyMessage(MsgPayLPCost, pay, false)

	// Player 1 recovers 1500 LP (9500 peak!)
	rec := make([]byte, 5)
	rec[0] = 1
	binary.LittleEndian.PutUint32(rec[1:5], 1500)
	st.ApplyMessage(MsgRecover, rec, false)

	// Player 1 takes 3000 damage (6500)
	dmg := make([]byte, 5)
	dmg[0] = 1
	binary.LittleEndian.PutUint32(dmg[1:5], 3000)
	st.ApplyMessage(MsgDamage, dmg, false)

	if len(st.LPHistory) != 5 {
		t.Fatalf("expected 5 LP snapshots, got %d: %+v", len(st.LPHistory), st.LPHistory)
	}
	last := st.LPHistory[len(st.LPHistory)-1]
	if last.LP0 != 6000 || last.LP1 != 6500 {
		t.Fatalf("unexpected final snapshot: %+v", last)
	}
	if peak := st.PeakLP(); peak != 9500 {
		t.Fatalf("expected PeakLP=9500, got %d", peak)
	}
}
