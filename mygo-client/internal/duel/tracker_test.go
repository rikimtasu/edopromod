package duel

import (
	"math"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestComputeDeckTracker(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			101: {ID: 101, Name: "Blue-Eyes White Dragon"},
			102: {ID: 102, Name: "Ash Blossom & Joyous Spring"},
			201: {ID: 201, Name: "Maxx \"C\""},
			202: {ID: 202, Name: "Infinite Impermanence"},
		},
	}
	startMain := []uint32{101, 101, 101, 102, 102}
	st := &DuelState{
		DB:           db,
		DeckCount:    [2]int{2, 35},
		OpponentSeen: map[uint32]int{201: 1},
	}
	st.Hand[0] = []*FieldCard{{Code: 101}}
	st.Grave[0] = []*FieldCard{{Code: 102}, {Code: 102}}
	st.Grave[1] = []*FieldCard{{Code: 202}, {Code: 202}}

	snap := ComputeDeckTracker(st, startMain, db)
	if snap.RemainingTotal != 2 {
		t.Fatalf("RemainingTotal=%d want 2", snap.RemainingTotal)
	}
	if len(snap.MyCards) != 2 {
		t.Fatalf("expected 2 unique deck cards, got %d", len(snap.MyCards))
	}
	// First row should be Blue-Eyes (2 remaining, 100% next draw), second should be Ash (0 remaining, depleted).
	if snap.MyCards[0].CardID != 101 || snap.MyCards[0].Remaining != 2 || math.Abs(snap.MyCards[0].DrawProb-1.0) > 1e-6 {
		t.Fatalf("unexpected row 0: %+v", snap.MyCards[0])
	}
	if snap.MyCards[1].CardID != 102 || !snap.MyCards[1].Depleted {
		t.Fatalf("unexpected row 1: %+v", snap.MyCards[1])
	}
	if len(snap.OpponentCards) != 2 || snap.OpponentTotal != 3 {
		t.Fatalf("unexpected OpponentCards: %+v (total=%d)", snap.OpponentCards, snap.OpponentTotal)
	}
}
