package data

import "testing"

func TestRoomPresetsPersistenceAndCodeBuilder(t *testing.T) {
	root := t.TempDir()

	// Verify built-in presets and room code formatting
	builtins := BuiltInRoomPresets()
	if len(builtins) < 5 {
		t.Fatalf("expected >=5 built-in presets, got %d", len(builtins))
	}
	if got := BuildRoomCode(RoomPreset{Mode: "Match (Bo3)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "180"}); got != "M#" {
		t.Fatalf("expected M#, got %q", got)
	}
	speed := RoomPreset{Mode: "Single (Bo1)", Rule: "MR5", LP: "4000", Hand: "4", Draw: "1", Time: "90", Password: "fast"}
	if got := BuildRoomCode(speed); got != "S,LP4000,ST4,TM90#fast" {
		t.Fatalf("expected S,LP4000,ST4,TM90#fast, got %q", got)
	}
	custom := RoomPreset{Name: "Friday Locals", Mode: "Match (Bo3)", Rule: "MR5", LP: "8000", Hand: "5", Draw: "1", Time: "240", NoCheck: true, Password: "loc"}
	if got := BuildRoomCode(custom); got != "M,TM240,NC#loc" {
		t.Fatalf("expected M,TM240,NC#loc, got %q", got)
	}

	// Save, reload, upsert, and delete
	all, err := SaveCustomRoomPreset(root, custom)
	if err != nil {
		t.Fatalf("SaveCustomRoomPreset failed: %v", err)
	}
	if len(all) != len(builtins)+1 {
		t.Fatalf("expected %d presets, got %d", len(builtins)+1, len(all))
	}

	loaded := LoadCustomRoomPresets(root)
	if len(loaded) != 1 || loaded[0].Name != "Friday Locals" || loaded[0].Time != "240" {
		t.Fatalf("unexpected reloaded custom presets: %+v", loaded)
	}

	// Delete custom preset
	afterDel, err := DeleteCustomRoomPreset(root, "friday locals")
	if err != nil {
		t.Fatalf("DeleteCustomRoomPreset failed: %v", err)
	}
	if len(afterDel) != len(builtins) {
		t.Fatalf("expected %d presets after delete, got %d", len(builtins), len(afterDel))
	}
}
