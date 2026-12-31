package data

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Each bit is a physical Main Deck slot, so a card cannot pay its own cost,
// be both materials, or remain a search target after it has been drawn.
const openingTrials = 4096

type buildStrategy struct {
	db                               *CardDB
	main                             []*Card
	extra                            *buildStrategy // set only when evaluating a finished list
	sets                             map[uint16]int
	hands                            []uint64
	monsters, tuners, fusion, bodies uint64
}

func openingDeals(size int) []uint64 {
	if size < 5 || size > 60 {
		return nil
	}
	rng := rand.New(rand.NewPCG(4242, 17))
	deals := make([]uint64, openingTrials)
	for i := range deals {
		for bits.OnesCount64(deals[i]) < 5 {
			deals[i] |= 1 << rng.IntN(size)
		}
	}
	return deals
}

func strategyFor(main []uint32, db *CardDB, hands []uint64) *buildStrategy {
	s := &buildStrategy{db: db, sets: map[uint16]int{}, hands: hands, main: make([]*Card, len(main))}
	for i, id := range main {
		c := db.Cards[id]
		if c == nil {
			continue
		}
		s.main[i] = c
		for _, sc := range c.SetcodeList() {
			s.sets[sc]++
		}
		text := cardLowerText(c)
		if strings.Contains(text, "fusion summon") || id == 24094653 {
			s.fusion |= 1 << i
		}
		if !c.IsMonster() {
			continue
		}
		s.monsters |= 1 << i
		if c.Type&TypeTuner != 0 {
			s.tuners |= 1 << i
		}
		if c.Level() <= 4 && c.Type&(TypeRitual|TypeSpecialSum) == 0 || strings.Contains(text, "special summon this card") {
			s.bodies |= 1 << i
		}
	}
	return s
}

var (
	levelSpec = regexp.MustCompile(`\blevel (\d+)( or lower| or higher)?\b`)
	// Only positive requirements. Ignore names in restrictions, examples and
	// once-per-turn text, which are not dependencies.
	targetSpec = regexp.MustCompile(`\b(add|send|banish|special summon|target|reveal|revealing|discard|tribute|you control|you have) (?:1 |a |an )?([^.;:\n]{1,95}?)( from your (?:main |extra )?deck| in your (?:gy|graveyard|hand)| from your hand| you control|:|;|,)`)
)

// Count independent cards that actually refer to a named engine piece. A
// frequently required Normal Monster can be more important than a third searcher.
func rankEnginePieces(pool []buildCandidate, db *CardDB) {
	support := map[uint32]int{}
	seen := map[uint32]bool{}
	for _, item := range pool {
		id := item.c.CanonicalID()
		if seen[id] {
			continue
		}
		seen[id] = true
		var refs []uint32
		for _, m := range reQuotedEN.FindAllStringSubmatch(cardLowerText(item.c), -1) {
			other := db.FindByName(m[1])
			if other == nil || other.CanonicalID() == id || slices.Contains(refs, other.CanonicalID()) {
				continue
			}
			refs = append(refs, other.CanonicalID())
			support[other.CanonicalID()]++
		}
	}
	for i := range pool {
		pool[i].score += 12 * min(5, support[pool[i].c.CanonicalID()])
	}
}

// matching interprets common English material/target descriptions. Unrecognized
// qualifiers stay permissive; the live core decides actual summon legality.
func (s *buildStrategy) matching(spec string) uint64 {
	if left, right, ok := strings.Cut(spec, " or "); ok && !strings.HasPrefix(right, "lower") && !strings.HasPrefix(right, "higher") {
		return s.matching(left) | s.matching(right)
	}
	var mask uint64
	quoted := reQuotedEN.FindStringSubmatch(spec)
	var named *Card
	var sets map[uint16]bool
	mentions := strings.Contains(spec, "mentions")
	if quoted != nil {
		named = s.db.FindByName(quoted[1])
		if named == nil {
			sets = resolveTermSetcodes(quoted[1], s.db, true)
		}
		spec = strings.ReplaceAll(spec, quoted[0], "")
	}
	level := levelSpec.FindStringSubmatch(spec)
	var lv int
	if level != nil {
		lv, _ = strconv.Atoi(level[1])
	}
	attrs, races := uint32(0), uint32(0)
	for bit := uint32(1); bit <= AttrDivine; bit <<= 1 {
		if containsWordBoundary(spec, strings.ToLower((&Card{Attribute: bit}).AttributeName())) {
			attrs |= bit
		}
	}
	for i, race := range AllRaces()[1:] {
		if containsWordBoundary(spec, strings.ToLower(race)) {
			races |= 1 << i
		}
	}
	for i, c := range s.main {
		if c == nil {
			continue
		}
		if quoted != nil {
			switch {
			case mentions:
				if !strings.Contains(cardLowerText(c), quoted[0]) {
					continue
				}
			case named != nil:
				if c.CanonicalID() != named.CanonicalID() {
					continue
				}
			default:
				if !cardMatchesSetcodeMap(c, sets) && !strings.Contains(strings.ToLower(c.NameEN+" "+c.Name), quoted[1]) {
					continue
				}
			}
		}
		if attrs != 0 && c.Attribute&attrs == 0 || races != 0 && uint32(c.Race)&races == 0 {
			continue
		}
		if strings.Contains(spec, "monster") && !c.IsMonster() || strings.Contains(spec, "effect monster") && c.Type&TypeEffect == 0 {
			continue
		}
		if strings.Contains(spec, "spell/trap") {
			if !c.IsSpell() && !c.IsTrap() {
				continue
			}
		} else if containsWordBoundary(spec, "spell") && !c.IsSpell() || containsWordBoundary(spec, "trap") && !c.IsTrap() {
			continue
		}
		if strings.Contains(spec, "tuner") && (c.Type&TypeTuner != 0) == strings.Contains(spec, "non-tuner") {
			continue
		}
		if level != nil && (int(c.Level()) < lv && level[2] != " or lower" || int(c.Level()) > lv && level[2] != " or higher") {
			continue
		}
		mask |= 1 << i
	}
	return mask
}

