package data

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModOverlayResolution(t *testing.T) {
	root := t.TempDir()
	// Base asset
	baseDir := filepath.Join(root, "textures")
	_ = os.MkdirAll(baseDir, 0o755)
	baseFile := filepath.Join(baseDir, "cover.png")
	_ = os.WriteFile(baseFile, []byte("base"), 0o644)

	// Mod pack asset
	modDir := filepath.Join(root, "mods", "alpha-pack", "textures")
	_ = os.MkdirAll(modDir, 0o755)
	modFile := filepath.Join(modDir, "cover.png")
	_ = os.WriteFile(modFile, []byte("mod"), 0o644)

	got := ResolveOverlayPath(root, "textures", "cover.png")
	if got != modFile {
		t.Fatalf("expected mod overlay %s, got %s", modFile, got)
	}

	// Disable pack -> falls back to base
	if err := SaveModOverlayEnabled(root, "alpha-pack", false); err != nil {
		t.Fatalf("SaveModOverlayEnabled: %v", err)
	}
	got = ResolveOverlayPath(root, "textures", "cover.png")
	if got != baseFile {
		t.Fatalf("expected base fallback %s after disabling mod, got %s", baseFile, got)
	}
}

func TestPvETowerProgressPersistence(t *testing.T) {
	root := t.TempDir()
	floors := DefaultPvETowerFloors()
	if len(floors) != 10 {
		t.Fatalf("expected 10 tower floors, got %d", len(floors))
	}
	prog, err := RecordPvETowerClear(root, 3, 5)
	if err != nil {
		t.Fatalf("RecordPvETowerClear: %v", err)
	}
	if !prog.ClearedFloors[3] || prog.HighestCleared != 3 || prog.BestTurns[3] != 5 {
		t.Fatalf("unexpected progress: %+v", prog)
	}
	reloaded := LoadPvETowerProgress(root)
	if !reloaded.ClearedFloors[3] || reloaded.HighestCleared != 3 {
		t.Fatalf("reloaded progress mismatch: %+v", reloaded)
	}
	prevThink := 0
	tierRank := map[string]int{"Casual": 1, "Standard": 2, "Strong": 3, "Boss": 4}
	prevTier := 0
	seenArch := map[string]bool{}
	for i, f := range floors {
		if f.Floor != i+1 {
			t.Fatalf("floor[%d].Floor = %d, want %d", i, f.Floor, i+1)
		}
		if f.Title == "" || f.TitleCN == "" || f.TitleJA == "" || f.Archetype == "" || f.Tier == "" ||
			f.Description == "" || f.DescriptionCN == "" || f.DescriptionJA == "" {
			t.Fatalf("floor %d has incomplete metadata: %+v", f.Floor, f)
		}
		if seenArch[f.Archetype] {
			t.Fatalf("duplicate tower archetype %q on floor %d", f.Archetype, f.Floor)
		}
		seenArch[f.Archetype] = true
		if f.ThinkMs < prevThink || f.ThinkMs <= 0 {
			t.Fatalf("floor %d ThinkMs=%d should be non-decreasing from %d", f.Floor, f.ThinkMs, prevThink)
		}
		prevThink = f.ThinkMs
		tr := tierRank[f.Tier]
		if tr == 0 || tr < prevTier {
			t.Fatalf("floor %d tier %q breaks monotonic difficulty order", f.Floor, f.Tier)
		}
		prevTier = tr
		mode := f.EffectiveGoFirstMode()
		if mode != "first" && mode != "second" && mode != "rps" {
			t.Fatalf("floor %d unexpected EffectiveGoFirstMode %q", f.Floor, mode)
		}
	}
	// Final Boss floors should challenge the player going second (boss goes first).
	if floors[len(floors)-1].EffectiveGoFirstMode() != "second" {
		t.Fatalf("expected Floor 10 boss to go first (player mode 'second'), got %q", floors[len(floors)-1].EffectiveGoFirstMode())
	}
}
