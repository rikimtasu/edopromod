package data

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// BanlistDiffEntry represents a single card whose copy limit changed between two banlists.
type BanlistDiffEntry struct {
	Code          uint32
	Name          string
	OldLimit      int // 0=Forbidden, 1=Limited, 2=Semi-Limited, 3=Unlimited
	NewLimit      int
	InCurrentDeck bool
}

// BanlistDiffReport groups all limit changes between an older and newer banlist.
type BanlistDiffReport struct {
	OldName      string
	NewName      string
	Forbidden    []BanlistDiffEntry // moved to 0
	Limited      []BanlistDiffEntry // moved to 1
	SemiLimited  []BanlistDiffEntry // moved to 2
	Unlimited    []BanlistDiffEntry // moved to 3 (freed)
	TotalChanges int
	DeckImpacted int
}

// CompareBanlists computes card-by-card limit differences from oldBL to newBL.
// If deck is non-nil, entries present in Main, Extra, or Side are flagged with InCurrentDeck
// and sorted to the top of each section.
func CompareBanlists(oldBL, newBL *Banlist, db *CardDB, deck *Deck, preferOCG bool) *BanlistDiffReport {
	rep := &BanlistDiffReport{}
	if oldBL != nil {
		rep.OldName = oldBL.Name
	}
	if newBL != nil {
		rep.NewName = newBL.Name
	}

	// Build deck membership set (including canonical alias IDs).
	deckCodes := make(map[uint32]bool)
	if deck != nil {
		addCodes := func(codes []uint32) {
			for _, code := range codes {
				deckCodes[code] = true
				if db != nil {
					if c := db.Cards[code]; c != nil && c.Alias != 0 {
						deckCodes[c.Alias] = true
					}
				}
			}
		}
		addCodes(deck.Main)
		addCodes(deck.Extra)
		addCodes(deck.Side)
	}

	// Union of all restricted card IDs in either banlist.
	allCodes := make(map[uint32]struct{})
	if oldBL != nil {
		for code := range oldBL.Limits {
			allCodes[code] = struct{}{}
		}
	}
	if newBL != nil {
		for code := range newBL.Limits {
			allCodes[code] = struct{}{}
		}
	}

	limitIn := func(bl *Banlist, code uint32) int {
		if bl == nil {
			return 3
		}
		if v, ok := bl.Limits[code]; ok {
			return v
		}
		if bl.Whitelist {
			return 0
		}
		return 3
	}

	for code := range allCodes {
		oldLim := limitIn(oldBL, code)
		newLim := limitIn(newBL, code)
		if oldLim == newLim {
			continue
		}

		name := fmt.Sprintf("#%d", code)
		inDeck := deckCodes[code]
		if db != nil {
			if c := db.Cards[code]; c != nil {
				if preferOCG && c.NameJA != "" {
					name = c.NameJA
				} else if c.Name != "" {
					name = c.Name
				} else if c.NameJA != "" {
					name = c.NameJA
				}
				if !inDeck && c.Alias != 0 && deckCodes[c.Alias] {
					inDeck = true
				}
			}
		}

		entry := BanlistDiffEntry{
			Code:          code,
			Name:          name,
			OldLimit:      oldLim,
			NewLimit:      newLim,
			InCurrentDeck: inDeck,
		}
		rep.TotalChanges++
		if inDeck {
			rep.DeckImpacted++
		}

		switch newLim {
		case 0:
			rep.Forbidden = append(rep.Forbidden, entry)
		case 1:
			rep.Limited = append(rep.Limited, entry)
		case 2:
			rep.SemiLimited = append(rep.SemiLimited, entry)
		default:
			rep.Unlimited = append(rep.Unlimited, entry)
		}
	}

	sortEntries := func(list []BanlistDiffEntry) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].InCurrentDeck != list[j].InCurrentDeck {
				return list[i].InCurrentDeck
			}
			li, lj := strings.ToLower(list[i].Name), strings.ToLower(list[j].Name)
			if li != lj {
				return li < lj
			}
			return list[i].Code < list[j].Code
		})
	}
	sortEntries(rep.Forbidden)
	sortEntries(rep.Limited)
	sortEntries(rep.SemiLimited)
	sortEntries(rep.Unlimited)

	return rep
}

// FilterBanlistDiff returns a filtered view of rep matching query (card name or ID)
// and optionally restricting to cards in the active deck.
func FilterBanlistDiff(rep *BanlistDiffReport, query string, onlyDeck bool) *BanlistDiffReport {
	if rep == nil {
		return &BanlistDiffReport{}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" && !onlyDeck {
		return rep
	}

	out := &BanlistDiffReport{
		OldName: rep.OldName,
		NewName: rep.NewName,
	}
	match := func(e BanlistDiffEntry) bool {
		if onlyDeck && !e.InCurrentDeck {
			return false
		}
		if q == "" {
			return true
		}
		if strings.Contains(strings.ToLower(e.Name), q) {
			return true
		}
		return strings.Contains(strconv.FormatUint(uint64(e.Code), 10), q)
	}
	filterList := func(src []BanlistDiffEntry) []BanlistDiffEntry {
		var dst []BanlistDiffEntry
		for _, e := range src {
			if match(e) {
				dst = append(dst, e)
				out.TotalChanges++
				if e.InCurrentDeck {
					out.DeckImpacted++
				}
			}
		}
		return dst
	}

	out.Forbidden = filterList(rep.Forbidden)
	out.Limited = filterList(rep.Limited)
	out.SemiLimited = filterList(rep.SemiLimited)
	out.Unlimited = filterList(rep.Unlimited)
	return out
}
