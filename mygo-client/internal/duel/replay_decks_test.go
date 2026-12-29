package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestExtractDecksEmbeddedAndOpponentSeat(t *testing.T) {
	rf := &ReplayFile{
		Name:    "auto_20261229_221050_online_Playmaker_vs_北洛",
		Players: []string{"北洛", "Playmaker"},
		Decks: []ReplayDeck{
			{Main: []uint32{46986414, 38033121}, Extra: []uint32{37818794}},
			{Main: []uint32{69272449, 96676583}, Extra: []uint32{93039339}},
		},
	}

	decks := rf.ExtractDecks(nil)
	if len(decks) != 2 {
		t.Fatalf("expected 2 embedded decks, got %d", len(decks))
	}
	if decks[0].Partial || decks[0].Source != "embedded" || decks[0].PlayerName != "北洛" {
		t.Fatalf("unexpected deck[0]: %+v", decks[0])
	}
	if opp := rf.OpponentSeat("MyNick", "Playmaker", "Player"); opp != 0 {
		t.Fatalf("OpponentSeat = %d, want 0 (北洛)", opp)
	}

	// Also verify when local player is seat 0 and filename has no _vs_ pattern.
	rf2 := &ReplayFile{
		Name:    "custom_saved_replay",
		Players: []string{"DuelistA", "RivalB"},
	}
	if opp := rf2.OpponentSeat("DuelistA"); opp != 1 {
		t.Fatalf("OpponentSeat = %d, want 1 (RivalB)", opp)
	}
}

func TestExtractDecksObservedFallbackCountsSimultaneousCopiesAndExcludesTokens(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			46986414: {ID: 46986414, Name: "Dark Magician", Type: data.TypeMonster | data.TypeNormal},
			37818794: {ID: 37818794, Name: "Red-Eyes Dark Dragoon", Type: data.TypeMonster | data.TypeFusion | data.TypeEffect},
			73915052: {ID: 73915052, Name: "Sheep Token", Type: data.TypeMonster | data.TypeToken},
		},
	}
	makeCompatMove := func(code uint32, pCon, pLoc, pSeq, pPos, cCon, cLoc, cSeq, cPos byte) RawPacket {
		b := make([]byte, 16)
		binary.LittleEndian.PutUint32(b[0:4], code)
		b[4], b[5], b[6], b[7] = pCon, pLoc, pSeq, pPos
		b[8], b[9], b[10], b[11] = cCon, cLoc, cSeq, cPos
		return RawPacket{Type: MsgMove, Data: b}
	}

	// Stream-only compat replay (no embedded rf.Decks):
	// Opponent (raw player 1) plays 1 Dark Magician -> GY -> revives it (still only 1 copy),
	// then brings out a 2nd Dark Magician simultaneously, summons Dragoon (Extra), and spawns a Token (excluded).
	packets := []RawPacket{
		{Type: MsgStart, Data: startPayload(0, true, 5, 8000, 40, 15, 40, 15)},
		makeCompatMove(46986414, 1, byte(LocHand), 0, 1, 1, byte(LocMZone), 0, 1),
		makeCompatMove(46986414, 1, byte(LocMZone), 0, 1, 1, byte(LocGrave), 0, 1),
		makeCompatMove(46986414, 1, byte(LocGrave), 0, 1, 1, byte(LocMZone), 0, 1),
		makeCompatMove(46986414, 1, byte(LocDeck), 0, 1, 1, byte(LocMZone), 1, 1),
		makeCompatMove(37818794, 1, byte(LocExtra), 0, 1, 1, byte(LocMZone), 2, 1),
		makeCompatMove(73915052, 1, 0, 0, 0, 1, byte(LocMZone), 3, 1), // Token must be filtered out
	}

	rf := &ReplayFile{
		Name:           "stream_only",
		IsCompatStream: true,
		Players:        []string{"Hero", "Villain"},
		Packets:        packets,
	}
	decks := rf.ExtractDecks(db)
	if len(decks) != 1 {
		t.Fatalf("expected 1 observed deck (for seat 1), got %d: %+v", len(decks), decks)
	}
	opp := decks[0]
	if opp.Seat != 1 || !opp.Partial || opp.Source != "observed" {
		t.Fatalf("unexpected observed deck metadata: %+v", opp)
	}
	if len(opp.Main) != 2 || opp.Main[0] != 46986414 || opp.Main[1] != 46986414 {
		t.Fatalf("expected 2 copies of Dark Magician in Main (token excluded), got %v", opp.Main)
	}
	if len(opp.Extra) != 1 || opp.Extra[0] != 37818794 {
		t.Fatalf("expected 1 copy of Dragoon in Extra, got %v", opp.Extra)
	}
}
