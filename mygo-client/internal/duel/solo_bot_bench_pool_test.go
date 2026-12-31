package duel

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SoloBenchOpponentSpec identifies one opponent deck in a live benchmark.
// Label is used in trace directories and JSON summaries; Path is loaded as a
// normal YDK deck at benchmark startup.
type SoloBenchOpponentSpec struct {
	Label string
	Path  string
}

// ParseSoloBenchOpponentSpecs parses EDOPROMOD_BENCH_OPPONENT_DECKS.
// Entries use the platform path-list separator. A label can be supplied as
// label=path; otherwise the YDK filename without its extension is used.
func ParseSoloBenchOpponentSpecs(raw string) ([]SoloBenchOpponentSpec, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	parts := filepath.SplitList(raw)
	seen := make(map[string]struct{}, len(parts))
	result := make([]SoloBenchOpponentSpec, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty opponent deck entry")
		}
		label, path, hasLabel := strings.Cut(part, "=")
		if !hasLabel {
			path = part
			label = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		label = strings.TrimSpace(label)
		path = strings.TrimSpace(path)
		if label == "" || path == "" {
			return nil, fmt.Errorf("invalid opponent deck entry %q: label and path are required", part)
		}
		key := strings.ToLower(strings.ReplaceAll(label, " ", "_"))
		if !filepath.IsLocal(label) || strings.ContainsAny(label, `\/:*?"<>|`) || label == "." {
			return nil, fmt.Errorf("invalid opponent deck label %q", label)
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate opponent deck label %q", label)
		}
		seen[key] = struct{}{}
		result = append(result, SoloBenchOpponentSpec{Label: label, Path: path})
	}
	return result, nil
}