type requirement struct {
	targets  uint64
	fromDeck bool
}

type engineCard struct {
	starter  bool
	requires []requirement
	missing  string
	score    int
}

func (s *buildStrategy) engine(c *Card, slot int) engineCard {
	text := cardLowerText(c)
	role := InferDefaultCardRole(c, s.db)
	starter := role == RoleStarter || strings.Contains(text, "special summon") && (strings.Contains(text, "from your deck") || strings.Contains(text, "from your extra deck") || strings.Contains(text, "token"))
	if strings.Contains(text, "banish 1 ") && strings.Contains(text, "from your deck") {
		starter = true
	}
	if c.IsTrap() || role == RoleHandtrap || c.IsMonster() && (c.Level() > 4 || c.Type&(TypeRitual|TypeSpecialSum) != 0) && !strings.Contains(text, "special summon this card") {
		starter = false
	}
	e := engineCard{starter: starter, score: min(12, cardBestSetcodeFreq(c, s.sets))}
	if starter {
		e.score += 20
	}
	if role == RoleExtender {
		e.score += 8
	}
	if c.IsMonster() && c.Type&TypeRitual != 0 {
		hasRitual := slices.ContainsFunc(s.main, func(other *Card) bool {
			return other != nil && other != c && (other.IsSpell() && other.Type&TypeRitual != 0 || strings.Contains(cardLowerText(other), "ritual summon"))
		})
		if !hasRitual {
			e.missing = "a Ritual Summon effect"
			e.score -= 100
		}
	}
	for _, m := range targetSpec.FindAllStringSubmatch(text, -1) {
		spec := strings.TrimSpace(m[2])
		fromDeck := strings.HasSuffix(m[3], "deck")
		if !fromDeck && !strings.Contains(m[3], "your") && !slices.Contains([]string{"you control", "you have", "target", "reveal", "revealing", "discard", "tribute"}, m[1]) {
			continue
		}
		if strings.Contains(spec, "opponent") || strings.Contains(spec, "this card") || strings.Contains(spec, "except") || strings.HasPrefix(spec, "no ") || strings.HasPrefix(spec, "only ") {
			continue
		}
		if !strings.Contains(spec, `"`) && !strings.Contains(spec, "monster") && !strings.Contains(spec, "tuner") && !strings.Contains(spec, "spell") && !strings.Contains(spec, "trap") {
			continue
		}
		// An unrestricted target on the field may belong to the opponent.
		if m[1] == "target" && !strings.Contains(m[3], "your") && m[3] != " you control" {
			continue
		}
		if m[3] == " from your extra deck" {
			if s.extra != nil && s.extra.matching(spec) == 0 {
				e.missing = spec + " in the Extra Deck"
				e.score -= 100
			}
			continue
		}
		mask := s.matching(spec)
		if slot >= 0 {
			mask &^= 1 << slot
		}
		if strings.Contains(m[3], "gy") || strings.Contains(m[3], "graveyard") {
			// A card in hand doesn't satisfy a graveyard prerequisite on turn one.
			e.starter = false
		}
		e.requires = append(e.requires, requirement{mask, fromDeck})
		if mask == 0 {
			e.missing = spec
			e.score -= 100
		} else {
			e.score += min(10, bits.OnesCount64(mask))
		}
	}
	return e
}

type openingResult struct {
	playable, dead, synergy int
	missing                 []string
}

