package data

import "testing"

func TestDeckSnapshotsAutoDedupAndRestore(t *testing.T) {
	root := t.TempDir()

	d := &Deck{
		Name:  "Blue-Eyes",
		Main:  []uint32{89631139, 89631139, 89631139},
		Extra: []uint32{23995346},
	}

	// First auto-snapshot should succeed
	snap1, created, err := CreateDeckSnapshot(root, d, "", false)
	if err != nil || !created || snap1 == nil {
		t.Fatalf("expected first snapshot to be created, created=%v err=%v", created, err)
	}

	// Second auto-snapshot with identical deck should be skipped
	_, createdDup, err := CreateDeckSnapshot(root, d, "", false)
	if err != nil || createdDup {
		t.Fatalf("expected identical auto-snapshot to be skipped, created=%v err=%v", createdDup, err)
	}

	// Manual labeled snapshot with force=true should succeed even if identical
	snap2, createdManual, err := CreateDeckSnapshot(root, d, "Pre-Regional", true)
	if err != nil || !createdManual || snap2 == nil || snap2.Label != "Pre-Regional" {
		t.Fatalf("expected forced manual snapshot with label, got snap=%+v created=%v err=%v", snap2, createdManual, err)
	}

	// Mutate deck and create another auto-snapshot
	d.Main = append(d.Main, 14558127)
	_, createdChanged, err := CreateDeckSnapshot(root, d, "", false)
	if err != nil || !createdChanged {
		t.Fatalf("expected changed deck auto-snapshot to be created, created=%v err=%v", createdChanged, err)
	}

	list := ListDeckSnapshots(root, "Blue-Eyes")
	if len(list) != 3 {
		t.Fatalf("expected 3 snapshots, got %d", len(list))
	}

	// Verify snapshot can be loaded cleanly and deleted
	restored, err := LoadDeck(snap1.Path)
	if err != nil || len(restored.Main) != 3 {
		t.Fatalf("expected restored snapshot with 3 Main cards, got %+v err=%v", restored, err)
	}
	if err := DeleteDeckSnapshot(snap1.Path); err != nil {
		t.Fatalf("DeleteDeckSnapshot failed: %v", err)
	}
	if got := len(ListDeckSnapshots(root, "Blue-Eyes")); got != 2 {
		t.Fatalf("expected 2 snapshots after delete, got %d", got)
	}
}
