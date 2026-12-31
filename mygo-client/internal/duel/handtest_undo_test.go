package duel

import (
	"path/filepath"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestHandTestUndoLastAction(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if !HasYGOProCore(root) {
		t.Skip("YGOPro core and scripts required")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatalf("LoadCardDB: %v", err)
	}
	// Simple 40-card normal monster deck (Blue-Eyes + Dark Magician)
	main := make([]uint32, 0, 40)
	for i := 0; i < 20; i++ {
		main = append(main, 89631139) // Blue-Eyes White Dragon
		main = append(main, 46986414) // Dark Magician
	}
	deck := &data.Deck{Name: "UndoTest", Main: main}
	sess, err := StartHandTestWithPracticeOptions(root, db, HandTestOptions{
		PlayerName: "Tester",
		Deck:       deck,
		StartLP:    8000,
		StartHand:  5,
		Rule:       "MR5",
		NoShuffle:  true,
	}, nil)
	if err != nil {
		t.Fatalf("StartHandTestWithPracticeOptions: %v", err)
	}
	defer sess.Close()

	if sess.CanUndoHandTest() {
		t.Fatalf("expected CanUndoHandTest == false before any user action")
	}
	initialTurn := sess.State.Turn
	initialPhase := sess.State.Phase
	initialHandLen := len(sess.State.Hand[0])

	// Advance to End Phase (action 7 in IdleCmd)
	sess.SendInt(7)

	if !sess.CanUndoHandTest() || sess.HandTestUndoCount() != 1 {
		t.Fatalf("expected 1 undoable user step, got can=%v count=%d", sess.CanUndoHandTest(), sess.HandTestUndoCount())
	}
	if sess.State.Turn == initialTurn && sess.State.Phase == initialPhase {
		t.Fatalf("expected state to advance after ending turn")
	}

	undid, err := sess.UndoLastAction()
	if err != nil || !undid {
		t.Fatalf("UndoLastAction failed: undid=%v err=%v", undid, err)
	}
	if sess.CanUndoHandTest() || sess.HandTestUndoCount() != 0 {
		t.Fatalf("expected 0 undoable steps after undo, got can=%v count=%d", sess.CanUndoHandTest(), sess.HandTestUndoCount())
	}
	if sess.State.Turn != initialTurn || sess.State.Phase != initialPhase || len(sess.State.Hand[0]) != initialHandLen {
		t.Fatalf("state not restored: got T%d ph=%d hand=%d, want T%d ph=%d hand=%d",
			sess.State.Turn, sess.State.Phase, len(sess.State.Hand[0]),
			initialTurn, initialPhase, initialHandLen)
	}
}
