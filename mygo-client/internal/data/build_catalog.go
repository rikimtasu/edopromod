package data

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// EDOPBot's installed deck_types.json records inclusion percentages and
// typical copies, separately for each format. Main and Extra share a list.
type catalogCard struct {
	ID     uint32  `json:"c"`
	Copies int     `json:"n"`
	Rate   float64 `json:"r"`
}

type catalogProfile struct {
	Name    string
	OCG     []catalogCard `json:"ocg_cards"`
	TCG     []catalogCard `json:"tcg_cards"`
	MD      []catalogCard `json:"md_cards"`
	OCGSide []catalogCard `json:"ocg_side"`
	TCGSide []catalogCard `json:"tcg_side"`
}

// Catalog hybrids such as "White Forest Winter Raven" omit the editor's +.
// Split only when both halves are exact set names and the split is unique.
func catalogFallbackTerms(name string, db *CardDB) []string {
	sets := make(map[string]bool, len(db.Setnames))
	for _, set := range db.Setnames {
		sets[strings.ToLower(strings.TrimSpace(set))] = true
	}
	whole := []string{name}
	if sets[strings.ToLower(name)] {
		return whole
	}
	var pair []string
	for i, ch := range name {
		if ch == ' ' && sets[strings.ToLower(name[:i])] && sets[strings.ToLower(name[i+1:])] {
			if pair != nil {
				return whole
			}
			pair = []string{name[:i], name[i+1:]}
		}
	}
	if pair != nil {
		return pair
	}
	return whole
}

func catalogForBuild(root, term, format string) (main, side []catalogCard, source string) {
	if root == "" {
		return nil, nil, ""
	}
	// Match the archetype as a whole. Only use a variant when it is a known
	// name for the same engine; substring matches can pick unrelated hybrids.
	wanted := strings.ToLower(strings.TrimSpace(term))
	variant := map[string]string{"swordsoul": "swordsoul tenyi", "blackwing": "blackwings", "cyberse": "@ignister", "cyberse combo": "@ignister"}[wanted]
	for _, dir := range []string{"runtime/sidecars/edopbot/data", "sidecars/edopbot/data", "config"} {
		path := filepath.Join(root, dir, "deck_types.json")
		var catalog struct {
			Date     string           `json:"generated_at"`
			Profiles []catalogProfile `json:"deck_types"`
		}
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &catalog) != nil {
			continue
		}
		var match *catalogProfile
		for i := range catalog.Profiles {
			p := &catalog.Profiles[i]
			if strings.EqualFold(p.Name, wanted) {
				match = p
				break
			}
			if variant != "" && strings.EqualFold(p.Name, variant) {
				match = p
			}
		}
		if match == nil {
			continue
		}
		switch format {
		case "ocg":
			main, side = match.OCG, match.OCGSide
		case "tcg":
			main, side = match.TCG, match.TCGSide
		case "md":
			main = match.MD
		}
		if len(main) > 0 {
			return main, side, fmt.Sprintf("%s · %s · EDOPBot catalog %s", match.Name, strings.ToUpper(format), catalog.Date)
		}
	}
	return nil, nil, ""
}

