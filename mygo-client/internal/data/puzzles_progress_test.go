package data

import "testing"

func TestSolvedPuzzlesProgress(t *testing.T) {
	root := t.TempDir()

	puzzles := []PuzzleEntry{
		{Name: "OTK 1", Path: `C:\puzzles\otk_01.lua`},
		{Name: "OTK 2", Path: `C:\puzzles\otk_02.lua`},
		{Name: "Chain 1", Path: `C:\puzzles\chain_01.lua`},
	}

	if solved := LoadSolvedPuzzles(root); CountSolvedPuzzles(puzzles, solved) != 0 {
		t.Fatalf("expected 0 solved initially")
	}

	newly, solved, err := MarkPuzzleSolved(root, puzzles[0].Path)
	if err != nil || !newly || !IsPuzzleSolved(solved, puzzles[0].Path) {
		t.Fatalf("MarkPuzzleSolved failed: newly=%v err=%v", newly, err)
	}

	// Marking again should be idempotent (newly == false)
	newly2, _, err := MarkPuzzleSolved(root, puzzles[0].Path)
	if err != nil || newly2 {
		t.Fatalf("expected idempotent re-mark, got newly=%v err=%v", newly2, err)
	}

	_, _, err = MarkPuzzleSolved(root, puzzles[2].Path)
	if err != nil {
		t.Fatalf("MarkPuzzleSolved 2nd failed: %v", err)
	}

	reloaded := LoadSolvedPuzzles(root)
	if got := CountSolvedPuzzles(puzzles, reloaded); got != 2 {
		t.Fatalf("expected 2 solved puzzles after reload, got %d", got)
	}
}
