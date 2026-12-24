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
	for i, f := range floors {
		if f.Floor != i+1 {
			t.Fatalf("floor[%d].Floor = %d, want %d", i, f.Floor, i+1)
		}
		if f.Title == "" || f.TitleCN == "" || f.Archetype == "" || f.Tier == "" {
			t.Fatalf("floor %d has incomplete metadata: %+v", f.Floor, f)
		}
		if f.ThinkMs < prevThink || f.ThinkMs <= 0 {
			t.Fatalf("floor %d ThinkMs=%d should be non-decreasing from %d", f.Floor, f.ThinkMs, prevThink)
		}
		prevThink = f.ThinkMs
	}
}
