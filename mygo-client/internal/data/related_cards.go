package data

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// RelatedCard represents a card related to a target card via archetype setcode,
// effect text cross-references, or local .ydk deck co-occurrence.
type RelatedCard struct {
	Card        *Card
	Score       int
	Reason      string // short human-readable badge (e.g., "In 4 decks", "Same Archetype", "Mentioned in text")
	CoDeckCount int
	SameArch    bool
	TextRef     bool
}

type coOccurrenceCache struct {
	mu       sync.RWMutex
	root     string
	deckCnt  int
	cardDeck map[uint32]map[string]struct{}
}

var relatedDeckCache coOccurrenceCache

// InvalidateRelatedCardsCache clears the cached .ydk co-occurrence index (e.g. after saving a deck).
func InvalidateRelatedCardsCache() {
	relatedDeckCache.mu.Lock()
	relatedDeckCache.root = ""
	relatedDeckCache.deckCnt = 0
	relatedDeckCache.cardDeck = nil
	relatedDeckCache.mu.Unlock()
}

func getCoOccurrenceMap(root string) map[uint32]map[string]struct{} {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	names := ListDecks(root)
	relatedDeckCache.mu.RLock()
	if relatedDeckCache.root == root && relatedDeckCache.deckCnt == len(names) && relatedDeckCache.cardDeck != nil {
		m := relatedDeckCache.cardDeck
		relatedDeckCache.mu.RUnlock()
		return m
	}
	relatedDeckCache.mu.RUnlock()

	idx := make(map[uint32]map[string]struct{}, 512)
	for _, name := range names {
		d, err := LoadDeck(filepath.Join(DeckDir(root), name+".ydk"))
		if err != nil || d == nil {
			continue
		}
		seenInDeck := make(map[uint32]struct{}, len(d.Main)+len(d.Extra)+len(d.Side))
		for _, id := range d.Main {
			seenInDeck[id] = struct{}{}
		}
		for _, id := range d.Extra {
			seenInDeck[id] = struct{}{}
		}
		for _, id := range d.Side {
			seenInDeck[id] = struct{}{}
		}
		for id := range seenInDeck {
			if idx[id] == nil {
				idx[id] = make(map[string]struct{})
			}
			idx[id][name] = struct{}{}
		}
	}

	relatedDeckCache.mu.Lock()
	relatedDeckCache.root = root
	relatedDeckCache.deckCnt = len(names)
	relatedDeckCache.cardDeck = idx
	relatedDeckCache.mu.Unlock()
	return idx
}

func extractSetcodes(raw uint64) []uint16 {
	if raw == 0 {
		return nil
	}
	var out []uint16
	for shift := uint(0); shift < 64; shift += 16 {
		sc := uint16((raw >> shift) & 0xffff)
		if sc != 0 {
			out = append(out, sc)
		}
	}
	return out
}

func shareSetcode(a, b []uint16) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, sa := range a {
		baseA := sa & 0x0fff
		for _, sb := range b {
			if sa == sb || (baseA != 0 && (sb&0x0fff) == baseA) {
				return true
			}
		}
	}
	return false
}

// extractQuotedNames pulls double-quoted card/archetype names from Yu-Gi-Oh! PSCT text.
func extractQuotedNames(desc string) []string {
	if desc == "" {
		return nil
	}
	var out []string
	seen := make(map[string]struct{})
	for i := 0; i < len(desc); i++ {
		if desc[i] != '"' {
			continue
		}
		j := strings.IndexByte(desc[i+1:], '"')
		if j < 0 {
			break
		}
		quoted := strings.TrimSpace(desc[i+1 : i+1+j])
		i = i + 1 + j
		if len(quoted) < 3 || len(quoted) > 64 {
			continue
		}
		low := strings.ToLower(quoted)
		if _, ok := seen[low]; !ok {
			seen[low] = struct{}{}
			out = append(out, low)
		}
	}
	return out
}

