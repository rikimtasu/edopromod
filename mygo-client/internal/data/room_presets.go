package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RoomPreset stores a reusable Online/LAN host room configuration.
type RoomPreset struct {
	Name           string `json:"name"`
	Banlist        string `json:"banlist,omitempty"`
	BanlistHash    uint32 `json:"banlist_hash,omitempty"`
	AllowedCards   string `json:"allowed_cards,omitempty"`
	Mode           string `json:"mode"`
	Rule           string `json:"rule"`
	LP             string `json:"lp"`
	Hand           string `json:"hand"`
	Draw           string `json:"draw"`
	Time           string `json:"time"`
	Team1          string `json:"team1,omitempty"`
	Team2          string `json:"team2,omitempty"`
	BestOf         string `json:"best_of,omitempty"`
	Relay          bool   `json:"relay,omitempty"`
	NoCheck        bool   `json:"no_check,omitempty"`
	NoCheckSize    bool   `json:"no_check_size,omitempty"`
	NoShuffle      bool   `json:"no_shuffle,omitempty"`
	MainMin        string `json:"main_min,omitempty"`
	MainMax        string `json:"main_max,omitempty"`
	ExtraMin       string `json:"extra_min,omitempty"`
	ExtraMax       string `json:"extra_max,omitempty"`
	SideMin        string `json:"side_min,omitempty"`
	SideMax        string `json:"side_max,omitempty"`
	Notes          string `json:"notes,omitempty"`
	Password       string `json:"password,omitempty"`
	HostPort       string `json:"host_port,omitempty"`
	TCGSegoc       bool   `json:"tcg_segoc,omitempty"`
	UseCustomFlags bool   `json:"use_custom_flags,omitempty"`
	CustomFlags    uint64 `json:"custom_flags,omitempty"`
	ForbiddenTypes uint32 `json:"forbidden_types,omitempty"`
	ExtraRules     uint16 `json:"extra_rules,omitempty"`
	BuiltIn        bool   `json:"-"`
}

// RoomPresetsPath returns <root>/config/room_presets.json.
func RoomPresetsPath(root string) string {
	return filepath.Join(root, "config", "room_presets.json")
}

