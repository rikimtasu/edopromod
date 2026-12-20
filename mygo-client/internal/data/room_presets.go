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
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	Rule      string `json:"rule"`
	LP        string `json:"lp"`
	Hand      string `json:"hand"`
	Draw      string `json:"draw"`
	Time      string `json:"time"`
	NoCheck   bool   `json:"no_check,omitempty"`
	NoShuffle bool   `json:"no_shuffle,omitempty"`
	Password  string `json:"password,omitempty"`
	BuiltIn   bool   `json:"-"`
}

// RoomPresetsPath returns <root>/config/room_presets.json.
func RoomPresetsPath(root string) string {
	return filepath.Join(root, "config", "room_presets.json")
}

// BuiltInRoomPresets returns ready-to-use default room host templates.
func BuiltInRoomPresets() []RoomPreset {
	return []RoomPreset{
		{Name: "Match (Bo3)", Mode: "Match (Bo3)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "180", BuiltIn: true},
		{Name: "Quick Single", Mode: "Single (Bo1)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "120", BuiltIn: true},
		{Name: "Tag (2v2)", Mode: "Tag (2v2)", Rule: "MR5", LP: "16000", Hand: "5", Draw: "1", Time: "180", BuiltIn: true},
		{Name: "Speed Duel", Mode: "Single (Bo1)", Rule: "MR5", LP: "4000", Hand: "4", Draw: "1", Time: "90", BuiltIn: true},
		{Name: "Retro MR3", Mode: "Match (Bo3)", Rule: "MR3", LP: "8000", Hand: "5", Draw: "1", Time: "180", BuiltIn: true},
		{Name: "Sandbox", Mode: "Single (Bo1)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "300", NoCheck: true, BuiltIn: true},
	}
}

// BuildRoomCode formats a RoomPreset into the standard SrvPro/EDOPro room pass string.
func BuildRoomCode(p RoomPreset) string {
	var parts []string
	switch p.Mode {
	case "Single (Bo1)":
		parts = append(parts, "S")
	case "Tag (2v2)":
		parts = append(parts, "T")
	default:
		parts = append(parts, "M")
	}
	if p.Rule == "MR4" {
		parts = append(parts, "MR4")
	} else if p.Rule == "MR3" {
		parts = append(parts, "MR3")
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
