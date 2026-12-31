package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetiredDuelLayoutFallsBackToArena(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	cfg.DuelLayout = "nexus"
	cfg.Field3D = false
	cfg.FanHands = true
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSystemConfig(root)
	if loaded.DuelLayout != LayoutArena || loaded.Field3D || !loaded.FanHands {
		t.Fatalf("got layout=%q 3D=%v fan=%v, want Arena with 2D and fanned hands", loaded.DuelLayout, loaded.Field3D, loaded.FanHands)
	}
}

func TestInvalidFieldAppearanceUsesDefaults(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	cfg.PlaymatTint, cfg.FieldDimming, cfg.ZoneOutline = "unknown", 100, "invalid"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSystemConfig(root)
	if loaded.PlaymatTint != MatTintOff || loaded.FieldDimming != 0 || loaded.ZoneOutline != OutlineDefault {
		t.Fatalf("unexpected appearance: tint=%q dim=%d outlines=%q", loaded.PlaymatTint, loaded.FieldDimming, loaded.ZoneOutline)
	}
}

func TestHandPreferencePreservesLegacySkin(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config", "system.conf")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	const legacy = "skin = Custom legacy skin"
	if err := os.WriteFile(path, []byte(legacy+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := LoadSystemConfig(root)
	if cfg.FanHands {
		t.Fatal("existing configs must default to straight hands")
	}
	cfg.FanHands, cfg.DuelPace = true, "turbo"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := LoadSystemConfig(root)
	if !loaded.FanHands || loaded.DuelPace != "turbo" {
		t.Fatal("duel preferences did not round trip")
	}
	contents, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(contents), legacy) {
		t.Fatalf("legacy setting was lost: %v", err)
	}
}

func TestSystemConfigPersistsPlayerAvatarPath(t *testing.T) {
	root := t.TempDir()
	want := filepath.Join(root, "custom art", "player.png")

	cfg := LoadSystemConfig(root)
	cfg.PlayerAvatar = want
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded := LoadSystemConfig(root)
	if loaded.PlayerAvatar != want {
		t.Fatalf("player avatar path = %q, want %q", loaded.PlayerAvatar, want)
	}
}

func TestStreamingModePersistenceAndAlias(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	if cfg.StreamingMode {
		t.Fatalf("expected StreamingMode default false")
	}
	cfg.StreamingMode = true
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded := LoadSystemConfig(root)
	if !loaded.StreamingMode {
		t.Fatalf("expected StreamingMode persisted true")
	}
	if got := DisplayPlayerName("RealHandle", false, true); got != StreamingLocalAlias {
		t.Fatalf("local streaming alias = %q, want %q", got, StreamingLocalAlias)
	}
	if got := DisplayPlayerName("OppHandle", true, true); got != StreamingOpponentAlias {
		t.Fatalf("opponent streaming alias = %q, want %q", got, StreamingOpponentAlias)
	}
	if got := DisplayPlayerName("RealHandle", false, false); got != "RealHandle" {
		t.Fatalf("non-streaming name = %q, want RealHandle", got)
	}
}

func TestSystemConfigCardArtStylePersistenceAndLegacyMigration(t *testing.T) {
	// 1. Legacy prefer_ocg_art=0 migrates cleanly to ArtStyleTCG when card_art_style is absent.
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config", "system.conf")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("prefer_ocg_art = 0\nlocale = English\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	migrated := LoadSystemConfig(root)
	if migrated.CardArtStyle != ArtStyleTCG {
		t.Fatalf("legacy prefer_ocg_art=0 migrated to %q, want %q", migrated.CardArtStyle, ArtStyleTCG)
	}

	// 2. Saving a unified CardArtStyle (OCG/TCG) round-trips accurately.
	migrated.CardArtStyle = ArtStyleOCG
	if migrated.CardArtQuality != ArtQualitySD {
		t.Fatalf("default CardArtQuality = %q, want %q", migrated.CardArtQuality, ArtQualitySD)
	}
	migrated.CardArtQuality = ArtQualityHD
	if err := migrated.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded := LoadSystemConfig(root)
	if reloaded.CardArtStyle != ArtStyleOCG {
		t.Fatalf("reloaded CardArtStyle = %q, want %q", reloaded.CardArtStyle, ArtStyleOCG)
	}
	if reloaded.CardArtQuality != ArtQualityHD {
		t.Fatalf("reloaded CardArtQuality = %q, want %q", reloaded.CardArtQuality, ArtQualityHD)
	}
}

func TestSystemConfigNoAnimationsPersistence(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	if cfg.NoAnimations {
		t.Fatal("expected NoAnimations default false")
	}
	cfg.NoAnimations = true
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded := LoadSystemConfig(root)
	if !reloaded.NoAnimations {
		t.Fatal("expected NoAnimations persisted true")
	}
	reloaded.NoAnimations = false
	if err := reloaded.Save(); err != nil {
		t.Fatalf("Save false: %v", err)
	}
	if LoadSystemConfig(root).NoAnimations {
		t.Fatal("expected NoAnimations persisted false")
	}
}

func TestSystemConfigReplaySaveFormatPersistence(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	if cfg.ReplaySaveFormat != "yrpX" {
		t.Fatalf("default ReplaySaveFormat = %q, want yrpX", cfg.ReplaySaveFormat)
	}
	if got := NormalizeReplaySaveFormat(".YRP3D"); got != "yrp3d" {
		t.Fatalf("NormalizeReplaySaveFormat(.YRP3D) = %q, want yrp3d", got)
	}
	if got := NormalizeReplaySaveFormat("unknown"); got != "yrpX" {
		t.Fatalf("NormalizeReplaySaveFormat(unknown) = %q, want yrpX", got)
	}
	cfg.ReplaySaveFormat = "yrp3d"
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded := LoadSystemConfig(root)
	if reloaded.ReplaySaveFormat != "yrp3d" {
		t.Fatalf("reloaded ReplaySaveFormat = %q, want yrp3d", reloaded.ReplaySaveFormat)
	}
}
