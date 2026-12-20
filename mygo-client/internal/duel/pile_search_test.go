package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestFilterPileCardsAndZones(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			101: {ID: 101, Name: "Ash Blossom & Joyous Spring", NameJA: "灰流うらら", Type: data.TypeMonster | data.TypeEffect, Desc: "Negate a card effect that adds from Deck."},
			102: {ID: 102, Name: "Called by the Grave", Type: data.TypeSpell | data.TypeQuickPlay, Desc: "Target 1 monster in your opponent's GY; banish it."},
			103: {ID: 103, Name: "Infinite Impermanence", Type: data.TypeTrap, Desc: "Negate monster effects until the end of this turn."},
			104: {ID: 104, Name: "Accesscode Talker", Type: data.TypeMonster | data.TypeLink, Desc: "Banish 1 Link Monster from your field or GY; destroy 1 card."},
		},
	}

	st := &DuelState{}
	st.Grave[0] = []*FieldCard{
		{Code: 101, Con: 0, Loc: LocGrave},
		{Code: 102, Con: 0, Loc: LocGrave},
		{Code: 103, Con: 0, Loc: LocGrave},
	}
	st.Removed[1] = []*FieldCard{
		{Code: 0, Con: 1, Loc: LocRemoved, Pos: PosFaceDownDefense},
		{Code: 102, Con: 1, Loc: LocRemoved, Pos: PosFaceUpAttack},
	}
	st.Extra[0] = []*FieldCard{
		{Code: 104, Con: 0, Loc: LocExtra},
	}

	if got := len(PileCards(st, 0, PileZoneGrave)); got != 3 {
		t.Fatalf("expected 3 cards in player 0 GY, got %d", got)
	}
	if got := len(PileCards(st, 1, PileZoneRemoved)); got != 2 {
		t.Fatalf("expected 2 cards in player 1 Banished, got %d", got)
	}
	if got := len(PileCards(st, 0, PileZoneExtra)); got != 1 {
		t.Fatalf("expected 1 card in player 0 Extra, got %d", got)
	}

	// Type filter: Spell only
	spells := FilterPileCards(st.Grave[0], db, "", "SPELL")
	if len(spells) != 1 || spells[0].Code != 102 {
		t.Fatalf("expected only Called by the Grave (102), got %+v", spells)
	}

	// Query by Japanese name
	jp := FilterPileCards(st.Grave[0], db, "うらら", "ALL")
	if len(jp) != 1 || jp[0].Code != 101 {
		t.Fatalf("expected Ash Blossom (101) for Japanese query, got %+v", jp)
	}

	// Query by effect text ("negate") + Monster filter
	negMonsters := FilterPileCards(st.Grave[0], db, "negate", "MONSTER")
	if len(negMonsters) != 1 || negMonsters[0].Code != 101 {
		t.Fatalf("expected only Ash Blossom (101) for negate+MONSTER, got %+v", negMonsters)
	}

	// Face-down banished card visible when unfiltered, hidden when filtered
	allBan := FilterPileCards(st.Removed[1], db, "", "ALL")
	if len(allBan) != 2 {
		t.Fatalf("expected 2 banished cards when unfiltered, got %d", len(allBan))
	}
	filteredBan := FilterPileCards(st.Removed[1], db, "called", "ALL")
	if len(filteredBan) != 1 || filteredBan[0].Code != 102 {
		t.Fatalf("expected only face-up Called by the Grave (102) when queried, got %+v", filteredBan)
	}
}
