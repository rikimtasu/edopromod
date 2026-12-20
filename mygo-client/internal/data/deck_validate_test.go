package data

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateDeckAndTrimBanlistViolations(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			100: {ID: 100, Name: "Maxx \"C\""},
			200: {ID: 200, Name: "Ash Blossom"},
			201: {ID: 201, Alias: 200, Name: "Ash Blossom (Alt Art)"},
		},
	}
	bl := &Banlist{
		Name: "Test TCG",
		Limits: map[uint32]int{
			100: 0, // Forbidden
			200: 2, // Semi-Limited
		},
	}
	d := &Deck{
		Name: "TestDeck",
		Main: []uint32{100, 200, 200, 201},
		Side: []uint32{100},
	}

	v := ValidateDeck(d, db, bl)
	if v.Legal {
		t.Fatalf("expected deck to be illegal")
	}
	if len(v.SizeIssues) != 1 {
		t.Fatalf("expected 1 size issue (Main < 40), got %v", v.SizeIssues)
	}
	if len(v.CardViolations) != 2 {
		t.Fatalf("expected 2 card violations (Maxx C 2/0, Ash Blossom 3/2), got %+v", v.CardViolations)
	}
	if v.CardViolations[0].Limit != 0 || v.CardViolations[0].Count != 2 {
		t.Fatalf("expected first violation to be Forbidden Maxx C (2/0), got %+v", v.CardViolations[0])
	}

	removed := TrimBanlistViolations(d, db, bl)
	if removed != 3 {
		t.Fatalf("expected 3 excess cards trimmed (2 Maxx C + 1 Ash), got %d", removed)
	}
	v2 := ValidateDeck(d, db, bl)
	if len(v2.CardViolations) != 0 {
		t.Fatalf("expected 0 card violations after trim, got %+v", v2.CardViolations)
	}
}

func TestExportDeckPNG(t *testing.T) {
	tmp := t.TempDir()
	d := &Deck{
		Name:  "BlueEyes",
		Main:  []uint32{89631139, 89631139, 89631139, 38517737},
		Extra: []uint32{23995346},
		Side:  []uint32{14558127},
	}
	outPath := filepath.Join(tmp, "deck.png")
	gotPath, err := ExportDeckPNG(d, nil, nil, tmp, false, outPath)
	if err != nil {
		t.Fatalf("ExportDeckPNG failed: %v", err)
	}
	f, err := os.Open(gotPath)
	if err != nil {
		t.Fatalf("open exported png failed: %v", err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("png decode config failed: %v", err)
	}
	if cfg.Width < 1000 || cfg.Height < 400 {
		t.Fatalf("unexpected PNG dimensions: %dx%d", cfg.Width, cfg.Height)
	}
}

func TestValidateDeckStrictChecks(t *testing.T) {
	if v := ValidateDeck(nil, nil, nil); v.Legal || len(v.SizeIssues) == 0 {
		t.Fatalf("expected nil deck to be illegal with size issue, got %+v", v)
	}

	db := &CardDB{
		Cards: map[uint32]*Card{
			1: {ID: 1, Name: "Blue-Eyes White Dragon", Type: TypeMonster},
			2: {ID: 2, Name: "Blue-Eyes Ultimate Dragon", Type: TypeMonster | TypeFusion},
			3: {ID: 3, Name: "Sheep Token", Type: TypeMonster | TypeToken},
			4: {ID: 4, Name: "Speed Duel Skill", Type: 0x8000000},
		},
	}
	main := make([]uint32, 0, 40)
	for i := 0; i < 37; i++ {
		main = append(main, 1)
	}
	main = append(main, 2, 3, 999999) // Extra in Main, Token, Unknown ID

	d := &Deck{
		Name:  "StrictCheck",
		Main:  main,
		Extra: []uint32{1}, // Main card in Extra
		Side:  []uint32{4}, // Skill card in Side
	}
	v := ValidateDeck(d, db, nil)
	if v.Legal {
		t.Fatalf("expected strict checks to flag deck as illegal")
	}
	if len(v.SizeIssues) < 2 {
		t.Fatalf("expected Extra-in-Main and Main-in-Extra size issues, got %v", v.SizeIssues)
	}
	foundToken, foundSkill, foundUnknown := false, false, false
	for _, cv := range v.CardViolations {
		switch cv.CardID {
		case 3:
			foundToken = cv.Limit == 0
		case 4:
			foundSkill = cv.Limit == 0
		case 999999:
			foundUnknown = cv.Limit == 0
		}
	}
	if !foundToken || !foundSkill || !foundUnknown {
		t.Fatalf("expected Token, Skill, and Unknown card violations, got %+v", v.CardViolations)
	}
}
