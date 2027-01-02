package data

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Restrict hard failures to an obligatory Deck operation at the start of
// an effect or after its cost. Conditional follow-ups stay advisory.
var requiredDeckAction = regexp.MustCompile(`^(?:[^.;:\n]+;\s*)?(?:add|send|banish|special summon|set|place|reveal) (?:1 |a |an )?("[^"\n]+"(?: or (?:1 )?"[^"\n]+")*(?: (?:monster|card|spell/trap|spell|trap))?|level \d+(?: or (?:lower|higher))? (?:[a-z-]+ ){0,2}monster|(?:fusion|xyz|synchro|link) monster)(?: directly)? from your (main |extra |hand or )?deck\b`)

// CheckBuildTargets is for generated lists only. A missing engine piece
// does not make a manually constructed deck illegal under the game rules.
func CheckBuildTargets(d *Deck, db *CardDB) error {
	if d == nil || db == nil || len(d.Main) > 60 || len(d.Extra) > 15 {
		return nil
	}
	main := strategyFor(d.Main, db, nil)
	main.extra = main.analysis.strategyFor(d.Extra, db, nil)
	if missing := main.missingTargets(); len(missing) > 0 {
		m := missing[0]
		zone := "Main Deck"
		if m.extra {
			zone = "Extra Deck"
		}
		return fmt.Errorf("%s needs %s in the %s", cardDisplayName(m.source), m.spec, zone)
	}
	return nil
}

type buildTarget struct {
	source *Card
	spec   string
	extra  bool
}

func (a *buildAnalysis) requiredTarget(c *Card) buildTarget {
	if target, ok := a.required[c]; ok {
		return target
	}
	if a.required == nil {
		a.required = make(map[*Card]buildTarget)
	}
	var target buildTarget
	text := strings.TrimSpace(a.text(c))
	if m := requiredDeckAction.FindStringSubmatch(text); m != nil && !strings.HasPrefix(text, "you can ") {
		tail := text[len(m[0]):]
		if !strings.HasPrefix(tail, " or ") && !strings.HasPrefix(tail, ", or ") {
			target = buildTarget{source: c, spec: m[1], extra: m[2] == "extra "}
		}
	}
	a.required[c] = target
	return target
}

// The native builder selects its Extra Deck after tuning the Main Deck.
// A nil extra means it has not been chosen yet; an empty one is final.
func (s *buildStrategy) missingTargets() []buildTarget {
	var missing []buildTarget
	for _, source := range []*buildStrategy{s, s.extra} {
		if source == nil {
			continue
		}
		for slot, c := range source.main {
			if c == nil {
				continue
			}
			target := s.analysis.requiredTarget(c)
			if target.source == nil || target.extra && s.extra == nil {
				continue
			}
			pool := s
			if target.extra {
				pool = s.extra
			}
			mask := pool.matching(strings.ReplaceAll(target.spec, " or 1 ", " or "))
			if pool == source {
				mask &^= 1 << slot
			}
			if mask == 0 {
				missing = append(missing, target)
			}
		}
	}
	return missing
}

func cardsShareSetcode(a, b *Card) bool {
	if a == nil || b == nil {
		return false
	}
	aList := a.SetcodeList()
	bList := b.SetcodeList()
	for _, sa := range aList {
		for _, sb := range bList {
			if sa == sb || sa&0x0fff == sb&0x0fff {
				return true
			}
		}
	}
	return false
}

// resolveMissingBuildTargets repairs missing obligatory Deck targets in native
// builds. Competitive builds pull the most synergistic legal target from the
// card database when the archetype pool has none; pure builds (or lists with no
// legal target under the active banlist) drop the unresolvable card and
// backfill from eligible remaining options.
func resolveMissingBuildTargets(d *Deck, db *CardDB, bl *Banlist, mainPools [][]buildCandidate, cardTerms map[uint32][]int, targetMain int, pure bool, metaCounts map[uint32]int, includeExtra bool) []string {
	if d == nil || db == nil || isRushBanlist(bl) || HasRushCards(d, db) || len(d.Main) > 60 || len(d.Extra) > 15 {
		return nil
	}
	var analysis buildAnalysis
	var notes []string
	removedIDs := map[uint32]bool{}

	for range 24 {
		s := analysis.strategyFor(d.Main, db, nil)
		if includeExtra {
			s.extra = analysis.strategyFor(d.Extra, db, nil)
		}
		missing := s.missingTargets()
		if len(missing) == 0 {
			break
		}
		m := missing[0]
		spec := strings.ReplaceAll(m.spec, " or 1 ", " or ")
		resolved := false

		if !pure {
			resolved, notes = tryAddMissingTarget(&analysis, s, d, db, bl, cardTerms, targetMain, metaCounts, includeExtra, missing, m, spec, removedIDs, notes)
		}
		if resolved {
			continue
		}

		// Could not add a legal target (pure mode or banned/unavailable target):
		// drop the unresolvable source card and backfill from legal cards.
		srcCanon := m.source.CanonicalID()
		removedIDs[srcCanon] = true
		removedMain := false
		filteredMain := d.Main[:0]
		for _, id := range d.Main {
			if deckCopyID(db, id) == srcCanon {
				removedMain = true
				continue
			}
			filteredMain = append(filteredMain, id)
		}
		d.Main = filteredMain
		removedExtra := false
		if !removedMain && includeExtra {
			filteredExtra := d.Extra[:0]
			for _, id := range d.Extra {
				if deckCopyID(db, id) == srcCanon {
					removedExtra = true
					continue
				}
				filteredExtra = append(filteredExtra, id)
			}
			d.Extra = filteredExtra
		}
		if !removedMain && !removedExtra {
			break
		}
		if removedMain {
			backfillAfterTargetDrop(&analysis, d, db, bl, mainPools, targetMain, pure, metaCounts, includeExtra, removedIDs)
		}
		notes = append(notes, fmt.Sprintf("Removed %s (no legal %s target in pool)", cardDisplayName(m.source), spec))
	}
	return notes
}

