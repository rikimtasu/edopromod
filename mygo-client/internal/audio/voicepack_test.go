package audio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVoicePackDiscoveryAndSelection(t *testing.T) {
	root := t.TempDir()
	vpDir := filepath.Join(root, "sound", "voices", "Kaiba")
	_ = os.MkdirAll(vpDir, 0o755)
	_ = os.WriteFile(filepath.Join(vpDir, "summon_01.wav"), []byte("RIFF"), 0o644)
	_ = os.WriteFile(filepath.Join(vpDir, "89631139.ogg"), []byte("OggS"), 0o644)

	packs := DiscoverVoicePacks(root)
	if len(packs) != 1 {
		t.Fatalf("expected 1 voicepack, got %d", len(packs))
	}
	if packs[0].Name != "Kaiba" || len(packs[0].Events[VoiceSummon]) != 1 || len(packs[0].CardLines[89631139]) != 1 {
		t.Fatalf("unexpected voicepack contents: %+v", packs[0])
	}

	eng := NewHeadlessEngine(root, Config{EnableSound: true, SoundVolume: 0.8})
	if err := eng.SetVoicePack("kaiba"); err != nil {
		t.Fatalf("SetVoicePack: %v", err)
	}
	if eng.ActiveVoicePack() != "kaiba" {
		t.Fatalf("ActiveVoicePack = %q, want kaiba", eng.ActiveVoicePack())
	}
}
