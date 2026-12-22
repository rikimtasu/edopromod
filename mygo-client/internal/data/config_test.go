package data

import (
	"path/filepath"
	"testing"
)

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
