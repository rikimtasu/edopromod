package duel

import (
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// PileZone identifies a searchable duel card pile.
type PileZone string

const (
	PileZoneGrave   PileZone = "GY"
	PileZoneRemoved PileZone = "BANISHED"
	PileZoneExtra   PileZone = "EXTRA"
	PileZoneCustom  PileZone = "CUSTOM"
)

// PileCards returns the live FieldCard slice for a player (0=You, 1=Opponent) and zone.
func PileCards(st *DuelState, player int, zone PileZone) []*FieldCard {
	if st == nil || player < 0 || player > 1 {
		return nil
	}
	switch zone {
	case PileZoneGrave:
		return st.Grave[player]
	case PileZoneRemoved:
		return st.Removed[player]
	case PileZoneExtra:
		return st.Extra[player]
	default:
		return nil
	}
}

// FilterPileCards filters a pile of duel FieldCards by case-insensitive card name/effect/code query
// and card category ("ALL", "MONSTER", "SPELL", "TRAP").
func FilterPileCards(cards []*FieldCard, db *data.CardDB, query string, typeFilter string) []*FieldCard {
	q := strings.ToLower(strings.TrimSpace(query))
	tf := strings.ToUpper(strings.TrimSpace(typeFilter))
	if tf == "" {
		tf = "ALL"
	}

	out := make([]*FieldCard, 0, len(cards))
	for _, fc := range cards {
		if fc == nil {
			continue
		}
		if fc.Code == 0 {
			// Face-down unknown cards are shown only when no query or type filter is active.
			if q == "" && tf == "ALL" {
				out = append(out, fc)
			}
			continue
		}

		var c *data.Card
		if db != nil {
			c = db.Cards[fc.Code]
		}

		if tf != "ALL" {
			if c == nil {
				continue
			}
			switch tf {
			case "MONSTER":
				if !c.IsMonster() {
					continue
				}
			case "SPELL":
				if !c.IsSpell() {
					continue
				}
			case "TRAP":
				if !c.IsTrap() {
					continue
				}
			}
		}

		if q != "" {
			matched := strings.Contains(strconv.FormatUint(uint64(fc.Code), 10), q)
			if !matched && c != nil {
				if strings.Contains(strings.ToLower(c.Name), q) ||
					strings.Contains(strings.ToLower(c.NameEN), q) ||
					strings.Contains(strings.ToLower(c.NameJA), q) ||
					strings.Contains(strings.ToLower(c.NameZH), q) ||
					strings.Contains(strings.ToLower(c.Desc), q) ||
					strings.Contains(strings.ToLower(c.DescEN), q) ||
					strings.Contains(strings.ToLower(c.DescJA), q) ||
					strings.Contains(strings.ToLower(c.SearchFold), q) {
					matched = true
				}
			}
			if !matched {
				continue
			}
		}

		out = append(out, fc)
	}
	return out
}
