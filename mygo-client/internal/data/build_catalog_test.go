package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCatalogBuildRatiosAndFormat(t *testing.T) {
	db := strategyFixture()
	db.Root = t.TempDir()
	var core []catalogCard
	for id := uint32(100); id <= 117; id++ {
		c := &Card{ID: id, Name: "Beacon", Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4}
		db.Cards[id] = c
		db.Sorted = append(db.Sorted, c)
		if id < 113 {
			core = append(core, catalogCard{id, 3, 100})
		}
	}
	db.Cards[101].Alias = 100
	db.Cards[117].Type |= TypeXyz
	profile := func(signature uint32) []catalogCard {
		return append(slices.Clone(core), catalogCard{signature, 1, 100}, catalogCard{116, 3, 90}, catalogCard{117, 2, 100})
	}
	raw, err := json.Marshal(map[string]any{"deck_types": []catalogProfile{{Name: "Beacon", OCG: profile(113), TCG: profile(114), MD: profile(115), OCGSide: []catalogCard{{115, 2, 100}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(db.Root, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(db.Root, "config", "deck_types.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	bl := &Banlist{Limits: map[uint32]int{117: 1}}
	for i, build := range []func(string, *CardDB, *Banlist, int, int, bool) (*Deck, string){AutoBuildArchetypeNativeWithOCGMeta, AutoBuildArchetypeNativeWithTCGMeta, AutoBuildArchetypeNativeWithMDMeta} {
		d, report := build("Beacon", db, bl, 40, 2, false)
		if d == nil || !strings.Contains(report, "EDOPBot catalog") || !ValidateDeck(d, db, bl).Legal || len(d.Main) != 40 {
			t.Fatalf("format %d: %s %+v", i, report, d)
		}
		if d.CountCopies(db, 100) != 3 || d.CountCopies(db, 117) != 1 || !slices.Contains(d.Main, uint32(113+i)) {
			t.Fatalf("ratios: %+v", d)
		}
		if i == 0 && !slices.Equal(d.Side, []uint32{115, 115}) {
			t.Fatalf("catalog side: %v", d.Side)
		}
	}
	for _, q := range []string{"Beacon", "Beacon + Other"} {
		_, report := AutoBuildArchetypeNativeWithOCGMeta(q, db, bl, 40, 0, q == "Beacon")
		if strings.Contains(report, "EDOPBot catalog") {
			t.Fatalf("catalog replaced pure/combo: %s", report)
		}
	}
}

func TestStarterAndInteractionUseSeparateCards(t *testing.T) {
	db := strategyFixture()
	db.Cards[1].Type |= TypeQuickPlay
	db.Cards[1].DescEN += ` Then you can negate the effects of 1 monster.`
	db.Cards[9] = &Card{ID: 9, Name: "Response", Type: TypeTrap, DescEN: `Negate the activation.`}
	s := strategyFor([]uint32{1, 2, 3, 4, 5, 9, 3}, db, []uint64{0b1011101, 0b0111101})
	r := s.openings()
	if r.playable != 2 || r.covered != 1 {
		t.Fatalf("double counted the starter as its own interaction: %+v", r)
	}
}

func TestBuildChecksExtraDeckCostAndControl(t *testing.T) {
	db := strategyFixture()
	db.Cards[9] = &Card{ID: 9, Name: "Beacon Link", Type: TypeMonster | TypeLink, Setcode: 1, LevelRaw: 2}
	s := strategyFor([]uint32{1, 2, 3, 4, 5}, db, nil)
	s.extra = strategyFor([]uint32{9}, db, nil)
	control := &Card{ID: 10, Type: TypeTrap, DescEN: `If you control a "Beacon" Link Monster: Negate the activation.`}
	cost := &Card{ID: 11, Type: TypeSpell, DescEN: `Send 1 Level 2 Fusion Monster from your Extra Deck to the GY; draw 1 card.`}
	if s.engine(control, -1).missing != "" || s.engine(cost, -1).missing == "" {
		t.Fatal("failed to distinguish Link and Fusion requirements")
	}
}
