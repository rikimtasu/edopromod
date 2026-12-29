package data

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PuzzleEntry describes a vanilla EDOPro Lua puzzle script from puzzles/ or single/.
type PuzzleEntry struct {
	Name        string
	Category    string
	Path        string
	RelPath     string
	Description string
}

// ListPuzzles recursively discovers official and custom .lua duel puzzles under puzzles/ and single/.
func ListPuzzles(root string) []PuzzleEntry {
	var out []PuzzleEntry
	seen := make(map[string]bool)

	for _, baseName := range []string{"puzzles", "single"} {
		baseDir, err := filepath.Abs(filepath.Join(root, baseName))
		if err != nil {
			baseDir = filepath.Join(root, baseName)
		}
		_ = filepath.WalkDir(baseDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if d != nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(d.Name()), ".lua") {
				return nil
			}
			lowName := strings.ToLower(d.Name())
			if lowName == "puzzle creator.lua" || lowName == "constant.lua" || lowName == "utility.lua" {
				return nil
			}
			if seen[path] {
				return nil
			}
			seen[path] = true

			rel, _ := filepath.Rel(baseDir, path)
			cat := filepath.Dir(rel)
			cat = strings.TrimPrefix(cat, "Canon collection"+string(filepath.Separator))
			if cat == "." || cat == "Canon collection" {
				cat = "General"
			}
			cat = filepath.ToSlash(cat)
			name := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			desc := extractPuzzleMessage(path)

			out = append(out, PuzzleEntry{
				Name:        name,
				Category:    cat,
				Path:        path,
				RelPath:     filepath.ToSlash(rel),
				Description: desc,
			})
			return nil
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func extractPuzzleMessage(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	var buf [4096]byte
	n, _ := f.Read(buf[:])
	_ = f.Close()
	if n <= 0 {
		return ""
	}
	s := string(buf[:n])
	start := strings.Index(s, "--[[message")
	if start < 0 {
		start = strings.Index(s, "--[[")
	}
	if start < 0 {
		return ""
	}
	body := s[start:]
	nl := strings.IndexByte(body, '\n')
	if nl >= 0 {
		body = body[nl+1:]
	}
	end := strings.Index(body, "]]")
	if end < 0 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(body[:end], "\r\n", "\n"), "\n")
	var clean []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, "\n")
}
