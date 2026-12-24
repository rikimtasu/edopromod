package data

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func buildBenchCardDB(n int) *CardDB {
	db := &CardDB{
		Cards:    make(map[uint32]*Card, n),
		Setnames: map[uint16]string{0xdd: "Blue-Eyes", 0x3b: "Red-Eyes", 0x115: "Sky Striker"},
	}
	templates := []struct {
		en, ja, cn, desc string
		t, attr, race    uint32
		atk, def, lv     int32
	}{
		{"Blue-Eyes White Dragon", "青眼の白龍", "青眼白龙", "This legendary dragon is a powerful engine of destruction.", TypeMonster | TypeNormal, AttrLight, 0x2000, 3000, 2500, 8},
		{"Ash Blossom & Joyous Spring", "灰流うらら", "灰流丽", "When a card or effect is activated that includes adding a card from the Deck to the hand (Quick Effect): You can discard this card; negate that effect.", TypeMonster | TypeEffect | TypeTuner, AttrFire, 0x10, 0, 1800, 3},
		{"Sky Striker Ace - Kagari", "閃刀姫－カガリ", "闪刀姬-篝火", "1 non-FIRE Sky Striker Ace monster. If this card is Special Summoned: You can target 1 Sky Striker Spell in your GY; add it to your hand.", TypeMonster | TypeEffect | TypeLink, AttrFire, 0x20, 1500, 0, 1},
		{"Infinite Impermanence", "無限泡影", "无限泡影", "Target 1 face-up monster your opponent controls; negate its effects until the end of this turn.", TypeTrap, 0, 0, 0, 0, 0},
		{"Kashtira Fenrir", "クシャトリラ・フェンリル", "俱舍怒威族·芬里尔狼", "If you control no monsters, you can Special Summon this card from your hand. During your Main Phase: You can add 1 Kashtira monster from your Deck to your hand.", TypeMonster | TypeEffect, AttrEarth, 0x100000, 2400, 2400, 7},
		{"Baronne de Fleur", "フルール・ド・バロネス", "鲜花女男爵", "1 Tuner + 1+ non-Tuner monsters. Once per turn: You can target 1 card on the field; destroy it. Once while face-up on the field (Quick Effect): negate the activation.", TypeMonster | TypeEffect | TypeSynchro, AttrWind, 0x1, 3000, 2400, 10},
		{"Dark Magician", "ブラック・マジシャン", "黑魔术师", "The ultimate wizard in terms of attack and defense.", TypeMonster | TypeNormal, AttrDark, 0x2, 2500, 2100, 7},
		{"Red-Eyes Black Dragon", "真紅眼の黒竜", "真红眼黑龙", "A ferocious dragon with a deadly attack.", TypeMonster | TypeNormal, AttrDark, 0x2000, 2400, 2000, 7},
	}

	db.Sorted = make([]*Card, 0, n)
	for i := 0; i < n; i++ {
		tpl := templates[i%len(templates)]
		id := uint32(100000 + i)
		name := fmt.Sprintf("%s #%d", tpl.en, i)
		c := &Card{
			ID:        id,
			Type:      tpl.t,
			Attribute: tpl.attr,
			Race:      tpl.race,
			ATK:       tpl.atk,
			DEF:       tpl.def,
			LevelRaw:  uint32(tpl.lv),
			Name:      name,
			NameEN:    name,
			NameJA:    tpl.ja,
			NameCNNw:  tpl.cn,
			Desc:      tpl.desc,
			DescEN:    tpl.desc,
		}
		if i%100 == 0 {
			c.ENAliases = []string{"staple", "handtrap"}
			c.CNAliases = []string{"手坑", "灰"}
		}
		c.SearchFold = FoldChineseQuery(strings.Join([]string{
			c.Name, c.NameJA, c.NameCNNw, c.Desc, strconv.FormatUint(uint64(c.ID), 10),
		}, " "))
		c.initSearchMeta()
		db.Cards[id] = c
		db.Sorted = append(db.Sorted, c)
	}
	sort.Slice(db.Sorted, func(i, j int) bool {
		return db.Sorted[i].Name < db.Sorted[j].Name
	})
	db.BuildSearchIndex()
	return db
}

func BenchmarkCardDBSearch_Broad(b *testing.B) {
	db := buildBenchCardDB(14000)
	f := SearchFilter{Query: "dragon", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = db.Filter(f, 100)
	}
}

func BenchmarkCardDBSearch_TypoFuzzy(b *testing.B) {
	db := buildBenchCardDB(14000)
	f := SearchFilter{Query: "blosom", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = db.Filter(f, 100)
	}
}

func BenchmarkCardDBSearch_MultiToken(b *testing.B) {
	db := buildBenchCardDB(14000)
	f := SearchFilter{Query: "blue-eyes white", Level: -1, Scale: -1, ATKMin: -1, ATKMax: -1, DEFMin: -1, DEFMax: -1, LimitOnly: -1}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = db.Filter(f, 100)
	}
}
