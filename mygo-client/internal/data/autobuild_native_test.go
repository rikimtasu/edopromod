package data

import "testing"

func buildMiniTestDB() *CardDB {
	db := &CardDB{
		Cards: map[uint32]*Card{
			10001: {ID: 10001, Name: "Blue-Eyes White Dragon", NameEN: "Blue-Eyes White Dragon", Setcode: 0xdd, Type: TypeMonster | TypeNormal, ATK: 3000, DEF: 2500, LevelRaw: 8},
			10002: {ID: 10002, Name: "Sage with Eyes of Blue", NameEN: "Sage with Eyes of Blue", Setcode: 0xdd, Type: TypeMonster | TypeEffect | TypeTuner, DescEN: "When this card is Normal Summoned: You can add 1 Level 1 LIGHT Tuner from your Deck to your hand."},
			10003: {ID: 10003, Name: "Maiden of White", NameEN: "Maiden of White", Setcode: 0xdd, Type: TypeMonster | TypeEffect | TypeTuner, DescEN: "You can send this card from your hand or field to the GY; place 1 True Light from your hand or Deck."},
			10004: {ID: 10004, Name: "Blue-Eyes Alternative White Dragon", NameEN: "Blue-Eyes Alternative White Dragon", Setcode: 0xdd, Type: TypeMonster | TypeEffect, DescEN: "Must first be Special Summoned from your hand by revealing 1 Blue-Eyes White Dragon."},
			10005: {ID: 10005, Name: "Blue-Eyes Spirit Dragon", NameEN: "Blue-Eyes Spirit Dragon", Setcode: 0xdd, Type: TypeMonster | TypeSynchro | TypeEffect},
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
