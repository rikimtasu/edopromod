package data

import (
	"strings"
	"testing"
)

func buildMiniTestDB() *CardDB {
	db := &CardDB{
		Cards: map[uint32]*Card{
			10001:    {ID: 10001, Name: "Blue-Eyes White Dragon", NameEN: "Blue-Eyes White Dragon", Setcode: 0xdd, Type: TypeMonster | TypeNormal, ATK: 3000, DEF: 2500, LevelRaw: 8},
			10002:    {ID: 10002, Name: "Sage with Eyes of Blue", NameEN: "Sage with Eyes of Blue", Setcode: 0xdd, Type: TypeMonster | TypeEffect | TypeTuner, DescEN: "When this card is Normal Summoned: You can add 1 Level 1 LIGHT Tuner from your Deck to your hand."},
			10003:    {ID: 10003, Name: "Maiden of White", NameEN: "Maiden of White", Setcode: 0xdd, Type: TypeMonster | TypeEffect | TypeTuner, DescEN: "You can send this card from your hand or field to the GY; place 1 True Light from your hand or Deck."},
			10004:    {ID: 10004, Name: "Blue-Eyes Alternative White Dragon", NameEN: "Blue-Eyes Alternative White Dragon", Setcode: 0xdd, Type: TypeMonster | TypeEffect, DescEN: "Must first be Special Summoned from your hand by revealing 1 Blue-Eyes White Dragon."},
			10005:    {ID: 10005, Name: "Blue-Eyes Spirit Dragon", NameEN: "Blue-Eyes Spirit Dragon", Setcode: 0xdd, Type: TypeMonster | TypeSynchro | TypeEffect},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect | TypeTuner, DescEN: "When a card or effect is activated (Quick Effect): You can discard this card; negate that effect."},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", NameEN: "Infinite Impermanence", Type: TypeTrap, DescEN: "If you control no cards, you can activate this card from your hand."},
			24224830: {ID: 24224830, Name: "Called by the Grave", NameEN: "Called by the Grave", Type: TypeSpell | TypeQuickPlay, DescEN: "Target 1 monster in your opponent's GY; banish it, and negate its effects."},
			24299458: {ID: 24299458, Name: "Forbidden Droplet", NameEN: "Forbidden Droplet", Type: TypeSpell | TypeQuickPlay, DescEN: "Send any number of other cards to the GY; negate effects and halve ATK."},
			27204311: {ID: 27204311, Name: "Nibiru, the Primal Being", NameEN: "Nibiru, the Primal Being", Type: TypeMonster | TypeEffect, DescEN: "During the Main Phase, if your opponent Normal or Special Summoned 5 or more monsters (Quick Effect): Tribute all face-up monsters."},
			29301450: {ID: 29301450, Name: "S:P Little Knight", NameEN: "S:P Little Knight", Type: TypeMonster | TypeLink | TypeEffect},
		},
		Setnames: map[uint16]string{
			0xdd: "Blue-Eyes",
		},
	}
	for _, c := range db.Cards {
		db.Sorted = append(db.Sorted, c)
	}
	return db
}

func TestAutoBuildFillsBeyondEightExtraCards(t *testing.T) {
	db := buildMiniTestDB()
	// One limited archetype monster and just the original seven staples.
	// S:P is already in the fixture, and all seven staples can be played twice.
	for id, kind := range map[uint32]uint32{
		65741786: TypeLink, 86066372: TypeLink, 4280258: TypeLink,
		90448279: TypeXyz, 93039339: TypeXyz, 84815190: TypeSynchro,
	} {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeEffect | kind}
	}
	bl := &Banlist{Limits: map[uint32]int{10005: 1}}
	d, _ := AutoBuildArchetypeNative("Blue-Eyes", db, bl, 40, 0, false)
	if got := len(d.Extra); got != 15 {
		t.Fatalf("auto-built %d Extra Deck cards, want 15: %v", got, d.Extra)
	}
	for _, id := range d.Extra {
		if d.CountCopies(db, id) > min(2, bl.LimitOf(db.Cards[id])) {
			t.Fatalf("too many copies of %d: %v", id, d.Extra)
		}
	}
}

