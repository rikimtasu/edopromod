package data

import (
	"bytes"
	"compress/flate"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestYDKEReleasedPasscodesWithPrereleaseScripts(t *testing.T) {
	// YGOPRODeck 751496, reduced to its two unknown cards and a side copy.
	const uri = "ydke://6l5oBQ==!y2VzBQ==!6l5oBQ==!"
	root := t.TempDir()
	delta := filepath.Join(root, "repositories", "delta-bagooska")
	type row = struct {
		id, typ    uint32
		atk, def   int32
		name, desc string
	}
	pre := filepath.Join(delta, "prerelease-others.cdb")
	createTestCDB(t, pre, []row{
		{id: 100462004, typ: TypeMonster, name: "Magistus Witchcrafter Aruru"},
		{id: 100462001, typ: TypeMonster | TypeLink, name: "Trinitas Magistus"},
	})
	conn, err := sql.Open("sqlite", pre)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec("UPDATE datas SET ot = 257"); err != nil {
		t.Fatal(err)
	}
	createTestCDB(t, filepath.Join(root, "config", "languages", "ja", "cards.cdb"), []row{
		{id: 90726122, name: "結晶の魔女神アルル"},
		{id: 91448779, name: "大いなる三賢者"},
	})
	scripts := filepath.Join(delta, "script", "pre-release")
	if err := os.MkdirAll(scripts, 0755); err != nil {
		t.Fatal(err)
	}
	for file, header := range map[string]string{
		"c100462004.lua": "--結晶の魔女神アルル\r\n--Magistus Witchcrafter Aruru\r\n",
		"c100462001.lua": "--大いなる三賢者\n--Trinitas Magistus\n",
	} {
		if err := os.WriteFile(filepath.Join(scripts, file), []byte(header), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "lflist.conf"), []byte("!Test OCG\n90726122 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	db, err := LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	d, _, err := ImportDeckText(uri, db)
	if err != nil {
		t.Fatal(err)
	}
	if v := ValidateDeck(d, db, nil); len(v.CardViolations) != 0 {
		t.Fatalf("unresolved: %+v", v.CardViolations)
	}
	if d.Main[0] != 100462004 || d.Extra[0] != 100462001 || d.Side[0] != 100462004 || !db.Cards[d.Extra[0]].IsExtra() {
		t.Fatalf("wrong local IDs or sections: %+v", d)
	}
	if db.ArtFallbackID(d.Main[0]) != 90726122 || db.ArtFallbackID(d.Extra[0]) != 91448779 {
		t.Fatal("missing official artwork passcodes")
	}
	if got := FormatDeckExport(d, db, DeckExportYDKE); got != uri {
		t.Fatalf("changed YDKE passcodes: %s", got)
	}
	if d.Main[0] != 100462004 || db.Cards[d.Main[0]].NameJA != "結晶の魔女神アルル" {
		t.Fatal("export changed the local card or its Japanese name is missing")
	}
	if v := ValidateDeck(d, db, db.FindBanlist("Test OCG")); len(v.CardViolations) != 1 || v.CardViolations[0].Limit != 1 {
		t.Fatalf("official limit missing: %+v", v.CardViolations)
	}

	// The cumulative updater preserves the installed language database. Older
	// releases lack both Japanese titles, so the verified pairs must work offline.
	db.loadDeckIDs(nil)
	if got, _, err := ImportDeckText(uri, db); err != nil || ExportYDKE(got) != ExportYDKE(d) {
		t.Fatalf("unresolved with an older overlay: %+v, %v", got, err)
	}

	// Exercise title matching independently of the verified English titles.
	db.Cards[100462004].NameEN = "Earlier translation A"
	db.Cards[100462001].NameEN = "Earlier translation B"
	db.loadDeckIDs(map[uint32]string{90726122: "結晶の魔女神アルル", 91448779: "大いなる三賢者"})
	if got, _, err := ImportDeckText(uri, db); err != nil || ExportYDKE(got) != ExportYDKE(d) {
		t.Fatalf("unresolved by script title: %+v, %v", got, err)
	}
	// A duplicate name must not cause either passcode to silently change.
	db.loadDeckIDs(map[uint32]string{90726122: "結晶の魔女神アルル", 90726123: "結晶の魔女神アルル"})
	if got, _, err := ImportDeckText(uri, db); err != nil || ExportYDKE(got) != uri {
		t.Fatalf("ambiguous or unknown passcode replaced: %+v, %v", got, err)
	}

	// After an update, resolve saved temporary IDs through Project Ignis's
	// mapping while leaving native passcodes and still-installed IDs intact.
	if err := os.WriteFile(filepath.Join(delta, "mappings.json"), []byte(`{"mappings":[[100462004,90726122],[100462001,91448779]]}`), 0644); err != nil {
		t.Fatal(err)
	}
	delete(db.Cards, 100462004)
	db.Cards[90726122] = &Card{ID: 90726122}
	db.Cards[91448779] = &Card{ID: 91448779}
	db.loadDeckIDs(map[uint32]string{91448779: "大いなる三賢者"})
	db.ResolveDeckIDs(d)
	if d.Main[0] != 90726122 || d.Side[0] != 90726122 || d.Extra[0] != 100462001 || db.localID(91448779) != 91448779 {
		t.Fatalf("incorrect IDs after release: %+v", d)
	}
}

func TestYGOPRODeckFallbacksWithoutJapaneseTitles(t *testing.T) {
	db := &CardDB{Root: t.TempDir(), Cards: map[uint32]*Card{
		101402093: {ID: 101402093, NameEN: "Angelechy Brilliant Move"},
		101403034: {ID: 101403034, NameEN: "Diabellze the Mistress of the White Crow Forest", Type: TypeMonster | TypeFusion},
		81480460:  {ID: 81480460, NameEN: "Barrel Dragon"},
		100465018: {ID: 100465018, NameEN: "Unrelated replacement"},
		95658967:  {ID: 95658967, NameEN: "Ritual Sanctuary"},
		20250830:  {ID: 20250830, NameEN: "Native printing"},
	}}
	db.loadDeckIDs(nil)
	input := &Deck{Main: []uint32{59062857, 81480461}, Extra: []uint32{63928793}, Side: []uint32{57988265, 20250830}}
	got, _, err := ImportDeckText(ExportYDKE(input), db)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Main, []uint32{101402093, 81480460}) || !reflect.DeepEqual(got.Extra, []uint32{101403034}) || !reflect.DeepEqual(got.Side, input.Side) {
		t.Fatalf("unexpected ID replacement: %+v", got)
	}
	if db.ArtFallbackID(101402093) != 59062857 || db.ArtFallbackID(101403034) != 63928793 {
		t.Fatal("missing printed passcode for prerelease art")
	}
	// A secondary image must not change how the native printing is shared.
	input.Main[1] = 81480460
	if uri := FormatDeckExport(got, db, DeckExportYDKE); uri != ExportYDKE(input) {
		t.Fatalf("unexpected exported IDs: %s", uri)
	}
}

func TestYDKERoundTripAndMultiFormatImport(t *testing.T) {
	orig := &Deck{
		Name:  "Cyber Test",
		Main:  []uint32{70095154, 70095154, 70095154, 23893227, 14558127},
		Extra: []uint32{1546123, 56364287},
		Side:  []uint32{27204311, 10045474},
	}

	// 1. YDKE export -> import round-trip
	ydke := ExportYDKE(orig)
	got, kind, err := ImportDeckText(ydke, nil)
	if err != nil {
		t.Fatalf("ImportDeckText(YDKE) failed: %v", err)
	}
	if kind != "YDKE" {
		t.Fatalf("expected kind YDKE, got %q", kind)
	}
	if !reflect.DeepEqual(got.Main, orig.Main) || !reflect.DeepEqual(got.Extra, orig.Extra) || !reflect.DeepEqual(got.Side, orig.Side) {
		t.Fatalf("YDKE mismatch:\ngot:  %+v\nwant: %+v", got, orig)
	}

	// 2. Embedded YDKE inside a URL / message
	embedded := "Check out this deck: https://ygoprodeck.com/deckbuilder/?y=" + ydke + " looks sweet!"
	got2, kind2, err := ImportDeckText(embedded, nil)
	if err != nil || kind2 != "YDKE" || !reflect.DeepEqual(got2.Main, orig.Main) {
		t.Fatalf("Embedded YDKE failed: err=%v kind=%q", err, kind2)
	}

	// 3. YGO Omega Base64 deflate import
	var raw bytes.Buffer
	raw.WriteByte(byte(len(orig.Main) + len(orig.Extra)))
	raw.WriteByte(byte(len(orig.Side)))
	writeID := func(id uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], id)
		raw.Write(b[:])
	}
	for _, id := range orig.Main {
		writeID(id)
	}
	for _, id := range orig.Extra {
		writeID(id)
	}
	for _, id := range orig.Side {
		writeID(id)
	}
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.DefaultCompression)
	_, _ = fw.Write(raw.Bytes())
	_ = fw.Close()
	omegaCode := base64.StdEncoding.EncodeToString(comp.Bytes())

	mockDB := &CardDB{
		Cards: map[uint32]*Card{
			70095154: {ID: 70095154, Name: "Cyber Dragon", Type: TypeMonster | TypeEffect},
			23893227: {ID: 23893227, Name: "Cyber Dragon Core", Type: TypeMonster | TypeEffect},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect},
			1546123:  {ID: 1546123, Name: "Cyber End Dragon", Type: TypeMonster | TypeFusion},
			56364287: {ID: 56364287, Name: "Cyber Dragon Sieger", Type: TypeMonster | TypeLink},
			27204311: {ID: 27204311, Name: "Nibiru, the Primal Being", Type: TypeMonster | TypeEffect},
			10045474: {ID: 10045474, Name: "Infinite Impermanence", Type: TypeTrap},
		},
	}

	gotOmega, kindOmega, err := ImportDeckText(omegaCode, mockDB)
	if err != nil {
		t.Fatalf("ImportDeckText(Omega) failed: %v", err)
	}
	if kindOmega != "Omega Base64" {
		t.Fatalf("expected Omega Base64, got %q", kindOmega)
	}
	if !reflect.DeepEqual(gotOmega.Main, orig.Main) || !reflect.DeepEqual(gotOmega.Extra, orig.Extra) || !reflect.DeepEqual(gotOmega.Side, orig.Side) {
		t.Fatalf("Omega mismatch:\ngot:  %+v\nwant: %+v", gotOmega, orig)
	}

	// 4. Raw .ydk text round-trip
	ydkText := ExportYDKText(orig)
	gotYDK, kindYDK, err := ImportDeckText(ydkText, mockDB)
	if err != nil || kindYDK != "YDK Text" || !reflect.DeepEqual(gotYDK.Main, orig.Main) {
		t.Fatalf("YDK text import failed: err=%v kind=%q", err, kindYDK)
	}

	// 5. Human-readable Card List export -> import round-trip
	listText := ExportCardNames(orig, mockDB)
	gotList, kindList, err := ImportDeckText(listText, mockDB)
	if err != nil || kindList != "Card List" || len(gotList.Main) != len(orig.Main) || len(gotList.Extra) != len(orig.Extra) || len(gotList.Side) != len(orig.Side) {
		t.Fatalf("Card List round-trip failed: err=%v kind=%q got=%+v", err, kindList, gotList)
	}
}
