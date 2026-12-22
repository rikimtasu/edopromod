package data

import "testing"

func TestComputeSmallWorldBridges(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			1: {ID: 1, Name: "Ash Blossom", Type: 0x21, Race: 0x10, Attribute: 0x04, LevelRaw: 3, ATK: 0, DEF: 1800},
			2: {ID: 2, Name: "Effect Veiler", Type: 0x21, Race: 0x02, Attribute: 0x10, LevelRaw: 1, ATK: 0, DEF: 0},
			3: {ID: 3, Name: "Starter Dragon", Type: 0x21, Race: 0x2000, Attribute: 0x10, LevelRaw: 4, ATK: 1800, DEF: 1200},
			4: {ID: 4, Name: "Question ATK", Type: 0x21, Race: 0x01, Attribute: 0x20, LevelRaw: 8, ATK: -2, DEF: -2},
		},
	}
	// Ash (ATK 0) -> Veiler (ATK 0, LIGHT) -> Starter Dragon (LIGHT)
	d := &Deck{Main: []uint32{1, 1, 2, 3, 4}}
	sum := ComputeSmallWorldBridges(d, db)
	if sum.MonsterCount != 4 {
		t.Fatalf("MonsterCount = %d, want 4", sum.MonsterCount)
	}
	if sum.TotalPaths == 0 {
		t.Fatalf("expected at least 1 Small World path")
	}
	found := false
	for _, b := range sum.Bridges {
		if b.RevealID == 1 && b.BridgeID == 2 && b.TargetID == 3 {
			found = true
			if b.RevealTrait != "ATK 0" || b.TargetTrait != "LIGHT" {
				t.Fatalf("unexpected traits: %+v", b)
			}
		}
		if b.RevealID == 4 || b.BridgeID == 4 || b.TargetID == 4 {
			t.Fatalf("card with '?' stats and unique race/attr/level should not bridge: %+v", b)
		}
	}
	if !found {
		t.Fatalf("expected Ash -> Veiler -> Starter Dragon path in %+v", sum.Bridges)
	}
}
