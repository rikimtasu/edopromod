package data

import (
	"math"
	"testing"
)

func TestMultivariateHypergeomComboMatchesExactMath(t *testing.T) {
	// 1. Single condition must match HypergeomAtLeast identically.
	gotSingle := MultivariateHypergeomCombo(40, 5, []ComboCondition{
		{Name: "Starters", Copies: 12, Min: 1, Max: -1},
	})
	wantSingle := HypergeomAtLeast(40, 12, 5, 1)
	if math.Abs(gotSingle-wantSingle) > 1e-9 {
		t.Fatalf("single condition mismatch: got %.9f want %.9f", gotSingle, wantSingle)
	}

	// 2. Two conditions: >=1 Starter (12) AND 0 Garnets (2) in a 40-card deck, 5-card hand.
	// Exact analytical: [C(38,5) - C(26,5)] / C(40,5)
	// C(40,5)=658008, C(38,5)=501942, C(26,5)=65780 => (501942 - 65780) / 658008 = 436162 / 658008
	gotTwo := MultivariateHypergeomCombo(40, 5, []ComboCondition{
		{Name: "Starters", Copies: 12, Min: 1, Max: -1},
		{Name: "Garnets", Copies: 2, Min: 0, Max: 0},
	})
	wantTwo := float64(501942-65780) / float64(658008)
	if math.Abs(gotTwo-wantTwo) > 1e-9 {
		t.Fatalf("starter+0garnet mismatch: got %.9f want %.9f", gotTwo, wantTwo)
	}

	// 3. Three conditions: >=1 Starter (12), >=1 Extender (6), 0 Garnets (2)
	res := ComputeComboOdds(40, []ComboCondition{
		{Name: "Starters", Copies: 12, Min: 1, Max: -1},
		{Name: "Extenders", Copies: 6, Min: 1, Max: -1},
		{Name: "Garnets", Copies: 2, Min: 0, Max: 0},
	})
	if res.First <= 0 || res.Second <= res.First || res.Second >= 1 {
		t.Fatalf("unexpected 3-condition odds: first=%.4f second=%.4f", res.First, res.Second)
	}

	// 4. Impossible conditions return 0
	if p := MultivariateHypergeomCombo(40, 5, []ComboCondition{
		{Name: "A", Copies: 25, Min: 1, Max: -1},
		{Name: "B", Copies: 20, Min: 1, Max: -1},
	}); p != 0 {
		t.Fatalf("expected 0 when pool sum > deckSize, got %f", p)
	}
	if p := MultivariateHypergeomCombo(40, 5, []ComboCondition{
		{Name: "A", Copies: 10, Min: 4, Max: -1},
		{Name: "B", Copies: 10, Min: 2, Max: -1},
	}); p != 0 {
		t.Fatalf("expected 0 when minSum > handSize, got %f", p)
	}
}
