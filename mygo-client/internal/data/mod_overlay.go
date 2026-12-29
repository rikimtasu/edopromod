package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ModOverlayPack describes one drop-in mod folder under <root>/mods/<name>/.
// Any file placed inside a mod pack mirroring EDOProMod's layout (pics/, textures/, sound/, expansions/, script/)
// automatically overrides the base asset when the pack is enabled.
type ModOverlayPack struct {
	Name        string `json:"name"`
	Dir         string `json:"dir"`
	Enabled     bool   `json:"enabled"`
	Priority    int    `json:"priority"`
	HasPics     bool   `json:"has_pics"`
	HasTextures bool   `json:"has_textures"`
	HasSound    bool   `json:"has_sound"`
	HasVoices   bool   `json:"has_voices"`
	HasScripts  bool   `json:"has_scripts"`
	HasCDB      bool   `json:"has_cdb"`
}

type modOverlayState struct {
	Disabled map[string]bool `json:"disabled,omitempty"`
	Order    []string        `json:"order,omitempty"`
}

// ModsDir returns the root directory for modular asset overlays (<root>/mods).
func ModsDir(root string) string {
	return filepath.Join(root, "mods")
}

func modOverlayConfigPath(root string) string {
	return filepath.Join(root, "config", "mods.json")
}

func loadModOverlayState(root string) modOverlayState {
	st := modOverlayState{Disabled: map[string]bool{}}
	raw, err := os.ReadFile(modOverlayConfigPath(root))
	if err != nil {
		return st
	}
	_ = json.Unmarshal(raw, &st)
	if st.Disabled == nil {
		st.Disabled = map[string]bool{}
	}
	return st
}

// SaveModOverlayEnabled persists the enabled/disabled state of a mod overlay pack.
func SaveModOverlayEnabled(root, packName string, enabled bool) error {
	st := loadModOverlayState(root)
	if enabled {
		delete(st.Disabled, packName)
	} else {
		st.Disabled[packName] = true
	}
	p := modOverlayConfigPath(root)
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(p, raw, 0o644)
}

func dirHasFiles(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// ListModOverlays discovers all mod overlay folders inside <root>/mods/.
// Packs are ordered by configured priority (or alphabetically, with "override" highest).
func ListModOverlays(root string) []ModOverlayPack {
	modsDir := ModsDir(root)
	entries, err := os.ReadDir(modsDir)
	if err != nil {
		return nil
	}
	st := loadModOverlayState(root)
	orderRank := make(map[string]int, len(st.Order))
	for i, name := range st.Order {
		orderRank[strings.ToLower(name)] = i + 1
	}

	var packs []ModOverlayPack
	for _, ent := range entries {
		if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		dir := filepath.Join(modsDir, ent.Name())
		hasCDB := false
		if matches, _ := filepath.Glob(filepath.Join(dir, "expansions", "*.cdb")); len(matches) > 0 {
			hasCDB = true
		}
		if !hasCDB {
			if matches, _ := filepath.Glob(filepath.Join(dir, "*.cdb")); len(matches) > 0 {
				hasCDB = true
			}
		}
		pack := ModOverlayPack{
			Name:        ent.Name(),
			Dir:         dir,
			Enabled:     !st.Disabled[ent.Name()],
			HasPics:     dirHasFiles(filepath.Join(dir, "pics")),
			HasTextures: dirHasFiles(filepath.Join(dir, "textures")),
			HasSound:    dirHasFiles(filepath.Join(dir, "sound")),
			HasVoices:   dirHasFiles(filepath.Join(dir, "sound", "voices")) || dirHasFiles(filepath.Join(dir, "voices")),
			HasScripts:  dirHasFiles(filepath.Join(dir, "script")),
			HasCDB:      hasCDB,
		}
		if r := orderRank[strings.ToLower(ent.Name())]; r > 0 {
			pack.Priority = r
		} else if strings.EqualFold(ent.Name(), "override") {
			pack.Priority = 0
		} else {
			pack.Priority = 1000
		}
		packs = append(packs, pack)
	}
	sort.Slice(packs, func(i, j int) bool {
		if packs[i].Priority != packs[j].Priority {
			return packs[i].Priority < packs[j].Priority
		}
		return strings.ToLower(packs[i].Name) < strings.ToLower(packs[j].Name)
	})
	return packs
}

// ResolveOverlayPath checks all enabled mod overlay directories in priority order for `relPath`
// before falling back to the base `<root>/<relPath>`.
func ResolveOverlayPath(root string, relPath ...string) string {
	for _, pack := range ListModOverlays(root) {
		if !pack.Enabled {
			continue
		}
		cand := filepath.Join(append([]string{pack.Dir}, relPath...)...)
		if fileExists(cand) {
			return cand
		}
	}
	return filepath.Join(append([]string{root}, relPath...)...)
}

// EnabledOverlayDirs returns the directory paths of all enabled mod overlay packs in priority order.
func EnabledOverlayDirs(root string) []string {
	packs := ListModOverlays(root)
	var out []string
	for _, p := range packs {
		if p.Enabled {
			out = append(out, p.Dir)
		}
	}
	return out
}
