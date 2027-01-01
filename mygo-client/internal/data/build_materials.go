package data

import (
	"math/bits"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	materialCount = regexp.MustCompile(`^([1-9])\+? `)
	rankMaterial  = regexp.MustCompile(`\brank (\d+)\b`)
	tokenLevel    = regexp.MustCompile(`token"?[^.\n]{0,65}level (\d+)`)
	// Only count effects that actually summon the specified monster.
	// A reveal by itself (e.g. Seventh Tachyon) is not a summon route.
	namedSummon  = regexp.MustCompile(`\bspecial summon 1 "([^"\n]+)" from your extra deck\b`)
	levelSummon  = regexp.MustCompile(`\bspecial summon 1 (level \d+ or lower (?:non-effect )?fusion monster) from your extra deck\b`)
	showCost     = regexp.MustCompile(`\bshow ([1-9]) ("[^"\n]+" monster) cards from your hand, deck`)
	changeSummon = regexp.MustCompile(`\btarget 1 ("[^"\n]+" monster) you control; [^.\n]*special summon 1 ("[^"\n]+" monster) from your extra deck with the same attribute`)
	revealSummon = regexp.MustCompile(`\breveal 1 ("[^"\n]+" fusion monster) in your extra deck, and for every ([1-9]) levels it has \(round down\), (?:send|shuffle) 1 ("[^"\n]+" card) [^.\n]*then special summon (?:the|that) revealed monster`)
)

func materialQty(spec string, fallback int) int {
	if m := materialCount.FindStringSubmatch(spec); m != nil {
		return int(m[1][0] - '0')
	}
	return fallback
}

// Match each material to a distinct physical card. Reassign earlier matches
// when a later named material needs the slot already used for a generic one.
func hasMaterials(groups []uint64, available uint64) bool {
	var assignment [64]int
	var visited uint64
	var match func(int) bool
	match = func(i int) bool {
		for options := groups[i] & available; options != 0; options &= options - 1 {
			slot := bits.TrailingZeros64(options)
			if visited&(1<<slot) != 0 {
				continue
			}
			visited |= 1 << slot
			if assignment[slot] == 0 || match(assignment[slot]-1) {
				assignment[slot] = i + 1
				return true
			}
		}
		return false
	}
	for i := range groups {
		visited = 0
		if !match(i) {
			return false
		}
	}
	return true
}

// Synchro levels are a subset sum over non-Tuners, with exactly one Tuner.
func (s *buildStrategy) synchroCheck(line string, level uint32) func(uint64) bool {
	left, right, _ := strings.Cut(line, " + ")
	tuners := s.tuners & s.matching(left)
	others := s.monsters &^ s.tuners & s.matching(right)
	// Swordsoul and similar engines create their own Tuner material.
	var tokenSources uint64
	for i, c := range s.main {
		if c == nil || others&(1<<i) == 0 {
			continue
		}
		text := cardLowerText(c)
		if !strings.Contains(text, "tuner") {
			continue
		}
		if match := tokenLevel.FindStringSubmatch(text); match != nil {
			lv, _ := strconv.Atoi(match[1])
			if c.Level()+uint32(lv) == level {
				tokenSources |= 1 << i
			}
		}
	}
	return func(available uint64) bool {
		if available&tokenSources != 0 {
			return true
		}
		var sums uint64
		for rest := others & available; rest != 0; rest &= rest - 1 {
			lv := s.main[bits.TrailingZeros64(rest)].Level()
			sums |= (sums | 1) << lv
		}
		for rest := tuners & available; rest != 0; rest &= rest - 1 {
			lv := s.main[bits.TrailingZeros64(rest)].Level()
			if lv < level && sums&(1<<(level-lv)) != 0 {
				return true
			}
		}
		return false
	}
}

// A Main Deck swap must not remove the last known route to an Extra Deck card.
func (s buildStrategy) losesRoute(alt buildStrategy, extra []uint32) bool {
	return s.losesRouteTo(alt, extra, extra)
}

func (s buildStrategy) losesRouteTo(alt buildStrategy, beforeExtra, afterExtra []uint32) bool {
	s.hands, alt.hands = nil, nil
	return slices.ContainsFunc(afterExtra, func(id uint32) bool {
		_, why := alt.materialHits(s.db.Cards[id], afterExtra)
		if why == "" {
			return false
		}
		if !slices.Contains(beforeExtra, id) {
			return true
		}
		_, before := s.materialHits(s.db.Cards[id], beforeExtra)
		return before == ""
	})
}

func (s *buildStrategy) materialScore(c *Card, extra []uint32) (int, string) {
	hits, reason := s.materialHits(c, extra)
	return 40 * max(0, hits) / max(1, len(s.hands)), reason
}

// Count sampled hands containing raw materials. A negative count indicates an
// indirect or unknown route; a nonempty reason means a missing requirement.
func (s *buildStrategy) materialHits(c *Card, extra []uint32) (int, string) {
	hits, reason := s.directMaterialHits(c, extra)
	if reason != "" && s.summonedByEffect(c) {
		return -1, ""
	}
	return hits, reason
}

