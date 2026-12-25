package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
