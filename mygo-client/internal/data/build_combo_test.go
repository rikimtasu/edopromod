package data

import (
	"slices"
	"testing"
)

func TestComboSlotChoices(t *testing.T) {
	db := strategyFixture()
	art := *db.Cards[2]
	art.ID, art.Alias = 12, 2
	db.Cards[12] = &art
	d := &Deck{Main: []uint32{1, 2, 4, 12}, Side: []uint32{4}}
	for id := uint32(100); id < 112; id++ {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeNormal, LevelRaw: 8}
		d.Main = append(d.Main, id, id, id)
	}
	keep := d.Clone()
	keep.Main = slices.Delete(keep.Main, 3, 4)
	policy := BuildPolicy{Pure: true, Keep: keep}
	bl := &Banlist{Limits: map[uint32]int{4: 2}}
	before := d.Clone()
	choices := ComboBuildChoices(d, db, bl, policy, nil)
	if len(choices) != 1 || !slices.Equal(choices[0].Slots, []int{3}) || choices[0].Deck.Main[3] != 1 || !slices.Equal(d.Main, before.Main) {
		t.Fatalf("expected only the surplus print to be replaceable: %v, deck %v", choices, d.Main)
	}
	for _, restricted := range []BuildPolicy{{Keep: d}, {Mode: ConstraintHighlander}, {Keep: keep, Mode: ConstraintMonsterMash}} {
		if choices := ComboBuildChoices(d, db, bl, restricted, nil); len(choices) > 0 {
			t.Fatalf("violated policy %+v: %v", restricted, choices)
		}
	}
	// Both prints are required as Xyz materials. One copy plus the Side
	// Deck card would still be legal but would remove the only known route.
	db.Cards[13] = &Card{ID: 13, Type: TypeMonster | TypeXyz, LevelRaw: 4, DescEN: "2 Level 4 LIGHT Dragon monsters"}
	d.Extra = []uint32{13}
	if choices := ComboBuildChoices(d, db, bl, policy, nil); len(choices) > 0 {
		t.Fatalf("removed a material: %v", choices)
	}
}

func TestComboBuildInstallsWholePackage(t *testing.T) {
	db := strategyFixture()
	// The searcher needs an absent Main target, which in turn summons a
	// missing Extra Deck payoff. Neither standalone addition is sufficient.
	db.Cards[1].DescEN = `You can add 1 "Beacon Scout" from your Deck to your hand.`
	db.Cards[2].DescEN = `Special Summon 1 "Beacon Knight" from your Extra Deck.`
	for _, c := range []*Card{
		{ID: 9, Name: "Beacon Knight", Setcode: 1, Type: TypeMonster | TypeFusion, LevelRaw: 8},
		{ID: 10, Name: "Beacon Guide", Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4},
		{ID: 11, Name: "Unrelated", Type: TypeMonster | TypeEffect, LevelRaw: 4},
	} {
		db.Cards[c.ID] = c
		db.Sorted = append(db.Sorted, c)
	}
	d := &Deck{Main: []uint32{1}, Side: []uint32{2}}
	for id := uint32(100); id < 113; id++ {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeNormal, LevelRaw: 8}
		d.Main = append(d.Main, id, id, id)
	}
	for id := uint32(200); id < 214; id++ {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeLink}
		d.Extra = append(d.Extra, id)
	}
	d.Extra = append(d.Extra, 200)
	before := d.Fingerprint()
	lines := [][]uint32{{1, 2, 10, 9}, {1, 2, 10, 9}, {1, 2, 11, 9}}
	choices := ComboBuildChoices(d, db, nil, BuildPolicy{}, lines)
	if len(choices) != 1 || len(choices[0].Slots) != 3 || choices[0].Payoff != 9 {
		t.Fatalf("expected a single coherent package: %+v", choices)
	}
	out := choices[0].Deck
	if choices[0].JointDraw(d, db) != 0 || choices[0].JointDraw(out, db) != MultivariateHypergeomCombo(40, 5, []ComboCondition{{Copies: 2, Min: 1, Max: -1}, {Copies: 1, Min: 1, Max: -1}, {Copies: 1, Min: 1, Max: -1}}) {
		t.Fatal("joint draw odds must exclude the Side and Extra Decks")
	}
	if out.CountCopies(db, 1) != 2 || out.CountCopies(db, 2) != 2 || out.CountCopies(db, 200) != 1 || !slices.Equal(out.Side, d.Side) || CheckBuildTargets(out, db) != nil || d.Fingerprint() != before {
		t.Fatalf("incomplete package or mutated preview: %+v", out)
	}
	for _, policy := range []BuildPolicy{{Pure: true}, {Mode: ConstraintNoExtra}, {Keep: &Deck{Extra: d.Extra}}} {
		if got := ComboBuildChoices(d, db, nil, policy, lines); len(got) != 0 {
			t.Fatalf("package broke %+v: %v", policy, got)
		}
	}
	for _, limits := range []map[uint32]int{{2: 1}, {9: 0}} {
		if got := ComboBuildChoices(d, db, &Banlist{Limits: limits}, BuildPolicy{}, lines); len(got) != 0 {
			t.Fatalf("package broke %v: %v", limits, got)
		}
	}
}
