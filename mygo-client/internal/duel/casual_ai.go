package duel

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// EDOPBot and deckopt load a directory of lists keyed by format. Give this
// build its own directory so it cannot change any installed room lists.
func writeSoloBanlist(dir, format string, list *data.Banlist) error {
	label := "OCG"
	switch strings.ToLower(format) {
	case "tcg", "goat", "edison":
		label = "TCG"
	case "md":
		label = "Master Duel"
	}
	return os.WriteFile(filepath.Join(dir, "solo.lflist.conf"), encodeBanlist("Solo "+label, list), 0600)
}

func encodeBanlist(label string, list *data.Banlist) []byte {
	var text strings.Builder
	fmt.Fprintf(&text, "!%s\n", label)
	if list.Whitelist {
		text.WriteString("$whitelist\n")
	}
	ids := make([]uint32, 0, len(list.Limits))
	for id := range list.Limits {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		fmt.Fprintf(&text, "%d %d\n", id, list.Limits[id])
	}
	return []byte(text.String())
}

// CheckSoloBanlist enforces combined copy limits across Main, Extra and Side.
// Solo can still use small practice decks, unlike a tournament room.
func CheckSoloBanlist(side string, deck *data.Deck, db *data.CardDB, list *data.Banlist) error {
	if list == nil || deck == nil {
		return nil
	}
	if db == nil || len(db.Cards) == 0 {
		return fmt.Errorf("cannot check %s without the card database", list.Name)
	}
	if issues := data.ValidateDeck(deck, db, list).CardViolations; len(issues) > 0 {
		v := issues[0]
		return fmt.Errorf("%s deck · %s: %s ×%d (limit %d)", side, list.Name, v.Name, v.Count, v.Limit)
	}
	return nil
}

// competitiveStapleCodes lists high-pressure handtraps, board-breakers, and floodgates
// stripped when Staple-Trimmed Casual AI mode is enabled.
var competitiveStapleCodes = map[uint32]bool{
	14558127: true, // Ash Blossom & Joyous Spring
	23434538: true, // Maxx "C"
	10045474: true, // Infinite Impermanence
	97268402: true, // Effect Veiler
	27204311: true, // Nibiru, the Primal Being
	94145021: true, // Droll & Lock Bird
	59438930: true, // Ghost Ogre & Snow Rabbit
	42141493: true, // Mulcharmy Fuwalos
	84192580: true, // Mulcharmy Purulia
	91800273: true, // Dimension Shifter
	24224830: true, // Called by the Grave
	65681983: true, // Crossout Designator
	25311006: true, // Triple Tactics Talent
	54366836: true, // Triple Tactics Thrust
	24299458: true, // Forbidden Droplet
	54693926: true, // Dark Ruler No More
	15693423: true, // Evenly Matched
	82732705: true, // Skill Drain
	41420027: true, // Solemn Judgment
	40605147: true, // Solemn Strike
	97045737: true, // Dominus Purge
	40366667: true, // Dominus Impulse
	38814750: true, // PSY-Framegear Gamma
	73642296: true, // Ghost Belle & Haunted Mansion
	52038441: true, // Ghost Mourner & Moonlit Chill
}

// IsCompetitiveStaple reports whether a card passcode is a high-pressure tournament staple.
func IsCompetitiveStaple(code uint32) bool {
	return competitiveStapleCodes[code]
}

// TrimCompetitiveStaples returns a casual-friendly clone of `deck` with competitive handtraps
// and floodgate staples removed from Main & Side decks, and backfills the Main Deck back to
// at least 40 cards using extra copies (up to 3x) of the deck's own remaining engine cards.
// Returns the trimmed deck and the number of staple copies removed.
func TrimCompetitiveStaples(deck *data.Deck, db *data.CardDB) (*data.Deck, int) {
	return TrimCompetitiveStaplesWithBanlist(deck, db, nil)
}

// TrimCompetitiveStaplesWithBanlist trims competitive staples like TrimCompetitiveStaples while
// respecting copy limits in `list` (including alias groups and whitelist lists) during backfill.
func TrimCompetitiveStaplesWithBanlist(deck *data.Deck, db *data.CardDB, list *data.Banlist) (*data.Deck, int) {
	if deck == nil {
		return nil, 0
	}
	out := deck.Clone()
	removed := 0

	canonicalCode := func(code uint32) uint32 {
		if db != nil {
			if c := db.Cards[code]; c != nil && c.Alias != 0 && c.Alias != code {
				if base := db.Cards[c.Alias]; base != nil {
					return c.Alias
				}
			}
		}
		return code
	}
	copyLimit := func(code uint32) int {
		if list == nil {
			return 3
		}
		key := canonicalCode(code)
		if lim, ok := list.Limits[key]; ok {
			return lim
		}
		if lim, ok := list.Limits[code]; ok {
			return lim
		}
		if list.Whitelist {
			return 0
		}
		return 3
	}

	keptMain := make([]uint32, 0, len(out.Main))
	counts := make(map[uint32]int, len(out.Main))
	var order []uint32
	for _, code := range out.Main {
		if IsCompetitiveStaple(code) {
			removed++
			continue
		}
		keptMain = append(keptMain, code)
		key := canonicalCode(code)
		if counts[key] == 0 {
			order = append(order, code)
		}
		counts[key]++
	}

	keptSide := make([]uint32, 0, len(out.Side))
	for _, code := range out.Side {
		if !IsCompetitiveStaple(code) {
			keptSide = append(keptSide, code)
		}
	}
	out.Side = keptSide

	// Account for Extra & kept Side Deck copies when checking combined copy limits.
	totalCounts := make(map[uint32]int, len(counts)+len(out.Extra)+len(out.Side))
	for k, v := range counts {
		totalCounts[k] = v
	}
	for _, code := range out.Extra {
		totalCounts[canonicalCode(code)]++
	}
	for _, code := range out.Side {
		totalCounts[canonicalCode(code)]++
	}

	// Keep deck legal (>= 40 cards) by topping up existing theme cards up to their legal copy limit.
	// Prefer non-brick monsters/spells already in the deck.
	if len(keptMain) < 40 && len(order) > 0 {
		for pass := 0; pass < 3 && len(keptMain) < 40; pass++ {
			addedAny := false
			for _, code := range order {
				if len(keptMain) >= 40 {
					break
				}
				key := canonicalCode(code)
				if totalCounts[key] >= copyLimit(code) {
					continue
				}
				if db != nil {
					if c := db.Cards[code]; c != nil && c.IsExtra() {
						continue
					}
				}
				keptMain = append(keptMain, code)
				totalCounts[key]++
				addedAny = true
			}
			if !addedAny {
				break
			}
		}
	}
	// Safety fallback if the original deck was almost entirely staples (still respecting banlist limits).
	if len(keptMain) < 40 {
		for _, code := range out.Main {
			if len(keptMain) >= 40 {
				break
			}
			key := canonicalCode(code)
			if totalCounts[key] < copyLimit(code) {
				keptMain = append(keptMain, code)
				totalCounts[key]++
			}
		}
	}
	out.Main = keptMain
	return out, removed
}
