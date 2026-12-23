package duel

import "edopromod/mygo-client/internal/data"

// HandtrapPreset defines a one-click practice interruption hand for the opponent.
type HandtrapPreset struct {
	ID          string
	Name        string
	ShortLabel  string
	Description string
	Cards       []uint32
}

// Standard Yu-Gi-Oh! handtrap passcodes used by DefaultHandtrapPresets.
const (
	CardAshBlossom    uint32 = 14558127 // Ash Blossom & Joyous Spring
	CardImpermanence  uint32 = 10045474 // Infinite Impermanence
	CardEffectVeiler  uint32 = 97268402 // Effect Veiler
	CardNibiru        uint32 = 27204311 // Nibiru, the Primal Being
	CardMaxxC         uint32 = 23434538 // Maxx "C"
	CardDrollLockBird uint32 = 94145021 // Droll & Lock Bird
	CardGhostOgre     uint32 = 59438930 // Ghost Ogre & Snow Rabbit
	CardMulcharmyFuwa uint32 = 42141493 // Mulcharmy Fuwalos
)

// DefaultHandtrapPresets returns curated one-click interruption hands for combo practice.
func DefaultHandtrapPresets() []HandtrapPreset {
	return []HandtrapPreset{
		{
			ID:          "ash",
			Name:        "Ash Blossom",
			ShortLabel:  "Ash",
			Description: "1x Ash Blossom & Joyous Spring",
			Cards:       []uint32{CardAshBlossom},
		},
		{
			ID:          "imperm",
			Name:        "Imperm",
			ShortLabel:  "Imperm",
			Description: "1x Infinite Impermanence",
			Cards:       []uint32{CardImpermanence},
		},
		{
			ID:          "ash_imperm",
			Name:        "Ash + Imperm",
			ShortLabel:  "Ash+Imp",
			Description: "Ash Blossom + Infinite Impermanence",
			Cards:       []uint32{CardAshBlossom, CardImpermanence},
		},
		{
			ID:          "nibiru",
			Name:        "Nibiru",
			ShortLabel:  "Nib",
			Description: "Nibiru, the Primal Being (5th summon test)",
			Cards:       []uint32{CardNibiru},
		},
		{
			ID:          "droll_veiler",
			Name:        "Droll + Veiler",
			ShortLabel:  "Droll+Veil",
			Description: "Droll & Lock Bird + Effect Veiler",
			Cards:       []uint32{CardDrollLockBird, CardEffectVeiler},
		},
		{
			ID:          "fuwalos_imperm",
			Name:        "Fuwalos + Imperm",
			ShortLabel:  "Fuwa+Imp",
			Description: "Mulcharmy Fuwalos + Infinite Impermanence",
			Cards:       []uint32{CardMulcharmyFuwa, CardImpermanence},
		},
		{
			ID:          "maxxc_ash",
			Name:        "Maxx C + Ash",
			ShortLabel:  "MaxxC+Ash",
			Description: "Maxx \"C\" + Ash Blossom",
			Cards:       []uint32{CardMaxxC, CardAshBlossom},
		},
		{
			ID:          "triple_ht",
			Name:        "Triple Interruption",
			ShortLabel:  "Ash+Imp+Nib",
			Description: "Ash Blossom + Infinite Impermanence + Nibiru",
			Cards:       []uint32{CardAshBlossom, CardImpermanence, CardNibiru},
		},
	}
}

// PrepareDeckWithStartingHandForce behaves like PrepareDeckWithStartingHand, and when
// injectMissing is true, any requested card not already present in deck.Main is injected
// at the top of the deck (replacing cards from the end so deck size stays consistent).
func PrepareDeckWithStartingHandForce(deck *data.Deck, wanted []uint32, shuffleRest bool, injectMissing bool) *data.Deck {
	if deck == nil {
		return nil
	}
	if len(wanted) == 0 {
		if shuffleRest {
			return ShuffleDeckMain(deck)
		}
		return deck.Clone()
	}
	if !injectMissing {
		return PrepareDeckWithStartingHand(deck, wanted, shuffleRest)
	}
	remaining := append([]uint32(nil), deck.Main...)
	picked := make([]uint32, 0, len(wanted))
	injectedCount := 0
	for _, want := range wanted {
		if want == 0 {
			continue
		}
		found := -1
		for i, code := range remaining {
			if code == want {
				found = i
				break
			}
		}
		if found >= 0 {
			picked = append(picked, remaining[found])
			remaining = append(remaining[:found], remaining[found+1:]...)
		} else {
			picked = append(picked, want)
			injectedCount++
		}
	}
	if shuffleRest && len(remaining) > 1 {
		tmp := &data.Deck{Main: remaining}
		remaining = ShuffleDeckMain(tmp).Main
	}
	// Keep main deck size capped at original length when injecting missing staples.
	if injectedCount > 0 && len(remaining) > injectedCount {
		remaining = remaining[:len(remaining)-injectedCount]
	}
	out := deck.Clone()
	out.Main = make([]uint32, 0, len(picked)+len(remaining))
	out.Main = append(out.Main, picked...)
	out.Main = append(out.Main, remaining...)
	return out
}
