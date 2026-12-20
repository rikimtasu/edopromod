package data

import (
	"math"
	"testing"
	"time"
)

func TestMatchHistoryPersistenceAndStats(t *testing.T) {
	root := t.TempDir()
	base := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	records := []MatchRecord{
		{ID: "1", Timestamp: base, Mode: "solo", DeckName: "Blue-Eyes", Opponent: "EDOPBot", WentFirst: true, Won: true, Turns: 4, FinalLP0: 8000, FinalLP1: 0},
		{ID: "2", Timestamp: base.Add(5 * time.Minute), Mode: "solo", DeckName: "Blue-Eyes", Opponent: "EDOPBot", WentFirst: false, Won: false, Turns: 6, FinalLP0: 0, FinalLP1: 4200},
		{ID: "3", Timestamp: base.Add(10 * time.Minute), Mode: "online", DeckName: "Blue-Eyes", Opponent: "Seto", WentFirst: true, Won: true, Turns: 5, FinalLP0: 6500, FinalLP1: 0},
		{ID: "4", Timestamp: base.Add(15 * time.Minute), Mode: "online", DeckName: "Snake-Eye", Opponent: "Yugi", WentFirst: false, Won: true, Turns: 3, FinalLP0: 8000, FinalLP1: 0},
	}

	for _, r := range records {
		if _, err := AppendMatchRecord(root, r); err != nil {
			t.Fatalf("AppendMatchRecord failed: %v", err)
		}
	}

	loaded := LoadMatchHistory(root)
	if len(loaded) != 4 {
		t.Fatalf("expected 4 records, got %d", len(loaded))
	}
	if loaded[0].ID != "4" {
		t.Fatalf("expected newest record ID=4 first, got %s", loaded[0].ID)
	}

	overall, decks := ComputeMatchStats(loaded)
	if overall.Total != 4 || overall.Wins != 3 || overall.Losses != 1 {
		t.Fatalf("unexpected overall totals: %+v", overall)
	}
	if math.Abs(overall.WinRate-75.0) > 0.01 {
		t.Fatalf("expected 75%% overall win rate, got %.2f", overall.WinRate)
	}
	if overall.FirstTotal != 2 || overall.FirstWins != 2 || math.Abs(overall.FirstWinRate-100.0) > 0.01 {
		t.Fatalf("unexpected going-1st stats: %+v", overall)
	}
	if overall.SecondTotal != 2 || overall.SecondWins != 1 || math.Abs(overall.SecondWinRate-50.0) > 0.01 {
		t.Fatalf("unexpected going-2nd stats: %+v", overall)
	}
	if overall.Streak != 2 {
		t.Fatalf("expected +2 win streak (IDs 4 and 3), got %d", overall.Streak)
	}
	if len(decks) != 2 {
		t.Fatalf("expected 2 deck buckets, got %d", len(decks))
	}
	if decks[0].DeckName != "Blue-Eyes" || decks[0].Total != 3 || decks[0].Wins != 2 {
		t.Fatalf("unexpected top deck stats: %+v", decks[0])
	}
	if math.Abs(decks[0].AvgTurns-5.0) > 0.01 {
		t.Fatalf("expected Blue-Eyes avg turns 5.0, got %.2f", decks[0].AvgTurns)
	}

	// Delete one record
	afterDel, err := DeleteMatchRecord(root, "2")
	if err != nil || len(afterDel) != 3 {
		t.Fatalf("DeleteMatchRecord failed: len=%d err=%v", len(afterDel), err)
	}

	// Clear history
	if err := ClearMatchHistory(root); err != nil {
		t.Fatalf("ClearMatchHistory failed: %v", err)
	}
	if got := LoadMatchHistory(root); len(got) != 0 {
		t.Fatalf("expected empty history after clear, got %d", len(got))
	}
}