func (s *buildStrategy) openings() openingResult {
	var result openingResult
	var starters uint64
	engine := make([]engineCard, len(s.main))
	for i, c := range s.main {
		if c == nil {
			continue
		}
		e := s.engine(c, i)
		engine[i] = e
		result.synergy += e.score
		if e.missing != "" {
			result.dead++
			result.missing = appendUnique(result.missing, c.DisplayName("en")+" needs "+e.missing)
		} else if e.starter {
			starters |= 1 << i
		}
	}
	for _, hand := range s.hands {
		for cand := hand & starters; cand != 0; cand &= cand - 1 {
			e := engine[bits.TrailingZeros64(cand)]
			ok := true
			for _, req := range e.requires {
				if req.fromDeck && req.targets&^hand == 0 || !req.fromDeck && req.targets&hand == 0 {
					ok = false
					break
				}
			}
			if ok {
				result.playable++
				break
			}
		}
	}
	return result
}

// Compare swaps on exactly the same random slot draws. Preserve each term's
// allocation and the generic package. Test missing targets before other swaps.
func improveOpenings(d *Deck, db *CardDB, bl *Banlist, pools [][]buildCandidate, terms map[uint32][]int, hands []uint64) {
	if len(hands) == 0 {
		return
	}
	for pass := 0; pass < 10; pass++ {
		s := strategyFor(d.Main, db, hands)
		base := s.openings()
		if pass >= 4 && base.dead == 0 {
			break
		}
		weak, low := -1, 1000
		var missing []string
		for i, id := range d.Main {
			if len(terms[id]) != 1 {
				continue
			}
			e := s.engine(db.Cards[id], i)
			if e.missing != "" {
				missing = appendUnique(missing, e.missing)
			}
			if e.missing == "" && d.CountCopies(db, id) == 1 {
				continue
			}
			if e.score < low {
				weak, low = i, e.score
			}
		}
		if weak < 0 {
			break
		}
		old := d.Main[weak]
		best, gain := old, 0
		tried := 0
		pool := pools[terms[old][0]]
		if len(missing) > 0 {
			pool = slices.Clone(pool)
			for i := range pool {
				for _, spec := range missing {
					if strings.Contains(spec, `"`+strings.ToLower(cardDisplayName(pool[i].c))+`"`) {
						pool[i].score += 200
					}
				}
			}
			slices.SortStableFunc(pool, func(a, b buildCandidate) int { return b.score - a.score })
		}
		for _, item := range pool {
			id := item.c.ID
			if item.c.CanonicalID() == db.Cards[old].CanonicalID() || d.CountCopies(db, id) >= legalMaxCopiesCard(item.c, bl) {
				continue
			}
			if s.engine(item.c, -1).score <= low {
				continue
			}
			d.Main[weak] = id
			next := strategyFor(d.Main, db, hands).openings()
			d.Main[weak] = old
			// A missing requirement outweighs a marginal improvement in draws.
			delta := next.playable - base.playable + (base.dead-next.dead)*len(hands) + next.synergy - base.synergy
			if next.dead <= base.dead && delta > gain {
				best, gain = id, delta
			}
			tried++
			if tried == 8 {
				break
			}
		}
		if best == old {
			break
		}
		d.Main[weak] = best
	}
}

// BuildReadiness reports the exact preview after all trimming and constraints.
func BuildReadiness(d *Deck, db *CardDB) string {
	if d == nil || db == nil || len(d.Main) < 5 || len(d.Main) > 60 {
		return "Insufficient cards for opening simulation."
	}
	s := strategyFor(d.Main, db, openingDeals(len(d.Main)))
	s.extra = strategyFor(d.Extra, db, nil)
	r := s.openings()
	var lines []string
	lines = append(lines, fmt.Sprintf("%d five-card hands: %.1f%% with a playable starter (estimate) · %d potentially dead copies", len(s.hands), 100*float64(r.playable)/float64(len(s.hands)), r.dead))
	lines = append(lines, r.missing...)
	if len(d.Extra) > 0 {
		lines = append(lines, "Extra Deck · estimated opening material access, before combos:")
	}
	seen := map[uint32]bool{}
	for _, id := range d.Extra {
		c := db.Cards[id]
		if c == nil || seen[c.CanonicalID()] {
			continue
		}
		seen[c.CanonicalID()] = true
		hits, reason := s.materialHits(c, d.Extra)
		if reason == "" {
			if hits < 0 {
				reason = "conditional or indirect route"
			} else {
				reason = fmt.Sprintf("%.1f%%", 100*float64(hits)/float64(len(s.hands)))
			}
		}
		lines = append(lines, cardDisplayName(c)+": "+reason)
	}
	return strings.Join(lines, "\n")
}
