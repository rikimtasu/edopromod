package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompareBanlistsHonorsWhitelist(t *testing.T) {
	wl := &Banlist{
		Name:      "GOAT",
		Whitelist: true,
		Limits:    map[uint32]int{100: 3},
	}
	std := &Banlist{
		Name:      "OCG",
		Whitelist: false,
		Limits:    map[uint32]int{200: 1},
	}
	diff := CompareBanlists(wl, std, nil, nil, false)
	found200 := false
	for _, entry := range diff.Limited {
		if entry.Code == 200 {
			found200 = true
			if entry.OldLimit != 0 || entry.NewLimit != 1 {
				t.Fatalf("card 200 under whitelist should be 0 -> 1, got %d -> %d", entry.OldLimit, entry.NewLimit)
			}
		}
	}
	if !found200 {
		t.Fatalf("expected card 200 in whitelist diff.Limited, got %+v", diff.Limited)
	}
}

func TestImportDeckTextDigitPrefixedCardName(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			23771716: {ID: 23771716, Name: "7 Colored Fish", Type: TypeMonster | TypeNormal},
		},
	}
	d, _, err := ImportDeckText("7 Colored Fish\n", db)
	if err != nil {
		t.Fatalf("ImportDeckText failed for digit-prefixed name: %v", err)
	}
	if len(d.Main) != 1 || d.Main[0] != 23771716 {
		t.Fatalf("unexpected imported deck: %+v", d.Main)
	}
}

func TestDeleteDeckRejectsPathTraversalAndCleansMetadata(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "escape.ydk")
	if err := os.WriteFile(outside, []byte("#main\n1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := DeleteDeck(root, "../escape"); err == nil {
		t.Fatal("expected DeleteDeck to reject path traversal")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file should remain untouched: %v", err)
	}

	// Verify deleting a valid deck cleans its notes so a later rename can reuse the name.
	d1 := &Deck{Path: filepath.Join(DeckDir(root), "Alpha.ydk"), Main: []uint32{1}}
	d2 := &Deck{Path: filepath.Join(DeckDir(root), "Beta.ydk"), Main: []uint32{2}}
	if err := SaveDeck(d1); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeck(d2); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeckNotes(root, DeckNotes{DeckName: "Alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeckNotes(root, DeckNotes{DeckName: "Beta"}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteDeck(root, "Alpha"); err != nil {
		t.Fatalf("DeleteDeck Alpha failed: %v", err)
	}
	if _, err := RenameDeck(root, "Beta", "Alpha"); err != nil {
		t.Fatalf("RenameDeck Beta -> Alpha after deleting Alpha failed: %v", err)
	}
}

func TestSidePlanUpsertUniqueIDsAfterDelete(t *testing.T) {
	store := &SidePlanStore{}
	store.UpsertPlan("Blue Eye", SideMatchupPlan{Name: "Tenpai"})
	store.UpsertPlan("Blue Eye", SideMatchupPlan{Name: "Tenpai"})
	if len(store.Decks["Blue Eye"]) != 2 {
		t.Fatalf("expected 2 plans, got %d", len(store.Decks["Blue Eye"]))
	}
	firstID := store.Decks["Blue Eye"][0].ID
	secondID := store.Decks["Blue Eye"][1].ID
	store.DeletePlan("Blue Eye", firstID)
	store.UpsertPlan("Blue Eye", SideMatchupPlan{Name: "Tenpai"})
	if len(store.Decks["Blue Eye"]) != 2 {
		t.Fatalf("expected 2 distinct plans after delete+re-add, got %d (overwrote %s)", len(store.Decks["Blue Eye"]), secondID)
	}
}
