package data

import (
	"fmt"
	"sort"
	"strings"
)

// CardViolation represents a banlist / copy-limit violation for one canonical card.
type CardViolation struct {
	CardID uint32
	Name   string
	Count  int
	Limit  int
}

// DeckValidation summarizes deck-size and banlist legality checks.
type DeckValidation struct {
	Legal          bool
	MainCount      int
	ExtraCount     int
	SideCount      int
	SizeIssues     []string
	CardViolations []CardViolation
}

// IssueCount returns the total number of size + banlist violations.
func (v *DeckValidation) IssueCount() int {
	if v == nil {
		return 0
	}
	return len(v.SizeIssues) + len(v.CardViolations)
}

// DeckCardPool counts Rush Duel cards and standard OCG/TCG cards across Main, Extra, and Side.
func DeckCardPool(d *Deck, db *CardDB) (rushCount, standardCount int) {
	if d == nil {
		return 0, 0
	}
	countSlice := func(ids []uint32) {
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if db != nil {
				if c := db.Cards[id]; c != nil {
					if c.IsRush() {
						rushCount++
					} else {
						standardCount++
					}
					continue
				}
			}
			if isRushCardID(id) {
				rushCount++
			} else {
				standardCount++
			}
		}
	}
	countSlice(d.Main)
	countSlice(d.Extra)
	countSlice(d.Side)
	return rushCount, standardCount
}

// IsRushDeck reports whether d contains Rush Duel cards and no standard OCG/TCG cards.
func IsRushDeck(d *Deck, db *CardDB) bool {
	rush, std := DeckCardPool(d, db)
	return rush > 0 && std == 0
}

// HasRushCards reports whether d contains any Rush Duel cards.
func HasRushCards(d *Deck, db *CardDB) bool {
	rush, _ := DeckCardPool(d, db)
	return rush > 0
}

// ValidateDeckFormatMatch verifies that d does not mix Rush Duel and OCG/TCG cards
// and matches the requested duel format ("rush" vs OCG/TCG/MD/GOAT/Edison).
func ValidateDeckFormatMatch(side string, d *Deck, db *CardDB, format string) error {
	if d == nil {
		return nil
	}
	rush, std := DeckCardPool(d, db)
	if rush == 0 && std == 0 {
		return nil
	}
	if side == "" {
		side = "Deck"
	}
	if rush > 0 && std > 0 {
		return fmt.Errorf("%s deck mixes Rush Duel (%d) and OCG/TCG (%d) cards — they cannot be combined", side, rush, std)
	}
	isRushFormat := strings.EqualFold(strings.TrimSpace(format), "rush")
	if isRushFormat && std > 0 {
		return fmt.Errorf("%s deck is a normal OCG/TCG deck and cannot fight in Rush Duel", side)
	}
	if !isRushFormat && rush > 0 {
		return fmt.Errorf("%s deck is a Rush Duel deck and cannot fight normal OCG/TCG decks (switch Format to Rush)", side)
	}
	return nil
}

// ValidateMatchupDecks enforces that neither deck mixes Rush and OCG/TCG cards,
// both match the selected format, and a Rush deck can never face an OCG/TCG deck.
func ValidateMatchupDecks(playerDeck, opponentDeck *Deck, db *CardDB, format string) error {
	if err := ValidateDeckFormatMatch("Player", playerDeck, db, format); err != nil {
		return err
	}
	if opponentDeck != nil {
		if err := ValidateDeckFormatMatch("Opponent", opponentDeck, db, format); err != nil {
			return err
		}
		pRush, pStd := DeckCardPool(playerDeck, db)
		oRush, oStd := DeckCardPool(opponentDeck, db)
		if (pRush > 0 && oStd > 0) || (pStd > 0 && oRush > 0) {
			return fmt.Errorf("Rush Duel decks cannot fight normal OCG/TCG decks")
		}
	}
	return nil
}

