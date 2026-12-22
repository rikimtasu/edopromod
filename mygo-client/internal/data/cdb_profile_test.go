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
}
