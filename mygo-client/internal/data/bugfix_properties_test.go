package data

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
	"testing/quick"
)

// Property 10 (Wave 5 Small World Bridge Exact-1-Match Symmetry):
// SmallWorldConnected(a, b) is always symmetric, rejects non-monsters, and is true
// if and only if exactly 1 of {Race, Attribute, Level, ATK, DEF} matches.
func TestPropertySmallWorldConnectedSymmetryAndExactMatch(t *testing.T) {
	races := []uint32{0x1, 0x2, 0x4, 0x8, 0x10, 0x20, 0x40}
	attrs := []uint32{0x1, 0x2, 0x4, 0x8, 0x10, 0x20}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		mkMonster := func(id uint32) *Card {
			return &Card{
				ID:        id,
				Type:      TypeMonster | TypeEffect,
				Race:      races[rng.Intn(len(races))],
				Attribute: attrs[rng.Intn(len(attrs))],
				LevelRaw:  uint32(1 + rng.Intn(10)),
				ATK:       int32(rng.Intn(8) * 500),
				DEF:       int32(rng.Intn(8) * 500),
			}
		}
		a := mkMonster(1)
		b := mkMonster(2)
		ab := SmallWorldConnected(a, b)
		ba := SmallWorldConnected(b, a)
		if ab != ba {
			return false
		}
		matches := 0
		if a.Race == b.Race {
			matches++
		}
		if a.Attribute == b.Attribute {
			matches++
		}
		if a.Level() == b.Level() {
			matches++
		}
		if a.ATK == b.ATK {
			matches++
		}
		if a.DEF == b.DEF {
			matches++
		}
		return ab == (matches == 1)
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatalf("SmallWorldConnected property failed: %v", err)
	}
}

// Property 11 (Wave 5 Deck DNA Constraint Mutator Invariants):
// EnforceDeckConstraint strictly enforces Highlander (<=1 copy), NoExtra (0 Extra),
// MonsterMash (100% Monsters in Main), and LowATK (all Monsters <= 1500 ATK) on any random deck.
func TestPropertyDeckConstraintEnforcerInvariants(t *testing.T) {
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		db := &CardDB{Cards: make(map[uint32]*Card)}
		var mainIDs, extraIDs []uint32
		for id := uint32(1); id <= 30; id++ {
			var c *Card
			switch id % 4 {
			case 0:
				c = &Card{ID: id, Type: TypeMonster | TypeEffect, ATK: int32((id % 6) * 600), Attribute: 0x10}
			case 1:
				c = &Card{ID: id, Type: TypeMonster | TypeEffect, ATK: 1200, Attribute: 0x20}
			case 2:
				c = &Card{ID: id, Type: TypeSpell}
			default:
				c = &Card{ID: id, Type: TypeMonster | TypeLink, ATK: int32((id % 5) * 700), Attribute: 0x20}
			}
			db.Cards[id] = c
			if c.IsExtra() {
				extraIDs = append(extraIDs, id)
			} else {
				mainIDs = append(mainIDs, id)
			}
		}

		makeDeck := func() *Deck {
			d := &Deck{}
			for i := 0; i < 20; i++ {
				d.Main = append(d.Main, mainIDs[rng.Intn(len(mainIDs))])
			}
			for i := 0; i < 8; i++ {
				d.Extra = append(d.Extra, extraIDs[rng.Intn(len(extraIDs))])
			}
			return d
		}

		// Highlander: every card appears at most once in Main and Extra
		dH := makeDeck()
		EnforceDeckConstraint(dH, db, ConstraintHighlander)
		seenH := make(map[uint32]int)
		for _, id := range append(append([]uint32(nil), dH.Main...), dH.Extra...) {
			seenH[id]++
			if seenH[id] > 1 {
				return false
			}
		}

		// NoExtra: Extra Deck is completely empty
		dNE := makeDeck()
		EnforceDeckConstraint(dNE, db, ConstraintNoExtra)
		if len(dNE.Extra) != 0 {
			return false
		}

		// MonsterMash: every Main Deck card is a Monster
		dMM := makeDeck()
		EnforceDeckConstraint(dMM, db, ConstraintMonsterMash)
		for _, id := range dMM.Main {
			if c := db.Cards[id]; c != nil && !c.IsMonster() {
				return false
			}
		}

		// LowATK: every Main Deck Monster has 0 <= ATK <= 1500
		dLA := makeDeck()
		EnforceDeckConstraint(dLA, db, ConstraintLowATK)
		for _, id := range dLA.Main {
			if c := db.Cards[id]; c != nil && c.IsMonster() && (c.ATK < 0 || c.ATK > 1500) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatalf("EnforceDeckConstraint property failed: %v", err)
	}
}

