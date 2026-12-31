package data

import (
	"strings"
	"testing"
)

func TestCheckBuildTargets(t *testing.T) {
	db := strategyFixture()
	d := &Deck{Main: []uint32{1}, Side: []uint32{2}}
	if err := CheckBuildTargets(d, db); err == nil || !strings.Contains(err.Error(), "Beacon Search") {
		t.Fatalf("side-only target: %v", err)
	}
	d.Main = append(d.Main, 2)
	for _, tc := range []struct {
		text    string
		missing bool
	}{
		{`Add 1 "Beacon Scout" from your Deck to your hand.`, false},
		{`Add 1 "Beacon Search" from your Deck to your hand.`, true},
		{`Pay 500 LP; add 1 "Beacon Spark" from your Deck to your hand.`, true},
		{`Add 1 "Beacon Spark" or 1 "Beacon Scout" from your Deck to your hand.`, false},
		{`Add 1 "Beacon" Trap from your Deck to your hand.`, true},
		{`Add 1 "Beacon" monster from your Deck to your hand.`, false},
		{`Send 1 card to the GY; Special Summon 1 Level 1 FIRE monster from your hand or Deck.`, true},
		{`Add 1 Level 4 or lower LIGHT Dragon monster from your Deck to your hand.`, false},
		{`Special Summon 1 "Beacon Scout" from your Extra Deck.`, true},
		{`Add 1 "Beacon Spark" from your Deck or GY to your hand.`, false},
		{`Draw 1 card, then you can add 1 "Beacon Spark" from your Deck to your hand.`, false},
		{`If another effect is activated: Set 1 "Beacon" Trap directly from your Deck.`, false},
	} {
		db.Cards[1].DescEN = tc.text
		if err := CheckBuildTargets(d, db); (err != nil) != tc.missing {
			t.Errorf("%s: %v", tc.text, err)
		}
	}
}