func TestApplyStaplePackageAndBanlist(t *testing.T) {
	db := buildMiniTestDB()
	bl := &Banlist{
		Name:   "Test",
		Limits: map[uint32]int{14558127: 2, 24224830: 1},
	}
	d := &Deck{Main: []uint32{10001, 10002}}
	added, _ := ApplyStaplePackage(d, db, bl, PackageHandtraps, 40)
	if added == 0 {
		t.Fatalf("expected handtraps to be added")
	}
	ashCount := 0
	for _, c := range d.Main {
		if c == 14558127 {
			ashCount++
		}
	}
	if ashCount != 2 {
		t.Fatalf("expected banlist limit of 2 Ash Blossom, got %d", ashCount)
	}
}

func TestAutoBuildArchetypeNativeAndDiffAndSidePlans(t *testing.T) {
	db := buildMiniTestDB()
	d, rep := AutoBuildArchetypeNative("Blue-Eyes", db, nil, 40, 15, false)
	if d == nil || len(d.Main) == 0 || rep == "" {
		t.Fatalf("expected non-empty offline auto-build deck, got %+v %q", d, rep)
	}
	if len(d.Extra) == 0 {
		t.Fatalf("expected extra deck cards in offline auto-build")
	}

	before := &Deck{Main: []uint32{10001, 10001, 10001, 10002, 10002}}
	diff := CompareDeckBuilds(before, d, db, nil)
	if len(diff.AddedCards) == 0 {
		t.Fatalf("expected AddedCards in CompareDeckBuilds diff")
	}

	plans := AutoGenerateSidePlans(d, db, nil)
	if len(plans) == 0 {
		t.Fatalf("expected auto-generated side plans when Side Deck is non-empty")
	}
}

func TestTCGMetaBuildUsesObservedStaplesAndReportsSources(t *testing.T) {
	db := buildMiniTestDB()
	db.Cards[42141493] = &Card{ID: 42141493, Name: "Mulcharmy Fuwalos", NameEN: "Mulcharmy Fuwalos", Type: TypeMonster | TypeEffect}
	db.Cards[84192580] = &Card{ID: 84192580, Name: "Mulcharmy Purulia", NameEN: "Mulcharmy Purulia", Type: TypeMonster | TypeEffect}
	db.Sorted = append(db.Sorted, db.Cards[42141493], db.Cards[84192580])

	deck, report := AutoBuildArchetypeNativeWithTCGMeta("Blue-Eyes", db, nil, 40, 0, false)
	if deck == nil {
		t.Fatal("expected a TCG meta build")
	}
	if !containsCard(deck.Main, 42141493) || !containsCard(deck.Main, 84192580) {
		t.Fatalf("expected the observed Mulcharmy staples in the TCG Main Deck, got %v", deck.Main)
	}
	if !strings.Contains(report, "YGOPRODeck") || !strings.Contains(report, "primite-blue-eyes-751111") {
		t.Fatalf("expected report to include clickable source evidence, got %q", report)
	}
	if metaCardBonus(42141493, tcgMetaStapleCounts) <= metaCardBonus(14558127, tcgMetaStapleCounts) {
		t.Fatal("observed Fuwalos frequency should rank above a staple absent from the sample")
	}
	if metaCardBonus(84192580, tcgMetaStapleCounts) != 8 {
		t.Fatalf("expected Purulia Main Deck evidence score from two sampled lists, got %d", metaCardBonus(84192580, tcgMetaStapleCounts))
	}
}

