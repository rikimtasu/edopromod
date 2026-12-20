package data

import (
	"fmt"
	"sort"
)

// DeckDiffEntry describes a copy-count difference for one card between Deck A and Deck B.
type DeckDiffEntry struct {
	Code   uint32
	Name   string
	CountA int
	CountB int
	Delta  int // CountB - CountA
}

// DeckDiffSection groups added, removed, and copy-count-changed cards within Main, Extra, or Side.
type DeckDiffSection struct {
	Added     []DeckDiffEntry
	Removed   []DeckDiffEntry
	Changed   []DeckDiffEntry
	Unchanged int
}

// DeckDiffResult summarizes all differences between two decks across Main, Extra, and Side.
type DeckDiffResult struct {
	DeckAName    string
	DeckBName    string
	Main         DeckDiffSection
	Extra        DeckDiffSection
	Side         DeckDiffSection
	TotalChanges int
}

// CompareDecks computes exact card additions, removals, and copy-count deltas from deckA to deckB.
func CompareDecks(deckA, deckB *Deck, db *CardDB) DeckDiffResult {
	var res DeckDiffResult
	if deckA != nil {
		res.DeckAName = deckA.Name
	}
	if deckB != nil {
		res.DeckBName = deckB.Name
	}
	var mainA, extraA, sideA []uint32
	var mainB, extraB, sideB []uint32
	if deckA != nil {
		mainA, extraA, sideA = deckA.Main, deckA.Extra, deckA.Side
	}
	if deckB != nil {
		mainB, extraB, sideB = deckB.Main, deckB.Extra, deckB.Side
	}

	res.Main = diffSection(mainA, mainB, db)
	res.Extra = diffSection(extraA, extraB, db)
	res.Side = diffSection(sideA, sideB, db)
	res.TotalChanges = len(res.Main.Added) + len(res.Main.Removed) + len(res.Main.Changed) +
		len(res.Extra.Added) + len(res.Extra.Removed) + len(res.Extra.Changed) +
		len(res.Side.Added) + len(res.Side.Removed) + len(res.Side.Changed)
	return res
}

func diffSection(listA, listB []uint32, db *CardDB) DeckDiffSection {
	cntA := map[uint32]int{}
	cntB := map[uint32]int{}
	allCodes := map[uint32]struct{}{}
	for _, c := range listA {
		cntA[c]++
		allCodes[c] = struct{}{}
	}
	for _, c := range listB {
		cntB[c]++
		allCodes[c] = struct{}{}
	}

	var sec DeckDiffSection
	for code := range allCodes {
		a := cntA[code]
		b := cntB[code]
		if a == b {
			sec.Unchanged += a
			continue
		}
		name := fmt.Sprintf("#%d", code)
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Name != "" {
				name = c.Name
			}
		}
		entry := DeckDiffEntry{
			Code:   code,
			Name:   name,
			CountA: a,
			CountB: b,
			Delta:  b - a,
		}
		switch {
		case a == 0 && b > 0:
			sec.Added = append(sec.Added, entry)
		case a > 0 && b == 0:
			sec.Removed = append(sec.Removed, entry)
		default:
			sec.Changed = append(sec.Changed, entry)
		}
	}

	sortEntries := func(s []DeckDiffEntry) {
		sort.Slice(s, func(i, j int) bool {
			if s[i].Name != s[j].Name {
				return s[i].Name < s[j].Name
			}
			return s[i].Code < s[j].Code
		})
	}
	sortEntries(sec.Added)
	sortEntries(sec.Removed)
	sortEntries(sec.Changed)
	return sec
}
