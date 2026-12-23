package data

import "strings"

// PSCTKeywordTag identifies a high-signal tactical keyword inside a PSCT clause.
type PSCTKeywordTag struct {
	Kind  string // "negate", "banish", "destroy", "target", "lock", "immune", "search"
	Label string
}

// ExtractClauseKeywords scans a single PSCT clause (Condition, Cost, Effect, or Restriction)
// and returns up to 3 concise tactical keyword badges for quick mid-duel scanning.
func ExtractClauseKeywords(clause string) []PSCTKeywordTag {
	if strings.TrimSpace(clause) == "" {
		return nil
	}
	low := strings.ToLower(clause)
	var out []PSCTKeywordTag
	seen := map[string]bool{}
	add := func(kind, label string) {
		if seen[kind] || len(out) >= 3 {
			return
		}
		seen[kind] = true
		out = append(out, PSCTKeywordTag{Kind: kind, Label: label})
	}

	if strings.Contains(low, "negate") || strings.Contains(clause, "無効") {
		add("negate", "NEGATE")
	}
	if strings.Contains(low, "banish") || strings.Contains(clause, "除外") {
		add("banish", "BANISH")
	}
	if strings.Contains(low, "destroy") || strings.Contains(clause, "破壊") {
		add("destroy", "DESTROY")
	}
	if strings.Contains(low, "target ") || strings.Contains(low, "targets ") || strings.Contains(clause, "対象") {
		add("target", "TARGET")
	}
	if strings.Contains(low, "cannot special summon") || strings.Contains(low, "cannot conduct your battle phase") || strings.Contains(clause, "特殊召喚できない") {
		add("lock", "LOCK")
	}
	if strings.Contains(low, "unaffected by") || strings.Contains(low, "cannot be targeted") || strings.Contains(low, "cannot be destroyed") || strings.Contains(low, "cannot be negated") || strings.Contains(clause, "効果を受けない") {
		add("immune", "IMMUNE")
	}
	if (strings.Contains(low, "add ") && strings.Contains(low, "deck to your hand")) || strings.Contains(clause, "デッキから手札に加える") {
		add("search", "SEARCH")
	}
	return out
}