func TestOCGMetaBuildUsesOCGStaplesAndReportsOCGSources(t *testing.T) {
	db := buildMiniTestDB()
	db.Cards[23434538] = &Card{ID: 23434538, Name: `Maxx "C"`, NameEN: `Maxx "C"`, Type: TypeMonster | TypeEffect}
	db.Cards[42141493] = &Card{ID: 42141493, Name: "Mulcharmy Fuwalos", NameEN: "Mulcharmy Fuwalos", Type: TypeMonster | TypeEffect}
	db.Sorted = append(db.Sorted, db.Cards[23434538], db.Cards[42141493])

	deck, report := AutoBuildArchetypeNativeWithOCGMeta("Blue-Eyes", db, nil, 40, 0, false)
	if deck == nil {
		t.Fatal("expected an OCG meta build")
	}
	if !containsCard(deck.Main, 23434538) || !containsCard(deck.Main, 42141493) {
		t.Fatalf("expected the observed OCG staples in the Main Deck, got %v", deck.Main)
	}
	if !strings.Contains(report, "OCG meta evidence") || !strings.Contains(report, "harpie-amazoness-750784") {
		t.Fatalf("expected report to include OCG-specific source evidence, got %q", report)
	}
	if metaCardBonus(23434538, ocgMetaStapleCounts) != 36 {
		t.Fatalf("expected Maxx C in all nine sampled OCG Main Decks, got score %d", metaCardBonus(23434538, ocgMetaStapleCounts))
	}
}

func containsCard(cards []uint32, code uint32) bool {
	for _, card := range cards {
		if card == code {
			return true
		}
	}
	return false
}