// Some effects bypass the printed materials. Check their deck requirements,
// but leave timing, field state and sequencing to the live duel engine.
func (s *buildStrategy) summonedByEffect(c *Card) bool {
	target := buildStrategy{db: s.db, analysis: s.analysis, main: []*Card{c}}
	for slot, source := range s.main {
		if source == nil {
			continue
		}
		text := s.analysis.text(source)
		if !strings.Contains(text, "extra deck") || !strings.Contains(text, "special summon") {
			continue
		}
		// Millennium Ankh, Jurrac Volcano and similar named summons.
		for _, m := range namedSummon.FindAllStringSubmatch(text, -1) {
			named := s.db.FindByName(m[1])
			if named == nil || named.CanonicalID() != c.CanonicalID() {
				continue
			}
			cost := showCost.FindStringSubmatch(text)
			if cost == nil || bits.OnesCount64(s.matching(cost[2])&^(1<<slot)) >= int(cost[1][0]-'0') {
				return true
			}
		}
		// Instant Fusion and Ready Fusion specify a Level ceiling instead.
		if m := levelSummon.FindStringSubmatch(text); m != nil && target.matching(m[1]) != 0 {
			return true
		}
		// Mask Change needs a HERO with the summoned monster's Attribute.
		if m := changeSummon.FindStringSubmatch(text); m != nil && target.matching(m[2]) != 0 {
			for pool := s.matching(m[1]) &^ (1 << slot); pool != 0; pool &= pool - 1 {
				if s.main[bits.TrailingZeros64(pool)].Attribute == c.Attribute {
					return true
				}
			}
		}
		// Azamina spells and traps pay one Sinful Spoils card per four Levels.
		if m := revealSummon.FindStringSubmatch(text); m != nil && target.matching(m[1]) != 0 {
			cost := int(c.Level()) / int(m[2][0]-'0')
			if bits.OnesCount64(s.matching(m[3])&^(1<<slot)) >= cost {
				return true
			}
		}
	}
	return false
}

func (s *buildStrategy) directMaterialHits(c *Card, extra []uint32) (int, string) {
	text := cardLowerText(c)
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if text == "" && c.Level() == 0 {
		return -1, ""
	}
	var check func(uint64) bool
	available := s.bodies
	switch {
	case c.ID == 93039339: // TY-PHON also uses one monster after opposing Extra Deck summons.
		if s.monsters == 0 {
			return 0, "needs a monster on the field"
		}
		return -1, ""
	case c.ID == 90448279: // ZEUS can overlay an Xyz that battled.
		for _, id := range extra {
			if xyz := s.db.Cards[id]; xyz != nil && xyz.IsXyz() && xyz.CanonicalID() != c.CanonicalID() {
				return -1, ""
			}
		}
		return 0, "needs another Xyz monster"
	case c.IsXyz():
		qty := materialQty(line, 2)
		if rank := rankMaterial.FindStringSubmatch(line); rank != nil {
			// Rank-based Xyz monsters use other Extra Deck monsters, not
			// Main Deck monsters whose Level matches the printed Rank.
			required, _ := strconv.Atoi(rank[1])
			pool := strategyFor(extra, s.db, nil)
			eligible := pool.matching(line)
			for i, m := range pool.main {
				if m == nil || !m.IsXyz() || int(m.Level()) != required || m.CanonicalID() == c.CanonicalID() {
					eligible &^= 1 << i
				}
			}
			if bits.OnesCount64(eligible) < qty {
				return 0, "missing Xyz materials in Extra Deck"
			}
			return -1, ""
		}
		eligible := s.monsters & s.matching(line)
		for i, m := range s.main {
			if m == nil || m.Level() != c.Level() {
				eligible &^= 1 << i
			}
		}
		check = func(hand uint64) bool { return bits.OnesCount64(eligible&hand) >= qty }
	case c.Type&TypeSynchro != 0:
		check = s.synchroCheck(line, c.Level())
	case c.Type&TypeFusion != 0:
		contact := strings.Contains(text, "without using") || strings.Contains(text, "by sending the above") || strings.Contains(text, "by banishing the above")
		if s.fusion == 0 && !contact {
			return 0, "no Fusion effect found"
		}
		var groups []uint64
		for _, spec := range strings.Split(line, " + ") {
			matches := s.matching(spec) & s.monsters
			if matches == 0 {
				return 0, "missing Fusion material: " + spec
			}
			for range materialQty(spec, 1) {
				groups = append(groups, matches)
			}
		}
		available = ^uint64(0) // Fusion effects often use monsters in hand.
		check = func(hand uint64) bool { return (contact || hand&s.fusion != 0) && hasMaterials(groups, hand) }
	case c.IsLink():
		qty := min(9, materialQty(line, max(1, int(c.Level()))))
		eligible := s.matching(line) & s.monsters
		different := strings.Contains(line, "different names")
		check = func(hand uint64) bool {
			matches := hand & eligible
			if bits.OnesCount64(matches) < qty || bits.OnesCount64(hand&s.monsters) < int(c.Level()) {
				return false
			}
			if !different {
				return true
			}
			var names [9]uint32
			n := 0
			for ; matches != 0; matches &= matches - 1 {
				id := s.main[bits.TrailingZeros64(matches)].CanonicalID()
				if !slices.Contains(names[:n], id) {
					names[n] = id
					n++
				}
				if n == qty {
					return true
				}
			}
			return false
		}
	default:
		return 0, ""
	}
	if !check(^uint64(0)) {
		return 0, "no matching Main Deck materials"
	}
	hits := 0
	for _, hand := range s.hands {
		if check(hand & available) {
			hits++
		}
	}
	return hits, ""
}