// Build around frequently played engine pieces first. Typical copy counts are
// ceilings, so a searchable one-of stays a one-of when other cards are banned.
func catalogBuild(term, format string, db *CardDB, bl *Banlist, targetMain, targetSide int) (*Deck, string) {
	cards, side, source := catalogForBuild(db.Root, term, format)
	if len(cards) == 0 {
		return nil, ""
	}
	sets := resolveTermSetcodes(term, db, true)
	low := strings.ToLower(term)
	weights := make(map[uint32]int)
	var main, extra []catalogCard
	eligible := func(item catalogCard) bool {
		c := db.Cards[item.ID]
		return item.Rate > 0 && item.Rate <= 100 && item.Copies > 0 && c != nil && !c.IsRush() && c.Type&TypeToken == 0 && legalMaxCopiesCard(c, bl) > 0
	}
	for _, item := range cards {
		if !eligible(item) {
			continue
		}
		c := db.Cards[item.ID]
		weight := int(item.Rate * 10)
		if matches, _ := cardMatchesArchetypeTerm(c, low, sets, true); matches {
			weight += 100
		}
		weights[item.ID] = weight
		if c.IsExtra() {
			extra = append(extra, item)
		} else {
			main = append(main, item)
		}
	}
	slices.SortStableFunc(main, func(a, b catalogCard) int { return weights[b.ID] - weights[a.ID] })
	d := &Deck{Name: SanitizeDeckName(term)}
	add := func(section *[]uint32, item catalogCard, limit int) {
		maxCopies := min(item.Copies, legalMaxCopies(item.ID, db, bl))
		for len(*section) < limit && d.CountCopies(db, item.ID) < maxCopies {
			*section = append(*section, item.ID)
		}
	}
	for _, item := range main {
		if item.Rate >= 30 {
			add(&d.Main, item, targetMain)
		}
	}
	// Sparse or stale profiles must not turn an unrelated handful of staples
	// into an entire deck. Let the native archetype search handle these cases.
	if len(d.Main) < targetMain*2/3 {
		return nil, ""
	}
	for _, item := range main {
		add(&d.Main, item, targetMain)
	}
	for _, list := range [][]uint32{handtrapPackageCodes, antiHTPackageCodes, breakerPackageCodes} {
		for _, id := range list {
			if weights[id] == 0 {
				add(&d.Main, catalogCard{ID: id, Copies: 2}, targetMain)
			}
		}
	}
	if len(d.Main) != targetMain {
		return nil, ""
	}
	hands := openingDeals(len(d.Main))
	strategy := strategyFor(d.Main, db, nil)
	// Resolve direct summons before considering overlay requirements such as
	// Exosisters Magnifica. Reserve space for commonly played payoffs.
	slices.SortStableFunc(extra, func(a, b catalogCard) int { return weights[b.ID] - weights[a.ID] })
	for _, threshold := range []float64{50, 0} {
		for range 2 {
			for _, item := range extra {
				if item.Rate < threshold || d.CountCopies(db, item.ID) > 0 {
					continue
				}
				if _, why := strategy.materialScore(db.Cards[item.ID], d.Extra); why == "" {
					add(&d.Extra, item, 15)
				}
			}
		}
	}
	FillExtraDeck(d, db, bl, ConstraintNone)
	refineCatalogSlots(d, db, bl, main, weights, hands)
	targetSide = min(15, max(0, targetSide))
	slices.SortStableFunc(side, func(a, b catalogCard) int { return int(10*b.Rate) - int(10*a.Rate) })
	coverSideMatchups(d, db, bl, targetSide, side)
	for _, item := range side {
		if eligible(item) {
			add(&d.Side, item, targetSide)
		}
	}
	fillSideStaples(d, db, bl, targetSide)
	if !ValidateDeck(d, db, bl).Legal {
		return nil, ""
	}
	d.SortDeck(db)
	return d, fmt.Sprintf("Native Auto-Build (Competitive)\n%s\nMain: %d · Extra: %d · Side: %d", source, len(d.Main), len(d.Extra), len(d.Side))
}

// Compare flexible slots using identical deals. Preserve the established core
// unless a required target is missing, and never go over the observed ratios.
func refineCatalogSlots(d *Deck, db *CardDB, bl *Banlist, pool []catalogCard, weights map[uint32]int, hands []uint64) {
	var analysis buildAnalysis
	extra := analysis.strategyFor(d.Extra, db, nil)
	for range 3 {
		s := analysis.strategyFor(d.Main, db, hands)
		s.extra = extra
		base := s.openings()
		cut, lowest := -1, 650
		for i, id := range d.Main {
			weight := weights[id]
			if s.engine(db.Cards[id], i).missing != "" {
				weight -= 1200
			}
			if weight < lowest {
				cut, lowest = i, weight
			}
		}
		if cut < 0 {
			return
		}
		old := d.Main[cut]
		best, gain := old, 0
		tried := 0
		for _, item := range pool {
			if d.CountCopies(db, item.ID) >= min(item.Copies, legalMaxCopies(item.ID, db, bl)) || deckCopyID(db, item.ID) == deckCopyID(db, old) {
				continue
			}
			d.Main[cut] = item.ID
			alt := analysis.strategyFor(d.Main, db, hands)
			alt.extra = s.extra
			trial := alt.openings()
			d.Main[cut] = old
			delta := (base.dead-trial.dead)*len(hands) + trial.playable - base.playable + trial.covered - base.covered + (weights[item.ID]-weights[old])/2
			if trial.dead <= base.dead && delta > gain && !s.losesRoute(*alt, d.Extra) {
				best, gain = item.ID, delta
			}
			tried++
			if tried == 6 {
				break
			}
		}
		if best == old {
			return
		}
		d.Main[cut] = best
	}
}
