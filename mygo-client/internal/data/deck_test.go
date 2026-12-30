package data

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDeckRemoveOnePrefersSelectedArtThenCountedCopies(t *testing.T) {
	db := &CardDB{Cards: map[uint32]*Card{
		10: {ID: 10}, 11: {ID: 11, Alias: 10}, 12: {ID: 12, Alias: 10},
	}}
	d := &Deck{Extra: []uint32{11, 99, 12}, Side: []uint32{10, 88}}
	if !d.RemoveOne(db, 10) || d.CountCopies(db, 10) != 2 || !slices.Equal(d.Side, []uint32{88}) {
		t.Fatalf("expected only the exact print in Side to be removed: %+v", d)
	}
	if !d.RemoveOne(db, 10) || d.CountCopies(db, 10) != 1 || !slices.Equal(d.Extra, []uint32{11, 99}) {
		t.Fatalf("expected one alternate print to be removed: %+v", d)
	}
	if !d.RemoveOne(db, 10) || d.RemoveOne(db, 10) || !slices.Equal(d.Extra, []uint32{99}) {
		t.Fatalf("removal should stop at zero copies: %+v", d)
	}
}

func TestRenameDeckChangesCaseOnDisk(t *testing.T) {
	root := t.TempDir()
	if err := SaveDeck(&Deck{Path: filepath.Join(DeckDir(root), "dragons.ydk"), Main: []uint32{42}}); err != nil {
		t.Fatal(err)
	}
	if _, err := RenameDeck(root, "dragons", "Dragons"); err != nil {
		t.Fatal(err)
	}
	if names := ListDecks(root); !slices.Equal(names, []string{"Dragons"}) {
		t.Fatalf("case-only rename was lost on reload: %v", names)
	}
}

func TestDeckRenameCarriesSavedWork(t *testing.T) {
	root := t.TempDir()
	d := &Deck{Name: "Old", Path: filepath.Join(DeckDir(root), "Old.ydk"), Main: []uint32{42}}
	if err := SaveDeck(d); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateDeckSnapshot(root, d, "opening", true); err != nil {
		t.Fatal(err)
	}
	org := NewDeckOrganizer()
	org.TogglePin(d.Name)
	if err := SaveDeckOrganizer(root, org); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeckNotes(root, DeckNotes{DeckName: d.Name, GeneralNotes: "Plan A"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveDeckRoles(root, d.Name, map[uint32]CardRole{42: RoleStarter}); err != nil {
		t.Fatal(err)
	}
	guides := LoadComboGuides(root)
	guides.AddGuide(DeckComboGuide{DeckName: d.Name, Title: "Combo"})
	if err := SaveComboGuides(root, guides); err != nil {
		t.Fatal(err)
	}
	plans := LoadSidePlans(root)
	plans.UpsertPlan(d.Name, SideMatchupPlan{Name: "Plan"})
	if err := SaveSidePlans(root, plans); err != nil {
		t.Fatal(err)
	}
	if _, err := RenameDeck(root, d.Name, "New"); err != nil {
		t.Fatal(err)
	}
	if len(ListDeckSnapshots(root, "New")) != 1 || !LoadDeckOrganizer(root).GetMeta("New").Pinned {
		t.Error("lost snapshots or organizer metadata")
	}
	if n := GetDeckNotes(root, "New"); n.DeckName != "New" || n.GeneralNotes != "Plan A" || len(LoadAllDeckNotes(root)) != 1 {
		t.Errorf("notes did not follow rename: %+v", n)
	}
	if LoadDeckRoles(root, "New")[42] != RoleStarter || len(LoadSidePlans(root).Decks["New"]) != 1 {
		t.Error("lost roles or side plan")
	}
	if g := LoadComboGuides(root).GuidesForDeck("New"); len(g) != 1 || g[0].DeckName != "New" {
		t.Errorf("combo guide did not follow rename: %+v", g)
	}
}

func TestDeckRenameDoesNotReplaceUnrelatedNotes(t *testing.T) {
	root := t.TempDir()
	d := &Deck{Name: "Old", Path: filepath.Join(DeckDir(root), "Old.ydk"), Main: []uint32{42}}
	if err := SaveDeck(d); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{d.Name, "New"} {
		if err := SaveDeckNotes(root, DeckNotes{DeckName: name, GeneralNotes: name}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := RenameDeck(root, d.Name, "New"); err == nil {
		t.Error("expected a conflict with the destination's saved notes")
	}
	if !slices.Equal(ListDecks(root), []string{d.Name}) || GetDeckNotes(root, d.Name).GeneralNotes != d.Name || GetDeckNotes(root, "New").GeneralNotes != "New" {
		t.Fatal("failed rename changed existing files")
	}
}

func TestLoadDeckRecognizesSectionCaseAndBOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.ydk")
	if err := os.WriteFile(path, []byte("\ufeff#MAIN\r\n1\r\n#EXTRA\r\n2\r\n!SIDE\r\n3\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDeck(path)
	if err != nil || !slices.Equal(d.Main, []uint32{1}) || !slices.Equal(d.Extra, []uint32{2}) || !slices.Equal(d.Side, []uint32{3}) {
		t.Fatalf("expected one card per section: %+v, %v", d, err)
	}
}

func TestImportYDKERejectsIncompleteCard(t *testing.T) {
	if _, err := ImportYDKE("ydke://AQAAAAI=!!!"); err == nil {
		t.Fatal("truncated passcode was silently discarded")
	}
}
