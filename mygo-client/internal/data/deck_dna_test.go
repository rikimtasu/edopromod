package data

import (
	"strings"
	"testing"
)

func buildDNATestDB() *CardDB {
	db := &CardDB{
		Cards: map[uint32]*Card{},
		Setnames: map[uint16]string{
			0x111: "FireKingTest",
			0x222: "UnchainedFireTest",
			0x333: "WaterLockConflictTest",
			0x444: "TearMillTest",
		},
	}
	add := func(c *Card) {
		db.Cards[c.ID] = c
		db.Sorted = append(db.Sorted, c)
	}

	// Seed Archetype (0x111): FIRE, Self-Destroy, GY Trigger, FIRE xenolock
	for i := uint32(0); i < 5; i++ {
		add(&Card{
			ID: 1000 + i, Name: "FK Monster " + string(rune('A'+i)), NameEN: "FK Monster " + string(rune('A'+i)),
			Type: TypeMonster | TypeEffect, Attribute: AttrFire, Race: 0x4000, LevelRaw: 4, ATK: 1800, DEF: 200,
			Setcode: 0x111,
			DescEN:  "If this card is destroyed by battle or card effect and sent to the GY: Special Summon 1 monster. You cannot Special Summon monsters, except FIRE monsters.",
		})
	}
	// Partner Archetype (0x222): FIRE, Self-Destroy, GY Trigger (perfect DNA twin!)
	for i := uint32(0); i < 5; i++ {
		add(&Card{
			ID: 2000 + i, Name: "Unchained Twin " + string(rune('A'+i)), NameEN: "Unchained Twin " + string(rune('A'+i)),
			Type: TypeMonster | TypeEffect, Attribute: AttrFire, Race: 0x8, LevelRaw: 4, ATK: 1500, DEF: 1500,
			Setcode: 0x222,
			DescEN:  "You can destroy 1 card you control; Special Summon this card. If this card is destroyed by battle or card effect and sent to the GY: Special Summon 1 monster.",
		})
	}
	// Conflicting Archetype (0x333): WATER, Self-Destroy (should lose to 0x222 because of FIRE lock!)
	for i := uint32(0); i < 5; i++ {
		add(&Card{
			ID: 3000 + i, Name: "Water Conflict " + string(rune('A'+i)), NameEN: "Water Conflict " + string(rune('A'+i)),
			Type: TypeMonster | TypeEffect, Attribute: AttrWater, Race: 0x40, LevelRaw: 7, ATK: 2500, DEF: 2000,
			Setcode: 0x333,
			DescEN:  "If this card is destroyed by battle or card effect and sent to the GY: Special Summon 1 monster.",
		})
	}
	// Opponent GY-Mill Archetype (0x444)
	for i := uint32(0); i < 5; i++ {
		add(&Card{
			ID: 4000 + i, Name: "Tear Mill " + string(rune('A'+i)), NameEN: "Tear Mill " + string(rune('A'+i)),
			Type: TypeMonster | TypeEffect, Attribute: AttrDark, Race: 0x40, LevelRaw: 4, ATK: 1500, DEF: 1200,
			Setcode: 0x444,
			DescEN:  "Send the top 3 cards of your Deck to the GY. If this card is sent to the GY by card effect: Fusion Summon 1 monster.",
		})
	}
	// Secret Tech (no setcode): FIRE Lv4 Self-Destroy + GY Trigger
	add(&Card{
		ID: 5001, Name: "Secret Fire Tech", NameEN: "Secret Fire Tech",
		Type: TypeMonster | TypeEffect, Attribute: AttrFire, Race: 0x4000, LevelRaw: 4, ATK: 1400, DEF: 200,
		DescEN: "You can destroy 1 monster in your hand; Special Summon this card. If this card is destroyed by battle or card effect and sent to the GY: Draw 1 card.",
	})
	// Small World + Bridge test cards:
	// Source: Ash Blossom (FIRE / Zombie / Lv3 / 0 / 1800)
	add(&Card{
		ID: 14558127, Name: "Ash Blossom", NameEN: "Ash Blossom & Joyous Spring",
		Type: TypeMonster | TypeEffect | TypeTuner, Attribute: AttrFire, Race: 0x10, LevelRaw: 3, ATK: 0, DEF: 1800,
		DescEN: "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect.",
	})
	// Bridge: shares ONLY Level 3 with Ash (WATER / Rock / Lv3 / 500 / 500) and ONLY ATK 500 with Target (DARK / Dragon / Lv8 / 500 / 2000)
	add(&Card{
		ID: 6001, Name: "Universal Bridge", NameEN: "Universal Bridge",
		Type: TypeMonster | TypeEffect, Attribute: AttrWater, Race: 0x100, LevelRaw: 3, ATK: 500, DEF: 500,
		DescEN: "Effect monster.",
	})
	add(&Card{
		ID: 6002, Name: "Boss Starter", NameEN: "Boss Starter",
		Type: TypeMonster | TypeEffect, Attribute: AttrDark, Race: 0x2000, LevelRaw: 8, ATK: 500, DEF: 2000,
		DescEN: "If this card is Normal Summoned: Add 1 card from your Deck to your hand.",
	})
	add(&Card{
		ID: 89558743, Name: "Small World", NameEN: "Small World",
		Type: TypeSpell, DescEN: "Reveal 1 monster in your hand...",
	})
	// GY hate counters for Counter-Meta Assassin
	add(&Card{ID: 91800273, Name: "Dimension Shifter", NameEN: "Dimension Shifter", Type: TypeMonster | TypeEffect})
	add(&Card{ID: 33854624, Name: "Bystial Magnamhut", NameEN: "Bystial Magnamhut", Type: TypeMonster | TypeEffect})
	add(&Card{ID: 99177923, Name: "D.D. Crow", NameEN: "D.D. Crow", Type: TypeMonster | TypeEffect})
	return db
}