// BuiltInRoomPresets returns ready-to-use default room host templates.
func BuiltInRoomPresets() []RoomPreset {
	return []RoomPreset{
		{Name: "Match (Bo3)", AllowedCards: "OCG/TCG", Mode: "Match (Bo3)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "180", Team1: "1", Team2: "1", BestOf: "3", BuiltIn: true},
		{Name: "TCG Match", AllowedCards: "TCG", Mode: "Match (Bo3)", Rule: "TCG MR5", LP: "8000", Hand: "5", Draw: "1", Time: "180", Team1: "1", Team2: "1", BestOf: "3", BuiltIn: true},
		{Name: "Quick Single", AllowedCards: "OCG/TCG", Mode: "Single (Bo1)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "120", Team1: "1", Team2: "1", BestOf: "1", BuiltIn: true},
		{Name: "Tag (2v2)", AllowedCards: "OCG/TCG", Mode: "Tag (2v2)", Rule: "MR5", LP: "16000", Hand: "5", Draw: "1", Time: "180", Team1: "2", Team2: "2", BestOf: "1", BuiltIn: true},
		{Name: "GOAT Format", AllowedCards: "TCG", Mode: "Match (Bo3)", Rule: "GOAT", LP: "8000", Hand: "5", Draw: "1", Time: "180", Team1: "1", Team2: "1", BestOf: "3", BuiltIn: true},
		{Name: "Speed Duel", AllowedCards: "Speed", Mode: "Single (Bo1)", Rule: "Speed", LP: "4000", Hand: "4", Draw: "1", Time: "90", Team1: "1", Team2: "1", BestOf: "1", MainMin: "20", MainMax: "30", ExtraMin: "0", ExtraMax: "5", SideMin: "0", SideMax: "5", BuiltIn: true},
		{Name: "Rush Duel", AllowedCards: "Rush", Mode: "Single (Bo1)", Rule: "Rush", LP: "8000", Hand: "4", Draw: "1", Time: "120", Team1: "1", Team2: "1", BestOf: "1", BuiltIn: true},
		{Name: "Sandbox", AllowedCards: "Anything goes", Mode: "Single (Bo1)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "300", Team1: "1", Team2: "1", BestOf: "1", NoCheck: true, NoCheckSize: true, BuiltIn: true},
	}
}

// BuildRoomCode formats a RoomPreset into the standard SrvPro/EDOPro room pass string.
func BuildRoomCode(p RoomPreset) string {
	var parts []string
	switch p.Mode {
	case "Single (Bo1)":
		parts = append(parts, "S")
	case "Tag (2v2)", "Relay":
		parts = append(parts, "T")
	default:
		parts = append(parts, "M")
	}
	switch strings.TrimSpace(p.AllowedCards) {
	case "OCG":
		parts = append(parts, "OO")
	case "TCG":
		parts = append(parts, "TO")
	case "Prerelease":
		parts = append(parts, "PR")
	case "Anything goes":
		parts = append(parts, "OT")
	}
	switch strings.TrimSpace(p.Rule) {
	case "MR4":
		parts = append(parts, "MR4")
	case "MR3":
		parts = append(parts, "MR3")
	case "MR2":
		parts = append(parts, "MR2")
	case "MR1":
		parts = append(parts, "MR1")
	case "GOAT":
		parts = append(parts, "GOAT")
	case "Speed":
		parts = append(parts, "SP")
	case "Rush":
		parts = append(parts, "RUSH")
	}
	if lp := strings.TrimSpace(p.LP); lp != "" && lp != "8000" {
		parts = append(parts, "LP"+lp)
	}
	if h := strings.TrimSpace(p.Hand); h != "" && h != "5" {
		parts = append(parts, "ST"+h)
	}
	if d := strings.TrimSpace(p.Draw); d != "" && d != "1" {
		parts = append(parts, "DR"+d)
	}
	if tm := strings.TrimSpace(p.Time); tm != "" && tm != "180" {
		parts = append(parts, "TM"+tm)
	}
	if p.NoCheck {
		parts = append(parts, "NC")
	}
	if p.NoShuffle {
		parts = append(parts, "NS")
	}
	if p.Relay || p.Mode == "Relay" {
		parts = append(parts, "RL")
	}
	return strings.Join(parts, ",") + "#" + strings.TrimSpace(p.Password)
}

// LoadCustomRoomPresets reads user-saved presets from disk.
func LoadCustomRoomPresets(root string) []RoomPreset {
	raw, err := os.ReadFile(RoomPresetsPath(root))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var list []RoomPreset
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil
	}
	for i := range list {
		list[i].BuiltIn = false
	}
	return list
}

// AllRoomPresets returns built-in presets followed by user-saved custom presets.
func AllRoomPresets(root string) []RoomPreset {
	out := BuiltInRoomPresets()
	out = append(out, LoadCustomRoomPresets(root)...)
	return out
}

// SaveCustomRoomPreset upserts a custom preset by name, persists to disk, and returns AllRoomPresets(root).
func SaveCustomRoomPreset(root string, preset RoomPreset) ([]RoomPreset, error) {
	preset.Name = strings.TrimSpace(preset.Name)
	if preset.Name == "" {
		return AllRoomPresets(root), nil
	}
	preset.BuiltIn = false
	custom := LoadCustomRoomPresets(root)
	replaced := false
	for i := range custom {
		if strings.EqualFold(custom[i].Name, preset.Name) {
			custom[i] = preset
			replaced = true
			break
		}
	}
	if !replaced {
		custom = append(custom, preset)
	}
	sort.Slice(custom, func(i, j int) bool {
		return strings.ToLower(custom[i].Name) < strings.ToLower(custom[j].Name)
	})
	if err := writeCustomRoomPresets(root, custom); err != nil {
		return AllRoomPresets(root), err
	}
	return AllRoomPresets(root), nil
}

// DeleteCustomRoomPreset removes a user-saved preset by name and returns AllRoomPresets(root).
func DeleteCustomRoomPreset(root, name string) ([]RoomPreset, error) {
	custom := LoadCustomRoomPresets(root)
	filtered := make([]RoomPreset, 0, len(custom))
	for _, p := range custom {
		if !strings.EqualFold(p.Name, name) {
			filtered = append(filtered, p)
		}
	}
	if err := writeCustomRoomPresets(root, filtered); err != nil {
		return AllRoomPresets(root), err
	}
	return AllRoomPresets(root), nil
}

func writeCustomRoomPresets(root string, list []RoomPreset) error {
	path := RoomPresetsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