func TestAutoBuildComboUnlimitedAndPureArchetype(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			// Archetype 1: HERO (0x0008) + Elemental HERO sub-archetype (0x3008)
			20001: {ID: 20001, Name: "Elemental HERO Stratos", NameEN: "Elemental HERO Stratos", Setcode: 0x3008, Type: TypeMonster | TypeEffect, DescEN: "When this card is Normal or Special Summoned: You can add 1 \"HERO\" monster from your Deck to your hand."},
			20002: {ID: 20002, Name: "Vision HERO Faris", NameEN: "Vision HERO Faris", Setcode: 0x5008, Type: TypeMonster | TypeEffect, DescEN: "You can discard 1 other \"HERO\" monster; Special Summon this card from your hand."},
			20003: {ID: 20003, Name: "A Hero Lives", NameEN: "A Hero Lives", Setcode: 0, Type: TypeSpell, DescEN: "Pay half your LP; Special Summon 1 Level 4 or lower \"Elemental HERO\" monster from your Deck."},
			20004: {ID: 20004, Name: "Elemental HERO Flame Wingman", NameEN: "Elemental HERO Flame Wingman", Setcode: 0x3008, Type: TypeMonster | TypeFusion | TypeEffect},
			// Unrelated substring trap: "Heroic" (must NOT leak into Pure HERO!)
			20099: {ID: 20099, Name: "Heroic Challenger - Thousand Blades", NameEN: "Heroic Challenger - Thousand Blades", Setcode: 0x006f, Type: TypeMonster | TypeEffect, DescEN: "You can discard 1 \"Heroic\" card; Special Summon 1 \"Heroic\" monster from your Deck."},

			// Archetype 2: Primite (0x01b0)
			21001: {ID: 21001, Name: "Primite Lordly Lode", NameEN: "Primite Lordly Lode", Setcode: 0x01b0, Type: TypeSpell | TypeContinuous, DescEN: "When this card is activated: Add 1 \"Primite\" card from your Deck to your hand."},
			21002: {ID: 21002, Name: "Primite Dragon Ether Beryl", NameEN: "Primite Dragon Ether Beryl", Setcode: 0x01b0, Type: TypeMonster | TypeEffect, DescEN: "If this card is Normal Summoned: You can Set 1 \"Primite\" Spell/Trap directly from your Deck."},
			21003: {ID: 21003, Name: "Primite Roar", NameEN: "Primite Roar", Setcode: 0x01b0, Type: TypeSpell | TypeQuickPlay, DescEN: "Special Summon 1 Normal Monster from your Deck."},

			// Archetype 3: Bystial (0x0188)
			22001: {ID: 22001, Name: "The Bystial Lubellion", NameEN: "The Bystial Lubellion", Setcode: 0x0188, Type: TypeMonster | TypeEffect, DescEN: "You can send this card from your hand to the GY; add 1 \"Bystial\" monster from your Deck to your hand."},
			22002: {ID: 22002, Name: "Bystial Magnamhut", NameEN: "Bystial Magnamhut", Setcode: 0x0188, Type: TypeMonster | TypeEffect, DescEN: "Target 1 LIGHT or DARK monster in either GY; banish it, and Special Summon this card."},

			// Archetype 4: Fiendsmith (0x01b1)
			23001: {ID: 23001, Name: "Fiendsmith Engraver", NameEN: "Fiendsmith Engraver", Setcode: 0x01b1, Type: TypeMonster | TypeEffect, DescEN: "You can discard this card; add 1 \"Fiendsmith\" Spell/Trap from your Deck to your hand."},
			23002: {ID: 23002, Name: "Fiendsmith's Tract", NameEN: "Fiendsmith's Tract", Setcode: 0x01b1, Type: TypeSpell, DescEN: "Add 1 LIGHT Fiend monster from your Deck to your hand, then discard 1 card."},
			23003: {ID: 23003, Name: "Fiendsmith's Requiem", NameEN: "Fiendsmith's Requiem", Setcode: 0x01b1, Type: TypeMonster | TypeLink | TypeEffect},

			// Generic staples (must NOT leak into Pure mode!)
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect | TypeTuner},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", NameEN: "Infinite Impermanence", Type: TypeTrap},
			29301450: {ID: 29301450, Name: "S:P Little Knight", NameEN: "S:P Little Knight", Type: TypeMonster | TypeLink | TypeEffect},
		},
		Setnames: map[uint16]string{
			0x0008: "HERO",
			0x3008: "Elemental HERO",
			0x5008: "Vision HERO",
			0x006f: "Heroic",
			0x01b0: "Primite",
			0x0188: "Bystial",
			0x01b1: "Fiendsmith",
		},
	}
	for _, c := range db.Cards {
		db.Sorted = append(db.Sorted, c)
	}

	// 1. Purer Archetype Build: HERO must include HERO sub-archetypes + A Hero Lives,
	// and MUST EXCLUDE Heroic Challenger and generic staples (Ash/Imperm/S:P).
	pureDeck, pureRep := AutoBuildArchetypeNative("HERO", db, nil, 40, 15, true)
	if pureDeck == nil {
		t.Fatalf("expected pure HERO deck, got nil (%s)", pureRep)
	}
	hasHero := false
	for _, id := range append(append([]uint32{}, pureDeck.Main...), append(pureDeck.Extra, pureDeck.Side...)...) {
		if id == 20001 || id == 20002 {
			hasHero = true
		}
		if id == 20099 {
			t.Fatalf("pure HERO deck leaked unrelated substring card Heroic Challenger (%d)", id)
		}
		if id == 14558127 || id == 10045474 || id == 29301450 {
			t.Fatalf("pure HERO deck leaked generic staple (%d)", id)
		}
	}
	if !hasHero {
		t.Fatalf("expected HERO cards in pure HERO deck")
	}

	// 2. 4-Archetype Combination Auto-Build (up to any amount): every archetype must be represented.
	comboDeck, comboRep := AutoBuildArchetypeNative("HERO + Primite + Bystial + Fiendsmith", db, nil, 40, 0, true)
	if comboDeck == nil {
		t.Fatalf("expected 4-way combo deck, got nil (%s)", comboRep)
	}
	hasSet := map[uint16]bool{}
	for _, id := range comboDeck.Main {
		if c := db.Cards[id]; c != nil {
			sc := uint16(c.Setcode & 0xffff)
			if sc&0x0fff == 0x0008 {
				hasSet[0x0008] = true
			} else {
				hasSet[sc] = true
			}
		}
	}
	for _, wantSC := range []uint16{0x0008, 0x01b0, 0x0188, 0x01b1} {
		if !hasSet[wantSC] {
			t.Fatalf("4-way combo deck missing archetype setcode 0x%x; report:\n%s", wantSC, comboRep)
		}
	}
	if len(comboDeck.Extra) == 0 {
		t.Fatalf("expected Extra Deck cards from HERO/Fiendsmith in 4-way combo")
	}
}
