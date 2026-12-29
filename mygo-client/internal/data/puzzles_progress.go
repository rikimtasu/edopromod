package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SolvedPuzzlesPath returns the JSON storage path under <root>/config/solved_puzzles.json.
func SolvedPuzzlesPath(root string) string {
	return filepath.Join(root, "config", "solved_puzzles.json")
}

// normalizePuzzleKey uses the puzzle filename (lowercase) so progress stays portable even if the folder moves.
func normalizePuzzleKey(pathOrName string) string {
	base := strings.TrimSpace(filepath.Base(pathOrName))
	return strings.ToLower(base)
}

// LoadSolvedPuzzles returns a lookup set of solved puzzle keys.
func LoadSolvedPuzzles(root string) map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(SolvedPuzzlesPath(root))
	if err != nil || len(raw) == 0 {
		return out
	}
	var keys []string
	if err := json.Unmarshal(raw, &keys); err != nil {
		return out
	}
	for _, k := range keys {
		if nk := normalizePuzzleKey(k); nk != "" {
			out[nk] = true
		}
	}
	return out
}

// IsPuzzleSolved reports whether the given puzzle path or filename has been solved.
func IsPuzzleSolved(solved map[string]bool, pathOrName string) bool {
	if len(solved) == 0 {
		return false
	}
	return solved[normalizePuzzleKey(pathOrName)]
}

// MarkPuzzleSolved records a puzzle as solved, persists to disk, and returns (newlySolved, updatedSet, err).
func MarkPuzzleSolved(root, pathOrName string) (bool, map[string]bool, error) {
	key := normalizePuzzleKey(pathOrName)
	solved := LoadSolvedPuzzles(root)
	if key == "" {
		return false, solved, nil
	}
	if solved[key] {
		return false, solved, nil
	}
	solved[key] = true
	return true, solved, saveSolvedPuzzles(root, solved)
}

// CountSolvedPuzzles counts how many puzzles in the provided slice have been solved.
func CountSolvedPuzzles(puzzles []PuzzleEntry, solved map[string]bool) int {
	if len(puzzles) == 0 || len(solved) == 0 {
		return 0
	}
	cnt := 0
	for _, p := range puzzles {
		if IsPuzzleSolved(solved, p.Path) {
			cnt++
		}
	}
	return cnt
}

func saveSolvedPuzzles(root string, solved map[string]bool) error {
	path := SolvedPuzzlesPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	keys := make([]string, 0, len(solved))
	for k, ok := range solved {
		if ok && k != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	raw, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, raw, 0o644)
}
