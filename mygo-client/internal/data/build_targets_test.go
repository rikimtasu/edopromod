package data

import (
	"slices"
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

func TestAutoBuildResolvesMissingCrossArchetypeTarget(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			72270339: {ID: 72270339, Name: "Diabellstar the Black Witch", NameEN: "Diabellstar the Black Witch", Setcode: 0x119b, Type: TypeMonster | TypeEffect, LevelRaw: 7, Attribute: AttrDark, DescEN: `You can Special Summon this card (from your hand) by sending 1 card from your hand or field to the GY. If this card is Normal or Special Summoned: You can Set 1 "Sinful Spoils" Spell/Trap from your Deck.`},
			23151193: {ID: 23151193, Name: "Diabellstar Vengeance", NameEN: "Diabellstar Vengeance", Setcode: 0x119b | (0x19e << 16), Type: TypeMonster | TypeEffect, LevelRaw: 8, Attribute: AttrDark},
			80845034: {ID: 80845034, Name: "WANTED: Seeker of Sinful Spoils", NameEN: "WANTED: Seeker of Sinful Spoils", Setcode: 0x19e, Type: TypeSpell | TypeQuickPlay, DescEN: `Add 1 "Diabellstar" monster from your Deck or GY to your hand.`},
			89023486: {ID: 89023486, Name: "Original Sinful Spoils - Snake-Eye", NameEN: "Original Sinful Spoils - Snake-Eye", Setcode: 0x19e | (0x19c << 16), Type: TypeSpell, DescEN: `Send 1 other face-up card you control to the GY; Special Summon 1 Level 1 FIRE monster from your hand or Deck. You can banish this card from your GY, then target 1 "Snake-Eye" or "Diabellstar" monster in your GY; add 1 Level 1 FIRE monster from your Deck to your hand.`},
			90241276: {ID: 90241276, Name: "Snake-Eyes Poplar", NameEN: "Snake-Eyes Poplar", Setcode: 0x19c, Type: TypeMonster | TypeEffect, LevelRaw: 1, Attribute: AttrFire, DescEN: `If this card is Normal or Special Summoned: You can add 1 "Snake-Eye" Spell/Trap from your Deck to your hand.`},
			99990001: {ID: 99990001, Name: "Generic Pyro", NameEN: "Generic Pyro", Type: TypeMonster | TypeNormal, LevelRaw: 1, Attribute: AttrFire},
		},
		Setnames: map[uint16]string{
			0x119b: "Diabellstar",
			0x19e:  "Sinful Spoils",
			0x19c:  "Snake-Eye",
		},
	}
	// Populate competitive staples so a competitive build reaches 40 cards.
	for _, code := range slices.Concat(handtrapPackageCodes, antiHTPackageCodes, breakerPackageCodes) {
		if db.Cards[code] == nil {
			db.Cards[code] = &Card{ID: code, Name: "Staple", NameEN: "Staple", Type: TypeSpell}
		}
	}
	for _, c := range db.Cards {
		db.Sorted = append(db.Sorted, c)
	}

	// Competitive build pulls the synergistic Snake-Eye Level 1 FIRE target.
	comp, rep := AutoBuildArchetypeNativeWithOCGMeta("Diabellstar", db, nil, 40, 0, false)
	if comp == nil {
		t.Fatalf("competitive Diabellstar build failed: %s", rep)
	}
	if err := CheckBuildTargets(comp, db); err != nil {
		t.Fatalf("competitive Diabellstar still missing target: %v", err)
	}
	if len(comp.Main) != 40 || !ValidateDeck(comp, db, nil).Legal {
		t.Fatalf("unexpected competitive Diabellstar deck: len=%d legal=%v", len(comp.Main), ValidateDeck(comp, db, nil).Legal)
	}
	if !slices.Contains(comp.Main, 89023486) || !slices.Contains(comp.Main, 90241276) {
		t.Fatalf("expected Original Sinful Spoils and synergistic Snake-Eyes Poplar, got %v (%s)", comp.Main, rep)
	}

	// Pure build keeps off-archetype cards out and drops the unresolvable card.
	pure, pureRep := AutoBuildArchetypeNative("Diabellstar", db, nil, 40, 0, true)
	if pure == nil {
		t.Fatalf("pure Diabellstar build failed: %s", pureRep)
	}
	if err := CheckBuildTargets(pure, db); err != nil {
		t.Fatalf("pure Diabellstar still missing target: %v", err)
	}
	if slices.Contains(pure.Main, 89023486) || slices.Contains(pure.Main, 90241276) || slices.Contains(pure.Main, 99990001) {
		t.Fatalf("pure Diabellstar should drop Original Sinful Spoils without pulling off-archetype cards: %v", pure.Main)
	}
}
