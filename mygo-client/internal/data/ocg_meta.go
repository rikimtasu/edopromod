package data

import "fmt"

// Main Deck frequencies from nine YGOPRODeck Tournament Meta Decks (OCG)
// lists checked on 2026-12-26. Counts are used to order observed staples.
var ocgMetaStapleCounts = map[uint32]int{
	42141493: 9, // Mulcharmy Fuwalos
	23434538: 9, // Maxx "C"
	14558127: 9, // Ash Blossom & Joyous Spring
	94145021: 9, // Droll & Lock Bird
	10045474: 5, // Infinite Impermanence
	27204311: 5, // Nibiru, the Primal Being
	59438930: 4, // Ghost Ogre & Snow Rabbit
	97268402: 4, // Effect Veiler
}

var ocgMetaEvidenceURLs = []string{
	"https://ygoprodeck.com/deck/harpie-amazoness-750784",
	"https://ygoprodeck.com/deck/magistus-fairy-tail-750783",
	"https://ygoprodeck.com/deck/harpie-amazoness-750782",
	"https://ygoprodeck.com/deck/ars-magna-elfnote-750781",
	"https://ygoprodeck.com/deck/witchcrafter-750674",
	"https://ygoprodeck.com/deck/unchained-750672",
	"https://ygoprodeck.com/deck/k9-750671",
	"https://ygoprodeck.com/deck/sacred-beast-750670",
	"https://ygoprodeck.com/deck/azamina-sun-god-750668",
}

func ocgMetaBuildReport() string {
	return fmt.Sprintf("\nOCG meta evidence: card preferences use Main Deck frequency from %d curated YGOPRODeck Tournament Meta Decks (OCG) lists (sample checked 2026-12-26). Examples: Harpie Amazoness, 1st, 30th Mogi Cup in Kyoto (https://ygoprodeck.com/deck/harpie-amazoness-750784); Magistus Fairy Tail, 2nd, 30th Mogi Cup in Kyoto (https://ygoprodeck.com/deck/magistus-fairy-tail-750783); Sacred Beast, 1st, Day Dream Winter Cup (https://ygoprodeck.com/deck/sacred-beast-750670). Counts are a small sample, not win-rate claims.", len(ocgMetaEvidenceURLs))
}
