package data

import "testing"

func TestDeckNotesAndMatchups(t *testing.T) {
	root := t.TempDir()

	// Empty deck returns default struct
	n := GetDeckNotes(root, "Blue-Eyes")
	if n.DeckName != "Blue-Eyes" || len(n.Matchups) != 0 {
		t.Fatalf("unexpected empty notes: %+v", n)
	}

	// Save general notes
	n.GeneralNotes = "Open Sage + Maiden; save Ash for Branded Fusion."
	if err := SaveDeckNotes(root, n); err != nil {
		t.Fatalf("SaveDeckNotes failed: %v", err)
	}

	// Add two matchups
	n, err := AddMatchupNote(root, "Blue-Eyes", MatchupNote{
		Opponent: "Snake-Eye",
		Going1st: "End on Spirit Dragon + Drillbeam",
		Going2nd: "Save Nibiru for Promethean Princess",
		SideIn:   "3x Nibiru, 2x Bystial Druiswurm",
		SideOut:  "2x Imperm, 3x Effect Veiler",
	})
	if err != nil || len(n.Matchups) != 1 {
		t.Fatalf("AddMatchupNote 1 failed: len=%d err=%v", len(n.Matchups), err)
	}
	mu1ID := n.Matchups[0].ID

	n, err = AddMatchupNote(root, "Blue-Eyes", MatchupNote{
		Opponent: "Tenpai",
		Going1st: "Set up Roar + Spirit Dragon",
		Going2nd: "Push for OTK before Battle Phase",
		SideIn:   "3x Dimensional Barrier",
		SideOut:  "3x Maxx C",
	})
	if err != nil || len(n.Matchups) != 2 {
		t.Fatalf("AddMatchupNote 2 failed: len=%d err=%v", len(n.Matchups), err)
	}

	// Reload from disk
	reloaded := GetDeckNotes(root, "Blue-Eyes")
	if reloaded.GeneralNotes != "Open Sage + Maiden; save Ash for Branded Fusion." {
		t.Fatalf("general notes did not persist: %q", reloaded.GeneralNotes)
	}
	if len(reloaded.Matchups) != 2 || reloaded.Matchups[0].Opponent != "Snake-Eye" {
		t.Fatalf("matchups did not persist: %+v", reloaded.Matchups)
	}

	// Delete first matchup
	afterDel, err := DeleteMatchupNote(root, "Blue-Eyes", mu1ID)
	if err != nil || len(afterDel.Matchups) != 1 || afterDel.Matchups[0].Opponent != "Tenpai" {
		t.Fatalf("DeleteMatchupNote failed: %+v err=%v", afterDel.Matchups, err)
	}
}
