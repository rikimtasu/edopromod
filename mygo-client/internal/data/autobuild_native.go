package data

import (
	"fmt"
	"sort"
	"strings"
)

// PackageID identifies a 1-click banlist-aware staple package for Deck Studio.
const (
	PackageHandtraps   = "handtraps"
	PackageBreakers    = "breakers"
	PackageAntiHT      = "anti_ht"
	PackageSideStaples = "side"
)

var (
	handtrapPackageCodes = []uint32{
		14558127, // Ash Blossom & Joyous Spring
		23434538, // Maxx "C"
		42141493, // Mulcharmy Fuwalos
		84192580, // Mulcharmy Purulia
		10045474, // Infinite Impermanence
		97268402, // Effect Veiler
		59438930, // Ghost Ogre & Snow Rabbit
		94145021, // Droll & Lock Bird
		27204311, // Nibiru, the Primal Being
	}
	breakerPackageCodes = []uint32{
		24299458, // Forbidden Droplet
		54693926, // Dark Ruler No More
		15693423, // Evenly Matched
		14532163, // Lightning Storm
		18144506, // Harpie's Feather Duster
		25311006, // Triple Tactics Talent
		48130397, // Super Polymerization
	}
	antiHTPackageCodes = []uint32{
		24224830, // Called by the Grave
		65681983, // Crossout Designator
		25311006, // Triple Tactics Talent
		35269904, // Triple Tactics Thrust
	}
	genericExtraStapleCodes = []uint32{
		29301450, // S:P Little Knight
		65741786, // I:P Masquerena
		86066372, // Accesscode Talker
		90448279, // Divine Arsenal AA-ZEUS - Sky Thunder
		93039339, // Super Starslayer TY-PHON - Sky Crisis
		84815190, // Baronne de Fleur
		4280258,  // Apollousa, Bow of the Goddess
		2857636,  // Knightmare Phoenix
		38342335, // Knightmare Unicorn
		75452921, // Knightmare Cerberus
		98127546, // Underworld Goddess of the Closed World
		50277355, // Cross-Sheep
		85289965, // Borrelsword Dragon
		21887175, // Mekk-Knight Crusadia Avramax
		49202162, // Black Luster Soldier - Soldier of Chaos
		99011763, // Beat Cop from the Underworld
		13117073, // Barricadeborg Blocker
		52119435, // Geonator Transverser
		31833038, // Borreload Dragon
		1861629,  // Decode Talker
		99111753, // Security Dragon
		22862454, // Proxy Dragon
		22850702, // Chaos Angel
	}
	sideStapleCodes = []uint32{
		27204311, // Nibiru, the Primal Being
		94145021, // Droll & Lock Bird
		15693423, // Evenly Matched
		14532163, // Lightning Storm
		18144506, // Harpie's Feather Duster
		54693926, // Dark Ruler No More
		24299458, // Forbidden Droplet
		33854624, // Bystial Magnamhut
		6637331,  // Bystial Druiswurm
		91800273, // Dimension Shifter
		24508238, // D.D. Crow
		73642296, // Ghost Belle & Haunted Mansion
		59438930, // Ghost Ogre & Snow Rabbit
	}
)

func deckCardCopies(d *Deck) map[uint32]int {
	counts := make(map[uint32]int, len(d.Main)+len(d.Extra)+len(d.Side))
	for _, c := range d.Main {
		counts[c]++
	}
	for _, c := range d.Extra {
		counts[c]++
	}
	for _, c := range d.Side {
		counts[c]++
	}
	return counts
}

func legalMaxCopies(code uint32, db *CardDB, bl *Banlist) int {
	if db == nil {
		return 3
	}
	c := db.Cards[code]
	if c == nil {
		return 0
	}
	if bl == nil {
		return 3
	}
	lim := bl.LimitOf(c)
	if lim < 0 {
		return 0
	}
	if lim > 3 {
		return 3
	}
	return lim
}

func isRushBanlist(bl *Banlist) bool {
	return bl != nil && strings.Contains(strings.ToLower(bl.Name), "rush")
}

// FillExtraDeck preserves existing cards and prefers new options before adding
// second or third copies when the available staple pool is small.
func FillExtraDeck(d *Deck, db *CardDB, bl *Banlist, mode ConstraintMode) int {
	if d == nil || db == nil || len(d.Extra) >= 15 || mode == ConstraintNoExtra ||
		HasRushCards(d, db) || isRushBanlist(bl) {
		return 0
	}
	before := len(d.Extra)
	attr := constraintAttribute(d, db, mode)
	strategy := strategyFor(d.Main, db, openingDeals(len(d.Main)))
	var pool []buildCandidate
	for rank, code := range genericExtraStapleCodes {
		c := db.Cards[code]
		if c == nil || !c.IsMonster() || !c.IsExtra() || c.IsRush() || !cardMatchesConstraint(c, mode, attr) || legalMaxCopiesCard(c, bl) == 0 {
			continue
		}
		score, reason := strategy.materialScore(c, d.Extra)
		if reason == "" {
			pool = append(pool, buildCandidate{c: c, score: score - rank})
		}
	}
	sort.SliceStable(pool, func(i, j int) bool { return pool[i].score > pool[j].score })
	for copies := 1; copies <= constraintCopyCap(3, mode); copies++ {
		for _, item := range pool {
			c, code := item.c, item.c.ID
			if legalMaxCopiesCard(c, bl) >= copies && d.CountCopies(db, code) == copies-1 {
				d.Extra = append(d.Extra, code)
				if len(d.Extra) == 15 {
					return len(d.Extra) - before
				}
			}
		}
	}
	return len(d.Extra) - before
}