// Property 12 (Commit 7d3a3b1f YDKE Encode/Decode Round-Trip & Wave 5 DNA Cosine Bounds):
// Any valid Deck round-trips through ExportYDKE -> ImportDeckText losslessly, and dnaCosine
// is symmetric and bounded in [0, 1] with zero NaN/Inf.
func TestPropertyYDKERoundTripAndDNACosineBounds(t *testing.T) {
	ydkeProp := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		mkSlice := func(maxN int) []uint32 {
			n := rng.Intn(maxN + 1)
			out := make([]uint32, n)
			for i := range out {
				out[i] = uint32(10000 + rng.Intn(99990000))
			}
			return out
		}
		orig := &Deck{
			Main:  mkSlice(45),
			Extra: mkSlice(15),
			Side:  mkSlice(15),
		}
		// Ensure at least 1 card so ImportDeckText treats it as a valid non-empty deck
		if len(orig.Main) == 0 && len(orig.Extra) == 0 && len(orig.Side) == 0 {
			orig.Main = []uint32{89631139}
		}
		encoded := ExportYDKE(orig)
		got, kind, err := ImportDeckText(encoded, nil)
		if err != nil || kind != "YDKE" {
			return false
		}
		if len(got.Main) == 0 && len(orig.Main) == 0 {
			got.Main = orig.Main
		}
		if len(got.Extra) == 0 && len(orig.Extra) == 0 {
			got.Extra = orig.Extra
		}
		if len(got.Side) == 0 && len(orig.Side) == 0 {
			got.Side = orig.Side
		}
		return reflect.DeepEqual(got.Main, orig.Main) &&
			reflect.DeepEqual(got.Extra, orig.Extra) &&
			reflect.DeepEqual(got.Side, orig.Side)
	}
	if err := quick.Check(ydkeProp, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("YDKE round-trip property failed: %v", err)
	}

	cosProp := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		var a, b [dnaDimCount]float64
		for i := 0; i < dnaDimCount; i++ {
			a[i] = rng.Float64() * 5.0
			b[i] = rng.Float64() * 5.0
		}
		ab := dnaCosine(a, b)
		ba := dnaCosine(b, a)
		return !math.IsNaN(ab) && !math.IsInf(ab, 0) && ab >= 0 && ab <= 1.0 && math.Abs(ab-ba) < 1e-9
	}
	if err := quick.Check(cosProp, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("dnaCosine property failed: %v", err)
	}

	// Empty deck round-trip + negative vector clamping in dnaCosine
	emptyEnc := ExportYDKE(&Deck{})
	emptyDec, err := ImportYDKE(emptyEnc)
	if err != nil || len(emptyDec.Main) != 0 || len(emptyDec.Extra) != 0 || len(emptyDec.Side) != 0 {
		t.Fatalf("empty YDKE round-trip failed: err=%v dec=%+v", err, emptyDec)
	}
	var negA, posB [dnaDimCount]float64
	negA[0], posB[0] = -1, 1
	if c := dnaCosine(negA, posB); c < 0 || c > 1 {
		t.Fatalf("dnaCosine failed to clamp negative dot product: %v", c)
	}
}

// Property 13 (Invariant Audit Fix #1 — Small World Solvers Agree on "?" ATK/DEF):
// SmallWorldConnected and smallWorldSharedTrait agree 100% on arbitrary Main Deck monsters,
// including monsters with "?" ATK or DEF (-2 in cards.cdb).
func TestPropertySmallWorldSolversAgreeOnUnknownStats(t *testing.T) {
	attrs := []uint32{0x01, 0x02, 0x04, 0x08, 0x10, 0x20}
	races := []uint32{0x1, 0x2, 0x4, 0x8, 0x10, 0x20}
	stats := []int32{-2, 0, 500, 1200, 1500, 1800, 2500}
	prop := func(a1, a2, r1, r2, l1, l2, atk1, atk2, def1, def2 uint8) bool {
		c1 := &Card{
			ID:        1,
			Type:      TypeMonster | TypeEffect,
			Attribute: attrs[int(a1)%len(attrs)],
			Race:      races[int(r1)%len(races)],
			LevelRaw:  uint32(1 + int(l1)%12),
			ATK:       stats[int(atk1)%len(stats)],
			DEF:       stats[int(def1)%len(stats)],
		}
		c2 := &Card{
			ID:        2,
			Type:      TypeMonster | TypeEffect,
			Attribute: attrs[int(a2)%len(attrs)],
			Race:      races[int(r2)%len(races)],
			LevelRaw:  uint32(1 + int(l2)%12),
			ATK:       stats[int(atk2)%len(stats)],
			DEF:       stats[int(def2)%len(stats)],
		}
		_, ok2 := smallWorldSharedTrait(c1, c2)
		return SmallWorldConnected(c1, c2) == ok2
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatalf("SmallWorld solver agreement property failed: %v", err)
	}
}

