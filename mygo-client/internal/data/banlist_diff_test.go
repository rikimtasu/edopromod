package data

import "testing"

func TestCompareBanlistsAndDeckImpact(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			1001: {ID: 1001, Name: "Maxx \"C\"", NameJA: "増殖するG"},
			1002: {ID: 1002, Name: "Ash Blossom", NameJA: "灰流うらら"},
			1003: {ID: 1003, Name: "Called by the Grave"},
			1004: {ID: 1004, Name: "Change of Heart"},
			1005: {ID: 1005, Name: "Pot of Greed"},
			1006: {ID: 1006, Name: "Raigeki"},
		},
	}
	oldBL := &Banlist{
		Name: "2026.01 OCG",
		Limits: map[uint32]int{
			1001: 2, // Semi-Limited -> Forbidden (0)
			1003: 2, // Semi-Limited -> Limited (1)
			1004: 0, // Forbidden -> Semi-Limited (2)
			1005: 0, // Forbidden -> Forbidden (unchanged)
			1006: 1, // Limited -> Unlimited (3)
		},
	}
	newBL := &Banlist{
		Name: "2026.04 OCG",
		Limits: map[uint32]int{
			1001: 0, // Newly Forbidden
			1002: 1, // Unlimited -> Limited (1)
			1003: 1, // Semi -> Limited (1)
			1004: 2, // Forbidden -> Semi-Limited (2)
			1005: 0, // Unchanged
		},
	}
	deck := &Deck{
		Main: []uint32{1001, 1003, 1003},
		Side: []uint32{1006},
	}

	rep := CompareBanlists(oldBL, newBL, db, deck, false)
	if rep.TotalChanges != 5 {
		t.Fatalf("expected 5 total changes (unchanged 1005 excluded), got %d", rep.TotalChanges)
	}
	if rep.DeckImpacted != 3 {
		t.Fatalf("expected 3 deck-impacted cards (1001, 1003, 1006), got %d", rep.DeckImpacted)
	}
	if len(rep.Forbidden) != 1 || rep.Forbidden[0].Code != 1001 || rep.Forbidden[0].OldLimit != 2 || rep.Forbidden[0].NewLimit != 0 {
		t.Fatalf("unexpected Forbidden bucket: %+v", rep.Forbidden)
	}
	if len(rep.Limited) != 2 {
		t.Fatalf("expected 2 Limited entries, got %+v", rep.Limited)
	}
	// Deck card (1003 Called by the Grave) should sort before non-deck card (1002 Ash Blossom)
	if rep.Limited[0].Code != 1003 || !rep.Limited[0].InCurrentDeck {
		t.Fatalf("expected deck-impacted card 1003 first in Limited, got %+v", rep.Limited)
	}
	if len(rep.SemiLimited) != 1 || rep.SemiLimited[0].Code != 1004 {
		t.Fatalf("unexpected SemiLimited bucket: %+v", rep.SemiLimited)
	}
	if len(rep.Unlimited) != 1 || rep.Unlimited[0].Code != 1006 || !rep.Unlimited[0].InCurrentDeck {
		t.Fatalf("unexpected Unlimited bucket: %+v", rep.Unlimited)
	}

	// Test Japanese preference
	repJP := CompareBanlists(oldBL, newBL, db, deck, true)
	if repJP.Forbidden[0].Name != "増殖するG" {
		t.Fatalf("expected Japanese card name, got %q", repJP.Forbidden[0].Name)
	}

	// Test filtering: onlyDeck
	onlyDeck := FilterBanlistDiff(rep, "", true)
	if onlyDeck.TotalChanges != 3 || len(onlyDeck.SemiLimited) != 0 {
		t.Fatalf("unexpected onlyDeck filter result: %+v", onlyDeck)
	}

	// Test filtering: query substring
	byQuery := FilterBanlistDiff(rep, "blossom", false)
	if byQuery.TotalChanges != 1 || len(byQuery.Limited) != 1 || byQuery.Limited[0].Code != 1002 {
		t.Fatalf("unexpected query filter result: %+v", byQuery)
	}
}
