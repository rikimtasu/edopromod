package data

import (
	"slices"
	"strings"
)

// ComboBuild keeps the original slot order until paired testing is complete.
// Slots are the changed Main Deck positions, Payoff an optional new Extra card.
type ComboBuild struct {
	Deck   *Deck
	Slots  []int
	Payoff uint32
}

// JointDraw gives the chance of naturally opening all the package's Main
// Deck names in five cards. Searches and the Extra payoff aren't draws.
func (b ComboBuild) JointDraw(d *Deck, db *CardDB) float64 {
	main := Deck{Main: d.Main}
	var conditions []ComboCondition
	for _, i := range b.Slots {
		copies := main.CountCopies(db, b.Deck.Main[i])
		conditions = append(conditions, ComboCondition{Copies: copies, Min: 1, Max: -1})
	}
	return MultivariateHypergeomCombo(len(main.Main), 5, conditions)
}

// Only surplus Main Deck prints may be cut. Keep one copy of every engine
// piece, the player's exact prints, live starters and interaction.
func comboCuts(s *buildStrategy, keep *Deck) []int {
	counts, protected := map[uint32]int{}, map[uint32]int{}
	for _, c := range s.main {
		counts[c.CanonicalID()]++
	}
	if keep != nil {
		for _, id := range keep.Main {
			protected[id]++
		}
	}
	var cuts []int
	scores := make([]int, len(s.main))
	for i, c := range s.main {
		if protected[c.ID] > 0 {
			protected[c.ID]--
			continue
		}
		id := c.CanonicalID()
		e := s.engine(c, i)
		if counts[id] < 2 || e.missing == "" && (e.starter || openingInteraction(c, s.db)) {
			continue
		}
		counts[id]--
		scores[i] = e.score
		cuts = append(cuts, i)
	}
	slices.SortStableFunc(cuts, func(a, b int) int { return scores[a] - scores[b] })
	return cuts[:min(len(cuts), 3)]
}

// Use an open Extra Deck slot or a surplus copy. Never evict a singleton
// payoff to fit another engine, or count a Side Deck copy as a spare.
func comboExtraSlot(d *Deck, db *CardDB, keep *Deck) int {
	if len(d.Extra) < 15 {
		return len(d.Extra)
	}
	protected := map[uint32]int{}
	if keep != nil {
		for _, id := range keep.Extra {
			protected[id]++
		}
	}
	for i, id := range d.Extra {
		if protected[id] > 0 {
			protected[id]--
			continue
		}
		for j, other := range d.Extra {
			if i != j && deckCopyID(db, other) == deckCopyID(db, id) {
				return i
			}
		}
	}
	return -1
}

func linkedPieces(a, b *Card) bool {
	return shareSetcode(a.SetcodeList(), b.SetcodeList()) ||
		strings.Contains(cardLowerText(a), `"`+strings.ToLower(b.DisplayName("en"))+`"`) ||
		strings.Contains(cardLowerText(b), `"`+strings.ToLower(a.DisplayName("en"))+`"`)
}

// Look for a named partner and a matching boss the pair can actually make
// with their own materials. Limit the database search to shared archetypes.
func namedPartners(s *buildStrategy, pool []*Card, consider func([]*Card, bool)) {
	var bosses []*Card
	for _, c := range s.db.Sorted {
		if c != nil && c.IsExtra() && !c.IsRush() && c.Setcode != 0 && c.CanonicalID() == c.ID {
			bosses = append(bosses, c)
		}
	}
	for _, a := range pool {
		if a.Setcode == 0 {
			continue
		}
		for _, m := range reQuotedEN.FindAllStringSubmatch(s.analysis.text(a), -1) {
			b := s.db.FindByName(m[1])
			if b == nil || b.CanonicalID() == a.CanonicalID() || b.IsExtra() || !shareSetcode(a.SetcodeList(), b.SetcodeList()) {
				continue
			}
			consider([]*Card{a, b}, false)
			if !a.IsMonster() || !b.IsMonster() {
				continue
			}
			pair := s.analysis.strategyFor([]uint32{a.ID, b.ID}, s.db, []uint64{3})
			for _, boss := range bosses {
				if shareSetcode(a.SetcodeList(), boss.SetcodeList()) && strings.Contains(s.analysis.text(boss), "(quick effect)") {
					if hits, _ := pair.materialHits(boss, nil); hits > 0 {
						consider([]*Card{a, b, boss}, false)
					}
				}
			}
		}
	}
}

type comboPool struct {
	deck        *Deck
	db          *CardDB
	bl          *Banlist
	policy      BuildPolicy
	attr        uint32
	main, extra map[uint32]bool
	cuts        []int
	extraSlot   int
}

