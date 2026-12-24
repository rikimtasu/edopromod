package data

import (
	"testing"
)

func TestEnglishAliasOperatorAndFuzzySearch(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			84815190: {ID: 84815190, Name: "Baronne de Fleur", NameEN: "Baronne de Fleur", Type: TypeMonster | TypeSynchro | TypeEffect, ATK: 3000, DEF: 2400, LevelRaw: 10, Attribute: AttrWind, Race: 0x1},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", NameEN: "Infinite Impermanence", Type: TypeTrap},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect | TypeTuner, ATK: 0, DEF: 1800, LevelRaw: 3, Attribute: AttrFire, Race: 0x10},
		},
	}
	db.loadEnglishAliases()
	for _, c := range db.Cards {
		fold := c.NameEN
		for _, al := range c.ENAliases {
			fold += " " + al
		}
		c.SearchFold = FoldChineseQuery(fold)
		db.Sorted = append(db.Sorted, c)
	}

	// 1. Shorthand alias search ("imperm")
	res := db.Filter(SearchFilter{Query: "imperm", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 20)
	if len(res) != 1 || res[0].ID != 10045474 {
		t.Fatalf("expected Infinite Impermanence for 'imperm', got %v", res)
	}

	// 2. Inline operators (atk>=2500 type:synchro attr:wind)
	res = db.Filter(SearchFilter{Query: "atk>=2500 type:synchro attr:wind", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 20)
	if len(res) != 1 || res[0].ID != 84815190 {
		t.Fatalf("expected Baronne de Fleur for operator query, got %v", res)
	}

	// 3. Inline level + tuner operator (lv:3 type:tuner)
	res = db.Filter(SearchFilter{Query: "lv:3 type:tuner", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 20)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom for lv:3 type:tuner, got %v", res)
	}

	// 4. Typo-tolerant fuzzy match ("impermance")
	res = db.Filter(SearchFilter{Query: "impermance", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}, 20)
	if len(res) != 1 || res[0].ID != 10045474 {
		t.Fatalf("expected fuzzy match Infinite Impermanence for 'impermance', got %v", res)
	}
}

func TestDeckRolesAndStressTestOverride(t *testing.T) {
	root := t.TempDir()
	roles := map[uint32]CardRole{
		1001: RoleStarter,
		1002: RoleGarnet,
	}
	if err := SaveDeckRoles(root, "MyDeck", roles); err != nil {
		t.Fatalf("SaveDeckRoles: %v", err)
	}
	reloaded := LoadDeckRoles(root, "MyDeck")
	if reloaded[1001] != RoleStarter || reloaded[1002] != RoleGarnet {
		t.Fatalf("roles not persisted cleanly: %+v", reloaded)
	}

	d := &Deck{Main: []uint32{1001, 1001, 1001, 1002, 1002}}
	sum := ComputeDeckRoleSummary(d, nil, reloaded)
	if sum.Starters != 3 || sum.Garnets != 2 {
		t.Fatalf("unexpected role summary: %+v", sum)
	}

	rep := RunBatchHandtrapStressTestWithRoles(d, nil, reloaded, 200, false, 42)
	if rep.StartersCount != 3 || rep.BricksCount != 2 {
		t.Fatalf("expected role overrides in stress test, got starters=%d bricks=%d", rep.StartersCount, rep.BricksCount)
	}
}

func TestSideMatchupPlanApplyAndPersist(t *testing.T) {
	root := t.TempDir()
	st := LoadSidePlans(root)
	plan := SideMatchupPlan{
		Name:    "vs Tenpai",
		GoFirst: true,
		SideOut: []uint32{100, 100},
		SideIn:  []uint32{200, 201},
	}
	st.UpsertPlan("BlueEyes", plan)
	if err := SaveSidePlans(root, st); err != nil {
		t.Fatalf("SaveSidePlans: %v", err)
	}
	reloaded := LoadSidePlans(root)
	plans := reloaded.PlansForDeck("BlueEyes")
	if len(plans) != 1 || plans[0].Name != "vs Tenpai" {
		t.Fatalf("unexpected reloaded plans: %+v", plans)
	}

	deck := &Deck{
		Main: []uint32{100, 100, 101},
		Side: []uint32{200, 201, 202},
	}
	n, err := ApplySidePlan(deck, nil, plans[0])
	if err != nil || n != 2 {
		t.Fatalf("ApplySidePlan failed: n=%d err=%v", n, err)
	}
	if len(deck.Main) != 3 || len(deck.Side) != 3 {
		t.Fatalf("deck sizes altered: main=%d side=%d", len(deck.Main), len(deck.Side))
	}
}

func TestComboGuideStorePersistence(t *testing.T) {
	root := t.TempDir()
	st := LoadComboGuides(root)
	st.AddGuide(DeckComboGuide{
		DeckName:     "SnakeEye",
		Title:        "1-Card Ash Line",
		StartingHand: []uint32{14558127},
		Endboard:     []uint32{84815190},
		Steps: []ComboGuideStep{
			{Turn: 1, Player: 0, Phase: "M1", Kind: "summon", CardCode: 14558127, CardName: "Ash Blossom"},
		},
	})
	if err := SaveComboGuides(root, st); err != nil {
		t.Fatalf("SaveComboGuides: %v", err)
	}
	reloaded := LoadComboGuides(root)
	guides := reloaded.GuidesForDeck("SnakeEye")
	if len(guides) != 1 || guides[0].Title != "1-Card Ash Line" || len(guides[0].Steps) != 1 {
		t.Fatalf("unexpected reloaded combo guides: %+v", guides)
	}
}
