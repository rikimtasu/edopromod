package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadCardDBWithProfileIsolatesEDOProAndYGOPro(t *testing.T) {
	tmp := t.TempDir()

	type row = struct {
		id   uint32
		typ  uint32
		atk  int32
		def  int32
		name string
		desc string
	}

	// Shared base cards.cdb
	createTestCDB(t, filepath.Join(tmp, "expansions", "cards.cdb"), []row{
		{id: 14558127, typ: TypeMonster | TypeEffect, atk: 0, def: 1800, name: "Ash Blossom Base", desc: "Base"},
	})
	// EDOPro-only delta-bagooska prerelease card & banlist
	createTestCDB(t, filepath.Join(tmp, "repositories", "delta-bagooska", "prerelease.cdb"), []row{
		{id: 90000001, typ: TypeMonster | TypeEffect, atk: 2500, def: 2000, name: "EDOPro Prerelease", desc: "Ignis"},
	})
	if err := os.WriteFile(filepath.Join(tmp, "lflist.conf"), []byte("!2026.10 EDOPro\n14558127 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Before profiles/ygopro exists, HasYGOProProfileDB is false and YGOPro profile falls back to base cards.cdb.
	if HasYGOProProfileDB(tmp) {
		t.Fatal("expected HasYGOProProfileDB == false before creating profiles/ygopro")
	}
	fallbackDB, err := LoadCardDBWithProfile(tmp, "English", DBProfileYGOPro)
	if err != nil {
		t.Fatalf("LoadCardDBWithProfile fallback: %v", err)
	}
	if fallbackDB.Cards[14558127] == nil {
		t.Fatal("expected YGOPro fallback DB to load base expansions/cards.cdb")
	}
	if fallbackDB.Cards[90000001] != nil {
		t.Fatal("expected YGOPro profile to ignore EDOPro delta-bagooska prerelease.cdb")
	}

	// Now populate profiles/ygopro with its own cards.cdb and lflist.conf.
	ygoDir := filepath.Join(tmp, "profiles", "ygopro")
	createTestCDB(t, filepath.Join(ygoDir, "cards.cdb"), []row{
		{id: 14558127, typ: TypeMonster | TypeEffect, atk: 0, def: 1800, name: "Ash Blossom YGOPro", desc: "OCG"},
		{id: 80000002, typ: TypeMonster | TypeEffect, atk: 3000, def: 2500, name: "SrvPro Prerelease", desc: "SrvPro"},
	})
	if err := os.WriteFile(filepath.Join(ygoDir, "lflist.conf"), []byte("!2026.10 OCG SrvPro\n14558127 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !HasYGOProProfileDB(tmp) {
		t.Fatal("expected HasYGOProProfileDB == true after populating profiles/ygopro")
	}

	edoDB, err := LoadCardDBWithProfile(tmp, "English", DBProfileEDOPro)
	if err != nil {
		t.Fatalf("LoadCardDBWithProfile(edopro): %v", err)
	}
	if edoDB.Profile != DBProfileEDOPro {
		t.Fatalf("edoDB.Profile = %q, want %q", edoDB.Profile, DBProfileEDOPro)
	}
	if edoDB.Cards[90000001] == nil || edoDB.Cards[80000002] != nil {
		t.Fatalf("EDOPro DB leaked YGOPro card or missed EDOPro card")
	}
	if len(edoDB.Banlists) == 0 || edoDB.Banlists[0].Name != "2026.10 EDOPro" {
		t.Fatalf("unexpected EDOPro banlists: %+v", edoDB.BanlistNames)
	}

	ygoDB, err := LoadCardDBWithProfile(tmp, "English", DBProfileYGOPro)
	if err != nil {
		t.Fatalf("LoadCardDBWithProfile(ygopro): %v", err)
	}
	if ygoDB.Profile != DBProfileYGOPro {
		t.Fatalf("ygoDB.Profile = %q, want %q", ygoDB.Profile, DBProfileYGOPro)
	}
	if ygoDB.Cards[80000002] == nil || ygoDB.Cards[90000001] != nil {
		t.Fatalf("YGOPro DB leaked EDOPro card or missed YGOPro card")
	}
	if ygoDB.Cards[14558127].Name != "Ash Blossom YGOPro" {
		t.Fatalf("YGOPro Ash name = %q, want Ash Blossom YGOPro", ygoDB.Cards[14558127].Name)
	}
	if len(ygoDB.Banlists) == 0 || ygoDB.Banlists[0].Name != "2026.10 OCG SrvPro" {
		t.Fatalf("unexpected YGOPro banlists: %+v", ygoDB.BanlistNames)
	}
	for _, db := range []*CardDB{edoDB, ygoDB} {
		bl := db.FindBanlist(January2027OCG)
		if bl == nil || bl.Hash != 0x418afea6 || db.BanlistsByHash[bl.Hash] != bl {
			t.Fatalf("missing or incompatible January 2027 OCG list for %s: %+v", db.Profile, bl)
		}
		var counts [3]int
		for _, lim := range bl.Limits {
			counts[lim]++
		}
		if counts != [3]int{93, 99, 12} {
			t.Fatalf("January restrictions %v", counts)
		}
		for id, want := range map[uint32]int{94145021: 0, 50277355: 0, 58036229: 0, 59581480: 0, 36270527: 1, 7293697: 1, 3040496: 1, 15341821: 1, 69015963: 1, 80453041: 2, 70828912: 2, 2295440: 2, 49238328: 3, 77103950: 3, 90241276: 3, 90361010: 3} {
			if got := bl.LimitOf(&Card{ID: id}); got != want {
				t.Errorf("%d has limit %d, want %d", id, got, want)
			}
		}
		if bl.LimitOf(&Card{ID: 4280259, Alias: 4280258}) != 0 {
			t.Error("alternate Apollousa bypasses banlist")
		}
	}
}

func TestYGOProJanuary2027ListKeepsClientName(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "profiles", "ygopro")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// An installed upstream list is loaded before the embedded fallback.
	if err := os.WriteFile(filepath.Join(dir, "lflist.conf"), []byte(ocgJanuary2027+"\n!2026.10\n14558127 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := LoadCardDBWithProfile(root, "English", DBProfileYGOPro)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Banlists) != 3 || db.Banlists[0].Name != January2027OCG || db.Banlists[1].Name != "2026.10" {
		t.Fatalf("unexpected profile list order or duplicates: %v", db.BanlistNames)
	}
	if db.FindBanlist(January2027OCG) != db.BanlistsByHash[0x418afea6] {
		t.Fatal("host selection and upstream room hash resolve to different lists")
	}
}

func TestYGOProProfilePrefersBundledYGOProDatabaseOverBabelCDB(t *testing.T) {
	root := filepath.Join("..", "..", "..", "build", "gframe")
	if !fileExists(filepath.Join(root, "config", "languages", "ja", "locales", "en-US", "cards.cdb")) {
		t.Skip("bundled ygopro-database en-US cards.cdb not present")
	}

	ygoDB, err := LoadCardDBWithProfile(root, "English", DBProfileYGOPro)
	if err != nil {
		t.Fatalf("LoadCardDBWithProfile(ygopro): %v", err)
	}

	// Fluorohydride Yummy scripts filter on setcode 0x1ca (BabelCDB uses 0x1c1).
	for _, tc := range []struct {
		id   uint32
		name string
	}{
		{31425736, "Cupsy☆Yummy"},
		{30581601, "Yummy★Snatchy"},
	} {
		c := ygoDB.Cards[tc.id]
		if c == nil {
			t.Fatalf("missing card %d (%s) in YGOPro DB", tc.id, tc.name)
		}
		found := false
		for _, sc := range c.SetcodeList() {
			if sc == 0x1ca {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("card %d (%s) setcodes=%x, want 0x1ca for Fluorohydride scripts", tc.id, c.Name, c.SetcodeList())
		}
	}

	// Fluorohydride Magicians' Souls calls SelectOption(Stringid(97631303,0), Stringid(97631303,1)).
	if got := ygoDB.ResolveDesc(97631303 << 4); got != "Special Summon this card" {
		t.Fatalf("Magicians' Souls desc 0 = %q, want %q", got, "Special Summon this card")
	}
	if got := ygoDB.ResolveDesc((97631303 << 4) | 1); got != "Send this card to the GY" {
		t.Fatalf("Magicians' Souls desc 1 = %q, want %q", got, "Send this card to the GY")
	}
	if got := ygoDB.SystemStrs[1]; got != "Normal Summon" {
		t.Fatalf("YGOPro English system string 1 = %q, want %q", got, "Normal Summon")
	}
}