func fillSideStaples(d *Deck, db *CardDB, bl *Banlist, target int) int {
	before := len(d.Side)
	coverSideMatchups(d, db, bl, target, nil)
	for _, code := range sideStapleCodes {
		if code == 91800273 && usesGraveyard(d, db) {
			continue
		}
		if len(d.Side) >= target {
			break
		}
		want := 2
		if code == 18144506 || code == 33854624 || code == 6637331 {
			want = 1
		}
		want = min(want, legalMaxCopies(code, db, bl))
		for d.CountCopies(db, code) < want && len(d.Side) < target {
			d.Side = append(d.Side, code)
		}
	}
	return len(d.Side) - before
}

// ApplyStaplePackage adds legal copies from a named competitive package into Main (or Side)
// while respecting the active Banlist and target deck size.
func ApplyStaplePackage(d *Deck, db *CardDB, bl *Banlist, pkg string, targetMain int) (int, string) {
	return applyStaplePackage(d, db, bl, pkg, targetMain, nil)
}

func applyStaplePackage(d *Deck, db *CardDB, bl *Banlist, pkg string, targetMain int, metaCounts map[uint32]int) (int, string) {
	if d == nil || db == nil {
		return 0, "No active deck or card database"
	}
	if targetMain <= 0 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}
	added := 0

	if pkg == PackageSideStaples {
		added = fillSideStaples(d, db, bl, 15)
		return added, fmt.Sprintf("Added %d legal Side Deck staple(s)", added)
	}

	var list []uint32
	label := "Staple"
	switch pkg {
	case PackageHandtraps:
		list = append([]uint32(nil), handtrapPackageCodes...)
		if len(metaCounts) > 0 {
			sort.SliceStable(list, func(i, j int) bool {
				return metaCardBonus(list[i], metaCounts) > metaCardBonus(list[j], metaCounts)
			})
		}
		label = "Handtrap"
	case PackageBreakers:
		list = breakerPackageCodes
		label = "Going-2nd Breaker"
	case PackageAntiHT:
		list = antiHTPackageCodes
		label = "Anti-Handtrap"
	default:
		return 0, "Unknown package"
	}

	for _, code := range list {
		if len(d.Main) >= targetMain {
			break
		}
		lim := legalMaxCopies(code, db, bl)
		if lim == 0 {
			continue
		}
		want := lim
		if code == 27204311 || code == 97268402 {
			if want > 2 {
				want = 2
			}
		}
		for d.CountCopies(db, code) < want && len(d.Main) < targetMain {
			d.Main = append(d.Main, code)
			added++
		}
	}
	return added, fmt.Sprintf("Added %d legal %s card(s) (Main: %d)", added, label, len(d.Main))
}

func legalMaxCopiesCard(c *Card, bl *Banlist) int {
	if c == nil {
		return 0
	}
	if bl == nil {
		return 3
	}
	lim := bl.LimitOf(c)
	if lim < 0 {
		return 0
	}
	if lim > 3 {
		return 3
	}
	return lim
}

func cardBestSetcodeFreq(c *Card, freq map[uint16]int) int {
	best := 0
	scAll := c.Setcode
	for i := 0; i < 4; i++ {
		if sc := uint16(scAll & 0xffff); sc != 0 {
			if f := freq[sc]; f > best {
				best = f
			}
		}
		scAll >>= 16
	}
	return best
}

func cardMatchesSetcodeMap(c *Card, m map[uint16]bool) bool {
	if len(m) == 0 {
		return false
	}
	scAll := c.Setcode
	for i := 0; i < 4; i++ {
		if sc := uint16(scAll & 0xffff); sc != 0 && m[sc] {
			return true
		}
		scAll >>= 16
	}
	return false
}

