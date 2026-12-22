package data

import "testing"

func TestFieldSpellBackdropSettingDefaultsOffAndPersists(t *testing.T) {
	root := t.TempDir()
	cfg := LoadSystemConfig(root)
	if cfg.FieldSpellBackdrop {
		t.Fatal("FieldSpellBackdrop should default off")
	}
	cfg.FieldSpellBackdrop = true
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded := LoadSystemConfig(root)
	if !loaded.FieldSpellBackdrop {
		t.Fatal("FieldSpellBackdrop was not restored after saving")
	}
}
