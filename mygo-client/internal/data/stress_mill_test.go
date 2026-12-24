package data

import (
	"math"
	"testing"
)

func TestComputeMillOdds(t *testing.T) {
	// 40-card deck, 10 targets, mill 5: ExpectedHits = 5 * 10 / 40 = 1.25
	res := ComputeMillOdds(40, 10, 5)
	if math.Abs(res.ExpectedHits-1.25) > 1e-6 {
		t.Fatalf("ExpectedHits = %.6f, want 1.25", res.ExpectedHits)
	}
	if math.Abs((res.HitZero+res.HitAtLeast1)-1.0) > 1e-6 {
		t.Fatalf("HitZero + HitAtLeast1 = %.6f, want 1.0", res.HitZero+res.HitAtLeast1)
	}
	if res.HitAtLeast2 <= 0 || res.HitAtLeast2 >= res.HitAtLeast1 {
		t.Fatalf("unexpected HitAtLeast2 = %.6f vs HitAtLeast1 = %.6f", res.HitAtLeast2, res.HitAtLeast1)
	}
	if len(res.Distribution) < 6 {
		t.Fatalf("expected distribution length >= 6, got %d", len(res.Distribution))
	}
}

func TestRunBatchHandtrapStressTest(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			1:        {ID: 1, Name: "Starter A", DescEN: "If this card is Normal Summoned: Add 1 card from your Deck to your hand."},
			2:        {ID: 2, Name: "Extender B", DescEN: "You can Special Summon this card from your hand. Send 1 card from your Deck to the GY."},
			24224830: {ID: 24224830, Name: "Called by the Grave", DescEN: "Target 1 monster in your opponent's GY; banish it, and negate its effects."},
			14558127: {ID: 14558127, Name: "Ash Blossom", DescEN: "When a card or effect is activated (Quick Effect): You can discard this card; negate that effect."},
			99:       {ID: 99, Name: "Vanilla Brick", Type: TypeMonster | TypeNormal, DescEN: "A normal monster."},
		},
	}
	deck := &Deck{}
	for i := 0; i < 12; i++ {
		deck.Main = append(deck.Main, 1)
	}
	for i := 0; i < 10; i++ {
		deck.Main = append(deck.Main, 2)
	}
	for i := 0; i < 3; i++ {
		deck.Main = append(deck.Main, 24224830, 14558127)
	}
	for i := 0; i < 12; i++ {
		deck.Main = append(deck.Main, 99)
	}

	rep := RunBatchHandtrapStressTest(deck, db, 1000, false, 42)
	if rep.Trials != 1000 || rep.HandSize != 5 || rep.DeckSize != 40 {
		t.Fatalf("unexpected header: %+v", rep)
	}
	if rep.PlayableRate < 0.85 || rep.PlayableRate > 1.0 {
		t.Fatalf("unexpected playable rate: %.4f", rep.PlayableRate)
	}
	if len(rep.Scenarios) != 5 {
		t.Fatalf("expected 5 stress scenarios, got %d", len(rep.Scenarios))
	}
	if rep.Scenarios[0].SurviveRate < rep.Scenarios[1].SurviveRate {
		t.Fatalf("1-HT survival (%.3f) should be >= 2-HT survival (%.3f)", rep.Scenarios[0].SurviveRate, rep.Scenarios[1].SurviveRate)
	}
}

func TestTriStandardChineseSearch(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			97268402: {ID: 97268402, Name: "Effect Veiler", NameEN: "Effect Veiler", Type: TypeMonster | TypeEffect},
			86066372: {ID: 86066372, Name: "Accesscode Talker", NameEN: "Accesscode Talker", Type: TypeMonster | TypeLink},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect},
		},
	}
	db.loadTriStandardCNNames(t.TempDir())
	for _, c := range db.Cards {
		c.SearchFold = FoldChineseQuery(c.Name + " " + c.NameCNNw + " " + c.NameCNOfficial + " " + c.NameCNMD + " " + c.CNAliases[0])
		db.Sorted = append(db.Sorted, c)
	}

	// NW name: 效果遮蒙者 -> Effect Veiler
	resNW := db.Filter(SearchFilter{Query: "效果遮蒙者", CNStandard: CNStandardNW, Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 10)
	if len(resNW) != 1 || resNW[0].ID != 97268402 {
		t.Fatalf("NW search failed: got %d results", len(resNW))
	}

	// Official CN name: 存取码语者 -> Accesscode Talker
	resOff := db.Filter(SearchFilter{Query: "存取码语者", CNStandard: CNStandardOfficial, Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 10)
	if len(resOff) != 1 || resOff[0].ID != 86066372 {
		t.Fatalf("Official CN search failed: got %d results", len(resOff))
	}

	// MD Traditional CN name: 灰流麗 -> Ash Blossom (matched in both Trad & Simp)
	resMD := db.Filter(SearchFilter{Query: "灰流麗", CNStandard: CNStandardMD, Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 10)
	if len(resMD) != 1 || resMD[0].ID != 14558127 {
		t.Fatalf("MD Traditional CN search failed: got %d results", len(resMD))
	}
}
