package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// PvETowerFloor defines one themed gauntlet stage in the PvE Tower (主题爬塔).
type PvETowerFloor struct {
	Floor       int    `json:"floor"`
	Title       string `json:"title"`
	TitleCN     string `json:"title_cn"`
	Theme       string `json:"theme"`
	RivalPreset string `json:"rival_preset"` // Meta rival preset name or archetype query
	Archetype   string `json:"archetype"`
	ThinkMs     int    `json:"think_ms"`
	CasualTrim  bool   `json:"casual_trim"` // Trim competitive staples on early floors
	GoSecond    bool   `json:"go_second"`   // Boss chooses to go second (e.g., Tenpai)
	Tier        string `json:"tier"`        // "Casual", "Standard", "Strong", "Boss"
	Description string `json:"description"`
}

// PvETowerProgress stores the player's persistent PvE Tower completion state.
type PvETowerProgress struct {
	HighestCleared int            `json:"highest_cleared"`
	ClearedFloors  map[int]bool   `json:"cleared_floors"`
	BestTurns      map[int]int    `json:"best_turns,omitempty"`
	TotalWins      int            `json:"total_wins"`
	UpdatedAt      string         `json:"updated_at,omitempty"`
}

// DefaultPvETowerFloors returns the 10-floor themed PvE Tower gauntlet updated for the current meta.
func DefaultPvETowerFloors() []PvETowerFloor {
	return []PvETowerFloor{
		{Floor: 1, Title: "Blue-Eyes Citadel", TitleCN: "青眼圣殿", Theme: "Blue-Eyes", RivalPreset: "Blue-Eyes", Archetype: "Blue-Eyes", ThinkMs: 100, CasualTrim: true, Tier: "Casual", Description: "Staple-trimmed modern Blue-Eyes warm-up duel."},
		{Floor: 2, Title: "Sky Striker Hangar", TitleCN: "闪刀机库", Theme: "Sky Striker", RivalPreset: "Sky Striker", Archetype: "Sky Striker", ThinkMs: 150, CasualTrim: true, Tier: "Casual", Description: "WCQ-winning Spell tempo & resource recursion (staple-trimmed)."},
		{Floor: 3, Title: "Unchained Abyss", TitleCN: "破械深渊", Theme: "Unchained", RivalPreset: "Unchained", Archetype: "Unchained", ThinkMs: 200, CasualTrim: true, Tier: "Casual", Description: "Destruction-triggered Fiend Link recursion (staple-trimmed)."},
		{Floor: 4, Title: "Sacred Beast Sanctum", TitleCN: "三幻魔圣域", Theme: "Sacred Beast", RivalPreset: "Sacred Beast", Archetype: "Sacred Beast", ThinkMs: 300, CasualTrim: false, Tier: "Standard", Description: "Explosive Sacred Beast draw & boss-monster pressure."},
		{Floor: 5, Title: "Maliss Cyberse Core", TitleCN: "码丽丝核心", Theme: "Maliss", RivalPreset: "Maliss", Archetype: "Maliss", ThinkMs: 400, CasualTrim: false, Tier: "Standard", Description: "Banish-zone Cyberse Link combos & trap disruption."},
		{Floor: 6, Title: "Yummy Wonderland", TitleCN: "美味兽乐园", Theme: "Yummy", RivalPreset: "Yummy", Archetype: "Yummy", ThinkMs: 500, CasualTrim: false, Tier: "Standard", Description: "Compact Synchro/Link midrange engine with layered quick disruptions."},
		{Floor: 7, Title: "Dracotail Crucible", TitleCN: "星辰龙尾试炼", Theme: "Dracotail", RivalPreset: "Dracotail", Archetype: "Dracotail", ThinkMs: 650, CasualTrim: false, Tier: "Strong", Description: "High-ceiling Fusion recursion and relentless board pressure."},
		{Floor: 8, Title: "Kewl Tune Arena", TitleCN: "酷乐调律竞技场", Theme: "Kewl Tune", RivalPreset: "Kewl Tune", Archetype: "Kewl Tune", ThinkMs: 800, CasualTrim: false, Tier: "Strong", Description: "Premier combo consistency with adaptable Extra Deck endboards."},
		{Floor: 9, Title: "Angelechy Sanctuary", TitleCN: "天使圣域", Theme: "Angelechy", RivalPreset: "Angelechy", Archetype: "Angelechy", ThinkMs: 1000, CasualTrim: false, Tier: "Boss", Description: "Top-tier ladder & tournament boss with resilient follow-up."},
		{Floor: 10, Title: "Elfnote Apex", TitleCN: "精灵音律顶点", Theme: "Elfnote", RivalPreset: "Elfnote", Archetype: "Elfnote", ThinkMs: 1200, CasualTrim: false, Tier: "Boss", Description: "Full-power current meta apex boss encounter."},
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
	return prog, os.WriteFile(p, raw, 0o644)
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
	return os.WriteFile(p, raw, 0o644)
}
