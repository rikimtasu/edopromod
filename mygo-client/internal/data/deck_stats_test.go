package data

import (
	"math"
	"testing"
)

func almostEqual(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestHypergeometricExactAndAtLeast(t *testing.T) {
	// Classic Yu-Gi-Oh! 40-card deck, 3 copies:
	// Going 1st (5 cards): P(>=1) = 1 - C(37,5)/C(40,5) = 20010/59280 = 0.3375506
	p1 := HypergeomAtLeast(40, 3, 5, 1)
	if !almostEqual(p1, 0.337551, 1e-5) {
		t.Fatalf("40c/3x/5h P(>=1): got %.6f, want ~0.337551", p1)
	}
	// Going 2nd (6 cards): P(>=1) = 1 - C(37,6)/C(40,6) = 23376/59280 = 0.3943320
	p2 := HypergeomAtLeast(40, 3, 6, 1)
	if !almostEqual(p2, 0.394332, 1e-5) {
		t.Fatalf("40c/3x/6h P(>=1): got %.6f, want ~0.394332", p2)
	}
	// 12 starters in 40 cards, 5-card hand: 1 - C(28,5)/C(40,5) = 1 - 98280/658008 = 0.850640
	pStarters := HypergeomAtLeast(40, 12, 5, 1)
	if !almostEqual(pStarters, 0.850640, 1e-5) {
		t.Fatalf("40c/12x/5h P(>=1): got %.6f, want ~0.850640", pStarters)
	}
	// 0-copy edge case
	if got := HypergeomAtLeast(40, 0, 5, 1); got != 0 {
		t.Fatalf("expected 0 for 0 copies, got %f", got)
	}
	// P(0) + P(>=1) == 1
	pZero := HypergeomZero(40, 3, 5)
	if !almostEqual(pZero+p1, 1.0, 1e-9) {
		t.Fatalf("expected P(0)+P(>=1)=1, got %f", pZero+p1)
	}
}

func TestAnalyzeDeckConsistencyAndSampleHand(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			1: {ID: 1, Type: TypeMonster | TypeEffect | TypeTuner, Name: "Ash Blossom", DescEN: "When a card or effect is activated (Quick Effect): You can discard this card; negate that effect."},
			2: {ID: 2, Type: TypeSpell, Name: "Reinforcement of the Army", DescEN: "Add 1 Level 4 or lower Warrior monster from your Deck to your hand."},
			3: {ID: 3, Type: TypeTrap, Name: "Infinite Impermanence", DescEN: "Target 1 face-up monster your opponent controls; negate its effects."},
		},
	}
	d := &Deck{
		Main: []uint32{1, 1, 1, 2, 2, 2, 3, 3, 3, 3},
	}

	rep := AnalyzeDeckConsistency(d, db)
	if rep.MainCount != 10 || rep.HandTraps != 3 || rep.Starters != 3 || rep.Disruption != 7 {
		t.Fatalf("unexpected consistency counts: %+v", rep)
	}
	if len(rep.CardOdds) != 3 {
		t.Fatalf("expected 3 unique cards in CardOdds, got %d", len(rep.CardOdds))
	}

	hand, rem := DrawSampleHand(d.Main, 5)
	if len(hand) != 5 || len(rem) != 5 {
		t.Fatalf("expected 5 drawn + 5 remaining, got %d + %d", len(hand), len(rem))
	}
}

func TestDeckLevelCurveAndTypeBreakdown(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			10: {ID: 10, Type: TypeMonster | TypeEffect, LevelRaw: 3, Attribute: AttrFire, Name: "Ash"},
			11: {ID: 11, Type: TypeMonster | TypeEffect, LevelRaw: 4, Attribute: AttrDark, Name: "Starter"},
			12: {ID: 12, Type: TypeSpell, Name: "Spell"},
			13: {ID: 13, Type: TypeMonster | TypeLink, LevelRaw: 2, Attribute: AttrDark, Name: "Link2"},
			14: {ID: 14, Type: TypeMonster | TypeXyz, LevelRaw: 4, Attribute: AttrLight, Name: "Rank4"},
		},
	}
	d := &Deck{
		Main:  []uint32{10, 10, 10, 11, 11, 12},
		Extra: []uint32{13, 13, 14},
	}

	rep := AnalyzeDeckConsistency(d, db)
	if len(rep.LevelCurve) != 12 || rep.LevelCurve[2].Count != 3 || rep.LevelCurve[3].Count != 2 || rep.MaxLevelCount != 3 {
		t.Fatalf("unexpected LevelCurve: max=%d curve=%+v", rep.MaxLevelCount, rep.LevelCurve)
	}
	if len(rep.AttrBreakdown) != 2 || rep.AttrBreakdown[0].Label != "FIRE" || rep.AttrBreakdown[0].Count != 3 {
		t.Fatalf("unexpected AttrBreakdown: %+v", rep.AttrBreakdown)
	}
	if len(rep.ExtraBreakdown) != 2 {
		t.Fatalf("expected 2 Extra Deck summon types, got %+v", rep.ExtraBreakdown)
	}
}