func TestSmallWorldBridgeSolver(t *testing.T) {
	db := buildDNATestDB()
	if !SmallWorldConnected(db.Cards[14558127], db.Cards[6001]) {
		t.Fatalf("expected Ash Blossom -> Universal Bridge to share exactly Level 3")
	}
	if !SmallWorldConnected(db.Cards[6001], db.Cards[6002]) {
		t.Fatalf("expected Universal Bridge -> Boss Starter to share exactly ATK 500")
	}
	if SmallWorldConnected(db.Cards[14558127], db.Cards[6002]) {
		t.Fatalf("expected Ash Blossom and Boss Starter to share 0 properties")
	}

	d := &Deck{Main: []uint32{14558127, 6002}}
	roles := map[uint32]CardRole{6002: RoleStarter}
	added, rep := AutoInjectSmallWorldPackage(d, db, nil, roles)
	if added == 0 || !strings.Contains(rep, "Universal Bridge") {
		t.Fatalf("expected Small World + Universal Bridge injection, got added=%d rep=%s", added, rep)
	}
}

func TestWildHybridDNADiscoveryAndXenolock(t *testing.T) {
	db := buildDNATestDB()
	d, rep := AutoBuildWildHybridNative("FireKingTest", nil, db, nil, 40, 0, true, ConstraintNone, 0)
	if d == nil {
		t.Fatalf("expected Wild Hybrid deck, got error: %s", rep)
	}
	if !strings.Contains(rep, "UnchainedFireTest") {
		t.Fatalf("expected FIRE DNA twin UnchainedFireTest to beat WATER conflict, got report:\n%s", rep)
	}

	// Highlander constraint should cap every card at 1 copy.
	dh, _ := AutoBuildWildHybridNative("FireKingTest", nil, db, nil, 40, 0, true, ConstraintHighlander, 0)
	if dh == nil {
		t.Fatalf("expected Highlander Wild Hybrid deck")
	}
	seen := map[uint32]int{}
	for _, code := range dh.Main {
		seen[code]++
		if seen[code] > 1 {
			t.Fatalf("Highlander violated for card %d (copies=%d)", code, seen[code])
		}
	}
}

func TestCounterMetaAssassinAndSecretTechRadar(t *testing.T) {
	db := buildDNATestDB()
	d := &Deck{Main: []uint32{1000, 1001, 1002}}

	// Counter-Meta Assassin against TearMillTest (GY/Mill heavy) should inject GY hate into Side.
	added, rep := AutoBuildCounterTechNative(d, "TearMillTest", db, nil)
	if added == 0 || len(d.Side) == 0 || !strings.Contains(rep, "GY") {
		t.Fatalf("expected GY hate Side Deck counters vs TearMillTest, got added=%d side=%d rep=%s", added, len(d.Side), rep)
	}

	// Secret Tech Radar should find Secret Fire Tech (5001) and NOT FireKingTest cards or Ash Blossom.
	techAdded, techRep := InjectSecretTechsNative(d, db, nil, ConstraintNone)
	if techAdded == 0 || !strings.Contains(techRep, "Secret Fire Tech") {
		t.Fatalf("expected Secret Fire Tech to be discovered, got added=%d rep=%s", techAdded, techRep)
	}
}
