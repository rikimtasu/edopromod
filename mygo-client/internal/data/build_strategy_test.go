package data

import (
	"math/bits"
	"slices"
	"strings"
	"testing"
)

func strategyFixture() *CardDB {
	db := &CardDB{Cards: map[uint32]*Card{}, Setnames: map[uint16]string{1: "Beacon"}}
	for _, c := range []*Card{
		{ID: 1, Name: "Beacon Search", Setcode: 1, Type: TypeSpell, DescEN: `Add 1 "Beacon Scout" from your Deck to your hand. You can only activate 1 "Beacon Search" per turn.`},
		{ID: 2, Name: "Beacon Scout", Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4, Attribute: AttrLight, Race: 0x2000},
		{ID: 3, Name: "Beacon Spark", Setcode: 1, Type: TypeMonster | TypeEffect | TypeTuner, LevelRaw: 2, Attribute: AttrDark},
		{ID: 4, Name: "Beacon Warden", Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4},
		{ID: 5, Name: "Beacon Fusion", Setcode: 1, Type: TypeSpell, DescEN: `Fusion Summon 1 monster from your Extra Deck.`},
		{ID: 6, Name: "Beacon Signal", Setcode: 1, Type: TypeSpell, DescEN: `Reveal 1 "Beacon Spark" in your hand; add 1 Level 4 LIGHT Dragon monster from your Deck to your hand.`},
		{ID: 7, Name: "Beacon Mist", Setcode: 1, Type: TypeSpell, DescEN: `If you control "Absent Knight": Add 1 "Beacon Scout" from your Deck to your hand.`},
		{ID: 8, Name: "Beacon Echo", Setcode: 1, Type: TypeSpell, DescEN: `Target 1 "Absent Knight" in your GY; Special Summon it.`},
	} {
		db.Cards[c.ID] = c
		db.Sorted = append(db.Sorted, c)
	}
	return db
}

func TestAlternativeOpeningEngines(t *testing.T) {
	db := strategyFixture()
	db.Cards[20] = &Card{ID: 20, Type: TypeMonster | TypePendulum, Name: "Enneacraft Scout", DescEN: `Pay 900 LP; reveal 3 "Enneacraft" cards from your Deck, your opponent randomly picks 1 for you to add to your hand.`}
	db.Cards[21] = &Card{ID: 21, Type: TypeSpell, Name: "Enneacraft Signal"}
	s := strategyFor([]uint32{20, 21, 21, 21, 2, 2, 2, 2}, db, []uint64{0b11110001, 0b11100011})
	if r := s.openings(); r.playable != 1 || r.dead != 0 {
		t.Fatalf("must have three targets remaining in deck: %+v", r)
	}
	db.Cards[46983930] = &Card{ID: 46983930, Type: TypeSpell}
	db.Cards[22] = &Card{ID: 22, Type: TypeMonster | TypeEffect, Setcode: 0x1ec, LevelRaw: 7, DescEN: drawSummon}
	s = strategyFor([]uint32{46983930, 22, 2, 2, 2, 2}, db, []uint64{0b111101, 0b111011, 0b111110})
	if r := s.openings(); r.playable != 1 || s.bodies&2 != 0 {
		t.Fatalf("Raise Moon needs a draw trigger in the deck: %+v, bodies %b", r, s.bodies)
	}
}

func TestOpeningDependenciesUsePhysicalCopies(t *testing.T) {
	db := strategyFixture()
	// Three five-card deals: drawable target left in Deck, target already
	// drawn, reveal cost missing. The other two effects have no legal target.
	s := strategyFor([]uint32{6, 3, 2, 4, 5, 7, 8}, db, []uint64{0b0111011, 0b0011111, 0b1111001})
	r := s.openings()
	if r.playable != 1 || r.dead != 2 {
		t.Fatalf("unexpected result: %+v", r)
	}
	d := &Deck{Main: []uint32{1, 3, 4, 5, 6, 7, 8}, Side: []uint32{2}}
	if r := BuildReadiness(d, db); !strings.Contains(r, "0.0%") || !strings.Contains(r, "Beacon Search needs") {
		t.Fatal(r)
	}
	deals := openingDeals(40)
	if len(deals) < 4000 || !slices.Equal(deals, openingDeals(40)) {
		t.Fatal("expected thousands of reproducible deals")
	}
	for _, h := range deals {
		if bits.OnesCount64(h) != 5 || h>>40 != 0 {
			t.Fatalf("bad deal %b", h)
		}
	}
}

func TestBuildUsesSimulationAndSynergy(t *testing.T) {
	db := strategyFixture()
	d := &Deck{Main: []uint32{7, 7, 7, 2, 2, 2, 4, 4, 4}}
	deals := openingDeals(len(d.Main))
	before := strategyFor(d.Main, db, deals).openings()
	pool := []buildCandidate{{c: db.Cards[1]}, {c: db.Cards[2]}}
	rankEnginePieces(pool, db)
	if pool[1].score <= pool[0].score {
		t.Fatal("the named target should earn support credit")
	}
	improveOpenings(d, db, nil, [][]buildCandidate{pool}, map[uint32][]int{7: {0}, 2: {0}, 1: {0}}, deals)
	after := strategyFor(d.Main, db, deals).openings()
	if after.dead != 0 || after.playable <= before.playable || d.CountCopies(db, 1) != 3 {
		t.Fatalf("%v: %+v -> %+v", d.Main, before, after)
	}
}

