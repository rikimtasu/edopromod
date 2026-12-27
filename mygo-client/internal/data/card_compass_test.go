package data

import (
	"strings"
	"testing"
)

func TestCardDBAlternateArts(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			46986414: {ID: 46986414, Name: "Dark Magician"},
			46986415: {ID: 46986415, Alias: 46986414, Name: "Dark Magician"},
			46986416: {ID: 46986416, Alias: 46986414, Name: "Dark Magician"},
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring"},
		},
	}

	// Looking up from either base card or any alt-art returns canonical base first then ascending alt IDs.
	alts := db.AlternateArts(db.Cards[46986416])
	if len(alts) != 3 {
		t.Fatalf("got %d alternate arts, want 3", len(alts))
	}
	if alts[0].ID != 46986414 || alts[1].ID != 46986415 || alts[2].ID != 46986416 {
		t.Fatalf("unexpected alt-art order: %d, %d, %d", alts[0].ID, alts[1].ID, alts[2].ID)
	}

	single := db.AlternateArts(db.Cards[14558127])
	if len(single) != 1 || single[0].ID != 14558127 {
		t.Fatalf("expected single print for non-alt card, got %+v", single)
	}
}

func TestResolveEffectDetailNumberedMapping(t *testing.T) {
	db := &CardDB{
		Cards: map[uint32]*Card{
			97631303: {
				ID:   97631303,
				Name: "Test Multi-Effect Card",
				Desc: "このカード名の①②の効果はそれぞれ１ターンに１度しか使用できない。\n①：手札から特殊召喚する。\n②：墓地へ送ってカードを１枚ドローする。",
				Strings: [16]string{
					0: "墓地へ送ってカードを１枚ドローする", // intentionally mapped to ② while strIdx==0!
					1: "",
				},
			},
			11111111: {
				ID:   11111111,
				Name: "Blank Strings Card",
				Desc: "If this card is Normal Summoned: You can add 1 Spell from your Deck to your hand.",
			},
		},
	}

	// Engine strIdx=0 matches printed ② (not blindly ①!).
	det := db.ResolveEffectDetail(97631303, (97631303<<4)|0)
	if det.Confidence != "text-match" || det.EffectNumber != 2 || det.Marker != "②" {
		t.Fatalf("expected ② text-match, got %+v", det)
	}
	if got := db.ResolveDescForCard(97631303, (97631303<<4)|0); !strings.HasPrefix(got, "② ") {
		t.Fatalf("expected ② prefix in ResolveDescForCard, got %q", got)
	}

	// Blank strN falls back to English PSCT effect text instead of returning empty!
	detBlank := db.ResolveEffectDetail(11111111, (11111111<<4)|0)
	if detBlank.Text == "" || !strings.Contains(detBlank.Text, "add 1 Spell") {
		t.Fatalf("expected PSCT fallback for blank strN, got %+v", detBlank)
	}
}

func TestDeckFingerprintAndReplaceCardID(t *testing.T) {
	d1 := &Deck{
		Main:  []uint32{14558127, 46986414, 14558127},
		Extra: []uint32{1000, 2000},
		Side:  []uint32{3000},
	}
	d2 := &Deck{
		Main:  []uint32{46986414, 14558127, 14558127}, // reordered Main
		Extra: []uint32{2000, 1000},                   // reordered Extra
		Side:  []uint32{3000},
	}
	d3 := &Deck{
		Main:  []uint32{46986414, 14558127}, // different multiplicity
		Extra: []uint32{1000, 2000},
		Side:  []uint32{3000},
	}
	fp1 := d1.Fingerprint()
	if len(fp1) != 20 {
		t.Fatalf("expected 20-char fingerprint, got %q", fp1)
	}
	if fp1 != d2.Fingerprint() {
		t.Fatalf("expected order-independent fingerprint match: %q vs %q", fp1, d2.Fingerprint())
	}
	if fp1 == d3.Fingerprint() {
		t.Fatalf("expected different multiplicity to change fingerprint")
	}

	// Swap alternate artwork in place.
	n := d1.ReplaceCardID(14558127, 14558128)
	if n != 2 {
		t.Fatalf("expected 2 copies replaced, got %d", n)
	}
	if d1.Main[0] != 14558128 || d1.Main[1] != 46986414 || d1.Main[2] != 14558128 {
		t.Fatalf("unexpected Main after swap: %v", d1.Main)
	}
}
