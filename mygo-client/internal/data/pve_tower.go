package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// PvETowerFloor defines one themed gauntlet stage in the PvE Tower (主题爬塔).
type PvETowerFloor struct {
	Floor         int    `json:"floor"`
	Title         string `json:"title"`
	TitleCN       string `json:"title_cn"`
	TitleJA       string `json:"title_ja,omitempty"`
	Theme         string `json:"theme"`
	StyleTag      string `json:"style_tag,omitempty"`
	RivalPreset   string `json:"rival_preset"` // Meta rival preset name or archetype query
	Archetype     string `json:"archetype"`
	ThinkMs       int    `json:"think_ms"`
	CasualTrim    bool   `json:"casual_trim"` // Trim competitive staples on early floors
	GoSecond      bool   `json:"go_second"`   // Boss plays going-second breaker strategy (player goes 1st)
	TurnOrder     string `json:"turn_order"`  // "first" (player 1st), "rps" (coin flip), "second" (boss 1st)
	Tier          string `json:"tier"`        // "Casual", "Standard", "Strong", "Boss"
	Description   string `json:"description"`
	DescriptionCN string `json:"description_cn,omitempty"`
	DescriptionJA string `json:"description_ja,omitempty"`
}

// EffectiveGoFirstMode returns the player turn-order mode ("first", "second", or "rps") for this floor.
func (f PvETowerFloor) EffectiveGoFirstMode() string {
	if f.GoSecond {
		return "first"
	}
	switch f.TurnOrder {
	case "first", "second", "rps":
		return f.TurnOrder
	default:
		return "first"
	}
}

// PvETowerProgress stores the player's persistent PvE Tower completion state.
type PvETowerProgress struct {
	HighestCleared int          `json:"highest_cleared"`
	ClearedFloors  map[int]bool `json:"cleared_floors"`
	BestTurns      map[int]int  `json:"best_turns,omitempty"`
	TotalWins      int          `json:"total_wins"`
	UpdatedAt      string       `json:"updated_at,omitempty"`
}

