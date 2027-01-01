package data

import (
	"fmt"
	"slices"
	"strings"
)

// Ordered fallback recommendations. Format-specific catalog recommendations
// take precedence within each group. The groups can overlap (Evenly Matched).
var sideMatchups = []struct {
	id, name, notes string
	first           bool
	answers         []uint32
}{
	{"swarm", "Summon-heavy combos", "Interrupt a search or a sequence of summons before the opponent establishes a board.", false, []uint32{27204311, 94145021, 42141493, 23434538}},
	{"grave", "Graveyard engines", "Disrupt a key graveyard effect or remove its target. Bystials need a LIGHT or DARK monster.", true, []uint32{24508238, 73642296, 67750322, 33854624, 6637331, 91800273}},
	{"backrow", "Backrow control", "Remove continuous effects or force out set cards before committing the engine.", false, []uint32{18144506, 8267140, 14532163, 15693423, 43898403, 23002292}},
	{"board", "Established monster boards", "Disable or clear opposing monsters before starting your combo.", false, []uint32{54693926, 24299458, 15693423, 14532163, 53129443}},
}

func usesGraveyard(d *Deck, db *CardDB) bool {
	n := 0
	for _, id := range d.Main {
		text := cardLowerText(db.Cards[id])
		if strings.Contains(text, "your gy") || strings.Contains(text, "your graveyard") || strings.Contains(text, "sent to the gy") {
			n++
		}
	}
	return n >= 6
}

// Fill gaps across matchups before spending the remaining slots on staples.
// Never remove pre-existing cards, or exceed the observed copy count of a
// catalog card. Small requested Side Decks keep their catalog ordering.
func coverSideMatchups(d *Deck, db *CardDB, bl *Banlist, target int, catalog []catalogCard) {
	if target < 8 || len(d.Side) >= target || HasRushCards(d, db) || isRushBanlist(bl) {
		return
	}
	grave := usesGraveyard(d, db)
	for level := 1; level <= 2; level++ {
		for _, m := range sideMatchups {
			if len(d.Side) >= target {
				return
			}
			have := 0
			for _, id := range m.answers {
				have += d.CountCopies(db, id)
			}
			if have >= level {
				continue
			}
			var pool []catalogCard
			seen := map[uint32]bool{}
			for _, item := range catalog {
				if item.Rate > 0 && item.Rate <= 100 && item.Copies > 0 && slices.Contains(m.answers, deckCopyID(db, item.ID)) {
					pool = append(pool, item)
					seen[deckCopyID(db, item.ID)] = true
				}
			}
			for _, id := range m.answers {
				if !seen[id] {
					pool = append(pool, catalogCard{ID: id, Copies: 2})
				}
			}
			for _, item := range pool {
				c := db.Cards[item.ID]
				if c == nil || c.IsExtra() || c.IsRush() || c.Type&TypeToken != 0 || grave && c.CanonicalID() == 91800273 {
					continue
				}
				if d.CountCopies(db, item.ID) < min(item.Copies, legalMaxCopiesCard(c, bl)) {
					d.Side = append(d.Side, item.ID)
					break
				}
			}
		}
	}
}

// Matchup plans use only the player's actual Side Deck. Test cumulative
// changes in physical slots so a later swap cannot break an earlier one.
func matchupSidePlans(d *Deck, db *CardDB, roleOf func(uint32) CardRole) []SideMatchupPlan {
	if db == nil || !ValidateDeck(d, db, nil).Legal || HasRushCards(d, db) {
		return nil
	}
	var analysis buildAnalysis
	hands := openingDeals(len(d.Main))
	base := analysis.strategyFor(d.Main, db, hands)
	base.extra = analysis.strategyFor(d.Extra, db, nil)
	before := base.openings()
	grave := usesGraveyard(d, db)
	var plans []SideMatchupPlan
	for _, m := range sideMatchups {
		plan := SideMatchupPlan{ID: "auto_vs_" + m.id, Name: "Vs. " + m.name, Notes: m.notes, GoFirst: m.first}
		trial := d.Clone()
		var cuts []int
		for slot, id := range d.Main {
			role := roleOf(id)
			if role != RoleHandtrap && role != RoleBoardbreaker || slices.Contains(m.answers, deckCopyID(db, id)) || base.engine(db.Cards[id], slot).starter {
				continue
			}
			cuts = append(cuts, slot)
		}
		for _, in := range d.Side {
			if len(plan.SideIn) >= 3 || len(cuts) == 0 {
				break
			}
			if !slices.Contains(m.answers, deckCopyID(db, in)) || grave && deckCopyID(db, in) == 91800273 || db.Cards[in].IsExtra() {
				continue
			}
			for j, slot := range cuts {
				old := trial.Main[slot]
				trial.Main[slot] = in
				next := analysis.strategyFor(trial.Main, db, hands)
				next.extra = base.extra
				after := next.openings()
				if after.dead > before.dead || after.playable < before.playable || CheckBuildTargets(trial, db) != nil || base.losesRoute(*next, trial.Extra) {
					trial.Main[slot] = old
					continue
				}
				plan.SideOut = append(plan.SideOut, old)
				plan.SideIn = append(plan.SideIn, in)
				cuts = slices.Delete(cuts, j, j+1)
				break
			}
		}
		if len(plan.SideIn) > 0 {
			plans = append(plans, plan)
		}
	}
	return plans
}

func sideCoverage(d *Deck, db *CardDB) string {
	var counts []string
	for _, m := range sideMatchups {
		n := 0
		for _, id := range d.Side {
			if slices.Contains(m.answers, deckCopyID(db, id)) {
				n++
			}
		}
		counts = append(counts, fmt.Sprintf("%s: %d", m.name, n))
	}
	return "Side Deck counters (overlap possible) · " + strings.Join(counts, " · ")
}
