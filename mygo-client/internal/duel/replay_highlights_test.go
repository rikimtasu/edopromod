package duel

import (
	"encoding/binary"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func makeUint32Pkt(t uint8, v uint32) RawPacket {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return RawPacket{Type: t, Data: b}
}

func makeDmgPkt(player uint8, amt uint32) RawPacket {
	b := make([]byte, 5)
	b[0] = player
	binary.LittleEndian.PutUint32(b[1:5], amt)
	return RawPacket{Type: MsgDamage, Data: b}
}

func TestExtractReplayHighlights(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			89631139: {ID: 89631139, Name: "Blue-Eyes White Dragon", Type: data.TypeMonster, ATK: 3000, LevelRaw: 8},
			14558127: {ID: 14558127, Name: "Ash Blossom", Type: data.TypeMonster, ATK: 0, LevelRaw: 3},
		},
	}

	packets := []RawPacket{
		{Type: MsgNewTurn, Data: []byte{0}},
		// Chain 4 on Turn 1
		{Type: MsgChaining, Data: []byte{0}},
		{Type: MsgChaining, Data: []byte{0}},
		{Type: MsgChaining, Data: []byte{0}},
		{Type: MsgChaining, Data: []byte{0}},
		{Type: MsgChainEnd, Data: nil},
		// Non-boss summon (should not bookmark)
		makeUint32Pkt(MsgSummoning, 14558127),
		// Turn 2: Boss summon + 4500 LP hit + OTK lethal hit
		{Type: MsgNewTurn, Data: []byte{1}},
		makeUint32Pkt(MsgSpSummoning, 89631139),
		makeDmgPkt(0, 4500),
		makeDmgPkt(0, 3500),
	}

	hls := ExtractReplayHighlights(packets, db)
	if len(hls) != 4 {
		t.Fatalf("expected 4 highlights (chain, boss, damage, otk), got %d: %+v", len(hls), hls)
	}
	if hls[0].Kind != "chain" || hls[0].Turn != 1 {
		t.Fatalf("expected T1 chain highlight first, got %+v", hls[0])
	}
	if hls[1].Kind != "boss" || hls[1].Turn != 2 {
		t.Fatalf("expected T2 boss highlight second, got %+v", hls[1])
	}
	if hls[2].Kind != "damage" || hls[2].Turn != 2 {
		t.Fatalf("expected T2 damage highlight third, got %+v", hls[2])
	}
	if hls[3].Kind != "otk" || hls[3].Turn != 2 {
		t.Fatalf("expected T2 otk highlight fourth, got %+v", hls[3])
	}
}
