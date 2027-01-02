package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func installTestCatalog(t *testing.T, db *CardDB, profiles ...catalogProfile) {
	t.Helper()
	db.Root = t.TempDir()
	raw, err := json.Marshal(map[string]any{"deck_types": profiles})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(db.Root, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(db.Root, "config", "deck_types.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogBuildsUseIndependentCurrentProfiles(t *testing.T) {
	db := strategyFixture()
	installTestCatalog(t, db, catalogProfile{Name: "Beacon", OCG: []catalogCard{{1, 1, 90}}, OCGSide: []catalogCard{{2, 1, 80}}})
	read := func() (uint32, uint32) {
		main, side, _ := catalogForBuild(db.Root, "Beacon", "ocg")
		if len(main) != 1 || len(side) != 1 {
			t.Fatalf("expected both sections, got %v %v", main, side)
		}
		m, s := main[0].ID, side[0].ID
		main[0].ID, side[0].ID = 0, 0
		return m, s
	}
	for range 2 {
		if m, s := read(); m != 1 || s != 2 {
			t.Fatalf("another build changed the profile: %d %d", m, s)
		}
	}
	path := filepath.Join(db.Root, "config", "deck_types.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `"c":1`, `"c":3`, 1)), 0644); err != nil {
		t.Fatal(err)
	}
	if m, s := read(); m != 3 || s != 2 {
		t.Fatalf("ignored a replacement catalog of the same size: %d %d", m, s)
	}
}

func TestCatalogBuildRatiosAndFormat(t *testing.T) {
	db := strategyFixture()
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
	installTestCatalog(t, db, catalogProfile{Name: "Beacon", OCG: profile(113), TCG: profile(114), MD: profile(115), OCGSide: []catalogCard{{115, 2, 100}}})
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

func TestCatalogMissingTargetFallsBackToLocalPool(t *testing.T) {
	db := strategyFixture()
	db.Setnames[2] = "Night Watch"
	// The catalog omits Beacon Scout, the only target of Beacon Search.
	pool := []catalogCard{{1, 1, 100}}
	for id := uint32(100); id <= 113; id++ {
		c := &Card{ID: id, Name: "Guard", Setcode: 1, Type: TypeMonster | TypeEffect, LevelRaw: 4}
		if id == 113 {
			c.Setcode = 2
		} else {
			pool = append(pool, catalogCard{id, 3, 100})
		}
		db.Cards[id] = c
		db.Sorted = append(db.Sorted, c)
	}
	installTestCatalog(t, db, catalogProfile{Name: "Beacon", OCG: pool}, catalogProfile{Name: "Beacon Night Watch", OCG: pool}, catalogProfile{Name: "Unknown", OCG: pool})
	for _, name := range []string{"Beacon", "Beacon Night Watch"} {
		d, report := AutoBuildArchetypeNative(name, db, nil, 40, 0, false)
		if !ValidateDeck(d, db, nil).Legal || CheckBuildTargets(d, db) != nil || !strings.Contains(report, "Skipped catalog build: Beacon Search needs") {
			t.Fatalf("%s: %s %+v", name, report, d)
		}
		if slices.Contains(d.Main, 113) != (name == "Beacon Night Watch") {
			t.Errorf("unexpected hybrid allocation: %s %v", name, d.Main)
		}
	}
	if d, report := AutoBuildArchetypeNative("Unknown", db, nil, 40, 0, false); d != nil || !strings.Contains(report, "Beacon Search needs") {
		t.Fatalf("lost the original missing-target diagnostic: %s %+v", report, d)
	}
	db.Setnames[3] = "Beacon Night Watch"
	if terms := catalogFallbackTerms("Beacon Night Watch", db); len(terms) != 1 {
		t.Fatalf("split an exact set name: %v", terms)
	}
}

// Exercise every format-specific entry in the bundled catalog. Legality and
// deck sizes are hard requirements; opening estimates are diagnostic only.
func TestAutoBuildCatalogCoverage(t *testing.T) {
	root := os.Getenv("EDOPROMOD_TEST_BUILD_ROOT")
	if root == "" {
		t.Skip("requires local database and EDOPBot catalog")
	}
	raw, err := os.ReadFile(filepath.Join(root, "config", "deck_types.json"))
	if os.IsNotExist(err) {
		t.Skip("missing config/deck_types.json")
	}
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Profiles []catalogProfile `json:"deck_types"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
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
		var total, full, warnings, noStarter int
		var playable, covered, extended, dead int
		for _, p := range catalog.Profiles {
			cards, build := p.OCG, AutoBuildArchetypeNativeWithOCGMeta
			if format == MatchFormatTCG {
				cards, build = p.TCG, AutoBuildArchetypeNativeWithTCGMeta
			}
			if len(cards) == 0 {
				continue
			}
			total++
			d, msg := build(p.Name, db, bl, 40, 15, false)
			if v := ValidateDeck(d, db, bl); !v.Legal || v.MainCount != 40 || v.ExtraCount != 15 || v.SideCount != 15 {
				t.Errorf("%s %s: %s %+v", name, p.Name, msg, v)
				continue
			}
			full++
			s := strategyFor(d.Main, db, openingDeals(len(d.Main)))
			s.extra = strategyFor(d.Extra, db, nil)
			r := s.openings()
			playable += r.playable
			covered += r.covered
			extended += r.extended
			dead += r.dead
			if p.Name == "Raise Moon" || p.Name == "Enneacraft" {
				t.Logf("%s %s: %.1f%% estimated starter access", format, p.Name, float64(r.playable)*100/openingTrials)
			}
			if r.dead > 0 {
				warnings++
				t.Logf("%s %s: %d potentially dead copies: %v", format, p.Name, r.dead, r.missing)
			}
			if r.playable == 0 {
				noStarter++
				t.Logf("%s %s: no starter detected", format, p.Name)
			}
		}
		t.Logf("%s: %d/%d legal 40/15/15 lists, %d with target warnings, %d with no detected starter", name, full, total, warnings, noStarter)
		if full > 0 {
			pct := 100 / float64(full*openingTrials)
			t.Logf("%s: %.2f%% starter, %.2f%% starter + interaction, %.2f%% starter + extender, %d potentially dead copies", name, pct*float64(playable), pct*float64(covered), pct*float64(extended), dead)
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