// Install every member before testing any dependencies. A new card must be
// linked to a Main Deck member of the line already present in this deck.
func (p comboPool) install(cards []*Card) ComboBuild {
	var additions []uint32
	var payoff uint32
	added := map[uint32]bool{}
	for _, c := range cards {
		if c == nil || c.IsRush() || !cardMatchesConstraint(c, p.policy.Mode, p.attr) {
			return ComboBuild{}
		}
		id := c.CanonicalID()
		if added[id] || p.deck.CountCopies(p.db, c.ID) >= constraintCopyCap(legalMaxCopiesCard(c, p.bl), p.policy.Mode) {
			return ComboBuild{}
		}
		added[id] = true
		if !p.main[id] && !p.extra[id] {
			if p.policy.Pure || !slices.ContainsFunc(cards, func(anchor *Card) bool {
				return anchor != nil && p.main[anchor.CanonicalID()] && linkedPieces(anchor, c)
			}) {
				return ComboBuild{}
			}
		}
		if c.IsExtra() {
			if p.extra[id] || p.extraSlot < 0 || payoff != 0 {
				return ComboBuild{}
			}
			payoff = c.ID
			continue
		}
		role := InferDefaultCardRole(c, p.db)
		if role == RoleHandtrap || role == RoleGarnet {
			return ComboBuild{}
		}
		additions = append(additions, c.ID)
	}
	if len(additions) == 0 || len(additions) > len(p.cuts) {
		return ComboBuild{}
	}
	slots := p.cuts[:len(additions)]
	trial := p.deck.Clone()
	for i, slot := range slots {
		if added[deckCopyID(p.db, trial.Main[slot])] {
			return ComboBuild{}
		}
		trial.Main[slot] = additions[i]
	}
	if payoff != 0 {
		if p.extraSlot == len(trial.Extra) {
			trial.Extra = append(trial.Extra, payoff)
		} else {
			trial.Extra[p.extraSlot] = payoff
		}
	}
	return ComboBuild{Deck: trial, Slots: slots, Payoff: payoff}
}

// ComboBuildChoices evaluates complete changes, including dependencies that
// would fail if installed one card at a time. Recorded lines are suggestions;
// the same legality, route and opening checks apply to every source.
func ComboBuildChoices(d *Deck, db *CardDB, bl *Banlist, policy BuildPolicy, lines [][]uint32) []ComboBuild {
	if db == nil || len(db.Cards) == 0 || !ValidateDeck(d, db, bl).Legal || HasRushCards(d, db) || policy.Mode == ConstraintHighlander {
		return nil
	}
	var analysis buildAnalysis
	hands := openingDeals(len(d.Main))
	base := analysis.strategyFor(d.Main, db, hands)
	base.extra = analysis.strategyFor(d.Extra, db, nil)
	cuts := comboCuts(base, policy.Keep)
	if len(cuts) == 0 {
		return nil
	}
	extraSlot := comboExtraSlot(d, db, policy.Keep)
	before := base.openings()
	attr := constraintAttribute(d, db, policy.Mode)
	main, extra := map[uint32]bool{}, map[uint32]bool{}
	for _, id := range d.Extra {
		extra[deckCopyID(db, id)] = true
	}
	var pool []*Card
	for _, c := range base.main {
		if !main[c.CanonicalID()] {
			pool = append(pool, c)
		}
		main[c.CanonicalID()] = true
	}
	type rankedBuild struct {
		ComboBuild
		score int
	}
	var singles, packages []rankedBuild
	available := comboPool{deck: d, db: db, bl: bl, policy: policy, attr: attr, main: main, extra: extra, cuts: cuts, extraSlot: extraSlot}
	seen := map[string]bool{}
	consider := func(cards []*Card, recorded bool) {
		build := available.install(cards)
		trial := build.Deck
		if trial == nil {
			return
		}
		key := trial.Fingerprint()
		if seen[key] || !ValidateDeck(trial, db, bl).Legal || CheckBuildTargets(trial, db) != nil {
			return
		}
		seen[key] = true
		next := analysis.strategyFor(trial.Main, db, hands)
		next.extra = analysis.strategyFor(trial.Extra, db, nil)
		after := next.openings()
		if after.dead > before.dead || after.playable < before.playable || base.losesRouteTo(*next, d.Extra, trial.Extra) {
			return
		}
		score := after.playable + after.covered - after.dead*openingTrials
		for _, slot := range build.Slots {
			e := next.engine(next.main[slot], slot)
			if e.missing != "" {
				return
			}
			score += e.score
		}
		option := rankedBuild{build, score}
		if len(cards) == 1 {
			singles = append(singles, option)
		} else {
			// Rank whole packages by access to a live follow-up across the
			// full deck, including hands without the newly added copies.
			option.score += after.extended + int(openingTrials*(build.JointDraw(trial, db)-build.JointDraw(d, db)))
			if recorded || build.Payoff != 0 {
				option.score += openingTrials / 10
			}
			packages = append(packages, option)
		}
	}
	for _, c := range pool {
		consider([]*Card{c}, false)
	}
	for _, line := range lines {
		if len(line) < 2 || len(line) > len(cuts)+1 {
			continue
		}
		var cards []*Card
		for _, id := range line {
			cards = append(cards, db.Cards[id])
		}
		consider(cards, true)
	}
	if !policy.Pure && len(cuts) >= 2 {
		namedPartners(base, pool, consider)
	}
	// The local pool also works without a combo book. Pair related pieces
	// and test named summon effects together with their missing payoff.
	for i, a := range pool {
		for _, m := range namedSummon.FindAllStringSubmatch(analysis.text(a), -1) {
			if c := db.FindByName(m[1]); c != nil && c.IsExtra() {
				consider([]*Card{a, c}, false)
			}
		}
		for _, b := range pool[i+1:] {
			if linkedPieces(a, b) {
				consider([]*Card{a, b}, false)
			}
		}
	}
	rank := func(a, b rankedBuild) int { return b.score - a.score }
	slices.SortStableFunc(singles, rank)
	slices.SortStableFunc(packages, rank)
	// Reserve room for both types of change within the solver budget.
	var out []ComboBuild
	for _, group := range [][]rankedBuild{singles[:min(1, len(singles))], packages, singles[min(1, len(singles)):]} {
		for _, option := range group {
			out = append(out, option.ComboBuild)
			if len(out) == 3 {
				return out
			}
		}
	}
	return out
}