// CompleteDeckNative finishes a partial deck to targetMain / 15 Extra / 15 Side natively in Go
// using the deck's dominant setcodes, banlist limits, and optional competitive staples.
func CompleteDeckNative(d *Deck, db *CardDB, bl *Banlist, targetMain int, casual bool) (int, string) {
	if d == nil || db == nil {
		return 0, "No active deck or card database"
	}
	if targetMain < 40 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}

	rush := IsRushDeck(d, db) || isRushBanlist(bl)
	// 1. Detect dominant setcodes already in the partial deck.
	setFreq := map[uint16]int{}
	addDeckSetcodes := func(codes []uint32) {
		for _, code := range codes {
			if c := db.Cards[code]; c != nil {
				scAll := c.Setcode
				for i := 0; i < 4; i++ {
					if sc := uint16(scAll & 0xffff); sc != 0 {
						setFreq[sc]++
					}
					scAll >>= 16
				}
			}
		}
	}
	addDeckSetcodes(d.Main)
	addDeckSetcodes(d.Extra)

	type scoredCard struct {
		card  *Card
		score int
	}
	var mainCands, extraCands []scoredCard
	evalCand := func(c *Card) {
		if c == nil || c.Type&TypeToken != 0 || c.IsRush() != rush {
			return
		}
		if legalMaxCopiesCard(c, bl) == 0 {
			return
		}
		bestSet := cardBestSetcodeFreq(c, setFreq)
		if bestSet == 0 {
			return
		}
		score := bestSet * 10
		switch InferDefaultCardRole(c, db) {
		case RoleStarter:
			score += 30
		case RoleExtender:
			score += 20
		case RoleBoardbreaker:
			score += 12
		case RoleGarnet:
			score -= 10
		}
		if c.IsExtra() {
			extraCands = append(extraCands, scoredCard{c, score})
		} else {
			mainCands = append(mainCands, scoredCard{c, score})
		}
	}

	var setcodeCards map[uint16][]*Card
	if len(setFreq) > 0 {
		db.searchMu.Lock()
		setcodeCards = db.setcodeCards
		db.searchMu.Unlock()
	}
	if len(setFreq) > 0 && len(setcodeCards) > 0 {
		seen := make(map[uint32]struct{}, 64)
		for sc := range setFreq {
			for _, c := range setcodeCards[sc] {
				if c == nil {
					continue
				}
				if _, dup := seen[c.ID]; dup {
					continue
				}
				seen[c.ID] = struct{}{}
				evalCand(c)
			}
		}
	} else if len(setFreq) > 0 {
		for _, c := range db.Sorted {
			evalCand(c)
		}
	}

	sort.Slice(mainCands, func(i, j int) bool {
		if mainCands[i].score != mainCands[j].score {
			return mainCands[i].score > mainCands[j].score
		}
		return mainCands[i].card.ID < mainCands[j].card.ID
	})
	sort.Slice(extraCands, func(i, j int) bool {
		if extraCands[i].score != extraCands[j].score {
			return extraCands[i].score > extraCands[j].score
		}
		return extraCands[i].card.ID < extraCands[j].card.ID
	})

	addedMain := 0
	addedExtra := 0

	// 2. Fill Main Deck with archetype cards up to targetMain (leave room for staples unless casual).
	archCap := targetMain
	if !casual && !rush && targetMain >= 40 {
		archCap = targetMain - 9
		if archCap < len(d.Main) {
			archCap = len(d.Main)
		}
	}
	for _, sc := range mainCands {
		if len(d.Main) >= archCap {
			break
		}
		lim := legalMaxCopies(sc.card.ID, db, bl)
		want := 2
		if InferDefaultCardRole(sc.card, db) == RoleStarter {
			want = 3
		}
		if want > lim {
			want = lim
		}
		for d.CountCopies(db, sc.card.ID) < want && len(d.Main) < archCap {
			d.Main = append(d.Main, sc.card.ID)
			addedMain++
		}
	}

	// 3. Top off remaining Main slots with legal competitive staples (unless casual) or more archetype cards.
	if !casual && !rush && len(d.Main) < targetMain {
		n1, _ := ApplyStaplePackage(d, db, bl, PackageHandtraps, targetMain)
		addedMain += n1
		if len(d.Main) < targetMain {
			n2, _ := ApplyStaplePackage(d, db, bl, PackageAntiHT, targetMain)
			addedMain += n2
		}
	}
	// Final backfill from archetype pool if still short of targetMain
	for _, sc := range mainCands {
		if len(d.Main) >= targetMain {
			break
		}
		lim := legalMaxCopies(sc.card.ID, db, bl)
		for d.CountCopies(db, sc.card.ID) < lim && len(d.Main) < targetMain {
			d.Main = append(d.Main, sc.card.ID)
			addedMain++
		}
	}

	// 4. Fill Extra Deck up to 15 (archetype ED first, then generic staples unless casual).
	strategy := strategyFor(d.Main, db, openingDeals(len(d.Main)))
	for _, sc := range extraCands {
		if len(d.Extra) >= 15 {
			break
		}
		if !rush {
			if _, reason := strategy.materialScore(sc.card, d.Extra); reason != "" {
				continue
			}
		}
		lim := legalMaxCopies(sc.card.ID, db, bl)
		want := 2
		if want > lim {
			want = lim
		}
		for d.CountCopies(db, sc.card.ID) < want && len(d.Extra) < 15 {
			d.Extra = append(d.Extra, sc.card.ID)
			addedExtra++
		}
	}
	if !casual && !rush {
		addedExtra += FillExtraDeck(d, db, bl, ConstraintNone)
	}

	return addedMain + addedExtra, fmt.Sprintf("Completed deck (+%d Main, +%d Extra -> %d/%d)", addedMain, addedExtra, len(d.Main), len(d.Extra))
}

