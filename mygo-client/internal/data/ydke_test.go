package data

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"reflect"
	"testing"
)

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
