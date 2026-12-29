package data

import (
	"testing"
)

func TestCommunityAliasesDictionaryCoverage(t *testing.T) {
	aliases := CommunityAliases()
	if len(aliases) < 250 {
		t.Fatalf("expected >=250 community-aliased cards, got %d", len(aliases))
	}
	checks := []struct {
		query string
		want  uint32
	}{
		{"灰萝莉", 14558127},
		{"ash", 14558127},
		{"增G", 23434538},
		{"cbtg", 24224830},
		{"baronne", 84815190},
		{"小夜", 29301450},
		{"提丰", 93039339},
		{"刻魔", 60764609},
		{"天杯场地", 25388971},
		{"红刀", 63288573},
		{"drnm", 54693926},
		{"dpe", 60461804},
	}
	for _, tc := range checks {
		ids := LookupCommunityAlias(tc.query)
		found := false
		for _, id := range ids {
			if id == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("LookupCommunityAlias(%q) = %v, want %d", tc.query, ids, tc.want)
		}
	}
}

func TestYGOMobileBitPackedRoundTripAndValidation(t *testing.T) {
	orig := &Deck{
		Name:  "Test",
		Main:  []uint32{14558127, 14558127, 14558127, 23434538, 23434538, 24224830},
		Extra: []uint32{84815190, 29301450},
		Side:  []uint32{27204311, 27204311, 15693423},
	}
	urlStr, err := ExportYGOMobileBitPacked(orig)
	if err != nil {
		t.Fatalf("ExportYGOMobileBitPacked: %v", err)
	}
	got, kind, err := ImportDeckText(urlStr, nil)
	if err != nil {
		t.Fatalf("ImportDeckText(%q): %v", urlStr, err)
	}
	if kind != "YGOMobile v1" {
		t.Fatalf("expected kind YGOMobile v1, got %q", kind)
	}
	if len(got.Main) != len(orig.Main) || len(got.Extra) != len(orig.Extra) || len(got.Side) != len(orig.Side) {
		t.Fatalf("roundtrip counts mismatch: got (%d/%d/%d), want (%d/%d/%d)",
			len(got.Main), len(got.Extra), len(got.Side),
			len(orig.Main), len(orig.Extra), len(orig.Side))
	}
	for i := range orig.Main {
		if got.Main[i] != orig.Main[i] {
			t.Fatalf("Main[%d] = %d, want %d", i, got.Main[i], orig.Main[i])
		}
	}
	if _, err := ImportYGOMobileBitPacked("https://deck.ourygo.top/?ygotype=deck&v=2&d=AAAA"); err == nil {
		t.Fatal("expected error for unsupported v=2 YGOMobile deck")
	}
}

func TestImportDeckTextCommunitySlangAndFlexibleFormats(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", Type: TypeMonster | TypeEffect},
			23434538: {ID: 23434538, Name: "Maxx \"C\"", Type: TypeMonster | TypeEffect},
			24224830: {ID: 24224830, Name: "Called by the Grave", Type: TypeSpell | TypeQuickPlay},
			84815190: {ID: 84815190, Name: "Baronne de Fleur", Type: TypeMonster | TypeSynchro | TypeEffect},
			29301450: {ID: 29301450, Name: "S:P Little Knight", Type: TypeMonster | TypeLink | TypeEffect},
			27204311: {ID: 27204311, Name: "Nibiru, the Primal Being", Type: TypeMonster | TypeEffect},
		},
	}

	raw := `
主卡组（8张）
- 3x 灰萝莉
- 增G (3)
- 墓指 ×2
1x baronne
1x 小夜
备牌：
27204311, 27204311
`
	deck, kind, err := ImportDeckText(raw, db)
	if err != nil {
		t.Fatalf("ImportDeckText failed: %v", err)
	}
	if kind != "Card List" {
		t.Fatalf("expected kind Card List, got %q", kind)
	}
	if len(deck.Main) != 8 {
		t.Fatalf("expected 8 Main cards (3 Ash + 3 Maxx C + 2 CBTG), got %d: %v", len(deck.Main), deck.Main)
	}
	if len(deck.Extra) != 2 {
		t.Fatalf("expected 2 auto-routed Extra cards (Baronne + S:P), got %d: %v", len(deck.Extra), deck.Extra)
	}
	if len(deck.Side) != 2 || deck.Side[0] != 27204311 {
		t.Fatalf("expected 2 Nibiru in Side from inline passcode list, got %v", deck.Side)
	}
}
