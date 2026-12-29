package data

import (
	"strings"
	"testing"
)

func TestRushArtDownloadTargets(t *testing.T) {
	ac := NewArtCache(t.TempDir(), false, nil)

	// SD Rush Duel card tries fast YGOProDeck SD first, then falls back to Rush-HD-Pictures PNG.
	sdTargets := ac.downloadTargetsFor(160020001, ArtStyleOCG, ArtQualitySD)
	if len(sdTargets) != 2 {
		t.Fatalf("Rush SD targets len = %d, want 2: %+v", len(sdTargets), sdTargets)
	}
	if !strings.Contains(sdTargets[0].url, "images.ygoprodeck.com/images/cards_small/160020001.jpg") {
		t.Fatalf("Rush SD target[0] = %q", sdTargets[0].url)
	}
	if !strings.Contains(sdTargets[1].url, "Yoshi80/Rush-HD-Pictures/master/pics/160020001.png") || sdTargets[1].notFoundGroup != "rush" {
		t.Fatalf("Rush SD target[1] = %+v", sdTargets[1])
	}

	// HD Rush Duel card prioritizes Rush-HD-Pictures PNG first, then YGOProDeck HD/SD fallbacks.
	hdTargets := ac.downloadTargetsFor(160001017, ArtStyleOCG, ArtQualityHD)
	if len(hdTargets) != 3 {
		t.Fatalf("Rush HD targets len = %d, want 3: %+v", len(hdTargets), hdTargets)
	}
	if !strings.Contains(hdTargets[0].url, "Yoshi80/Rush-HD-Pictures/master/pics/160001017.png") {
		t.Fatalf("Rush HD target[0] = %q", hdTargets[0].url)
	}
}

func TestRushCardScopeAndFilterIsolation(t *testing.T) {
	ocg := &Card{ID: 89631139, Name: "Blue-Eyes White Dragon", OT: 3, Type: TypeMonster | TypeNormal, ATK: 3000}
	rush := &Card{ID: 160001017, Name: "Sevens Road Magician", OT: ScopeRush | 1, Type: TypeMonster | TypeEffect, ATK: 2100}
	db := &CardDB{
		Cards:  map[uint32]*Card{ocg.ID: ocg, rush.ID: rush},
		Sorted: []*Card{ocg, rush},
	}

	if ocg.IsRush() || !rush.IsRush() {
		t.Fatalf("IsRush mismatch: ocg=%v rush=%v", ocg.IsRush(), rush.IsRush())
	}
	if got := rush.ScopeLabel(); got != "Rush" {
		t.Fatalf("rush.ScopeLabel() = %q, want Rush", got)
	}

	// Standard "All" search excludes Rush cards so OCG/TCG deck building stays clean.
	baseFilter := SearchFilter{Category: "All", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}
	stdRes := db.Filter(baseFilter, 50)
	if len(stdRes) != 1 || stdRes[0].ID != ocg.ID {
		t.Fatalf("standard filter = %+v, want only OCG card", stdRes)
	}

	// "Rush" category returns only Rush Duel cards.
	rushFilter := baseFilter
	rushFilter.Category = "Rush"
	rushRes := db.Filter(rushFilter, 50)
	if len(rushRes) != 1 || rushRes[0].ID != rush.ID {
		t.Fatalf("rush category filter = %+v, want only Rush card", rushRes)
	}

	// Selecting a Rush banlist automatically includes Rush cards under "All".
	banFilter := baseFilter
	banFilter.Banlist = &Banlist{Name: "2026.01 Rush"}
	banRes := db.Filter(banFilter, 50)
	if len(banRes) != 2 {
		t.Fatalf("rush banlist filter len = %d, want 2", len(banRes))
	}
}

