package duel

import (
	"edopromod/mygo-client/internal/data"
)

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
	if deck == nil {
		return nil, 0
	}
	out := deck.Clone()
	removed := 0

	keptMain := make([]uint32, 0, len(out.Main))
	counts := make(map[uint32]int, len(out.Main))
	var order []uint32
	for _, code := range out.Main {
		if IsCompetitiveStaple(code) {
			removed++
			continue
		}
		keptMain = append(keptMain, code)
		if counts[code] == 0 {
			order = append(order, code)
		}
		counts[code]++
	}

	// Keep deck legal (>= 40 cards) by topping up existing theme cards up to 3 copies each.
	// Prefer non-brick monsters/spells already in the deck.
	if len(keptMain) < 40 && len(order) > 0 {
		for pass := 0; pass < 3 && len(keptMain) < 40; pass++ {
			addedAny := false
			for _, code := range order {
				if len(keptMain) >= 40 {
					break
				}
				if counts[code] >= 3 {
					continue
				}
				if db != nil {
					if c := db.Cards[code]; c != nil && c.IsExtra() {
						continue
					}
				}
				keptMain = append(keptMain, code)
				counts[code]++
				addedAny = true
			}
			if !addedAny {
				break
			}
		}
	}
	// Safety fallback if the original deck was almost entirely staples
	if len(keptMain) < 40 {
		for _, code := range out.Main {
			if len(keptMain) >= 40 {
				break
			}
			if counts[code] < 3 {
				keptMain = append(keptMain, code)
				counts[code]++
			}
		}
	}
	out.Main = keptMain

	keptSide := make([]uint32, 0, len(out.Side))
	for _, code := range out.Side {
		if !IsCompetitiveStaple(code) {
			keptSide = append(keptSide, code)
		}
	}
	out.Side = keptSide
	return out, removed
}