func tryAddMissingTarget(analysis *buildAnalysis, s *buildStrategy, d *Deck, db *CardDB, bl *Banlist, cardTerms map[uint32][]int, targetMain int, metaCounts map[uint32]int, includeExtra bool, missing []buildTarget, m buildTarget, spec string, removedIDs map[uint32]bool, notes []string) (bool, []string) {
	var eligible []*Card
	seen := map[uint32]bool{m.source.CanonicalID(): true}
	for _, c := range db.Sorted {
		if c == nil || c.Type&TypeToken != 0 || c.IsRush() || c.IsExtra() != m.extra {
			continue
		}
		canon := c.CanonicalID()
		if seen[canon] || removedIDs[canon] {
			continue
		}
		lim := legalMaxCopiesCard(c, bl)
		if lim == 0 || d.CountCopies(db, c.ID) >= lim {
			continue
		}
		seen[canon] = true
		eligible = append(eligible, c)
	}

	var matched []buildCandidate
	srcText := analysis.text(m.source)
	srcName := strings.ToLower(m.source.DisplayName("en"))
	for chunk := range slices.Chunk(eligible, 64) {
		opts := buildStrategy{db: db, analysis: analysis, main: chunk}
		mask := opts.matching(spec)
		for i, c := range chunk {
			if mask&(1<<i) == 0 {
				continue
			}
			// Avoid picking a target that introduces its own unmet requirement.
			if req := analysis.requiredTarget(c); req.source != nil {
				reqSpec := strings.ReplaceAll(req.spec, " or 1 ", " or ")
				if req.extra {
					if includeExtra && s.extra.matching(reqSpec) == 0 {
						continue
					}
				} else if s.matching(reqSpec) == 0 {
					continue
				}
			}
			score := 0
			if cardsShareSetcode(c, m.source) {
				score += 200
			}
			score += min(120, cardBestSetcodeFreq(c, s.sets)*20)
			cName := strings.ToLower(c.DisplayName("en"))
			cText := analysis.text(c)
			if cName != "" && strings.Contains(srcText, `"`+cName+`"`) || srcName != "" && strings.Contains(cText, `"`+srcName+`"`) {
				score += 80
			}
			if m.extra {
				if ms, reason := s.materialScore(c, d.Extra); reason == "" {
					score += 60 + ms
				}
			} else {
				if s.engine(c, -1).missing == "" {
					score += 40
				}
				switch InferDefaultCardRole(c, db) {
				case RoleStarter:
					score += 35
				case RoleExtender:
					score += 22
				case RoleHandtrap:
					score += 15
				case RoleBoardbreaker:
					score += 10
				case RoleGarnet:
					score -= 8
				}
				if c.IsMonster() && (c.Level() <= 4 && c.Type&(TypeRitual|TypeSpecialSum) == 0 || strings.Contains(cText, "special summon this card") && !drawTriggerOnly(cText)) {
					score += 15
				}
				if len(metaCounts) > 0 {
					score += metaCardBonus(c.ID, metaCounts)
				}
			}
			matched = append(matched, buildCandidate{c: c, score: score})
		}
	}
	if len(matched) == 0 {
		return false, notes
	}
	slices.SortStableFunc(matched, func(a, b buildCandidate) int {
		if a.score != b.score {
			return b.score - a.score
		}
		if a.c.ID < b.c.ID {
			return -1
		}
		if a.c.ID > b.c.ID {
			return 1
		}
		return 0
	})

	limit := min(8, len(matched))
	for _, cand := range matched[:limit] {
		if m.extra {
			if len(d.Extra) < 15 {
				d.Extra = append(d.Extra, cand.c.ID)
				alt := analysis.strategyFor(d.Main, db, nil)
				alt.extra = analysis.strategyFor(d.Extra, db, nil)
				if improvesTargets(missing, alt.missingTargets()) {
					return true, append(notes, fmt.Sprintf("Added %s (Extra) for %s", cardDisplayName(cand.c), cardDisplayName(m.source)))
				}
				d.Extra = d.Extra[:len(d.Extra)-1]
				continue
			}
			for _, cut := range targetExtraCutOrder(d.Extra, db, cardTerms, m.source.CanonicalID()) {
				old := d.Extra[cut]
				d.Extra[cut] = cand.c.ID
				alt := analysis.strategyFor(d.Main, db, nil)
				alt.extra = analysis.strategyFor(d.Extra, db, nil)
				if improvesTargets(missing, alt.missingTargets()) {
					return true, append(notes, fmt.Sprintf("Added %s (Extra) for %s", cardDisplayName(cand.c), cardDisplayName(m.source)))
				}
				d.Extra[cut] = old
			}
			continue
		}

		if len(d.Main) < targetMain {
			d.Main = append(d.Main, cand.c.ID)
			alt := analysis.strategyFor(d.Main, db, nil)
			if includeExtra {
				alt.extra = s.extra
			}
			if improvesTargets(missing, alt.missingTargets()) {
				return true, append(notes, fmt.Sprintf("Added %s for %s", cardDisplayName(cand.c), cardDisplayName(m.source)))
			}
			d.Main = d.Main[:len(d.Main)-1]
			continue
		}
		for _, cut := range targetMainCutOrder(d, s, db, cardTerms, m.source.CanonicalID()) {
			old := d.Main[cut]
			d.Main[cut] = cand.c.ID
			alt := analysis.strategyFor(d.Main, db, nil)
			if includeExtra {
				alt.extra = s.extra
			}
			ok := improvesTargets(missing, alt.missingTargets()) && (!includeExtra || !s.losesRoute(*alt, d.Extra))
			if ok {
				return true, append(notes, fmt.Sprintf("Added %s for %s", cardDisplayName(cand.c), cardDisplayName(m.source)))
			}
			d.Main[cut] = old
		}
	}
	return false, notes
}