func TestRushLegendValidationAndTrim(t *testing.T) {
	filler := &Card{ID: 160301005, Name: "Dark Sorcerer", OT: ScopeRush, Type: TypeMonster | TypeNormal, ATK: 1500}
	legMon1 := &Card{ID: 160001000, Name: "Blue-Eyes White Dragon (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeMonster | TypeNormal, ATK: 3000}
	legMon2 := &Card{ID: 160002000, Name: "Dark Magician (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeMonster | TypeNormal, ATK: 2500}
	legSpell1 := &Card{ID: 160204049, Name: "Graceful Charity (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeSpell}
	legSpell2 := &Card{ID: 160417004, Name: "Monster Reborn (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeSpell}
	legTrap1 := &Card{ID: 160014065, Name: "Negate Attack (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeTrap}
	legTrap2 := &Card{ID: 160202019, Name: "Trap Hole (Rush)", OT: ScopeRush | ScopeLegend, Type: TypeTrap}

	db := &CardDB{Cards: map[uint32]*Card{
		filler.ID:    filler,
		legMon1.ID:   legMon1,
		legMon2.ID:   legMon2,
		legSpell1.ID: legSpell1,
		legSpell2.ID: legSpell2,
		legTrap1.ID:  legTrap1,
		legTrap2.ID:  legTrap2,
	}}
	// Fill 37 distinct normal Rush fillers so we don't hit 3-copy limit.
	baseMain := make([]uint32, 0, 40)
	for i := uint32(0); i < 37; i++ {
		id := uint32(160301100 + i)
		db.Cards[id] = &Card{ID: id, Name: "Filler", OT: ScopeRush, Type: TypeMonster | TypeNormal}
		baseMain = append(baseMain, id)
	}

	// Legal: 1 Legend Monster + 1 Legend Spell + 1 Legend Trap.
	legalDeck := &Deck{Main: append(append([]uint32(nil), baseMain...), legMon1.ID, legSpell1.ID, legTrap1.ID)}
	if v := ValidateDeck(legalDeck, db, nil); !v.Legal {
		t.Fatalf("expected 1/1/1 Legend Rush deck to be legal, got size=%v viols=%+v", v.SizeIssues, v.CardViolations)
	}

	// Illegal: 2 Legend Monsters, 2 Legend Spells, 2 Legend Traps, plus duplicate Legend copy.
	badDeck := &Deck{Main: append(append([]uint32(nil), baseMain...), legMon1.ID, legMon1.ID, legMon2.ID, legSpell1.ID, legSpell2.ID, legTrap1.ID, legTrap2.ID)}
	v := ValidateDeck(badDeck, db, nil)
	if v.Legal || len(v.SizeIssues) < 3 || len(v.CardViolations) == 0 {
		t.Fatalf("expected Legend category + copy violations, got size=%v viols=%+v", v.SizeIssues, v.CardViolations)
	}

	removed := TrimBanlistViolations(badDeck, db, nil)
	if removed != 4 {
		t.Fatalf("TrimBanlistViolations removed %d, want 4", removed)
	}
	if v2 := ValidateDeck(badDeck, db, nil); !v2.Legal {
		t.Fatalf("expected deck legal after trimming excess Legends, got size=%v viols=%+v", v2.SizeIssues, v2.CardViolations)
	}
}

func TestRushMaximumPartAndStarterDecks(t *testing.T) {
	yggL := &Card{ID: 160202010, Name: "Yggdrago the Sky Emperor [L]", Type: TypeMonster | TypeEffect | TypeMaximum, OT: ScopeRush}
	yggC := &Card{ID: 160202011, Name: "Yggdrago the Sky Emperor", Type: TypeMonster | TypeEffect | TypeMaximum, OT: ScopeRush}
	yggR := &Card{ID: 160202012, Name: "Yggdrago the Sky Emperor [R]", Type: TypeMonster | TypeEffect | TypeMaximum, OT: ScopeRush}
	if yggL.MaximumPart() != "L" || yggC.MaximumPart() != "C" || yggR.MaximumPart() != "R" {
		t.Fatalf("unexpected parts: %q %q %q", yggL.MaximumPart(), yggC.MaximumPart(), yggR.MaximumPart())
	}
	if yggL.MaximumFamily() != "Yggdrago the Sky Emperor" || yggL.MaximumFamily() != yggC.MaximumFamily() || yggC.MaximumFamily() != yggR.MaximumFamily() {
		t.Fatalf("families mismatch: %q %q %q", yggL.MaximumFamily(), yggC.MaximumFamily(), yggR.MaximumFamily())
	}

	starters := RushStarterDecks()
	if len(starters) != 3 {
		t.Fatalf("expected 3 curated Rush starter decks, got %d", len(starters))
	}
	for _, sd := range starters {
		if len(sd.Main) != 40 {
			t.Fatalf("%s has %d cards, want 40", sd.Name, len(sd.Main))
		}
		for _, id := range sd.Main {
			if !isRushCardID(id) {
				t.Fatalf("%s contains non-Rush ID %d", sd.Name, id)
			}
		}
	}

	root := t.TempDir()
	n1, err := EnsureRushStarterDecks(root)
	if err != nil || n1 != 3 {
		t.Fatalf("first EnsureRushStarterDecks = (%d, %v), want (3, nil)", n1, err)
	}
	n2, err := EnsureRushStarterDecks(root)
	if err != nil || n2 != 0 {
		t.Fatalf("second EnsureRushStarterDecks = (%d, %v), want (0, nil)", n2, err)
	}
	if rival := DefaultRushBotDeck("[Rush Starter] Sevens Road Spellcasters"); rival == nil || !strings.Contains(rival.Name, "Dragias") {
		t.Fatalf("unexpected Rush rival deck: %+v", rival)
	}
}

func TestRushCannotMixOrFightStandardOCGTCG(t *testing.T) {
	ocg := &Card{ID: 89631139, Name: "Blue-Eyes White Dragon", OT: 3, Type: TypeMonster | TypeNormal}
	rush := &Card{ID: 160301001, Name: "Sevens Road Magician", OT: ScopeRush, Type: TypeMonster | TypeEffect}
	db := &CardDB{Cards: map[uint32]*Card{ocg.ID: ocg, rush.ID: rush}}

	rushDeck := &Deck{Name: "Rush", Main: RushStarterDecks()[0].Main}
	stdMain := make([]uint32, 40)
	for i := range stdMain {
		stdMain[i] = ocg.ID
	}
	stdDeck := &Deck{Name: "OCG", Main: stdMain}
	mixedDeck := &Deck{Name: "Mixed", Main: []uint32{ocg.ID, rush.ID}}

	if err := ValidateMatchupDecks(rushDeck, stdDeck, db, "ocg"); err == nil {
		t.Fatal("expected Rush player deck vs OCG deck under ocg format to be rejected")
	}
	if err := ValidateMatchupDecks(stdDeck, rushDeck, db, "ocg"); err == nil {
		t.Fatal("expected OCG player deck vs Rush deck under ocg format to be rejected")
	}
	if err := ValidateMatchupDecks(rushDeck, stdDeck, db, "rush"); err == nil {
		t.Fatal("expected Rush player deck vs OCG deck under rush format to be rejected")
	}
	if err := ValidateMatchupDecks(stdDeck, rushDeck, db, "rush"); err == nil {
		t.Fatal("expected OCG player deck vs Rush deck under rush format to be rejected")
	}
	if err := ValidateMatchupDecks(mixedDeck, rushDeck, db, "rush"); err == nil {
		t.Fatal("expected mixed Rush+OCG deck to be rejected")
	}
	if err := ValidateMatchupDecks(rushDeck, DefaultRushBotDeck("Rush"), db, "rush"); err != nil {
		t.Fatalf("expected Rush vs Rush under rush format to succeed, got %v", err)
	}
	if err := ValidateMatchupDecks(stdDeck, stdDeck, db, "ocg"); err != nil {
		t.Fatalf("expected OCG vs OCG under ocg format to succeed, got %v", err)
	}

	// ValidateDeck rejects mixed decks and banlist/format mismatches.
	if v := ValidateDeck(mixedDeck, db, nil); v.Legal {
		t.Fatal("expected ValidateDeck to reject mixed Rush + OCG/TCG deck")
	}
	if v := ValidateDeck(rushDeck, nil, &Banlist{Name: "2026.01 OCG"}); v.Legal {
		t.Fatal("expected ValidateDeck to reject Rush deck under OCG banlist")
	}
	if v := ValidateDeck(stdDeck, nil, &Banlist{Name: "2026.01 Rush"}); v.Legal {
		t.Fatal("expected ValidateDeck to reject OCG deck under Rush banlist")
	}
}
