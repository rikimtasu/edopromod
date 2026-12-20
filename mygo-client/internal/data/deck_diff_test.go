package data

import "testing"

func TestCompareDecks(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			100: {ID: 100, Name: "Ash Blossom"},
			200: {ID: 200, Name: "Maxx C"},
			300: {ID: 300, Name: "Infinite Impermanence"},
			400: {ID: 400, Name: "Nibiru"},
			500: {ID: 500, Name: "S:P Little Knight"},
		},
	}

	deckA := &Deck{
		Name:  "V1",
		Main:  []uint32{100, 100, 100, 200, 200, 300},
		Extra: []uint32{500},
		Side:  []uint32{400, 400},
	}
	deckB := &Deck{
		Name:  "V2",
		Main:  []uint32{100, 100, 100, 200, 400, 400},
		Extra: []uint32{500},
		Side:  []uint32{300, 300},
	}

	res := CompareDecks(deckA, deckB, db)
	if res.Main.Unchanged != 3 {
		t.Fatalf("expected 3 unchanged Main cards (3x Ash), got %d", res.Main.Unchanged)
	}
	if len(res.Main.Added) != 1 || res.Main.Added[0].Code != 400 || res.Main.Added[0].Delta != 2 {
		t.Fatalf("unexpected Main added: %+v", res.Main.Added)
	}
	if len(res.Main.Removed) != 1 || res.Main.Removed[0].Code != 300 || res.Main.Removed[0].Delta != -1 {
		t.Fatalf("unexpected Main removed: %+v", res.Main.Removed)
	}
	if len(res.Main.Changed) != 1 || res.Main.Changed[0].Code != 200 || res.Main.Changed[0].Delta != -1 {
		t.Fatalf("unexpected Main changed: %+v", res.Main.Changed)
	}
	if res.Extra.Unchanged != 1 || len(res.Extra.Added) != 0 || len(res.Extra.Removed) != 0 {
		t.Fatalf("unexpected Extra diff: %+v", res.Extra)
	}
	if len(res.Side.Added) != 1 || len(res.Side.Removed) != 1 {
		t.Fatalf("unexpected Side diff: %+v", res.Side)
	}
	if res.TotalChanges != 5 {
		t.Fatalf("expected 5 total changed card entries, got %d", res.TotalChanges)
	}
}
