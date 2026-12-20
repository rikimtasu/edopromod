package data

import (
	"math"
	"math/rand/v2"
	"sort"
)

// logChoose computes ln(C(n, k)) using math.Lgamma for numerical stability.
func logChoose(n, k int) float64 {
	if k < 0 || k > n {
		return math.Inf(-1)
	}
	if k == 0 || k == n {
		return 0
	}
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// HypergeomExact returns the exact probability P(X = want) of drawing `want` copies
// from a deck of size `deckSize` containing `copies` target cards when drawing `handSize` cards.
func HypergeomExact(deckSize, copies, handSize, want int) float64 {
	if deckSize <= 0 || handSize <= 0 {
		if want == 0 {
			return 1
		}
		return 0
	}
	if handSize > deckSize {
		handSize = deckSize
	}
	if copies < 0 {
		copies = 0
	}
	if copies > deckSize {
		copies = deckSize
	}
	if want < 0 || want > copies || want > handSize || handSize-want > deckSize-copies {
		return 0
	}
	lp := logChoose(copies, want) + logChoose(deckSize-copies, handSize-want) - logChoose(deckSize, handSize)
	p := math.Exp(lp)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// HypergeomAtLeast returns the exact probability P(X >= minWant) of opening at least `minWant` copies.
func HypergeomAtLeast(deckSize, copies, handSize, minWant int) float64 {
	if minWant <= 0 {
		return 1
	}
	if deckSize <= 0 || handSize <= 0 || copies < minWant {
		return 0
	}
	if handSize > deckSize {
		handSize = deckSize
	}
	maxDraw := copies
	if handSize < maxDraw {
		maxDraw = handSize
	}
	sum := 0.0
	for k := minWant; k <= maxDraw; k++ {
		sum += HypergeomExact(deckSize, copies, handSize, k)
	}
	if sum > 1 {
		return 1
	}
	if sum < 0 {
		return 0
	}
	return sum
}

// HypergeomZero returns the exact probability P(X = 0) of NOT drawing any copy (e.g., 0 Garnets/Bricks).
func HypergeomZero(deckSize, copies, handSize int) float64 {
	return HypergeomExact(deckSize, copies, handSize, 0)
}

// ConsistencyMetric represents one auto-computed probability row for Going 1st (5) and Going 2nd (6).
type ConsistencyMetric struct {
	Key    string  // i18n or category key
	Label  string  // human-readable fallback
	Copies int     // number of matching cards in Main Deck
	MinHit int     // threshold (>= MinHit)
	First  float64 // P(opening >= MinHit in 5-card hand) in [0, 1]
	Second float64 // P(opening >= MinHit in 6-card hand) in [0, 1]
}

// DeckCardOdds summarizes one unique card in the Main Deck and its opening odds.
type DeckCardOdds struct {
	CardID uint32
	Name   string
	Copies int
	Role   string // primary inferred tactical role
	First  float64
	Second float64
}

// CurveBucket represents one bar or pill in a Level/Attribute/Extra Deck distribution chart.
type CurveBucket struct {
	Label    string
	Count    int
	ColorHex string
}

// DeckConsistencyReport holds full hypergeometric analysis and curve distributions for a deck.
type DeckConsistencyReport struct {
	MainCount      int
	ExtraCount     int
	SideCount      int
	Monsters       int
	Spells         int
	Traps          int
	Starters       int
	HandTraps      int
	Disruption     int
	DrawCards      int
	OneOfs         int
	Metrics        []ConsistencyMetric
	CardOdds       []DeckCardOdds
	LevelCurve     []CurveBucket // Lv 1..12 Main Deck monster distribution
	MaxLevelCount  int
	AttrBreakdown  []CurveBucket // Main Deck monster attribute distribution
	ExtraBreakdown []CurveBucket // Extra Deck Fusion/Synchro/Xyz/Link breakdown
}

// AnalyzeDeckConsistency computes exact Going 1st (5) and Going 2nd (6) hypergeometric
// consistency metrics using PSCT role classification on the active Main Deck.
func AnalyzeDeckConsistency(d *Deck, db *CardDB) *DeckConsistencyReport {
	rep := &DeckConsistencyReport{}
	if d == nil {
		return rep
	}
	rep.MainCount = len(d.Main)
	rep.ExtraCount = len(d.Extra)
	rep.SideCount = len(d.Side)
	if rep.MainCount == 0 {
		return rep
	}

	copyMap := make(map[uint32]int, len(d.Main))
	var uniqueOrder []uint32
	for _, cid := range d.Main {
		if copyMap[cid] == 0 {
			uniqueOrder = append(uniqueOrder, cid)
		}
		copyMap[cid]++
	}

	var levelCounts [13]int
	attrCounts := map[string]int{}

	for _, cid := range uniqueOrder {
		cnt := copyMap[cid]
		if cnt == 1 {
			rep.OneOfs++
		}
		var card *Card
		if db != nil {
			card = db.Cards[cid]
		}
		name := ""
		primaryRole := ""
		if card != nil {
			name = card.Name
			switch {
			case card.IsMonster():
				rep.Monsters += cnt
				if lv := card.Level(); lv >= 1 && lv <= 12 {
					levelCounts[lv] += cnt
				}
				if attr := card.AttributeName(); attr != "" {
					attrCounts[attr] += cnt
				}
			case card.IsSpell():
				rep.Spells += cnt
			case card.IsTrap():
				rep.Traps += cnt
			}

			an := AnalyzeCard(card, db)
			isStarter := false
			isHandTrap := false
			isDisrupt := false
			isDraw := false
			for _, r := range an.Roles {
				if primaryRole == "" {
					primaryRole = r
				}
				switch r {
				case "Search", "Special Summon", "GY Setup":
					isStarter = true
				case "Hand Trap":
					isHandTrap = true
				case "Negate", "Removal", "Bounce", "Banish", "Floodgate":
					isDisrupt = true
				case "Draw":
					isDraw = true
				}
			}
			if isStarter {
				rep.Starters += cnt
			}
			if isHandTrap {
				rep.HandTraps += cnt
			}
			if isDisrupt {
				rep.Disruption += cnt
			}
			if isDraw {
				rep.DrawCards += cnt
			}
		}

		rep.CardOdds = append(rep.CardOdds, DeckCardOdds{
			CardID: cid,
			Name:   name,
			Copies: cnt,
			Role:   primaryRole,
			First:  HypergeomAtLeast(rep.MainCount, cnt, 5, 1),
			Second: HypergeomAtLeast(rep.MainCount, cnt, 6, 1),
		})
	}

	// Build Level Curve (Lv 1..12)
	rep.LevelCurve = make([]CurveBucket, 12)
	for lv := 1; lv <= 12; lv++ {
		c := levelCounts[lv]
		if c > rep.MaxLevelCount {
			rep.MaxLevelCount = c
		}
		rep.LevelCurve[lv-1] = CurveBucket{
			Label:    []string{"", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}[lv],
			Count:    c,
			ColorHex: "#E5BC61",
		}
	}

	// Build Attribute Breakdown
	attrColors := map[string]string{
		"DARK":   "#9B72CF",
		"LIGHT":  "#E5BC61",
		"FIRE":   "#E06666",
		"WATER":  "#5B9BD5",
		"WIND":   "#3FA982",
		"EARTH":  "#C49A6C",
		"DIVINE": "#F2C94C",
	}
	for attr, cnt := range attrCounts {
		col := attrColors[attr]
		if col == "" {
			col = "#A0A8B8"
		}
		rep.AttrBreakdown = append(rep.AttrBreakdown, CurveBucket{Label: attr, Count: cnt, ColorHex: col})
	}
	sort.Slice(rep.AttrBreakdown, func(i, j int) bool {
		if rep.AttrBreakdown[i].Count != rep.AttrBreakdown[j].Count {
			return rep.AttrBreakdown[i].Count > rep.AttrBreakdown[j].Count
		}
		return rep.AttrBreakdown[i].Label < rep.AttrBreakdown[j].Label
	})

	// Build Extra Deck Summon Type Breakdown
	if len(d.Extra) > 0 && db != nil {
		var fus, syn, xyz, lnk int
		for _, cid := range d.Extra {
			c := db.Cards[cid]
			if c == nil {
				continue
			}
			switch {
			case c.Type&TypeLink != 0:
				lnk++
			case c.Type&TypeXyz != 0:
				xyz++
			case c.Type&TypeSynchro != 0:
				syn++
			case c.Type&TypeFusion != 0:
				fus++
			}
		}
		extraSpecs := []CurveBucket{
			{Label: "Fusion", Count: fus, ColorHex: "#A36AD6"},
			{Label: "Synchro", Count: syn, ColorHex: "#DCE3EE"},
			{Label: "Xyz", Count: xyz, ColorHex: "#8C96A8"},
			{Label: "Link", Count: lnk, ColorHex: "#5B9BD5"},
		}
		for _, eb := range extraSpecs {
			if eb.Count > 0 {
				rep.ExtraBreakdown = append(rep.ExtraBreakdown, eb)
			}
		}
	}

	sort.Slice(rep.CardOdds, func(i, j int) bool {
		if rep.CardOdds[i].Copies != rep.CardOdds[j].Copies {
			return rep.CardOdds[i].Copies > rep.CardOdds[j].Copies
		}
		return rep.CardOdds[i].Name < rep.CardOdds[j].Name
	})

	addMetric := func(key, label string, copies, minHit int) {
		rep.Metrics = append(rep.Metrics, ConsistencyMetric{
			Key:    key,
			Label:  label,
			Copies: copies,
			MinHit: minHit,
			First:  HypergeomAtLeast(rep.MainCount, copies, 5, minHit),
			Second: HypergeomAtLeast(rep.MainCount, copies, 6, minHit),
		})
	}

	addMetric("starter_1", "≥1 Starter / Extender", rep.Starters, 1)
	addMetric("starter_2", "≥2 Starters / Extenders", rep.Starters, 2)
	addMetric("handtrap_1", "≥1 Hand Trap", rep.HandTraps, 1)
	addMetric("handtrap_2", "≥2 Hand Traps", rep.HandTraps, 2)
	addMetric("disrupt_1", "≥1 Disruption / Negate", rep.Disruption, 1)
	addMetric("draw_1", "≥1 Draw Card", rep.DrawCards, 1)
	addMetric("monster_1", "≥1 Monster", rep.Monsters, 1)
	addMetric("spell_1", "≥1 Spell", rep.Spells, 1)
	addMetric("trap_1", "≥1 Trap", rep.Traps, 1)

	return rep
}

// DrawSampleHand draws `count` cards without replacement from a shuffled copy of `main`.
// Returns the drawn hand and the remaining shuffled deck so "+1 Draw" works cleanly.
func DrawSampleHand(main []uint32, count int) (hand []uint32, remaining []uint32) {
	if len(main) == 0 || count <= 0 {
		return nil, nil
	}
	pool := append([]uint32(nil), main...)
	rand.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	if count > len(pool) {
		count = len(pool)
	}
	return pool[:count], pool[count:]
}
