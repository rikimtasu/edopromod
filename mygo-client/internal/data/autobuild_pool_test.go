package data

import (
	"os"
	"slices"
	"testing"
)

func TestAutoBuildSmallExtraPool(t *testing.T) {
	db := buildMiniTestDB()
	// A small engine, a second artwork of its only Synchro, and generic Links.
	art := *db.Cards[10005]
	art.ID, art.Alias = 10006, 10005
	db.Cards[10006] = &art
	db.Sorted = append(db.Sorted, &art)
	links := []uint32{65741786, 86066372, 2857636, 38342335, 75452921, 99011763, 50277355, 13117073, 85289965, 31833038, 98127546, 52119435, 1861629, 49202162}
	for _, id := range links {
		db.Cards[id] = &Card{ID: id, Type: TypeMonster | TypeEffect | TypeLink, LevelRaw: 2}
	}
	bl := &Banlist{Limits: map[uint32]int{10005: 1, 29301450: 0, 65741786: 1}}
	d, _ := AutoBuildArchetypeNative("Blue-Eyes", db, bl, 40, 0, false)
	if d == nil || len(d.Extra) != 15 || d.CountCopies(db, 10005) != 1 || slices.Contains(d.Extra, uint32(29301450)) {
		t.Fatalf("unexpected Extra Deck: %+v", d)
	}
	for _, id := range d.Extra {
		if d.CountCopies(db, id) > 1 {
			t.Fatalf("duplicate %d while distinct options remain", id)
		}
	}
	pure, _ := AutoBuildArchetypeNative("Blue-Eyes", db, bl, 40, 0, true)
	if len(pure.Extra) != 1 || pure.CountCopies(db, 10005) != 1 {
		t.Fatalf("pure: %v", pure.Extra)
	}
	d.Extra = d.Extra[:8]
	original := slices.Clone(d.Extra)
	CompleteDeckNative(d, db, bl, 40, false)
	if len(d.Extra) != 15 || !slices.Equal(d.Extra[:8], original) {
		t.Fatalf("completion changed existing cards or stopped early: %v", d.Extra)
	}
}

func TestFillExtraDeckRespectsCardPool(t *testing.T) {
	db := buildMiniTestDB()
	db.Cards[10001].Attribute = 0x10
	db.Cards[29301450].Attribute = 0x20
	db.Cards[65741786] = &Card{ID: 65741786, Type: TypeMonster | TypeLink, Attribute: 0x10}
	db.Cards[65741787] = &Card{ID: 65741787, Alias: 65741786, Type: TypeMonster | TypeLink, Attribute: 0x10}
	bl := &Banlist{Limits: map[uint32]int{65741786: 2}}
	d := &Deck{Main: []uint32{10001}, Side: []uint32{65741787}}
	if added := FillExtraDeck(d, db, bl, ConstraintSingleAttr); added != 1 || d.Extra[0] != 65741786 {
		t.Fatalf("expected only one more copy of the matching Link, got %v", d.Extra)
	}
	bl.Name = "Rush Duel"
	if added := FillExtraDeck(d, db, bl, ConstraintNone); added != 0 {
		t.Fatalf("added standard cards under a Rush banlist: %v", d.Extra)
	}
}

func TestAutoBuildRealPool(t *testing.T) {
	root := os.Getenv("EDOPROMOD_TEST_BUILD_ROOT")
	if root == "" {
		t.Skip("requires local database")
	}
	db, err := LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{MatchFormatOCG, MatchFormatTCG} {
		name, _ := PickBanlistForMatchFormat(db, format)
		bl := db.FindBanlist(name)
		if bl == nil {
			t.Fatalf("missing %s banlist", format)
		}
		build := AutoBuildArchetypeNativeWithOCGMeta
		if format == MatchFormatTCG {
			build = AutoBuildArchetypeNativeWithTCGMeta
		}
		for _, q := range []string{"Blue-Eyes", "Diabellstar", "Swordsoul", "Exosister", "Zefra", "Maliss", "Cyberse", "Dark Magician", "Labrynth", "Sky Striker", "Traptrix", "Eldlich", "Odd-Eyes", "Blackwing", "Salamangreat"} {
			t.Run(format+"/"+q, func(t *testing.T) {
				d, msg := build(q, db, bl, 40, 15, false)
				if d == nil {
					t.Fatal(msg)
				}
				t.Logf("snapshot %s %s %s", format, q, d.Fingerprint())
				t.Log(BuildReadiness(d, db))
				if q == "Blue-Eyes" && !slices.ContainsFunc(d.Main, func(id uint32) bool { return deckCopyID(db, id) == 89631139 }) {
					t.Error("missing Blue-Eyes White Dragon from the engine")
				}
				if v := ValidateDeck(d, db, bl); !v.Legal || len(d.Main) != 40 || len(d.Extra) != 15 || len(d.Side) != 15 {
					t.Errorf("%s: %+v, Extra Deck: %v", name, v, d.Extra)
				}
			})
		}
	}
}
