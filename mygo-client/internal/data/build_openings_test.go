package data

import (
	"slices"
	"testing"
)

func TestOpeningRefinementRestoresTargetOutsideShortlist(t *testing.T) {
	db := strategyFixture()
	db.Cards[1].DescEN = `Add 1 Level 4 LIGHT Dragon monster from your Deck to your hand.`
	// The only legal target is a one-of, below even the first 64 candidates.
	var native []buildCandidate
	var catalog []catalogCard
	for id := uint32(100); id < 165; id++ {
		c := &Card{ID: id, Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4}
		db.Cards[id] = c
		native = append(native, buildCandidate{c: c})
		catalog = append(catalog, catalogCard{id, 1, 20})
	}
	native = append(native, buildCandidate{c: db.Cards[2]})
	catalog = append(catalog, catalogCard{2, 1, 5})
	for _, method := range []string{"catalog", "native"} {
		t.Run(method, func(t *testing.T) {
			d := &Deck{Main: []uint32{1, 1, 1, 3, 3, 3, 4, 4, 4}}
			hands := openingDeals(len(d.Main))
			if method == "catalog" {
				refineCatalogSlots(d, db, nil, catalog, map[uint32]int{1: 1000, 2: 50, 3: 950, 4: 300}, hands)
			} else {
				bl := &Banlist{Limits: map[uint32]int{2: 1}}
				improveOpenings(d, db, bl, [][]buildCandidate{native}, map[uint32][]int{1: {0}, 2: {0}, 4: {0}}, hands)
			}
			if err := CheckBuildTargets(d, db); err != nil || d.CountCopies(db, 1) != 3 || d.CountCopies(db, 2) != 1 || d.CountCopies(db, 3) != 3 {
				t.Fatalf("expected to keep the searchers and restore the target: %v, %v", d.Main, err)
			}
		})
	}
}

func TestCatalogRefinementTriesAnotherCutWhenFirstBreaksSynchro(t *testing.T) {
	db := strategyFixture()
	db.Cards[9] = &Card{ID: 9, Type: TypeMonster | TypeSynchro, LevelRaw: 6, DescEN: "1 Tuner + 1+ non-Tuner monsters"}
	d := &Deck{Main: []uint32{3, 4, 4, 4, 2, 2, 2}, Extra: []uint32{9}}
	// Card 3 is the least popular card, but also the only Tuner. Try a
	// spare Warden instead, without exceeding the catalog's single Search.
	weights := map[uint32]int{3: 100, 4: 200, 1: 150, 2: 950}
	refineCatalogSlots(d, db, nil, []catalogCard{{1, 1, 15}}, weights, openingDeals(len(d.Main)))
	if d.CountCopies(db, 1) != 1 || d.CountCopies(db, 3) != 1 || d.CountCopies(db, 4) != 2 {
		t.Fatalf("lost the only Synchro route or missed the useful swap: %v", d.Main)
	}
}

func TestCatalogRefinementPrefersRepairingLastSearcher(t *testing.T) {
	db := strategyFixture()
	weights := map[uint32]int{1: 300, 2: 100, 3: 900, 4: 950}
	for _, available := range []bool{true, false} {
		d := &Deck{Main: []uint32{1, 3, 3, 4, 4, 4}}
		pool := []catalogCard{{3, 3, 90}}
		if available {
			pool = append(pool, catalogCard{2, 1, 10})
		}
		refineCatalogSlots(d, db, nil, pool, weights, openingDeals(len(d.Main)))
		if err := CheckBuildTargets(d, db); err != nil || slices.Contains(d.Main, 1) != available || slices.Contains(d.Main, 2) != available {
			t.Fatalf("target available: %v, got %v, %v", available, d.Main, err)
		}
	}
}

