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

// DefaultPvETowerFloors returns the 10-floor themed PvE Tower gauntlet.
func DefaultPvETowerFloors() []PvETowerFloor {
	return []PvETowerFloor{
		{Floor: 1, Title: "Blue-Eyes Citadel", TitleCN: "青眼圣殿", Theme: "Blue-Eyes", RivalPreset: "Blue-Eyes", Archetype: "Blue-Eyes", ThinkMs: 100, CasualTrim: true, Tier: "Casual", Description: "Staple-trimmed Blue-Eyes warm-up duel."},
		{Floor: 2, Title: "Dark Magician Sanctum", TitleCN: "黑魔导圣域", Theme: "Dark Magician", RivalPreset: "Dark Magician", Archetype: "Dark Magician", ThinkMs: 100, CasualTrim: true, Tier: "Casual", Description: "Staple-trimmed spellcaster control."},
		{Floor: 3, Title: "Sky Striker Hangar", TitleCN: "闪刀机库", Theme: "Sky Striker", RivalPreset: "Sky Striker", Archetype: "Sky Striker", ThinkMs: 200, CasualTrim: true, Tier: "Casual", Description: "Spell-focused tempo & resource recursion."},
		{Floor: 4, Title: "Swordsoul Summit", TitleCN: "相剑之巅", Theme: "Swordsoul", RivalPreset: "Swordsoul", Archetype: "Swordsoul", ThinkMs: 300, CasualTrim: false, Tier: "Standard", Description: "Consistent Synchro midrange boards."},
		{Floor: 5, Title: "Branded Abyss", TitleCN: "烙印深渊", Theme: "Branded Despia", RivalPreset: "Branded Despia", Archetype: "Branded", ThinkMs: 400, CasualTrim: false, Tier: "Standard", Description: "Layered Fusion disruptions & end-phase recursion."},
		{Floor: 6, Title: "Labrynth Keep", TitleCN: "白银城要塞", Theme: "Labrynth", RivalPreset: "Labrynth", Archetype: "Labrynth", ThinkMs: 400, CasualTrim: false, Tier: "Standard", Description: "Trap-heavy grind game and hand disruption."},
		{Floor: 7, Title: "Kashtira Fortress", TitleCN: "俱舍怒威要塞", Theme: "Kashtira", RivalPreset: "Kashtira", Archetype: "Kashtira", ThinkMs: 600, CasualTrim: false, Tier: "Strong", Description: "Face-down banishing and zone pressure."},
		{Floor: 8, Title: "Tearlaments Maelstrom", TitleCN: "珠泪漩涡", Theme: "Tearlaments", RivalPreset: "Tearlaments", Archetype: "Tearlaments", ThinkMs: 800, CasualTrim: false, Tier: "Strong", Description: "Explosive mill chains on both turns."},
		{Floor: 9, Title: "Tenpai Dragon Crucible", TitleCN: "天杯龙试炼", Theme: "Tenpai Dragon", RivalPreset: "Tenpai Dragon", Archetype: "Tenpai Dragon", ThinkMs: 1000, CasualTrim: false, GoSecond: true, Tier: "Boss", Description: "Going-2nd OTK Dragon gauntlet boss."},
		{Floor: 10, Title: "Snake-Eye Fiendsmith Apex", TitleCN: "蛇眼刻魔顶点", Theme: "Snake-Eye", RivalPreset: "Snake-Eye", Archetype: "Snake-Eye", ThinkMs: 1200, CasualTrim: false, Tier: "Boss", Description: "Full-power meta apex boss encounter."},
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