func targetMainCutOrder(d *Deck, s *buildStrategy, db *CardDB, cardTerms map[uint32][]int, srcCanon uint32) []int {
	type slotRank struct {
		slot, tier, score int
	}
	var slots []slotRank
	for i, id := range d.Main {
		c := db.Cards[id]
		if c == nil || c.CanonicalID() == srcCanon {
			continue
		}
		copies := d.CountCopies(db, id)
		isStaple := len(cardTerms[id]) == 0
		var tier int
		switch {
		case isStaple && copies > 1:
			tier = 0
		case isStaple:
			tier = 1
		case copies > 1:
			tier = 2
		default:
			tier = 3
		}
		score := s.engine(c, i).score
		if isStaple {
			// Cut later-added (lower-priority) staples first.
			score = -i
		}
		slots = append(slots, slotRank{slot: i, tier: tier, score: score})
	}
	slices.SortStableFunc(slots, func(a, b slotRank) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		return a.score - b.score
	})
	out := make([]int, len(slots))
	for i, sr := range slots {
		out[i] = sr.slot
	}
	return out
}

func targetExtraCutOrder(extra []uint32, db *CardDB, cardTerms map[uint32][]int, srcCanon uint32) []int {
	var staples, others []int
	for i := len(extra) - 1; i >= 0; i-- {
		id := extra[i]
		if deckCopyID(db, id) == srcCanon {
			continue
		}
		if len(cardTerms[id]) == 0 {
			staples = append(staples, i)
		} else {
			others = append(others, i)
		}
	}
	return append(staples, others...)
}

func backfillAfterTargetDrop(analysis *buildAnalysis, d *Deck, db *CardDB, bl *Banlist, mainPools [][]buildCandidate, targetMain int, pure bool, metaCounts map[uint32]int, includeExtra bool, removedIDs map[uint32]bool) {
	canAdd := func(c *Card) bool {
		if c == nil || c.IsExtra() || c.IsRush() || c.Type&TypeToken != 0 {
			return false
		}
		if removedIDs[c.CanonicalID()] {
			return false
		}
		lim := legalMaxCopiesCard(c, bl)
		if lim == 0 || d.CountCopies(db, c.ID) >= lim {
			return false
		}
		d.Main = append(d.Main, c.ID)
		alt := analysis.strategyFor(d.Main, db, nil)
		if includeExtra {
			alt.extra = analysis.strategyFor(d.Extra, db, nil)
		}
		// Never re-introduce a card whose own required target is missing.
		ok := true
		for _, m := range alt.missingTargets() {
			if m.source.CanonicalID() == c.CanonicalID() {
				ok = false
				break
			}
		}
		if !ok {
			d.Main = d.Main[:len(d.Main)-1]
			return false
		}
		return true
	}

	for _, pool := range mainPools {
		for _, item := range pool {
			for len(d.Main) < targetMain && canAdd(item.c) {
			}
		}
	}
	if pure || len(d.Main) >= targetMain {
		return
	}
	ht := slices.Clone(handtrapPackageCodes)
	if len(metaCounts) > 0 {
		slices.SortStableFunc(ht, func(a, b uint32) int {
			return metaCardBonus(b, metaCounts) - metaCardBonus(a, metaCounts)
		})
	}
	for _, list := range [][]uint32{ht, antiHTPackageCodes, breakerPackageCodes} {
		for _, code := range list {
			c := db.Cards[code]
			for len(d.Main) < targetMain && canAdd(c) {
			}
		}
	}
}
