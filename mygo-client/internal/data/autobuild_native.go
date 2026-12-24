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
		10045474, // Infinite Impermanence
		97268402, // Effect Veiler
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
		54366836, // Triple Tactics Thrust
	}
	genericExtraStapleCodes = []uint32{
		29301450, // S:P Little Knight
		65741786, // I:P Masquerena
		86066372, // Accesscode Talker
		90448279, // Divine Arsenal AA-ZEUS - Sky Thunder
		93039339, // Super Starslayer TY-PHON - Sky Crisis
		84815190, // Baronne de Fleur
		4280258,  // Apollousa, Bow of the Goddess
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
		99177923, // D.D. Crow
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

// ApplyStaplePackage adds legal copies from a named competitive package into Main (or Side)
// while respecting the active Banlist and target deck size.
func ApplyStaplePackage(d *Deck, db *CardDB, bl *Banlist, pkg string, targetMain int) (int, string) {
	if d == nil || db == nil {
		return 0, "No active deck or card database"
	}
	if targetMain <= 0 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}
	counts := deckCardCopies(d)
	added := 0

	if pkg == PackageSideStaples {
		for _, code := range sideStapleCodes {
			if len(d.Side) >= 15 {
				break
			}
			lim := legalMaxCopies(code, db, bl)
			if lim == 0 {
				continue
			}
			want := 2
			if code == 18144506 || code == 33854624 || code == 6637331 {
				want = 1
			}
			if want > lim {
				want = lim
			}
			for counts[code] < want && len(d.Side) < 15 {
				d.Side = append(d.Side, code)
				counts[code]++
				added++
			}
		}
		return added, fmt.Sprintf("Added %d legal Side Deck staple(s)", added)
	}

	var list []uint32
	label := "Staple"
	switch pkg {
	case PackageHandtraps:
		list = handtrapPackageCodes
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
		for counts[code] < want && len(d.Main) < targetMain {
			d.Main = append(d.Main, code)
			counts[code]++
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
		if c == nil || c.Type&TypeToken != 0 {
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

	if len(setFreq) > 0 && len(db.setcodeCards) > 0 {
		seen := make(map[uint32]struct{}, 64)
		for sc := range setFreq {
			for _, c := range db.setcodeCards[sc] {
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

	counts := deckCardCopies(d)
	addedMain := 0
	addedExtra := 0

	// 2. Fill Main Deck with archetype cards up to targetMain (leave room for staples unless casual).
	archCap := targetMain
	if !casual && targetMain >= 40 {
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
		for counts[sc.card.ID] < want && len(d.Main) < archCap {
			d.Main = append(d.Main, sc.card.ID)
			counts[sc.card.ID]++
			addedMain++
		}
	}

	// 3. Top off remaining Main slots with legal competitive staples (unless casual) or more archetype cards.
	if !casual && len(d.Main) < targetMain {
		n1, _ := ApplyStaplePackage(d, db, bl, PackageHandtraps, targetMain)
		addedMain += n1
		if len(d.Main) < targetMain {
			n2, _ := ApplyStaplePackage(d, db, bl, PackageAntiHT, targetMain)
			addedMain += n2
		}
	}
	// Final backfill from archetype pool if still short of targetMain
	counts = deckCardCopies(d)
	for _, sc := range mainCands {
		if len(d.Main) >= targetMain {
			break
		}
		lim := legalMaxCopies(sc.card.ID, db, bl)
		for counts[sc.card.ID] < lim && len(d.Main) < targetMain {
			d.Main = append(d.Main, sc.card.ID)
			counts[sc.card.ID]++
			addedMain++
		}
	}

	// 4. Fill Extra Deck up to 15 (archetype ED first, then generic staples unless casual).
	for _, sc := range extraCands {
		if len(d.Extra) >= 15 {
			break
		}
		lim := legalMaxCopies(sc.card.ID, db, bl)
		want := 2
		if want > lim {
			want = lim
		}
		for counts[sc.card.ID] < want && len(d.Extra) < 15 {
			d.Extra = append(d.Extra, sc.card.ID)
			counts[sc.card.ID]++
			addedExtra++
		}
	}
	if !casual && len(d.Extra) < 15 {
		for _, code := range genericExtraStapleCodes {
			if len(d.Extra) >= 15 {
				break
			}
			lim := legalMaxCopies(code, db, bl)
			if lim > 0 && counts[code] == 0 {
				d.Extra = append(d.Extra, code)
				counts[code]++
				addedExtra++
			}
		}
	}

	return addedMain + addedExtra, fmt.Sprintf("Completed deck (+%d Main, +%d Extra -> %d/%d)", addedMain, addedExtra, len(d.Main), len(d.Extra))
}

// AutoBuildArchetypeNative builds a legal archetype (or hybrid "A + B") deck directly from cards.cdb
// without requiring the external deckopt sidecar binary.
func AutoBuildArchetypeNative(query string, db *CardDB, bl *Banlist, targetMain, targetSide int, casual bool) (*Deck, string) {
	if db == nil {
		return nil, "Card database not loaded"
	}
	if targetMain < 40 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}
	rawParts := strings.Split(query, "+")
	var terms []string
	for _, p := range rawParts {
		if t := strings.TrimSpace(p); t != "" {
			terms = append(terms, t)
		}
	}
	if len(terms) == 0 {
		return nil, "Enter an archetype name (e.g. Blue-Eyes or Snake-Eye + Fiendsmith)"
	}

	// Resolve matching setcodes + direct name matches for each term.
	lowTerms := make([]string, len(terms))
	matchSetcodes := map[uint16]bool{}
	for i, term := range terms {
		low := strings.ToLower(term)
		lowTerms[i] = low
		for sc, name := range db.Setnames {
			if strings.Contains(strings.ToLower(name), low) {
				matchSetcodes[sc] = true
			}
		}
	}

	d := &Deck{Name: SanitizeDeckName(strings.Join(terms, "_"))}
	counts := map[uint32]int{}

	type cand struct {
		c     *Card
		score int
	}
	var mainCands, extraCands []cand
	addMatchedCard := func(c *Card) {
		if c == nil || c.Type&TypeToken != 0 {
			return
		}
		if legalMaxCopiesCard(c, bl) == 0 {
			return
		}
		score := 10
		switch InferDefaultCardRole(c, db) {
		case RoleStarter:
			score += 35
		case RoleExtender:
			score += 22
		case RoleBoardbreaker:
			score += 10
		case RoleGarnet:
			score -= 8
		}
		if c.IsExtra() {
			extraCands = append(extraCands, cand{c, score})
		} else {
			mainCands = append(mainCands, cand{c, score})
		}
	}

	usedIndex := false
	if len(db.setcodeCards) > 0 && len(db.trigramIndex) > 0 {
		termTokens := make([][]string, len(terms))
		allIndexable := true
		for i, low := range lowTerms {
			toks := strings.Fields(FoldChineseQuery(low))
			has3 := false
			for _, tk := range toks {
				if len(tk) >= 3 {
					has3 = true
					break
				}
			}
			if !has3 {
				allIndexable = false
				break
			}
			termTokens[i] = toks
		}
		if allIndexable {
			usedIndex = true
			seen := make(map[uint32]struct{}, 64)
			for sc := range matchSetcodes {
				for _, c := range db.setcodeCards[sc] {
					if c == nil {
						continue
					}
					if _, dup := seen[c.ID]; dup {
						continue
					}
					seen[c.ID] = struct{}{}
					addMatchedCard(c)
				}
			}
			for i, toks := range termTokens {
				idxs, ok := db.trigramCandidates(toks)
				if !ok {
					continue
				}
				lowTerm := lowTerms[i]
				for _, idx := range idxs {
					c := db.Sorted[idx]
					if c == nil {
						continue
					}
					if _, dup := seen[c.ID]; dup {
						continue
					}
					lowName := strings.ToLower(c.NameEN)
					if lowName == "" {
						lowName = strings.ToLower(c.Name)
					}
					if strings.Contains(lowName, lowTerm) {
						seen[c.ID] = struct{}{}
						addMatchedCard(c)
					}
				}
			}
		}
	}

	if !usedIndex {
		for _, c := range db.Sorted {
			if c == nil || c.Type&TypeToken != 0 {
				continue
			}
			if legalMaxCopiesCard(c, bl) == 0 {
				continue
			}
			matched := cardMatchesSetcodeMap(c, matchSetcodes)
			if !matched {
				lowName := strings.ToLower(c.NameEN)
				if lowName == "" {
					lowName = strings.ToLower(c.Name)
				}
				for _, low := range lowTerms {
					if strings.Contains(lowName, low) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
			addMatchedCard(c)
		}
	}
	if len(mainCands) == 0 && len(extraCands) == 0 {
		return nil, fmt.Sprintf("No cards found matching %q in loaded card DB", query)
	}
	sort.Slice(mainCands, func(i, j int) bool {
		if mainCands[i].score != mainCands[j].score {
			return mainCands[i].score > mainCands[j].score
		}
		return mainCands[i].c.ID < mainCands[j].c.ID
	})
	sort.Slice(extraCands, func(i, j int) bool {
		if extraCands[i].score != extraCands[j].score {
			return extraCands[i].score > extraCands[j].score
		}
		return extraCands[i].c.ID < extraCands[j].c.ID
	})

	// Seed core cards, then complete via CompleteDeckNative.
	seedCap := targetMain - 10
	if casual || seedCap < 24 {
		seedCap = targetMain
	}
	for _, item := range mainCands {
		if len(d.Main) >= seedCap {
			break
		}
		lim := legalMaxCopies(item.c.ID, db, bl)
		want := 2
		if InferDefaultCardRole(item.c, db) == RoleStarter {
			want = 3
		}
		if want > lim {
			want = lim
		}
		for counts[item.c.ID] < want && len(d.Main) < seedCap {
			d.Main = append(d.Main, item.c.ID)
			counts[item.c.ID]++
		}
	}
	for _, item := range extraCands {
		if len(d.Extra) >= 12 {
			break
		}
		lim := legalMaxCopies(item.c.ID, db, bl)
		want := 2
		if want > lim {
			want = lim
		}
		for counts[item.c.ID] < want && len(d.Extra) < 12 {
			d.Extra = append(d.Extra, item.c.ID)
			counts[item.c.ID]++
		}
	}

	_, _ = CompleteDeckNative(d, db, bl, targetMain, casual)
	if targetSide > 0 && !casual {
		_, _ = ApplyStaplePackage(d, db, bl, PackageSideStaples, targetMain)
	}
	d.SortDeck(db)

	mode := "Competitive"
	if casual {
		mode = "Casual / Pure Theme"
	}
	rep := fmt.Sprintf("Offline Native Auto-Build (%s)\nQuery: %s\nMain: %d · Extra: %d · Side: %d", mode, query, len(d.Main), len(d.Extra), len(d.Side))
	return d, rep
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
	return plans
}
