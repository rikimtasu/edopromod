package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func makeBenchDuelCards() []*data.Card {
	return []*data.Card{
		{
			ID:        44362883,
			Name:      "Branded Fusion",
			Type:      data.TypeSpell,
			Setcode:   0x015d,
			Desc:      "Fusion Summon 1 Fusion Monster that mentions \"Fallen of Albaz\" as material. You cannot Special Summon monsters from the Extra Deck, except Fusion Monsters, the turn you activate this card. You can only activate 1 \"Branded Fusion\" per turn.",
		},
		{
			ID:        56003780,
			Name:      "Welcome Labrynth",
			Type:      data.TypeTrap,
			Setcode:   0x017e,
			Desc:      "Special Summon 1 \"Labrynth\" monster from your Deck, also until the end of the next turn after this card resolves, you cannot Special Summon monsters from the Deck or Extra Deck, except Fiend monsters. You can only use each effect of \"Welcome Labrynth\" once per turn.",
		},
		{
			ID:        14558127,
			Name:      "Ash Blossom & Joyous Spring",
			Type:      data.TypeMonster | data.TypeEffect | data.TypeTuner,
			Attribute: 0x04,
			Race:      0x10,
			Setcode:   0x0000,
			Desc:      "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect. You can only use this effect of \"Ash Blossom & Joyous Spring\" once per turn.",
		},
		{
			ID:        89631139,
			Name:      "Blue-Eyes White Dragon",
			Type:      data.TypeMonster | data.TypeNormal,
			Attribute: 0x10,
			Race:      0x2000,
			Setcode:   0x00dd,
			Desc:      "This legendary dragon is a powerful engine of destruction. Virtually invincible, very few have faced this awesome creature and lived to tell the tale.",
		},
		{
			ID:        999001,
			Name:      "JP Dark Lock",
			Type:      data.TypeMonster | data.TypeEffect,
			Attribute: 0x20,
			Race:      0x08,
			Setcode:   0x30080008,
			Desc:      "この効果の発動後、ターン終了時まで自分は闇属性モンスターしか特殊召喚できない。また、このターン自分はバトルフェイズを行えない。このカード名の効果は1ターンに1度しか使用できない。",
		},
		{
			ID:        84815190,
			Name:      "Baronne de Fleur",
			Type:      data.TypeMonster | data.TypeEffect | data.TypeSynchro,
			Attribute: 0x08,
			Race:      0x01,
			Setcode:   0x0000,
			Desc:      "Once per turn: You can target 1 card on the field; destroy it. Once while face-up on the field, when a card or effect is activated (Quick Effect): You can negate the activation, and if you do, destroy that card.",
		},
	}
}

func BenchmarkMatchesAnnounceFilter(b *testing.B) {
	cards := makeBenchDuelCards()
	// Typical ocgcore filter: (IsType(Monster) && IsSetcard(0x0008)) || (IsAttribute(0x10) && !IsType(Trap))
	opcodes := []uint64{
		uint64(data.TypeMonster), opcodeIsType,
		0x0008, opcodeIsSetcard,
		opcodeAnd,
		0x10, opcodeIsAttribute,
		uint64(data.TypeTrap), opcodeIsType,
		opcodeNot,
		opcodeAnd,
		opcodeOr,
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink bool
	for i := 0; i < b.N; i++ {
		for _, c := range cards {
			sink = MatchesAnnounceFilter(c, opcodes)
		}
	}
	_ = sink
}

func BenchmarkExtractTurnLocks(b *testing.B) {
	cards := makeBenchDuelCards()
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		for _, c := range cards {
			sink += len(ExtractTurnLocks(0, c))
		}
	}
	_ = sink
}

func BenchmarkExtractCardOPTKind(b *testing.B) {
	cards := makeBenchDuelCards()
	b.ReportAllocs()
	b.ResetTimer()
	var sink int
	for i := 0; i < b.N; i++ {
		for _, c := range cards {
			sink += len(ExtractCardOPTKind(c))
		}
	}
	_ = sink
}
