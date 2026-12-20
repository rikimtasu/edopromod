package data

import "testing"

func TestKeybindStorePersistenceAndConflicts(t *testing.T) {
	root := t.TempDir()
	st := LoadKeybindStore(root)

	// Verify defaults
	if got := st.Get(ActionDeckSave); !got.Equals(KeyBinding{Ctrl: true, Key: "S"}) {
		t.Fatalf("expected default Ctrl+S for Save, got %+v", got)
	}
	if st.IsCustomized(ActionDeckSave) {
		t.Fatalf("expected Save not to be customized initially")
	}

	// Conflict detection: binding DeckOdds to Ctrl+S should conflict with DeckSave
	if conflict := st.FindConflict(ActionDeckOdds, KeyBinding{Ctrl: true, Key: "S"}); conflict != ActionDeckSave {
		t.Fatalf("expected conflict with %s, got %s", ActionDeckSave, conflict)
	}
	// Cross-group (Duel vs Deck) should NOT conflict
	if conflict := st.FindConflict(ActionDuelChainCycle, KeyBinding{Ctrl: true, Key: "S"}); conflict != "" {
		t.Fatalf("expected no cross-group conflict between duel and deck, got %s", conflict)
	}
	// Global shortcut conflicts with deck group
	if conflict := st.FindConflict(ActionDeckOdds, KeyBinding{Key: "F1"}); conflict != ActionGlobalShortcuts {
		t.Fatalf("expected global conflict with %s, got %s", ActionGlobalShortcuts, conflict)
	}

	// Customize and persist
	custom := KeyBinding{Ctrl: true, Shift: true, Key: "K"}
	st.Set(ActionDeckOdds, custom)
	if !st.IsCustomized(ActionDeckOdds) {
		t.Fatalf("expected ActionDeckOdds to be marked customized")
	}
	if custom.Format() != "Ctrl + Shift + K" {
		t.Fatalf("unexpected Format(): %q", custom.Format())
	}
	if err := st.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Reload from disk
	reloaded := LoadKeybindStore(root)
	if got := reloaded.Get(ActionDeckOdds); !got.Equals(custom) {
		t.Fatalf("expected reloaded keybind %+v, got %+v", custom, got)
	}

	// Reset single action and ResetAll
	reloaded.Reset(ActionDeckOdds)
	if reloaded.IsCustomized(ActionDeckOdds) {
		t.Fatalf("expected ActionDeckOdds to be reset to default")
	}
	reloaded.Set(ActionDuelChainCycle, KeyBinding{Key: "Q"})
	reloaded.ResetAll()
	if got := reloaded.Get(ActionDuelChainCycle); !got.Equals(KeyBinding{Key: "C"}) {
		t.Fatalf("expected default C after ResetAll, got %+v", got)
	}
}