// ParseArchetypeComboTerms splits a combination query ("A + B + C + ..." or comma-separated)
// into unique, ordered archetype terms (supporting any number of archetypes).
func ParseArchetypeComboTerms(query string) []string {
	if strings.TrimSpace(query) == "" {
		return nil
	}
	parts := strings.FieldsFunc(query, func(r rune) bool {
		return r == '+' || r == ',' || r == '|'
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// containsWordBoundary reports whether needle appears in haystack on whole-word boundaries
// (e.g. "hero" matches "Elemental HERO" and "HERO Flash!!" but NOT "Heroic Challenger").
func containsWordBoundary(haystack, needle string) bool {
	if needle == "" || len(needle) > len(haystack) {
		return false
	}
	start := 0
	for {
		idx := strings.Index(haystack[start:], needle)
		if idx < 0 {
			return false
		}
		pos := start + idx
		end := pos + len(needle)
		leftOK := pos == 0 || !isWordChar(haystack[pos-1])
		rightOK := end == len(haystack) || !isWordChar(haystack[end])
		if leftOK && rightOK {
			return true
		}
		start = pos + 1
		if start >= len(haystack) {
			return false
		}
	}
}

// resolveTermSetcodes resolves official setcodes for a single archetype term.
// In pure mode it strongly prefers exact setcode matches (plus their official sub-archetype
// setcodes sharing the same 12-bit base) and word-boundary matches so "HERO" does not pull
// in "Heroic" and "Cyber" does not pull in "Cyberse".
func resolveTermSetcodes(term string, db *CardDB, pure bool) map[uint16]bool {
	out := map[uint16]bool{}
	if db == nil {
		return out
	}
	low := strings.ToLower(strings.TrimSpace(term))
	if low == "" {
		return out
	}

	// Tier 1: Exact setname match (plus official sub-archetypes when the exact match is a base setcode).
	var exactBase []uint16
	for sc, name := range db.Setnames {
		if strings.EqualFold(strings.TrimSpace(name), low) {
			out[sc] = true
			if sc&0xf000 == 0 {
				exactBase = append(exactBase, sc&0x0fff)
			}
		}
	}
	if len(exactBase) > 0 {
		for sc := range db.Setnames {
			base := sc & 0x0fff
			for _, eb := range exactBase {
				if base == eb {
					out[sc] = true
					break
				}
			}
		}
	}
	if len(out) > 0 {
		return out
	}

	// Tier 2: Whole-word match against setnames.
	for sc, name := range db.Setnames {
		if containsWordBoundary(strings.ToLower(name), low) {
			out[sc] = true
		}
	}
	if len(out) > 0 {
		return out
	}

	// Tier 3: Substring fallback only when no exact or whole-word setname matched.
	if !pure || len(low) >= 4 {
		for sc, name := range db.Setnames {
			if strings.Contains(strings.ToLower(name), low) {
				out[sc] = true
			}
		}
	}
	return out
}

func cardMatchesArchetypeTerm(c *Card, lowTerm string, termSetcodes map[uint16]bool, pure bool) (bool, int) {
	if c == nil || c.Type&TypeToken != 0 {
		return false, 0
	}
	// 1. Direct setcode membership (strongest purity signal).
	if cardMatchesSetcodeMap(c, termSetcodes) {
		return true, 50
	}

	lowName := strings.ToLower(c.NameEN)
	if lowName == "" {
		lowName = strings.ToLower(c.Name)
	}
	// 2. Card name match on whole-word boundary.
	if containsWordBoundary(lowName, lowTerm) {
		return true, 28
	}

	// 3. Explicit archetype support card quoting "<archetype>" in its card text
	// (e.g. True Light / Bingo Machine quoting "Blue-Eyes").
	desc := c.DescEN
	if desc == "" {
		desc = c.Desc
	}
	// This runs for every card and term. Compare only the quoted names
	// instead of lowercasing the entire effect text for each comparison.
	for len(desc) >= len(lowTerm)+2 {
		start := strings.IndexByte(desc, '"')
		if start < 0 {
			break
		}
		desc = desc[start+1:]
		if len(desc) > len(lowTerm) && desc[len(lowTerm)] == '"' && strings.EqualFold(desc[:len(lowTerm)], lowTerm) {
			return true, 32
		}
	}

	// 4. Loose substring fallback only in non-pure mode when no setcodes were resolved.
	if !pure && len(termSetcodes) == 0 && strings.Contains(lowName, lowTerm) {
		return true, 12
	}
	return false, 0
}

// computeComboBudgets distributes totalSlots across n archetypes fairly.
// For 2 archetypes, primary gets a slight 55/45 lead; for 3+ archetypes, slots are split
// evenly with remainder going to earlier archetypes.
func computeComboBudgets(totalSlots, n int) []int {
	if n <= 0 {
		return nil
	}
	budgets := make([]int, n)
	if n == 1 {
		budgets[0] = totalSlots
		return budgets
	}
	if n == 2 {
		p0 := (totalSlots*55 + 50) / 100
		if p0 < 1 && totalSlots > 0 {
			p0 = 1
		}
		if p0 > totalSlots-1 && totalSlots > 1 {
			p0 = totalSlots - 1
		}
		budgets[0] = p0
		budgets[1] = totalSlots - p0
		return budgets
	}
	base := totalSlots / n
	rem := totalSlots % n
	for i := 0; i < n; i++ {
		budgets[i] = base
		if i < rem {
			budgets[i]++
		}
	}
	return budgets
}

// AutoBuildArchetypeNative builds a legal pure archetype or multi-archetype combination
// ("A + B + C + ..." up to any number of archetypes) deck directly from cards.cdb
// without requiring the external deckopt sidecar binary.
// When casual/pure is true, builds a strict, purer archetype (or pure combination) deck
// with zero generic staples and fair per-archetype slot budgeting.
func AutoBuildArchetypeNative(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool) (*Deck, string) {
	format := "ocg"
	if bl != nil {
		name := strings.ToLower(bl.Name)
		switch {
		case strings.Contains(name, "tcg"):
			format = "tcg"
		case strings.Contains(name, "master duel"):
			format = "md"
		}
	}
	return autoBuildArchetypeNative(query, db, bl, targetMain, targetSide, pure, format, nil, "")
}

func AutoBuildArchetypeNativeWithMDMeta(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool) (*Deck, string) {
	return autoBuildArchetypeNative(query, db, bl, targetMain, targetSide, pure, "md", nil, "")
}

// AutoBuildArchetypeNativeWithTCGMeta uses a dated sample of curated YGOPRODeck
// TCG tournament lists to order observed Main Deck staples in competitive builds.
func AutoBuildArchetypeNativeWithTCGMeta(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool) (*Deck, string) {
	return autoBuildArchetypeNative(query, db, bl, targetMain, targetSide, pure, "tcg", tcgMetaStapleCounts, tcgMetaBuildReport())
}

// AutoBuildArchetypeNativeWithOCGMeta ranks competitive OCG builds against a
// dated sample of curated YGOPRODeck OCG tournament lists.
func AutoBuildArchetypeNativeWithOCGMeta(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool) (*Deck, string) {
	return autoBuildArchetypeNative(query, db, bl, targetMain, targetSide, pure, "ocg", ocgMetaStapleCounts, ocgMetaBuildReport())
}

type buildCandidate struct {
	c                 *Card
	score, matchCount int
}

func autoBuildArchetypeNative(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool, format string, metaCounts map[uint32]int, metaReport string) (*Deck, string) {
	if db == nil {
		return nil, "Card database not loaded"
	}
	if targetMain < 40 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}
	terms := ParseArchetypeComboTerms(query)
	if len(terms) == 0 {
		return nil, "Enter an archetype name or combination (e.g. Blue-Eyes or Snake-Eye + Fiendsmith + Azamina)"
	}

	if !pure && len(terms) == 1 && !isRushBanlist(bl) {
		if d, report := catalogBuild(terms[0], format, db, bl, targetMain, targetSide); d != nil {
			err := CheckBuildTargets(d, db)
			if err == nil {
				return d, report
			}
			// A catalog can omit a required target even when the local card
			// pool has a complete engine. Keep the original diagnostic if the
			// native search cannot produce a full, legal replacement.
			fallback, msg := buildFromArchetypePools(catalogFallbackTerms(terms[0], db), db, bl, targetMain, targetSide, false, metaCounts, metaReport)
			if fallback == nil || len(fallback.Main) != targetMain || !ValidateDeck(fallback, db, bl).Legal {
				return nil, err.Error()
			}
			return fallback, msg + "\nSkipped catalog build: " + err.Error()
		}
	}
	return buildFromArchetypePools(terms, db, bl, targetMain, targetSide, pure, metaCounts, metaReport)
}

func buildFromArchetypePools(terms []string, db *CardDB, bl *Banlist, targetMain, targetSide int, pure bool, metaCounts map[uint32]int, metaReport string) (*Deck, string) {
	nTerms := len(terms)
	lowTerms := make([]string, nTerms)
	termSetcodes := make([]map[uint16]bool, nTerms)
	for i, term := range terms {
		lowTerms[i] = strings.ToLower(term)
		termSetcodes[i] = resolveTermSetcodes(term, db, pure)
	}

	mainPools := make([][]buildCandidate, nTerms)
	extraPools := make([][]buildCandidate, nTerms)
	cardTerms := make(map[uint32][]int, 128)

	// Gather candidates per archetype term so every archetype in an N-way combo has its own pool.
	rush := isRushBanlist(bl)
	for _, c := range db.Sorted {
		if c == nil || c.Type&TypeToken != 0 || c.IsRush() != rush {
			continue
		}
		if legalMaxCopiesCard(c, bl) == 0 {
			continue
		}
		var matchedTerms []int
		var matchedBonuses []int
		for i := 0; i < nTerms; i++ {
			if ok, bonus := cardMatchesArchetypeTerm(c, lowTerms[i], termSetcodes[i], pure); ok {
				matchedTerms = append(matchedTerms, i)
				matchedBonuses = append(matchedBonuses, bonus)
			}
		}
		if len(matchedTerms) == 0 {
			continue
		}
		cardTerms[c.ID] = matchedTerms

		roleScore := 10
		switch InferDefaultCardRole(c, db) {
		case RoleStarter:
			roleScore += 35
		case RoleExtender:
			roleScore += 22
		case RoleBoardbreaker:
			roleScore += 10
		case RoleGarnet:
			roleScore -= 8
		}
		if len(metaCounts) > 0 && !pure && !c.IsExtra() {
			roleScore += metaCardBonus(c.ID, metaCounts)
		}
		// Bridge cards that belong to 2+ archetypes in a combination get a strong synergy boost.
		bridgeBonus := (len(matchedTerms) - 1) * 35

		for idx, ti := range matchedTerms {
			sc := buildCandidate{
				c:          c,
				score:      roleScore + matchedBonuses[idx] + bridgeBonus,
				matchCount: len(matchedTerms),
			}
			if c.IsExtra() {
				extraPools[ti] = append(extraPools[ti], sc)
			} else {
				mainPools[ti] = append(mainPools[ti], sc)
			}
		}
	}

	totalFound := 0
	for i := 0; i < nTerms; i++ {
		if !rush {
			rankEnginePieces(mainPools[i], db)
		}
		sort.Slice(mainPools[i], func(a, b int) bool {
			if mainPools[i][a].score != mainPools[i][b].score {
				return mainPools[i][a].score > mainPools[i][b].score
			}
			return mainPools[i][a].c.ID < mainPools[i][b].c.ID
		})
		totalFound += len(mainPools[i]) + len(extraPools[i])
	}
	if totalFound == 0 {
		return nil, fmt.Sprintf("No cards found matching %q in loaded card DB", strings.Join(terms, " + "))
	}

	deckName := strings.Join(terms, "_")
	if len(deckName) > 48 {
		deckName = deckName[:48]
	}
	d := &Deck{Name: SanitizeDeckName(deckName)}
	mainByTerm := make([]int, nTerms)
	extraByTerm := make([]int, nTerms)

	// Main Deck budget: Pure mode dedicates 100% of targetMain to the archetype(s).
	// Competitive mode reserves 9 slots for handtraps/anti-HT staples.
	archMainCap := targetMain
	if !pure && !rush {
		archMainCap = targetMain - 9
		minCore := 24
		if nTerms*4 > minCore {
			minCore = nTerms * 4
		}
		if minCore > targetMain {
			minCore = targetMain
		}
		if archMainCap < minCore {
			archMainCap = minCore
		}
	}

	mainBudgets := computeComboBudgets(archMainCap, nTerms)
	// Pass 1: Guaranteed core allocation per archetype (starters at 3x, extenders/core at 2x).
	for i := 0; i < nTerms; i++ {
		used := 0
		for _, item := range mainPools[i] {
			if used >= mainBudgets[i] || len(d.Main) >= archMainCap {
				break
			}
			lim := legalMaxCopiesCard(item.c, bl)
			want := 2
			role := InferDefaultCardRole(item.c, db)
			if role == RoleStarter || item.matchCount > 1 {
				want = 3
			} else if pure && len(mainPools[i]) <= 14 {
				want = 3
			}
			if want > lim {
				want = lim
			}
			for d.CountCopies(db, item.c.ID) < want && used < mainBudgets[i] && len(d.Main) < archMainCap {
				d.Main = append(d.Main, item.c.ID)
				used++
				mainByTerm[i]++
			}
		}
	}

	// Pass 2: Round-robin overflow redistribution across archetypes with remaining legal copies
	// so compact engines naturally hand unused slots to larger engines in the combination.
	cursor := make([]int, nTerms)
	for len(d.Main) < archMainCap {
		progressed := false
		for i := 0; i < nTerms && len(d.Main) < archMainCap; i++ {
			for cursor[i] < len(mainPools[i]) {
				item := mainPools[i][cursor[i]]
				lim := legalMaxCopiesCard(item.c, bl)
				if d.CountCopies(db, item.c.ID) < lim {
					d.Main = append(d.Main, item.c.ID)
					mainByTerm[i]++
					progressed = true
					break
				}
				cursor[i]++
			}
		}
		if !progressed {
			break
		}
	}

	// Competitive mode: fill remaining Main slots with legal Handtrap + Anti-HT staples.
	if !pure && !rush && len(d.Main) < targetMain {
		if len(metaCounts) > 0 {
			_, _ = applyStaplePackage(d, db, bl, PackageHandtraps, targetMain, metaCounts)
		} else {
			_, _ = ApplyStaplePackage(d, db, bl, PackageHandtraps, targetMain)
		}
		if len(d.Main) < targetMain {
			_, _ = ApplyStaplePackage(d, db, bl, PackageAntiHT, targetMain)
		}
		// Final backfill from archetype pools if staples didn't reach targetMain.
		for i := 0; i < nTerms && len(d.Main) < targetMain; i++ {
			for _, item := range mainPools[i] {
				if len(d.Main) >= targetMain {
					break
				}
				lim := legalMaxCopiesCard(item.c, bl)
				for d.CountCopies(db, item.c.ID) < lim && len(d.Main) < targetMain {
					d.Main = append(d.Main, item.c.ID)
					mainByTerm[i]++
				}
			}
		}
	}

	// Re-evaluate dependencies against the actual Main Deck, then rank Extra
	// Deck options by direct material access using the same opening deals.
	hands := openingDeals(len(d.Main))
	var targetNotes []string
	if !rush {
		improveOpenings(d, db, bl, mainPools, cardTerms, hands)
		targetNotes = append(targetNotes, resolveMissingBuildTargets(d, db, bl, mainPools, cardTerms, targetMain, pure, metaCounts, false)...)
		if len(targetNotes) > 0 {
			hands = openingDeals(len(d.Main))
		}
	}
	strategy := strategyFor(d.Main, db, hands)
	var overlays []buildCandidate
	for i, pool := range extraPools {
		kept := pool[:0]
		for _, item := range pool {
			if !rush {
				if line, _, _ := strings.Cut(cardLowerText(item.c), "\n"); item.c.IsXyz() && rankMaterial.MatchString(line) {
					overlays = append(overlays, item)
					continue
				}
				score, reason := strategy.materialScore(item.c, d.Extra)
				if reason != "" {
					continue
				}
				item.score += score + min(12, cardBestSetcodeFreq(item.c, strategy.sets))
			}
			kept = append(kept, item)
		}
		sort.Slice(kept, func(a, b int) bool {
			if kept[a].score != kept[b].score {
				return kept[a].score > kept[b].score
			}
			return kept[a].c.ID < kept[b].c.ID
		})
		extraPools[i] = kept
	}

	// Extra Deck fair allocation across all N archetypes.
	extraArchCap := 15
	if !pure && !rush {
		extraArchCap = 12
	}
	extraBudgets := computeComboBudgets(extraArchCap, nTerms)
	for i := 0; i < nTerms; i++ {
		used := 0
		for _, item := range extraPools[i] {
			if used >= extraBudgets[i] || len(d.Extra) >= extraArchCap {
				break
			}
			lim := legalMaxCopiesCard(item.c, bl)
			want := 2
			if nTerms >= 3 && extraBudgets[i] <= 4 {
				want = 1
			}
			if want > lim {
				want = lim
			}
			for d.CountCopies(db, item.c.ID) < want && used < extraBudgets[i] && len(d.Extra) < extraArchCap {
				d.Extra = append(d.Extra, item.c.ID)
				used++
				extraByTerm[i]++
			}
		}
	}
	// Check rank-based summons only after their base Xyz cards were selected.
	for _, item := range overlays {
		if len(d.Extra) >= extraArchCap {
			break
		}
		if d.CountCopies(db, item.c.ID) > 0 {
			continue
		}
		if _, reason := strategy.materialScore(item.c, d.Extra); reason == "" {
			d.Extra = append(d.Extra, item.c.ID)
			extraByTerm[cardTerms[item.c.ID][0]]++
		}
	}
	// Overflow redistribution for Extra Deck across archetypes.
	exCursor := make([]int, nTerms)
	for len(d.Extra) < extraArchCap {
		progressed := false
		for i := 0; i < nTerms && len(d.Extra) < extraArchCap; i++ {
			for exCursor[i] < len(extraPools[i]) {
				item := extraPools[i][exCursor[i]]
				lim := legalMaxCopiesCard(item.c, bl)
				if d.CountCopies(db, item.c.ID) < lim {
					d.Extra = append(d.Extra, item.c.ID)
					extraByTerm[i]++
					progressed = true
					break
				}
				exCursor[i]++
			}
		}
		if !progressed {
			break
		}
	}
	// Competitive mode: top off Extra Deck with generic staples up to 15.
	if !pure && !rush {
		FillExtraDeck(d, db, bl, ConstraintNone)
	}
	if !rush {
		extraNotes := resolveMissingBuildTargets(d, db, bl, mainPools, cardTerms, targetMain, pure, metaCounts, true)
		if len(extraNotes) > 0 {
			targetNotes = append(targetNotes, extraNotes...)
			if !pure && len(d.Extra) < 15 {
				FillExtraDeck(d, db, bl, ConstraintNone)
			}
		}
	}

	// Side Deck: Competitive uses Side staples; Pure uses leftover in-archetype tech cards.
	if targetSide > 0 {
		if targetSide > 15 {
			targetSide = 15
		}
		if !pure && !rush {
			fillSideStaples(d, db, bl, targetSide)
		} else {
			for i := 0; i < nTerms && len(d.Side) < targetSide; i++ {
				for _, item := range mainPools[i] {
					if len(d.Side) >= targetSide {
						break
					}
					lim := legalMaxCopiesCard(item.c, bl)
					for d.CountCopies(db, item.c.ID) < lim && len(d.Side) < targetSide {
						d.Side = append(d.Side, item.c.ID)
					}
				}
			}
		}
	}
	d.SortDeck(db)

	var mode string
	switch {
	case pure && nTerms > 1:
		mode = fmt.Sprintf("Pure Combination (%d archetypes)", nTerms)
	case pure:
		mode = "Pure Archetype"
	case nTerms > 1:
		mode = fmt.Sprintf("Competitive Combination (%d archetypes)", nTerms)
	default:
		mode = "Competitive"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Native Auto-Build (%s)\nQuery: %s\nMain: %d · Extra: %d · Side: %d", mode, strings.Join(terms, " + "), len(d.Main), len(d.Extra), len(d.Side))
	if len(metaCounts) > 0 && !pure {
		b.WriteString(metaReport)
	}
	for _, note := range targetNotes {
		b.WriteString("\n" + note)
	}
	if nTerms > 1 {
		b.WriteString("\nCombination Breakdown:")
		for i, term := range terms {
			fmt.Fprintf(&b, "\n  • %s: %d Main, %d Extra", term, mainByTerm[i], extraByTerm[i])
		}
	}
	if err := CheckBuildTargets(d, db); err != nil {
		return nil, err.Error()
	}
	return d, b.String()
}

// DeckBuildDiffReport summarizes card changes and 1,000-hand stress-test deltas between two decks.
type DeckBuildDiffReport struct {
	AddedCards     []string
	RemovedCards   []string
	BeforePlayable float64
	AfterPlayable  float64
	BeforeHT1      float64
	AfterHT1       float64
	BeforeHT2      float64
	AfterHT2       float64
}

func CompareDeckBuilds(before, after *Deck, db *CardDB, roles map[uint32]CardRole) DeckBuildDiffReport {
	var rep DeckBuildDiffReport
	if after == nil {
		return rep
	}
	nameOf := func(code uint32) string {
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Name != "" {
				return c.Name
			}
		}
		return fmt.Sprintf("#%d", code)
	}
	cntMap := func(d *Deck) map[uint32]int {
		m := map[uint32]int{}
		if d == nil {
			return m
		}
		for _, c := range d.Main {
			m[c]++
		}
		for _, c := range d.Extra {
			m[c]++
		}
		return m
	}
	bMap := cntMap(before)
	aMap := cntMap(after)
	allCodes := map[uint32]bool{}
	for c := range bMap {
		allCodes[c] = true
	}
	for c := range aMap {
		allCodes[c] = true
	}
	for code := range allCodes {
		diff := aMap[code] - bMap[code]
		if diff > 0 {
			rep.AddedCards = append(rep.AddedCards, fmt.Sprintf("+%dx %s", diff, nameOf(code)))
		} else if diff < 0 {
			rep.RemovedCards = append(rep.RemovedCards, fmt.Sprintf("-%dx %s", -diff, nameOf(code)))
		}
	}
	sort.Strings(rep.AddedCards)
	sort.Strings(rep.RemovedCards)

	extractScen := func(r BatchHandtrapStressReport, id string) float64 {
		for _, sc := range r.Scenarios {
			if sc.ID == id {
				return sc.SurviveRate
			}
		}
		return 0
	}
	if before != nil && len(before.Main) > 0 {
		br := RunBatchHandtrapStressTestWithRoles(before, db, roles, 1000, false, 4242)
		rep.BeforePlayable = br.PlayableRate
		rep.BeforeHT1 = extractScen(br, "ht1")
		rep.BeforeHT2 = extractScen(br, "ht2")
	}
	if len(after.Main) > 0 {
		ar := RunBatchHandtrapStressTestWithRoles(after, db, roles, 1000, false, 4242)
		rep.AfterPlayable = ar.PlayableRate
		rep.AfterHT1 = extractScen(ar, "ht1")
		rep.AfterHT2 = extractScen(ar, "ht2")
	}
	return rep
}

// AutoGenerateSidePlans builds default Going 1st and Going 2nd SideMatchupPlans from a deck's Main + Side.
func AutoGenerateSidePlans(d *Deck, db *CardDB, roles map[uint32]CardRole) []SideMatchupPlan {
	if d == nil || len(d.Main) == 0 || len(d.Side) == 0 {
		return nil
	}
	roleOf := func(code uint32) CardRole {
		if roles != nil {
			if r, ok := roles[code]; ok {
				return r
			}
		}
		if db != nil {
			return InferDefaultCardRole(db.Cards[code], db)
		}
		return RoleNone
	}

	// Pick up to 6 Main Deck boardbreakers/handtraps for Going 1st swap-out,
	// and up to 6 Side Deck going-1st / defensive cards for Going 1st swap-in.
	var mainBreakers, mainHTs, sideBreakers, sideDefense []uint32
	for _, c := range d.Main {
		switch roleOf(c) {
		case RoleBoardbreaker:
			mainBreakers = append(mainBreakers, c)
		case RoleHandtrap:
			mainHTs = append(mainHTs, c)
		}
	}
	for _, c := range d.Side {
		r := roleOf(c)
		if r == RoleBoardbreaker || c == 27204311 || c == 15693423 || c == 14532163 || c == 54693926 || c == 24299458 {
			sideBreakers = append(sideBreakers, c)
		} else {
			sideDefense = append(sideDefense, c)
		}
	}

	var plans []SideMatchupPlan
	// Plan 1: Going 1st (side out breakers -> side in defense/handtraps)
	out1 := mainBreakers
	if len(out1) == 0 {
		out1 = mainHTs
	}
	in1 := sideDefense
	if len(in1) == 0 {
		in1 = d.Side
	}
	n1 := len(out1)
	if len(in1) < n1 {
		n1 = len(in1)
	}
	if n1 > 6 {
		n1 = 6
	}
	if n1 > 0 {
		plans = append(plans, SideMatchupPlan{
			ID:      "auto_go_first",
			Name:    "Auto: Going 1st",
			GoFirst: true,
			SideOut: append([]uint32(nil), out1[:n1]...),
			SideIn:  append([]uint32(nil), in1[:n1]...),
		})
	}

	// Plan 2: Going 2nd (side out slower defense/extra HTs -> side in boardbreakers)
	out2 := mainHTs
	if len(out2) == 0 {
		out2 = d.Main
	}
	in2 := sideBreakers
	if len(in2) == 0 {
		in2 = d.Side
	}
	n2 := len(out2)
	if len(in2) < n2 {
		n2 = len(in2)
	}
	if n2 > 6 {
		n2 = 6
	}
	if n2 > 0 {
		plans = append(plans, SideMatchupPlan{
			ID:      "auto_go_second",
			Name:    "Auto: Going 2nd (Boardbreakers)",
			GoFirst: false,
			SideOut: append([]uint32(nil), out2[:n2]...),
			SideIn:  append([]uint32(nil), in2[:n2]...),
		})
	}
	return append(plans, matchupSidePlans(d, db, roleOf)...)
}
