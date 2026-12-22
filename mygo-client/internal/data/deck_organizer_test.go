package data

import (
	"testing"
)

func TestDeckOrganizerPersistenceAndFiltering(t *testing.T) {
	root := t.TempDir()

	org := LoadDeckOrganizer(root)
	if len(org.AllFolders()) == 0 {
		t.Fatalf("expected default folders, got empty")
	}

	if !org.AddFolder("Regionals") {
		t.Fatalf("expected AddFolder(Regionals) to succeed")
	}
	if org.AddFolder("regionals") {
		t.Fatalf("expected case-insensitive duplicate folder to be rejected")
	}

	org.SetFolder("Snake-Eye", "Regionals")
	org.ToggleTag("Snake-Eye", "OCG")
	org.ToggleTag("Snake-Eye", "Combo")
	org.TogglePin("Snake-Eye")

	org.SetFolder("Labrynth", "Tournament")
	org.ToggleTag("Labrynth", "Control")
	org.ToggleTag("Labrynth", "OCG")

	if err := SaveDeckOrganizer(root, org); err != nil {
		t.Fatalf("SaveDeckOrganizer failed: %v", err)
	}

	reloaded := LoadDeckOrganizer(root)
	decks := []string{"Blue-Eyes", "Labrynth", "Snake-Eye"}

	if got := reloaded.CountInFolder(decks, FolderUnfiled); got != 1 {
		t.Fatalf("expected 1 unfiled deck, got %d", got)
	}
	if got := reloaded.CountInFolder(decks, "Regionals"); got != 1 {
		t.Fatalf("expected 1 deck in Regionals, got %d", got)
	}

	// Pinned deck should sort first even though "Blue-Eyes" < "Snake-Eye" alphabetically.
	allFiltered := reloaded.FilterDecks(decks, FolderAll, FolderAll, "", false)
	if len(allFiltered) != 3 || allFiltered[0] != "Snake-Eye" {
		t.Fatalf("expected Snake-Eye pinned first, got %v", allFiltered)
	}

	// Tag filter + query
	ocg := reloaded.FilterDecks(decks, FolderAll, "OCG", "", false)
	if len(ocg) != 2 {
		t.Fatalf("expected 2 OCG decks, got %v", ocg)
	}
	byTagQuery := reloaded.FilterDecks(decks, FolderAll, FolderAll, "control", false)
	if len(byTagQuery) != 1 || byTagQuery[0] != "Labrynth" {
		t.Fatalf("expected query 'control' to match Labrynth, got %v", byTagQuery)
	}

	// Key card set, persist, rename, and toggle
	reloaded.SetKeyCard("Blue-Eyes", 89631139)
	if err := SaveDeckOrganizer(root, reloaded); err != nil {
		t.Fatalf("SaveDeckOrganizer after SetKeyCard failed: %v", err)
	}
	reloaded2 := LoadDeckOrganizer(root)
	if got := reloaded2.GetMeta("Blue-Eyes").KeyCard; got != 89631139 {
		t.Fatalf("expected persisted key card 89631139, got %d", got)
	}
	reloaded2.RenameDeck("Blue-Eyes", "Blue-Eyes Primite")
	if got := reloaded2.GetMeta("Blue-Eyes Primite").KeyCard; got != 89631139 {
		t.Fatalf("expected RenameDeck to preserve key card, got %d", got)
	}
	if reloaded2.ToggleKeyCard("Blue-Eyes Primite", 89631139) {
		t.Fatalf("expected ToggleKeyCard on existing key card to clear it")
	}
	if got := reloaded2.GetMeta("Blue-Eyes Primite").KeyCard; got != 0 {
		t.Fatalf("expected cleared key card 0, got %d", got)
	}

	// Rename & Delete folder
	reloaded.RenameDeck("Snake-Eye", "Snake-Eye Fiendsmith")
	if reloaded.GetMeta("Snake-Eye Fiendsmith").Folder != "Regionals" || !reloaded.GetMeta("Snake-Eye Fiendsmith").Pinned {
		t.Fatalf("expected RenameDeck to preserve folder and pin")
	}
	reloaded.DeleteFolder("Regionals")
	if reloaded.GetMeta("Snake-Eye Fiendsmith").Folder != "" {
		t.Fatalf("expected DeleteFolder to move deck back to unfiled")
	}
}
