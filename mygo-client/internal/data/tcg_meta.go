package data

import "fmt"

// These counts were tallied from the Main Decks of the following curated
// YGOPRODeck TCG tournament lists on 2026-12-26. They are a small, dated
// sample, used as a tie-breaking preference rather than a claim of win rate.
var tcgMetaStapleCounts = map[uint32]int{
	42141493: 9, // Mulcharmy Fuwalos
	59438930: 7, // Ghost Ogre & Snow Rabbit
	97268402: 4, // Effect Veiler
	84192580: 2, // Mulcharmy Purulia
}

var tcgMetaEvidenceURLs = []string{
	"https://ygoprodeck.com/deck/primite-blue-eyes-751111",
	"https://ygoprodeck.com/deck/angelechy-751114",
	"https://ygoprodeck.com/deck/raise-moon-751110",
	"https://ygoprodeck.com/deck/atlantis-mermail-751107",
	"https://ygoprodeck.com/deck/radiant-typhoon-751103",
	"https://ygoprodeck.com/deck/unchained-751100",
	"https://ygoprodeck.com/deck/rokket-750931",
	"https://ygoprodeck.com/deck/toon-750828",
	"https://ygoprodeck.com/deck/trirealm-rift-750477",
}

func tcgMetaBuildReport() string {
	return fmt.Sprintf("\nTCG meta evidence: card preferences use Main Deck frequency from %d curated YGOPRODeck tournament lists (sample checked 2026-12-26). Examples: Primite Blue-Eyes, 1st, Kuwait City WCQ Regional (https://ygoprodeck.com/deck/primite-blue-eyes-751111); Angelechy, 1st, Concepcion WCQ Regional (https://ygoprodeck.com/deck/angelechy-751114); Raise Moon, Top 8, Kuwait City WCQ Regional (https://ygoprodeck.com/deck/raise-moon-751110). Counts are a small sample, not win-rate claims.", len(tcgMetaEvidenceURLs))
}

func metaCardBonus(code uint32, counts map[uint32]int) int {
	return counts[code] * 4
}