// DefaultPvETowerFloors returns the 10-floor themed PvE Tower gauntlet arranged from
// staple-trimmed warm-ups up to cross-format tournament apex bosses. Every archetype
// has full OCG, TCG, and Master Duel card-pool coverage in EDOPBot's deck_types.json.
func DefaultPvETowerFloors() []PvETowerFloor {
	return []PvETowerFloor{
		{
			Floor:         1,
			Title:         "Blue-Eyes Citadel",
			TitleCN:       "青眼圣殿",
			TitleJA:       "青眼の聖殿",
			Theme:         "Blue-Eyes",
			StyleTag:      "Dragon Synchro",
			RivalPreset:   "Blue-Eyes",
			Archetype:     "Blue-Eyes",
			ThinkMs:       150,
			CasualTrim:    true,
			TurnOrder:     "first",
			Tier:          "Casual",
			Description:   "Staple-trimmed modern Blue-Eyes Synchro & high-ATK beatdown warm-up.",
			DescriptionCN: "精简泛用手坑的现代青眼同调卡组，适合热身开局。",
			DescriptionJA: "汎用誘発を抑えた現代青眼シンクロによるウォーミングアップ戦。",
		},
		{
			Floor:         2,
			Title:         "Sky Striker Hangar",
			TitleCN:       "闪刀机库",
			TitleJA:       "閃刀機格納庫",
			Theme:         "Sky Striker",
			StyleTag:      "Spell Breaker",
			RivalPreset:   "Sky Striker",
			Archetype:     "Sky Striker",
			ThinkMs:       200,
			CasualTrim:    true,
			GoSecond:      true,
			TurnOrder:     "first",
			Tier:          "Casual",
			Description:   "Going-second Spell tempo, board breakers, and Ace recursion (staple-trimmed).",
			DescriptionCN: "后攻魔法解场与资源循环的闪刀姬试炼（精简泛用）。",
			DescriptionJA: "後攻捲り魔法とリソース循環を軸とした閃刀姫戦（汎用調整）。",
		},
		{
			Floor:         3,
			Title:         "Witchcrafter Atelier",
			TitleCN:       "魔女术工坊",
			TitleJA:       "ウィッチクラフト工房",
			Theme:         "Witchcrafter",
			StyleTag:      "Spellcaster Control",
			RivalPreset:   "Witchcrafter",
			Archetype:     "Witchcrafter",
			ThinkMs:       250,
			CasualTrim:    true,
			TurnOrder:     "first",
			Tier:          "Casual",
			Description:   "Grind-game Spellcaster control with End Phase Spell recovery (staple-trimmed).",
			DescriptionCN: "依赖手牌魔法续航与场控的魔女术卡组（精简泛用）。",
			DescriptionJA: "エンドフェイズの魔法回収で粘り強く戦うウィッチクラフト戦（汎用調整）。",
		},
		{
			Floor:         4,
			Title:         "Dracotail Crucible",
			TitleCN:       "星辰龙尾试炼",
			TitleJA:       "ドラゴンテイル試練",
			Theme:         "Dracotail",
			StyleTag:      "Fusion Midrange",
			RivalPreset:   "Dracotail",
			Archetype:     "Dracotail",
			ThinkMs:       350,
			CasualTrim:    false,
			TurnOrder:     "rps",
			Tier:          "Standard",
			Description:   "Full-power Fusion recursion and relentless midrange board pressure.",
			DescriptionCN: "全速星辰龙尾融合续航，持续施加中速场面压力。",
			DescriptionJA: "融合リソース循環と継続的な盤面圧力を仕掛けるドラゴンテイル戦。",
		},
		{
			Floor:         5,
			Title:         "Unchained Abyss",
			TitleCN:       "破械深渊",
			TitleJA:       "破械の深淵",
			Theme:         "Unchained",
			StyleTag:      "Fiend Link",
			RivalPreset:   "Unchained",
			Archetype:     "Unchained",
			ThinkMs:       450,
			CasualTrim:    false,
			TurnOrder:     "rps",
			Tier:          "Standard",
			Description:   "Destruction-triggered Fiend Link combo lines with opponent-monster Link removal.",
			DescriptionCN: "通过自炸触发与吃怪连接展开的完整破械恶魔族连招。",
			DescriptionJA: "破壊トリガーと相手モンスター巻き込みリンクを駆使する破械戦。",
		},
		{
			Floor:         6,
			Title:         "Maliss Cyberse Core",
			TitleCN:       "码丽丝核心",
			TitleJA:       "M∀LICEコア",
			Theme:         "Maliss",
			StyleTag:      "Cyberse Link",
			RivalPreset:   "Maliss",
			Archetype:     "Maliss",
			ThinkMs:       600,
			CasualTrim:    false,
			TurnOrder:     "rps",
			Tier:          "Standard",
			Description:   "Banish-zone Cyberse Link combos backed by layered Trap & draw disruption.",
			DescriptionCN: "除外区反复起跳的码丽丝电子界连接体系与陷阱阻抗。",
			DescriptionJA: "除外ゾーン帰還を軸に多層妨害を構える M∀LICE サイバース戦。",
		},
		{
			Floor:         7,
			Title:         "Yummy Wonderland",
			TitleCN:       "味美喵乐园",
			TitleJA:       "ヤミーワンダーランド",
			Theme:         "Yummy",
			StyleTag:      "Synchro/Link Tempo",
			RivalPreset:   "Yummy",
			Archetype:     "Yummy",
			ThinkMs:       800,
			CasualTrim:    false,
			TurnOrder:     "rps",
			Tier:          "Strong",
			Description:   "Hyper-compact Synchro/Link midrange engine with resilient quick-effect disruptions.",
			DescriptionCN: "极高运转率的味美喵同调/连接中速引擎与多层二速干扰。",
			DescriptionJA: "高密度なシンクロ／リンク展開と即時妨害を併せ持つヤミー戦。",
		},
		{
			Floor:         8,
			Title:         "Sacred Beast Sanctum",
			TitleCN:       "三幻魔圣域",
			TitleJA:       "三幻魔の聖域",
			Theme:         "Sacred Beast",
			StyleTag:      "Boss Beatdown",
			RivalPreset:   "Sacred Beast",
			Archetype:     "Sacred Beast",
			ThinkMs:       1000,
			CasualTrim:    false,
			TurnOrder:     "rps",
			Tier:          "Strong",
			Description:   "Explosive draw engines, continuous floodgates, and overwhelming 4000-ATK boss pressure.",
			DescriptionCN: "强力抽滤与永续压制加持下的三幻魔高攻终端压迫。",
			DescriptionJA: "圧倒的なドロー加速と永続制圧で 4000 打点を叩きつける三幻魔戦。",
		},
		{
			Floor:         9,
			Title:         "Chaos Ritual Sanctum",
			TitleCN:       "光暗混沌仪式圣域",
			TitleJA:       "カオス儀式聖域",
			Theme:         "Dark Magician Chaos Ritual",
			StyleTag:      "Ritual Boss",
			RivalPreset:   "Dark Magician Chaos Ritual",
			Archetype:     "Dark Magician Chaos Ritual",
			ThinkMs:       1200,
			CasualTrim:    false,
			TurnOrder:     "second",
			Tier:          "Boss",
			Description:   "Boss goes first: top-tier OCG & MD Light-and-Darkness Ritual powerhouse with deep follow-up.",
			DescriptionCN: "首领先攻：OCG/MD 一线光与暗仪式强者，拥有厚重终场与后续续航。",
			DescriptionJA: "ボス先攻：OCG・MD 上位の光と闇の儀式パワーデッキによる制圧盤面。",
		},
		{
			Floor:         10,
			Title:         "Elfnote Apex",
			TitleCN:       "耀圣音律顶点",
			TitleJA:       "エルフノート頂点",
			Theme:         "Elfnote",
			StyleTag:      "Meta Apex",
			RivalPreset:   "Elfnote",
			Archetype:     "Elfnote",
			ThinkMs:       1600,
			CasualTrim:    false,
			TurnOrder:     "second",
			Tier:          "Boss",
			Description:   "Final Boss goes first: full-power #1 cross-format tournament apex encounter.",
			DescriptionCN: "最终首领先攻：全功率跨环境顶级上位卡组「耀圣」终极决战。",
			DescriptionJA: "最終ボス先攻：全環境トップシェアを誇るエルフノートとの頂上決戦。",
		},
	}
}

