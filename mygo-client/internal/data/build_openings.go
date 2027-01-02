package data

import (
	"slices"
	"strings"
)

type openingChoice struct {
	card  *Card
	limit int
}

// Bound the work per pass in the editor. Alternate artwork and repeated
// copies count as one choice, so they cannot crowd out a different card.
const (
	maxOpeningCuts    = 3
	maxOpeningChoices = 8
)

// Keep the native builder's slot allocation. Generic staples and cards shared
// by several requested engines have no single pool to swap within.
func improveOpenings(d *Deck, db *CardDB, bl *Banlist, pools [][]buildCandidate, terms map[uint32][]int, hands []uint64) {
	choices := make([][]openingChoice, len(pools))
	for i, pool := range pools {
		choices[i] = make([]openingChoice, 0, len(pool))
		for _, item := range pool {
			choices[i] = append(choices[i], openingChoice{item.c, legalMaxCopiesCard(item.c, bl)})
		}
	}
	refineOpenings(d, db, hands, func(id uint32) []openingChoice {
		if len(terms[id]) != 1 {
			return nil
		}
		return choices[terms[id][0]]
	}, nil)
}

// A target may be a family, Level or monster type, and can rank far below
// the usual candidates. Match the entire pool before limiting the trials.
func (s *buildStrategy) replacements(d *Deck, pool []openingChoice, old *Card, needs []string) []*Card {
	var candidates []*Card
	seen := map[uint32]bool{old.CanonicalID(): true}
	for _, item := range pool {
		c := item.card
		if seen[c.CanonicalID()] || d.CountCopies(s.db, c.ID) >= item.limit {
			continue
		}
		seen[c.CanonicalID()] = true
		candidates = append(candidates, c)
		if len(needs) == 0 && len(candidates) == maxOpeningChoices {
			return candidates
		}
	}
	if len(needs) == 0 {
		return candidates
	}
	var targets, others []*Card
	// Each match mask spans at most 64 physical slots.
	for chunk := range slices.Chunk(candidates, 64) {
		options := buildStrategy{db: s.db, analysis: s.analysis, main: chunk}
		var matches uint64
		for _, spec := range needs {
			matches |= options.matching(spec)
		}
		for i, c := range chunk {
			if matches&(1<<i) != 0 {
				targets = append(targets, c)
			} else {
				others = append(others, c)
			}
		}
	}
	ordered := append(targets, others...)
	return ordered[:min(maxOpeningChoices, len(ordered))]
}

type openingCut struct {
	slot, score int
	dropsSource bool
}

// Prefer restoring an obligatory target to dropping the card that needs it.
// Only open up duplicate core slots when a required target is missing.
func (s *buildStrategy) openingCuts(d *Deck, required []buildTarget, weights map[uint32]int) ([]openingCut, []string) {
	var needs []string
	keep := map[uint32]bool{}
	for _, target := range required {
		if !target.extra {
			needs = appendUnique(needs, strings.ReplaceAll(target.spec, " or 1 ", " or "))
			keep[target.source.CanonicalID()] = true
		}
	}
	var cuts []openingCut
	seen := map[uint32]bool{}
	main := Deck{Main: d.Main}
	for slot, c := range s.main {
		id := c.CanonicalID()
		if seen[id] {
			continue
		}
		seen[id] = true
		e := s.engine(c, slot)
		if e.needed != "" {
			needs = appendUnique(needs, e.needed)
		}
		single := main.CountCopies(s.db, c.ID) == 1
		score := e.score
		if weights != nil {
			score = weights[c.ID]
			if e.missing != "" {
				score -= 1200
			} else if score >= 650 && (single || len(required) == 0) {
				continue
			}
		} else if single && e.missing == "" {
			continue
		}
		cuts = append(cuts, openingCut{slot, score, single && keep[id]})
	}
	slices.SortStableFunc(cuts, func(a, b openingCut) int { return a.score - b.score })
	return cuts, needs
}

// On an incomplete list, each change must resolve a required target without
// introducing a different missing requirement.
func improvesTargets(before, after []buildTarget) bool {
	if len(after) == 0 {
		return true
	}
	if len(after) >= len(before) {
		return false
	}
	for _, target := range after {
		if !slices.Contains(before, target) {
			return false
		}
	}
	return true
}

// Compare different cards to cut on the same deals. The lowest-ranked card
// may be the only search target or summon route, even when it isn't a starter.
func refineOpenings(d *Deck, db *CardDB, hands []uint64, poolFor func(uint32) []openingChoice, weights map[uint32]int) {
	if len(hands) == 0 {
		return
	}
	var analysis buildAnalysis
	var extra *buildStrategy
	passes := 10
	if weights != nil { // catalog lists already have a final Extra Deck
		extra = analysis.strategyFor(d.Extra, db, nil)
		passes = 3
	}
	for pass := range passes {
		s := analysis.strategyFor(d.Main, db, hands)
		s.extra = extra
		base := s.openings()
		required := s.missingTargets()
		if pass >= 4 && base.dead == 0 && len(required) == 0 {
			return
		}
		cuts, needs := s.openingCuts(d, required, weights)
		bestSlot, gain := -1, 0
		var bestID uint32
		tried := 0
		for _, cut := range cuts {
			old := s.main[cut.slot]
			choices := s.replacements(d, poolFor(old.ID), old, needs)
			if len(choices) == 0 {
				continue
			}
			for _, c := range choices {
				d.Main[cut.slot] = c.ID
				alt := analysis.strategyFor(d.Main, db, hands)
				d.Main[cut.slot] = old.ID
				alt.extra = extra
				missing := alt.missingTargets()
				if !improvesTargets(required, missing) {
					continue
				}
				next := alt.openings()
				if next.dead > base.dead || next.playable < base.playable {
					continue
				}
				delta := next.playable - base.playable + next.covered - base.covered + (next.extended-base.extended)/2
				delta += (base.dead - next.dead + len(required) - len(missing)) * len(hands)
				// A searcher with no legal target in the pool can still be
				// replaced. Prefer keeping it when another cut fixes the list.
				if cut.dropsSource {
					delta -= len(hands) / 2
				}
				if weights != nil {
					delta += (weights[c.ID] - weights[old.ID]) / 2
				} else {
					delta += next.synergy - base.synergy
				}
				if delta > gain && !s.losesRoute(*alt, d.Extra) {
					bestSlot, bestID, gain = cut.slot, c.ID, delta
				}
			}
			tried++
			if tried == maxOpeningCuts {
				break
			}
		}
		if bestSlot < 0 {
			return
		}
		d.Main[bestSlot] = bestID
	}
}