// Property 14 (Invariant Audit Fix #2 — TrimBanlistViolations Clears All ValidateDeck CardViolations):
// For any random deck containing legal, banned/limited, Token, Skill, and unknown card IDs,
// TrimBanlistViolations leaves zero CardViolations under ValidateDeck.
func TestPropertyTrimBanlistViolationsEliminatesCardViolations(t *testing.T) {
	const typeSkill uint32 = 0x8000000
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		db := &CardDB{
			Cards: map[uint32]*Card{
				100: {ID: 100, Name: "Legal Monster", Type: TypeMonster | TypeEffect},
				101: {ID: 101, Name: "Limited Spell", Type: TypeSpell},
				102: {ID: 102, Name: "Banned Trap", Type: TypeTrap},
				103: {ID: 103, Name: "Token Card", Type: TypeMonster | TypeToken},
				104: {ID: 104, Name: "Skill Card", Type: typeSkill},
				200: {ID: 200, Name: "Legal Link", Type: TypeMonster | TypeLink},
			},
		}
		bl := &Banlist{Limits: map[uint32]int{101: 1, 102: 0}}
		pool := []uint32{100, 101, 102, 103, 104, 99999999}
		d := &Deck{}
		for i := 0; i < 20; i++ {
			d.Main = append(d.Main, pool[rng.Intn(len(pool))])
		}
		for i := 0; i < 6; i++ {
			d.Extra = append(d.Extra, 200)
		}
		for i := 0; i < 6; i++ {
			d.Side = append(d.Side, pool[rng.Intn(len(pool))])
		}
		TrimBanlistViolations(d, db, bl)
		v := ValidateDeck(d, db, bl)
		return len(v.CardViolations) == 0
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatalf("TrimBanlistViolations post-condition property failed: %v", err)
	}
}

// Property 15 (Invariant Audit Fix #6 — RoleGarnet Override Clears All Positive Stress Tags):
// When every card in a deck (including Ash Blossom, Called By, and GY-setup starters) is
// explicitly tagged RoleGarnet, PlayableRate, AntiHTRate, and all survival rates are 0.
func TestPropertyRoleGarnetClearsAllPositiveStressTags(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			14558127: {ID: 14558127, Name: "Ash Blossom", Type: TypeMonster | TypeEffect, DescEN: "negate that effect"},
			24224830: {ID: 24224830, Name: "Called by the Grave", Type: TypeSpell, DescEN: "banish from graveyard; negate that effect"},
			50000001: {ID: 50000001, Name: "GY Setup Brick", Type: TypeMonster | TypeEffect, DescEN: "Send 1 monster from your Deck to the GY; Special Summon this card."},
		},
	}
	pool := []uint32{14558127, 24224830, 50000001}
	prop := func(seed uint64) bool {
		if seed == 0 {
			seed = 1
		}
		d := &Deck{Main: make([]uint32, 15)}
		roles := make(map[uint32]CardRole, len(pool))
		for i := range d.Main {
			id := pool[i%len(pool)]
			d.Main[i] = id
			roles[id] = RoleGarnet
		}
		rep := RunBatchHandtrapStressTestWithRoles(d, db, roles, 60, false, seed)
		if rep.StartersCount != 0 || rep.ExtendersCount != 0 || rep.AntiHTCount != 0 || rep.HandtrapsCount != 0 || rep.BricksCount != len(d.Main) {
			return false
		}
		if rep.PlayableRate != 0 || rep.AntiHTRate != 0 {
			return false
		}
		for _, sc := range rep.Scenarios {
			if sc.SurviveRate != 0 {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 40}); err != nil {
		t.Fatalf("RoleGarnet stress-tag clearing property failed: %v", err)
	}
}
