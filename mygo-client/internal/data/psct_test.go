package data

import (
	"testing"
)

func TestAnalyzeCardEnglishPSCT(t *testing.T) {
	ash := &Card{
		ID:     14558127,
		Type:   TypeMonster | TypeEffect | TypeTuner,
		Name:   "Ash Blossom & Joyous Spring",
		NameEN: "Ash Blossom & Joyous Spring",
		Desc: "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect.\n" +
			"● Add a card from the Deck to the hand.\n" +
			"● Special Summon from the Deck.\n" +
			"● Send a card from the Deck to the GY.\n" +
			"You can only use this effect of \"Ash Blossom & Joyous Spring\" once per turn.",
		DescEN: "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect.\n" +
			"● Add a card from the Deck to the hand.\n" +
			"● Special Summon from the Deck.\n" +
			"● Send a card from the Deck to the GY.\n" +
			"You can only use this effect of \"Ash Blossom & Joyous Spring\" once per turn.",
	}

	a := AnalyzeCard(ash, nil)
	if !a.HasQuick {
		t.Fatalf("expected HasQuick=true")
	}
	if !a.HasHOPT {
		t.Fatalf("expected HasHOPT=true")
	}
	if len(a.MainBlocks) < 2 {
		t.Fatalf("expected at least 2 blocks (main effect + HOPT), got %d", len(a.MainBlocks))
	}
	first := a.MainBlocks[0]
	if first.Condition == "" || first.Cost == "" || first.Resolution == "" {
		t.Fatalf("expected Condition/Cost/Resolution split, got cond=%q cost=%q res=%q", first.Condition, first.Cost, first.Resolution)
	}
	if len(first.Bullets) != 3 {
		t.Fatalf("expected 3 modal bullets, got %d", len(first.Bullets))
	}
	hasHandTrap := false
	hasNegate := false
	for _, r := range a.Roles {
		if r == "Hand Trap" {
			hasHandTrap = true
		}
		if r == "Negate" {
			hasNegate = true
		}
	}
	if !hasHandTrap || !hasNegate {
		t.Fatalf("expected Hand Trap and Negate roles, got %v", a.Roles)
	}
	// Self-name should not appear in mentions
	if len(a.Mentions) != 0 {
		t.Fatalf("expected self-name excluded from mentions, got %+v", a.Mentions)
	}
}

func TestAnalyzeCardLinkAndConjunctions(t *testing.T) {
	link := &Card{
		ID:     50588353,
		Type:   TypeMonster | TypeLink | TypeEffect,
		DEF:    int32(LinkBL | LinkBR),
		Name:   "Crystron Halqifibrax",
		NameEN: "Crystron Halqifibrax",
		Desc:   "2 monsters, including a Tuner\nIf this card is Link Summoned: You can Special Summon 1 Level 3 or lower Tuner from your hand or Deck in Defense Position, but it cannot activate its effects this turn. During your opponent's Main Phase or Battle Phase (Quick Effect): You can banish this card you control; Special Summon 1 Tuner Synchro Monster from your Extra Deck, and if you do, draw 1 card.",
		DescEN: "2 monsters, including a Tuner\nIf this card is Link Summoned: You can Special Summon 1 Level 3 or lower Tuner from your hand or Deck in Defense Position, but it cannot activate its effects this turn. During your opponent's Main Phase or Battle Phase (Quick Effect): You can banish this card you control; Special Summon 1 Tuner Synchro Monster from your Extra Deck, and if you do, draw 1 card.",
	}

	if link.LinkMarkers() != (LinkBL | LinkBR) {
		t.Fatalf("unexpected link markers: %#x", link.LinkMarkers())
	}
	a := AnalyzeCard(link, nil)
	if len(a.MainBlocks) == 0 || a.MainBlocks[0].Kind != BlockMaterials {
		t.Fatalf("expected first block to be BlockMaterials, got %+v", a.MainBlocks)
	}
	if len(a.Conjunctions) == 0 || a.Conjunctions[0].Key != "and_if_you_do" {
		t.Fatalf("expected and_if_you_do conjunction, got %+v", a.Conjunctions)
	}
}

func TestAnalyzeCardJapaneseOCGAndMentions(t *testing.T) {
	db := &CardDB{
		Sorted: []*Card{
			{ID: 89631139, Name: "青眼の白龍", NameEN: "Blue-Eyes White Dragon", NameJA: "青眼の白龍"},
		},
	}
	card := &Card{
		ID:     38517737,
		Type:   TypeMonster | TypeEffect,
		Name:   "青眼の亜白龍",
		NameJA: "青眼の亜白龍",
		Desc:   "このカード名の②の効果は１ターンに１度しか使用できない。①：手札の「青眼の白龍」１体を相手に見せた場合に特殊召喚できる。②：相手フィールドのモンスター１体を対象として発動できる。そのモンスターを破壊する。",
	}

	a := AnalyzeCard(card, db)
	if !a.HasHOPT {
		t.Fatalf("expected HasHOPT=true for JP card")
	}
	if len(a.Mentions) != 1 || a.Mentions[0].CardID != 89631139 {
		t.Fatalf("expected resolved mention to Blue-Eyes White Dragon, got %+v", a.Mentions)
	}
	if len(a.MainBlocks) < 3 {
		t.Fatalf("expected preamble + ① + ② blocks, got %d", len(a.MainBlocks))
	}
}