// ValidateDeck checks Main (40-60), Extra (<=15), Side (<=15), zone placement,
// Rush vs OCG/TCG separation, disallowed Token/Skill/unknown cards, and copy limits against bl.
func ValidateDeck(d *Deck, db *CardDB, bl *Banlist) *DeckValidation {
	res := &DeckValidation{Legal: false}
	if d == nil {
		res.SizeIssues = append(res.SizeIssues, "No deck loaded")
		return res
	}
	res.MainCount = len(d.Main)
	res.ExtraCount = len(d.Extra)
	res.SideCount = len(d.Side)

	if res.MainCount < 40 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Main %d/40", res.MainCount))
	} else if res.MainCount > 60 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Main %d/60", res.MainCount))
	}
	if res.ExtraCount > 15 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Extra %d/15", res.ExtraCount))
	}
	if res.SideCount > 15 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Side %d/15", res.SideCount))
	}

	const typeSkill uint32 = 0x8000000
	hasDB := db != nil && len(db.Cards) > 0

	type cardBucket struct {
		sampleID uint32
		name     string
		count    int
		limit    int
	}
	counts := make(map[uint32]cardBucket, len(d.Main)+len(d.Extra)+len(d.Side))
	extraInMain := 0
	mainInExtra := 0
	legendMonsters := 0
	legendSpells := 0
	legendTraps := 0

	tally := func(ids []uint32, zone string) {
		for _, id := range ids {
			canon := id
			var c *Card
			if hasDB {
				c = db.Cards[id]
				if c != nil {
					canon = c.CanonicalID()
					if c.IsLegend() {
						if (zone == "main" || zone == "extra") && c.IsMonster() {
							legendMonsters++
						} else if zone == "main" && c.IsSpell() {
							legendSpells++
						} else if zone == "main" && c.IsTrap() {
							legendTraps++
						}
					}
				}
			}
			b, ok := counts[canon]
			if ok {
				if hasDB && c != nil && c.Type&TypeToken == 0 && c.Type&typeSkill == 0 {
					if zone == "main" && c.IsExtra() {
						extraInMain++
					} else if zone == "extra" && !c.IsExtra() {
						mainInExtra++
					}
					if c.IsLegend() && b.limit > 1 {
						b.limit = 1
					}
					if bl != nil {
						if lim := bl.LimitOf(c); lim < b.limit {
							b.limit = lim
						}
					}
				}
				b.count++
				counts[canon] = b
				continue
			}
			var name string
			lim := 3
			if hasDB {
				if c == nil {
					name = fmt.Sprintf("Unknown card #%d", id)
					lim = 0
				} else {
					if c.Name != "" {
						name = c.Name
					} else {
						name = fmt.Sprintf("#%d", id)
					}
					if c.Type&TypeToken != 0 {
						name = name + " (Token)"
						lim = 0
					} else if c.Type&typeSkill != 0 {
						name = name + " (Skill)"
						lim = 0
					} else {
						if zone == "main" && c.IsExtra() {
							extraInMain++
						} else if zone == "extra" && !c.IsExtra() {
							mainInExtra++
						}
						if c.IsLegend() {
							lim = 1
						}
						if bl != nil {
							if blLim := bl.LimitOf(c); blLim < lim {
								lim = blLim
							}
						}
					}
				}
			} else {
				name = fmt.Sprintf("#%d", id)
			}
			counts[canon] = cardBucket{sampleID: id, name: name, count: 1, limit: lim}
		}
	}
	tally(d.Main, "main")
	tally(d.Extra, "extra")
	tally(d.Side, "side")

	if extraInMain > 0 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("%d Extra Deck card(s) in Main Deck", extraInMain))
	}
	if mainInExtra > 0 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("%d Main Deck card(s) in Extra Deck", mainInExtra))
	}
	if legendMonsters > 1 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Legend Monsters %d/1", legendMonsters))
	}
	if legendSpells > 1 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Legend Spells %d/1", legendSpells))
	}
	if legendTraps > 1 {
		res.SizeIssues = append(res.SizeIssues, fmt.Sprintf("Legend Traps %d/1", legendTraps))
	}
	rushCount, stdCount := DeckCardPool(d, db)
	if rushCount > 0 && stdCount > 0 {
		res.SizeIssues = append(res.SizeIssues, "Cannot mix Rush Duel and OCG/TCG cards in the same deck")
	} else if bl != nil {
		rushBanlist := strings.Contains(strings.ToLower(bl.Name), "rush")
		if rushBanlist && stdCount > 0 {
			res.SizeIssues = append(res.SizeIssues, "OCG/TCG cards cannot be used under a Rush Duel banlist")
		} else if !rushBanlist && rushCount > 0 {
			res.SizeIssues = append(res.SizeIssues, "Rush Duel cards cannot be used under an OCG/TCG banlist")
		}
	}

	for _, b := range counts {
		if b.count > b.limit {
			res.CardViolations = append(res.CardViolations, CardViolation{
				CardID: b.sampleID,
				Name:   b.name,
				Count:  b.count,
				Limit:  b.limit,
			})
		}
	}

	sort.Slice(res.CardViolations, func(i, j int) bool {
		if res.CardViolations[i].Limit != res.CardViolations[j].Limit {
			return res.CardViolations[i].Limit < res.CardViolations[j].Limit
		}
		return res.CardViolations[i].Name < res.CardViolations[j].Name
	})

	res.Legal = len(res.SizeIssues) == 0 && len(res.CardViolations) == 0
	return res
}

// TrimBanlistViolations removes excess copies above the active banlist limit (trimming Side first,
// then Extra, then Main) and returns how many cards were removed.
func TrimBanlistViolations(d *Deck, db *CardDB, bl *Banlist) int {
	if d == nil {
		return 0
	}
	const typeSkill uint32 = 0x8000000
	hasDB := db != nil && len(db.Cards) > 0
	canonAndLimit := func(id uint32) (uint32, int, *Card) {
		canon := id
		lim := 3
		var c *Card
		if hasDB {
			c = db.Cards[id]
			if c == nil {
				return canon, 0, nil
			}
			canon = c.CanonicalID()
			if c.Type&TypeToken != 0 || c.Type&typeSkill != 0 {
				return canon, 0, c
			}
			if c.IsLegend() {
				lim = 1
			}
			if bl != nil {
				if blLim := bl.LimitOf(c); blLim < lim {
					lim = blLim
				}
			}
		}
		return canon, lim, c
	}

	seen := make(map[uint32]int)
	legendMon, legendSpell, legendTrap := 0, 0, 0
	removed := 0
	filterSlice := func(in []uint32, checkLegend bool) []uint32 {
		out := make([]uint32, 0, len(in))
		for _, id := range in {
			canon, lim, c := canonAndLimit(id)
			if seen[canon] >= lim {
				removed++
				continue
			}
			if checkLegend && c != nil && c.IsLegend() {
				if c.IsMonster() {
					if legendMon >= 1 {
						removed++
						continue
					}
					legendMon++
				} else if c.IsSpell() {
					if legendSpell >= 1 {
						removed++
						continue
					}
					legendSpell++
				} else if c.IsTrap() {
					if legendTrap >= 1 {
						removed++
						continue
					}
					legendTrap++
				}
			}
			seen[canon]++
			out = append(out, id)
		}
		return out
	}

	// Preserve Main & Extra first, then Side
	d.Main = filterSlice(d.Main, true)
	d.Extra = filterSlice(d.Extra, true)
	d.Side = filterSlice(d.Side, false)
	return removed
}
