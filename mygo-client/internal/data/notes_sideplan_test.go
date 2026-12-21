package data

import "testing"

func TestApplyMatchupSidePlanStructuredAndText(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			100: {ID: 100, Name: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect},
			200: {ID: 200, Name: "Nibiru, the Primal Being", Type: TypeMonster | TypeEffect},
			300: {ID: 300, Name: "Solemn Judgment", Type: TypeTrap},
			400: {ID: 400, Name: "Lightning Storm", Type: TypeSpell},
		},
	}

	// 1. Structured card IDs
	d := &Deck{
		Name: "Ryzeal",
		Main: []uint32{100, 100, 100, 200, 200},
		Side: []uint32{300, 300, 300, 400},
	}
	plan := MatchupNote{
		Opponent:     "Tenpai",
		SideInCards:  []uint32{300, 300},
		SideOutCards: []uint32{200, 200},
	}
	res := ApplyMatchupSidePlan(d, plan, db)
	if res.SwappedIn != 2 || res.SwappedOut != 2 || len(res.Warnings) != 0 {
		t.Fatalf("unexpected structured result: %+v", res)
	}
	if len(d.Main) != 5 || len(d.Side) != 4 {
		t.Fatalf("unexpected deck counts: main=%d side=%d", len(d.Main), len(d.Side))
	}

	// 2. Text-only fallback parsing ("2x Nibiru" / "2x Solemn Judgment")
	textPlan := MatchupNote{
		Opponent: "Back to Original",
		SideIn:   "2x Nibiru",
		SideOut:  "2x Solemn Judgment",
	}
	res2 := ApplyMatchupSidePlan(d, textPlan, db)
	if res2.SwappedIn != 2 || res2.SwappedOut != 2 || len(res2.Warnings) != 0 {
		t.Fatalf("unexpected text fallback result: %+v", res2)
	}
}

func TestComputeMatchupStats(t *testing.T) {
	recs := []MatchRecord{
		{DeckName: "Blue-Eyes", Opponent: "Ryzeal", WentFirst: true, Won: true, Turns: 3},
		{DeckName: "Blue-Eyes", Opponent: "Ryzeal", WentFirst: false, Won: false, Turns: 4},
		{DeckName: "Blue-Eyes", Opponent: "Maliss", WentFirst: true, Won: true, Turns: 2},
		{DeckName: "Branded", Opponent: "Ryzeal", WentFirst: true, Won: false, Turns: 5},
	}
	stats := ComputeMatchupStats(recs, "Blue-Eyes")
	if len(stats) != 2 {
		t.Fatalf("expected 2 opponents for Blue-Eyes, got %d", len(stats))
	}
	if stats[0].Opponent != "Ryzeal" || stats[0].Wins != 1 || stats[0].Losses != 1 || stats[0].FirstWinRate != 100 || stats[0].SecondWinRate != 0 {
		t.Fatalf("unexpected Ryzeal stats: %+v", stats[0])
	}
	if stats[1].Opponent != "Maliss" || stats[1].WinRate != 100 {
		t.Fatalf("unexpected Maliss stats: %+v", stats[1])
	}
}
