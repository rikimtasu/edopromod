package data

import (
	"fmt"
	"slices"
)

// BuildPolicy travels with the preview. A later change to the editor controls
// must not relax the restrictions of a build already under test.
type BuildPolicy struct {
	Pure bool
	Mode ConstraintMode
	Keep *Deck // cards supplied by the player when completing an existing deck
}

// RepairBuild changes at most two duplicate slots. It keeps the engine, Side
// and Extra intact, and never changes the supplied deck or the player's cards.
func RepairBuild(d *Deck, db *CardDB, bl *Banlist, policy BuildPolicy, weakHands [][]uint32, blockedBy []uint32) (*Deck, []string) {
	if db == nil || !ValidateDeck(d, db, bl).Legal || HasRushCards(d, db) {
		return nil, nil
	}
	work := d.Clone()
	hands := openingDeals(len(work.Main))
	weak := map[uint32]int{}
	for _, hand := range weakHands {
		for _, id := range hand {
			weak[deckCopyID(db, id)]++
		}
	}
	// Prefer protection for a witnessed choke point. Crossout also needs an
	// actual copy of the opposing card still in the Main Deck.
	protection := map[uint32]int{}
	for _, trap := range blockedBy {
		if trap == 14558127 || trap == 94145021 {
			protection[24224830] = 30
		}
		if slices.Contains(d.Main, trap) {
			protection[65681983] = 25
		}
	}
	attr := constraintAttribute(work, db, policy.Mode)
	pool := slices.Clone(work.Main)
	if !policy.Pure {
		pool = append(pool, 24224830, 65681983, 10045474, 14558127, 97268402, 24299458)
	}
	slices.Sort(pool)
	pool = slices.Compact(pool)
	// Use the same scale on both sides of a swap. Do not put a card cut in
	// the first pass back into the list on the second pass.
	cutIDs := map[uint32]bool{}
	value := func(c *Card, e engineCard) int {
		score := e.score - 5*weak[c.CanonicalID()] + protection[c.ID]
		if InferDefaultCardRole(c, db) == RoleHandtrap || c.ID == 10045474 {
			score += 15
		}
		return score
	}
	var changes []string
	for range 2 {
		s := strategyFor(work.Main, db, hands)
		s.extra = strategyFor(work.Extra, db, nil)
		base := s.openings()
		cut, lowest := -1, 1000
		for i, id := range work.Main {
			c := db.Cards[id]
			copies := work.CountCopies(db, id)
			if copies <= 1 || policy.Keep != nil && copies <= policy.Keep.CountCopies(db, id) {
				continue
			}
			e := s.engine(c, i)
			if e.starter && e.missing == "" {
				continue
			}
			score := value(c, e)
			if score < lowest {
				lowest, cut = score, i
			}
		}
		if cut < 0 {
			break
		}
		old := work.Main[cut]
		var choices []buildCandidate
		for _, id := range pool {
			c := db.Cards[id]
			if c == nil || cutIDs[c.CanonicalID()] || c.IsExtra() || c.IsRush() || !cardMatchesConstraint(c, policy.Mode, attr) || c.CanonicalID() == deckCopyID(db, old) {
				continue
			}
			if work.CountCopies(db, id) >= constraintCopyCap(legalMaxCopiesCard(c, bl), policy.Mode) {
				continue
			}
			if id == 65681983 && protection[id] == 0 {
				continue
			}
			e := s.engine(c, -1)
			if e.missing != "" {
				continue
			}
			score := value(c, e)
			if score > lowest {
				choices = append(choices, buildCandidate{c: c, score: score})
			}
		}
		slices.SortStableFunc(choices, func(a, b buildCandidate) int { return b.score - a.score })
		best, gain := old, 0
		for _, choice := range choices[:min(8, len(choices))] {
			work.Main[cut] = choice.c.ID
			trial := strategyFor(work.Main, db, hands)
			trial.extra = s.extra
			r := trial.openings()
			work.Main[cut] = old
			if r.dead > base.dead || r.playable < base.playable {
				continue
			}
			// Reject a change that invalidates an existing summon route.
			if slices.ContainsFunc(work.Extra, func(id uint32) bool {
				_, why := trial.materialHits(db.Cards[id], work.Extra)
				if why == "" {
					return false
				}
				_, before := s.materialHits(db.Cards[id], work.Extra)
				return before == ""
			}) {
				continue
			}
			delta := (base.dead-r.dead)*openingTrials + r.playable - base.playable + choice.score - lowest
			if delta > gain {
				best, gain = choice.c.ID, delta
			}
		}
		if best == old {
			break
		}
		work.Main[cut] = best
		cutIDs[deckCopyID(db, old)] = true
		changes = append(changes, fmt.Sprintf("%s → %s", cardDisplayName(db.Cards[old]), cardDisplayName(db.Cards[best])))
	}
	if len(changes) == 0 || d.Fingerprint() == work.Fingerprint() || !ValidateDeck(work, db, bl).Legal {
		return nil, nil
	}
	work.SortDeck(db)
	return work, changes
}