func pveTowerProgressPath(root string) string {
	return filepath.Join(root, "config", "pve_tower_progress.json")
}

// LoadPvETowerProgress reads saved PvE Tower progression from config/pve_tower_progress.json.
func LoadPvETowerProgress(root string) PvETowerProgress {
	prog := PvETowerProgress{
		ClearedFloors: map[int]bool{},
		BestTurns:     map[int]int{},
	}
	raw, err := os.ReadFile(pveTowerProgressPath(root))
	if err != nil {
		return prog
	}
	_ = json.Unmarshal(raw, &prog)
	if prog.ClearedFloors == nil {
		prog.ClearedFloors = map[int]bool{}
	}
	if prog.BestTurns == nil {
		prog.BestTurns = map[int]int{}
	}
	return prog
}

// RecordPvETowerClear marks a tower floor as cleared and persists updated progression.
func RecordPvETowerClear(root string, floor int, turns int) (PvETowerProgress, error) {
	prog := LoadPvETowerProgress(root)
	if floor > 0 {
		prog.ClearedFloors[floor] = true
		if floor > prog.HighestCleared {
			prog.HighestCleared = floor
		}
		if turns > 0 {
			if prev := prog.BestTurns[floor]; prev == 0 || turns < prev {
				prog.BestTurns[floor] = turns
			}
		}
		prog.TotalWins++
		prog.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	p := pveTowerProgressPath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	raw, err := json.MarshalIndent(prog, "", "  ")
	if err != nil {
		return prog, err
	}
	return prog, writeFileAtomic(p, raw, 0o644)
}

// ResetPvETowerProgress clears saved PvE Tower progression.
func ResetPvETowerProgress(root string) error {
	prog := PvETowerProgress{
		ClearedFloors: map[int]bool{},
		BestTurns:     map[int]int{},
	}
	p := pveTowerProgressPath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	raw, err := json.MarshalIndent(prog, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, raw, 0o644)
}