// FindRelatedCards discovers cards related to target using 100% local signals:
//  1. Local .ydk deck co-occurrence (cards frequently played together in your decks)
//  2. Archetype Setcode overlap (exact or base archetype match)
//  3. Effect text cross-references (target mentions candidate by name, or candidate mentions target)
func FindRelatedCards(db *CardDB, root string, target *Card, limit int) []RelatedCard {
	if db == nil || target == nil {
		return nil
	}
	if limit <= 0 {
		limit = 12
	}
	targetCanon := target.CanonicalID()
	targetSets := extractSetcodes(target.Setcode)
	targetNameLow := strings.ToLower(strings.TrimSpace(target.Name))
	targetQuotes := extractQuotedNames(target.Desc)
	if len(targetQuotes) == 0 && target.DescEN != "" {
		targetQuotes = extractQuotedNames(target.DescEN)
	}

	// 1. Co-occurrence counts across local .ydk decks.
	coCounts := make(map[uint32]int)
	if idx := getCoOccurrenceMap(root); idx != nil {
		targetDecks := idx[target.ID]
		if len(targetDecks) == 0 && targetCanon != target.ID {
			targetDecks = idx[targetCanon]
		}
		if len(targetDecks) > 0 {
			for otherID, otherDecks := range idx {
				if otherID == target.ID || otherID == targetCanon {
					continue
				}
				shared := 0
				for dn := range targetDecks {
					if _, ok := otherDecks[dn]; ok {
						shared++
					}
				}
				if shared > 0 {
					coCounts[otherID] = shared
				}
			}
		}
	}

	type acc struct {
		card         *Card
		score        int
		coDecks      int
		sameArch     bool
		textRef      bool
		exactMention bool
	}
	byCanon := make(map[uint32]*acc, 64)

	for _, c := range db.Sorted {
		if c == nil || c.ID == target.ID || c.CanonicalID() == targetCanon {
			continue
		}
		// Skip Tokens
		if c.Type&TypeToken != 0 {
			continue
		}
		co := coCounts[c.ID]
		sameArch := shareSetcode(targetSets, extractSetcodes(c.Setcode))

		textRef := false
		exactMention := false
		cNameLow := strings.ToLower(strings.TrimSpace(c.Name))
		for _, q := range targetQuotes {
			if cNameLow == q {
				textRef = true
				exactMention = true
				break
			}
			if len(q) >= 4 && strings.Contains(cNameLow, q) {
				textRef = true
			}
		}
		if !textRef && len(targetNameLow) >= 4 {
			cDesc := strings.ToLower(c.Desc)
			if cDesc == "" {
				cDesc = strings.ToLower(c.DescEN)
			}
			if strings.Contains(cDesc, `"`+targetNameLow+`"`) {
				textRef = true
				exactMention = true
			}
		}

		if co == 0 && !sameArch && !textRef {
			continue
		}

		score := 0
		if co > 0 {
			score += 35 + co*15
		}
		if exactMention {
			score += 45
		} else if textRef {
			score += 22
		}
		if sameArch {
			score += 28
		}

		canon := c.CanonicalID()
		if prev, exists := byCanon[canon]; !exists || score > prev.score {
			byCanon[canon] = &acc{
				card:         c,
				score:        score,
				coDecks:      co,
				sameArch:     sameArch,
				textRef:      textRef,
				exactMention: exactMention,
			}
		}
	}

	out := make([]RelatedCard, 0, len(byCanon))
	for _, a := range byCanon {
		reason := ""
		switch {
		case a.coDecks > 0 && a.sameArch:
			reason = fmt.Sprintf("Archetype · %d deck(s)", a.coDecks)
		case a.coDecks > 0:
			if a.coDecks == 1 {
				reason = "In 1 deck"
			} else {
				reason = fmt.Sprintf("In %d decks", a.coDecks)
			}
		case a.exactMention:
			reason = "Named Synergy"
		case a.sameArch && a.textRef:
			reason = "Archetype · Text Ref"
		case a.sameArch:
			reason = "Same Archetype"
		default:
			reason = "Text Synergy"
		}
		out = append(out, RelatedCard{
			Card:        a.card,
			Score:       a.score,
			Reason:      reason,
			CoDeckCount: a.coDecks,
			SameArch:    a.sameArch,
			TextRef:     a.textRef,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].CoDeckCount != out[j].CoDeckCount {
			return out[i].CoDeckCount > out[j].CoDeckCount
		}
		return strings.ToLower(out[i].Card.Name) < strings.ToLower(out[j].Card.Name)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