func TestExtraDeckMaterialRoutes(t *testing.T) {
	db := strategyFixture()
	for _, tc := range []struct {
		name        string
		kind, level uint32
		text        string
		good, bad   []uint32
	}{
		{"Synchro", TypeSynchro, 6, "1 Tuner + 1+ non-Tuner monsters", []uint32{3, 4}, []uint32{2, 4}},
		{"Xyz", TypeXyz, 4, "2 Level 4 monsters", []uint32{2, 4}, []uint32{3, 4}},
		{"Link", TypeLink, 2, "2 monsters with different names", []uint32{2, 4}, []uint32{2, 2}},
		{"Fusion", TypeFusion, 8, `1 monster + "Beacon Scout"`, []uint32{2, 4, 5}, []uint32{2, 5}},
		{"Fusion effect", TypeFusion, 8, `"Beacon Scout" + "Beacon Warden"`, []uint32{2, 4, 5}, []uint32{2, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Card{ID: 100, Type: TypeMonster | tc.kind, LevelRaw: tc.level, DescEN: tc.text}
			if score, why := strategyFor(tc.good, db, []uint64{7}).materialScore(c, nil); why != "" || score == 0 {
				t.Fatalf("rejected %v: %s", tc.good, why)
			}
			if _, why := strategyFor(tc.bad, db, nil).materialScore(c, nil); why == "" {
				t.Fatalf("accepted %v", tc.bad)
			}
		})
	}
}

func TestExtraDeckSummonEffects(t *testing.T) {
	db := strategyFixture()
	// The family also has a card named exactly "Beacon".
	for _, c := range []*Card{
		{ID: 9, Name: "Beacon", Setcode: 1, Type: TypeSpell},
		{ID: 10, Name: "Beacon Knight", Setcode: 1, Type: TypeMonster | TypeFusion | TypeEffect, LevelRaw: 8, Attribute: AttrLight, DescEN: `2 Dragon monsters`},
		{ID: 11, Name: "Scout Knight", Type: TypeMonster | TypeFusion, LevelRaw: 5, DescEN: `1 Dragon monster`},
		{ID: 12, Name: "Signal", Type: TypeSpell},
	} {
		db.Cards[c.ID] = c
		db.Sorted = append(db.Sorted, c)
	}
	for _, tc := range []struct {
		name, text    string
		target, other uint32
		good, bad     []uint32
	}{
		{"named", `Show 2 "Beacon" Monster Cards from your hand, Deck, and/or face-up field, then Special Summon 1 "Beacon Knight" from your Extra Deck.`, 10, 11, []uint32{12, 2, 3}, []uint32{12, 2}},
		{"attribute", `Target 1 "Beacon" monster you control; send it to the GY, then Special Summon 1 "Beacon" monster from your Extra Deck with the same Attribute.`, 10, 11, []uint32{12, 2}, []uint32{12, 3}},
		{"revealed", `Reveal 1 "Beacon" Fusion Monster in your Extra Deck, and for every 4 Levels it has (round down), send 1 "Beacon" card from your hand to the GY, then Special Summon that revealed monster. (This is treated as a Fusion Summon.)`, 10, 11, []uint32{12, 2, 9}, []uint32{12, 9}},
		{"level", `Pay 1000 LP; Special Summon 1 Level 5 or lower Fusion Monster from your Extra Deck. (This is treated as a Fusion Summon.)`, 11, 10, []uint32{12, 2}, []uint32{2}},
		{"non-effect", `Pay 1000 LP; Special Summon 1 Level 8 or lower non-Effect Fusion Monster from your Extra Deck. (This is treated as a Fusion Summon.)`, 11, 10, []uint32{12, 2}, []uint32{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db.Cards[12].DescEN = tc.text
			s := strategyFor(tc.good, db, nil)
			s.extra = strategyFor([]uint32{tc.target}, db, nil)
			if hits, why := s.materialHits(db.Cards[tc.target], nil); why != "" || hits != -1 {
				t.Fatalf("expected conditional summon, got %d %q", hits, why)
			}
			if e := s.engine(db.Cards[12], 0); e.missing != "" {
				t.Fatalf("missed an available target: %s", e.missing)
			}
			if !s.losesRoute(*strategyFor(tc.bad, db, nil), []uint32{tc.target}) {
				t.Fatal("allowed a swap that removed the only summon route")
			}
			if _, why := s.materialHits(db.Cards[tc.other], nil); why == "" {
				t.Fatal("effect enabled an unrelated Fusion")
			}
		})
	}
	db.Cards[12].DescEN = `Reveal 1 "Beacon" Fusion Monster in your Extra Deck; add 1 monster from your Deck to your hand.`
	s := strategyFor([]uint32{12, 2, 2}, db, nil)
	if _, why := s.materialHits(db.Cards[10], nil); why == "" {
		t.Fatal("a reveal alone cannot summon the monster")
	}
}
