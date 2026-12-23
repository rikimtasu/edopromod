package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeckMetaGoFirstPrefAndBossBGM(t *testing.T) {
	root := t.TempDir()
	org := NewDeckOrganizer()

	if got := org.CycleGoFirstPref("BlueEyes"); got != "first" {
		t.Fatalf("first cycle = %q, want first", got)
	}
	if got := org.CycleGoFirstPref("BlueEyes"); got != "second" {
		t.Fatalf("second cycle = %q, want second", got)
	}
	if got := org.CycleGoFirstPref("BlueEyes"); got != "" {
		t.Fatalf("third cycle = %q, want empty (Ask)", got)
	}
	org.SetGoFirstPref("BlueEyes", "2nd")
	org.SetBossBGM("BlueEyes", 89631139, "sound/song/boss.mp3")

	if err := SaveDeckOrganizer(root, org); err != nil {
		t.Fatalf("SaveDeckOrganizer: %v", err)
	}
	loaded := LoadDeckOrganizer(root)
	meta := loaded.GetMeta("BlueEyes")
	if meta.GoFirstPref != "second" {
		t.Fatalf("loaded GoFirstPref = %q, want second", meta.GoFirstPref)
	}
	if meta.BossCardCode != 89631139 {
		t.Fatalf("loaded BossCardCode = %d, want 89631139", meta.BossCardCode)
	}
	if meta.BossBGMPath != "sound/song/boss.mp3" {
		t.Fatalf("loaded BossBGMPath = %q, want sound/song/boss.mp3", meta.BossBGMPath)
	}
}

func TestFindRelatedCardsLocalSignals(t *testing.T) {
	root := t.TempDir()
	InvalidateRelatedCardsCache()

	cBEWD := &Card{
		ID:      89631139,
		Name:    "Blue-Eyes White Dragon",
		Setcode: 0x00dd,
		Type:    TypeMonster | TypeNormal,
		Desc:    "This legendary dragon is a powerful engine of destruction.",
	}
	cSage := &Card{
		ID:      8240199,
		Name:    "Sage with Eyes of Blue",
		Setcode: 0x00dd,
		Type:    TypeMonster | TypeEffect | TypeTuner,
		Desc:    `You can discard this card, then target 1 Effect Monster you control; send it to the GY, and if you do, Special Summon 1 "Blue-Eyes" monster from your Deck.`,
	}
	cMelody := &Card{
		ID:      48800175,
		Name:    "The Melody of Awakening Dragon",
		Setcode: 0,
		Type:    TypeSpell,
		Desc:    `Discard 1 card; add up to 2 Dragon monsters with 3000 or more ATK and 2500 or less DEF from your Deck to your hand.`,
	}
	cMention := &Card{
		ID:      38517737,
		Name:    "Blue-Eyes Alternative White Dragon",
		Setcode: 0x00dd,
		Type:    TypeMonster | TypeEffect,
		Desc:    `Must first be Special Summoned (from your hand) by revealing "Blue-Eyes White Dragon" in your hand.`,
	}
	cUnrelated := &Card{
		ID:      123456,
		Name:    "Kuriboh",
		Setcode: 0x00a4,
		Type:    TypeMonster | TypeEffect,
		Desc:    "During damage calculation, discard this card.",
	}

	db := &CardDB{
		Cards: map[uint32]*Card{
			cBEWD.ID:      cBEWD,
			cSage.ID:      cSage,
			cMelody.ID:    cMelody,
			cMention.ID:   cMention,
			cUnrelated.ID: cUnrelated,
		},
		Sorted: []*Card{cBEWD, cSage, cMelody, cMention, cUnrelated},
	}

	// Write two local .ydk decks where Blue-Eyes White Dragon & Melody are co-played.
	deckDir := DeckDir(root)
	if err := os.MkdirAll(deckDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ydk := "#main\n89631139\n48800175\n8240199\n#extra\n!side\n"
	if err := os.WriteFile(filepath.Join(deckDir, "DeckA.ydk"), []byte(ydk), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deckDir, "DeckB.ydk"), []byte(ydk), 0o644); err != nil {
		t.Fatal(err)
	}

	res := FindRelatedCards(db, root, cBEWD, 10)
	if len(res) != 3 {
		t.Fatalf("expected 3 related cards (excluding self & Kuriboh), got %d", len(res))
	}
	found := map[uint32]RelatedCard{}
	for _, r := range res {
		found[r.Card.ID] = r
	}
	if r, ok := found[cMelody.ID]; !ok || r.CoDeckCount != 2 {
		t.Fatalf("expected Melody with CoDeckCount=2, got %+v", r)
	}
	if r, ok := found[cMention.ID]; !ok || !r.TextRef || !r.SameArch {
		t.Fatalf("expected Alternative with TextRef & SameArch, got %+v", r)
	}
	if r, ok := found[cSage.ID]; !ok || !r.SameArch || r.CoDeckCount != 2 {
		t.Fatalf("expected Sage with SameArch & CoDeckCount=2, got %+v", r)
	}
}