func TestNativeRefinementSkipsExhaustedPool(t *testing.T) {
	db := strategyFixture()
	d := &Deck{Main: []uint32{3, 3, 3, 4, 4, 4, 2, 2, 2}, Side: []uint32{10}}
	db.Cards[10] = &Card{ID: 10, Alias: 1, Type: TypeSpell}
	bl := &Banlist{Limits: map[uint32]int{1: 2}}
	pools := [][]buildCandidate{{{c: db.Cards[3]}}, {{c: db.Cards[1]}, {c: db.Cards[4]}}}
	terms := map[uint32][]int{3: {0}, 4: {1}, 1: {1}, 2: {0, 1}}
	improveOpenings(d, db, bl, pools, terms, openingDeals(len(d.Main)))
	if !slices.Equal(d.Main, []uint32{3, 3, 3, 1, 4, 4, 2, 2, 2}) || !slices.Equal(d.Side, []uint32{10}) {
		t.Fatalf("expected one legal swap in the second engine, got %+v", d)
	}
}

func TestOpeningTargetExclusions(t *testing.T) {
	db := strategyFixture()
	db.Cards[4].Race = 0x1
	db.Cards[9] = &Card{ID: 9, Alias: 2, Type: TypeMonster, LevelRaw: 4, Attribute: AttrLight, Race: 0x2000, Setcode: 1}
	db.Cards[10] = &Card{ID: 10, Type: TypeMonster, LevelRaw: 4, Race: 0x8000}
	s := strategyFor([]uint32{2, 3, 4, 9, 10, 1}, db, nil)
	for spec, want := range map[string]uint64{
		`non-dragon "beacon" monster`:               0b000110,
		`level 4 non-light monster`:                 0b010100,
		`level 4 monster other than "beacon scout"`: 0b010100,
		`beast-warrior monster`:                     0b010000,
		`non-beast-warrior monster`:                 0b001111,
	} {
		if got := s.matching(spec); got != want {
			t.Errorf("%s: got %06b, want %06b", spec, got, want)
		}
	}
}

func TestOpeningPairedTargetsNeedDistinctCopies(t *testing.T) {
	db := strategyFixture()
	s := strategyFor([]uint32{1, 2, 3, 4}, db, nil)
	for _, text := range []string{
		`Send 1 Dragon monster and 1 non-Dragon monster from your Deck to the GY.`,
		`Send 1 monster and 1 LIGHT Dragon monster from your Deck to the GY.`,
	} {
		c := &Card{ID: 20, Type: TypeSpell, DescEN: text}
		e := s.engine(c, -1)
		if e.missing != "" || !e.liveIn(0b1001) || e.liveIn(0b1101) || e.liveIn(0b0011) {
			t.Errorf("%s: expected a Dragon and a separate monster left in the Deck: %+v", text, e)
		}
	}
}

func TestOpeningPairedLevelsShareTypeAndAttribute(t *testing.T) {
	db := strategyFixture()
	db.Cards[9] = &Card{ID: 9, Type: TypeMonster, LevelRaw: 6, Attribute: AttrLight, Race: 0x2000}
	c := &Card{ID: 10, Type: TypeSpell, DescEN: `Special Summon 1 Level 4 or lower and 1 Level 5 or higher LIGHT Dragon monsters from your Deck.`}
	s := strategyFor([]uint32{2, 3, 4, 9}, db, nil)
	e := s.engine(c, -1)
	if e.missing != "" || !e.liveIn(0b0110) || e.liveIn(0b0001) || e.liveIn(0b1000) {
		t.Fatalf("expected two LIGHT Dragons in separate Level ranges: %+v", e)
	}
	other := &Card{ID: 11, Type: TypeSpell, DescEN: `Special Summon 1 Level 4 DARK Warrior monster and 1 Level 6 LIGHT Dragon monster from your Deck.`}
	if e := s.engine(other, -1); e.missing == "" {
		t.Fatal("the Level 4 LIGHT Dragon cannot satisfy a separate DARK Warrior requirement")
	}
}
