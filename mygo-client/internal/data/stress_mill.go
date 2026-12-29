package data

import (
	"math/rand/v2"
	"strings"
)

// MillPreset defines a common Yu-Gi-Oh! excavate/mill scenario for quick RNG math checks.
type MillPreset struct {
	ID        string
	Label     string
	MillCount int
}

// DefaultMillPresets returns common mill / excavate counts used in competitive decks.
func DefaultMillPresets() []MillPreset {
	return []MillPreset{
		{ID: "mill3", Label: "Mill 3 (Kitkallos / Tear)", MillCount: 3},
		{ID: "mill4", Label: "Mill 4 (Zombie Vampire)", MillCount: 4},
		{ID: "mill5", Label: "Mill 5 (Chaos Ruler / Minerva)", MillCount: 5},
		{ID: "exc6", Label: "Excavate 6 (Prosperity)", MillCount: 6},
		{ID: "mill8", Label: "Mill 8 (Kelbek / Agido)", MillCount: 8},
		{ID: "mill10", Label: "Mill 10 (Grass 50v40)", MillCount: 10},
		{ID: "mill20", Label: "Mill 20 (Grass 60v40)", MillCount: 20},
	}
}

// MillMathResult holds exact hypergeometric probabilities for milling/excavating cards from a deck.
type MillMathResult struct {
	DeckSize     int
	TargetCopies int
	MillCount    int
	HitAtLeast1  float64
	HitAtLeast2  float64
	HitZero      float64
	ExpectedHits float64
	Distribution []float64 // P(X = k) for k = 0..min(millCount, targetCopies, 6)
}

// ComputeMillOdds calculates exact hypergeometric RNG mill / excavate probabilities.
func ComputeMillOdds(deckSize, targetCopies, millCount int) MillMathResult {
	res := MillMathResult{
		DeckSize:     deckSize,
		TargetCopies: targetCopies,
		MillCount:    millCount,
	}
	if deckSize <= 0 || millCount <= 0 {
		res.HitZero = 1
		res.Distribution = []float64{1}
		return res
	}
	if targetCopies < 0 {
		targetCopies = 0
	}
	if targetCopies > deckSize {
		targetCopies = deckSize
	}
	if millCount > deckSize {
		millCount = deckSize
	}
	res.TargetCopies = targetCopies
	res.MillCount = millCount
	res.HitZero = HypergeomZero(deckSize, targetCopies, millCount)
	res.HitAtLeast1 = HypergeomAtLeast(deckSize, targetCopies, millCount, 1)
	res.HitAtLeast2 = HypergeomAtLeast(deckSize, targetCopies, millCount, 2)
	res.ExpectedHits = float64(millCount) * float64(targetCopies) / float64(deckSize)

	maxK := targetCopies
	if millCount < maxK {
		maxK = millCount
	}
	if maxK > 6 {
		maxK = 6
	}
	res.Distribution = make([]float64, maxK+1)
	for k := 0; k <= maxK; k++ {
		res.Distribution[k] = HypergeomExact(deckSize, targetCopies, millCount, k)
	}
	return res
}

// ReasoningResult holds exact negative-hypergeometric mill statistics for Reasoning / Monster Gate.
type ReasoningResult struct {
	DeckRemaining      int
	SummonableMonsters int
	NonMonsterCount    int
	ExpectedMilled     float64 // E[non-monsters sent to GY] = S / (M + 1)
	ExpectedExcavated  float64 // E[total cards excavated incl. monster] = (S + 1) / (M + 1)
	ProbMillAtLeast5   float64 // P(at least 5 non-monsters before first monster)
	ProbMillAtLeast10  float64 // P(at least 10 non-monsters before first monster)
}

// CountNormalSummonableMonsters estimates how many Main Deck monsters stop Reasoning / Monster Gate.
func CountNormalSummonableMonsters(d *Deck, db *CardDB) int {
	if d == nil || db == nil {
		return 0
	}
	cnt := 0
	for _, cid := range d.Main {
		c := db.Cards[cid]
		if c == nil || !c.IsMonster() || c.Type&TypeRitual != 0 {
			continue
		}
		low := strings.ToLower(c.DescEN)
		if low == "" {
			low = strings.ToLower(c.Desc)
		}
		if strings.Contains(low, "cannot be normal summoned") {
			continue
		}
		cnt++
	}
	return cnt
}

// ComputeReasoningOdds computes exact Reasoning / Monster Gate excavation averages and tail probabilities.
func ComputeReasoningOdds(deckRemaining, summonableMonsters int) ReasoningResult {
	if deckRemaining < 1 {
		deckRemaining = 40
	}
	if summonableMonsters < 0 {
		summonableMonsters = 0
	}
	if summonableMonsters > deckRemaining {
		summonableMonsters = deckRemaining
	}
	nonMon := deckRemaining - summonableMonsters
	res := ReasoningResult{
		DeckRemaining:      deckRemaining,
		SummonableMonsters: summonableMonsters,
		NonMonsterCount:    nonMon,
	}
	if summonableMonsters == 0 {
		res.ExpectedMilled = float64(nonMon)
		res.ExpectedExcavated = float64(deckRemaining)
		if nonMon >= 5 {
			res.ProbMillAtLeast5 = 1
		}
		if nonMon >= 10 {
			res.ProbMillAtLeast10 = 1
		}
		return res
	}
	res.ExpectedMilled = float64(nonMon) / float64(summonableMonsters+1)
	res.ExpectedExcavated = float64(nonMon+1) / float64(summonableMonsters+1)
	probAllNonMon := func(k int) float64 {
		if k <= 0 {
			return 1
		}
		if k > nonMon || k > deckRemaining {
			return 0
		}
		tot := nChooseK(deckRemaining, k)
		if tot <= 0 {
			return 0
		}
		return nChooseK(nonMon, k) / tot
	}
	res.ProbMillAtLeast5 = probAllNonMon(5)
	res.ProbMillAtLeast10 = probAllNonMon(10)
	return res
}

// HandtrapStressScenario captures survival statistics for one handtrap pressure tier.
type HandtrapStressScenario struct {
	ID          string
	Label       string
	Description string
	PassCount   int
	SurviveRate float64 // 0..1
}

// BatchHandtrapStressReport summarizes a Monte Carlo batch stress-test of opening hands
// against standard competitive handtrap interruption profiles.
type BatchHandtrapStressReport struct {
	Trials         int
	HandSize       int // 5 = Go 1st, 6 = Go 2nd
	DeckSize       int
	StartersCount  int
	ExtendersCount int
	AntiHTCount    int
	HandtrapsCount int
	BricksCount    int
	PlayableRate   float64 // opens >= 1 starter
	BrickRate      float64 // opens 0 starters
	AntiHTRate     float64 // opens >= 1 anti-handtrap card (Called By, Crossout, Ash, TTT)
	Scenarios      []HandtrapStressScenario
}

// Known anti-handtrap / crossout / turn-skip counter passcodes.
var (
	antiHandtrapCodes = map[uint32]bool{
		24224830: true, // Called by the Grave
		65681983: true, // Crossout Designator
		14558127: true, // Ash Blossom & Joyous Spring (stops Maxx C / Fuwalos)
		25311006: true, // Triple Tactics Talent
		54366836: true, // Triple Tactics Thrust
		38814750: true, // PSY-Framegear Gamma
		10045474: true, // Infinite Impermanence (answers some monster interruptions)
		94145021: true, // Droll & Lock Bird (self-droll vs Maxx C / Fuwalos)
	}
	antiMaxxCCodes = map[uint32]bool{
		24224830: true, // Called by the Grave
		65681983: true, // Crossout Designator
		14558127: true, // Ash Blossom & Joyous Spring
		94145021: true, // Droll & Lock Bird
	}
)

const (
	stressTagStarter uint8 = 1 << iota
	stressTagExtender
	stressTagAntiHT
	stressTagAntiMaxxC
	stressTagHandtrap
	stressTagGYNonSrch
)

func classifyStressCardMask(code uint32, db *CardDB) uint8 {
	var mask uint8
	if antiHandtrapCodes[code] {
		mask |= stressTagAntiHT
	}
	if antiMaxxCCodes[code] {
		mask |= stressTagAntiMaxxC
	}
	if db == nil {
		return mask
	}
	c := db.Cards[code]
	if c == nil {
		return mask
	}
	desc := c.DescEN
	if desc == "" {
		desc = c.Desc
	}
	if desc == "" {
		return mask
	}
	low := strings.ToLower(desc)
	isQuick := strings.Contains(low, "(quick effect)") || strings.Contains(low, "during either player's turn")
	if isQuick && (strings.Contains(low, "discard this card") || strings.Contains(low, "send this card from your hand") || strings.Contains(low, "from your hand")) {
		mask |= stressTagHandtrap
	}
	if strings.Contains(low, "from your deck to your hand") || (strings.Contains(low, "add 1 ") && strings.Contains(low, "to your hand")) {
		mask |= stressTagStarter
	}
	if strings.Contains(low, "draw 1 card") || strings.Contains(low, "draw 2 cards") || strings.Contains(low, "draw cards") {
		mask |= stressTagExtender
	}
	if strings.Contains(low, "special summon") {
		mask |= stressTagStarter | stressTagExtender | stressTagGYNonSrch
	}
	if strings.Contains(low, "from your deck to the gy") || strings.Contains(low, "from your deck to the graveyard") || strings.Contains(low, "excavate") {
		mask |= stressTagStarter | stressTagExtender | stressTagGYNonSrch
	}
	if strings.Contains(low, "negate that effect") && (strings.Contains(low, "graveyard") || strings.Contains(low, "declare 1 card name")) {
		mask |= stressTagAntiHT | stressTagAntiMaxxC
	}
	return mask
}

// RunBatchHandtrapStressTest runs `trials` Monte Carlo opening-hand simulations on `d`
// and measures how often the deck plays through 1 HT, 2 HTs, Maxx "C"/Fuwalos, Nibiru, and Droll.
// Pass seed == 0 for a fresh random run, or a non-zero seed for deterministic tests.
func RunBatchHandtrapStressTest(d *Deck, db *CardDB, trials int, goSecond bool, seed uint64) BatchHandtrapStressReport {
	return RunBatchHandtrapStressTestWithRoles(d, db, nil, trials, goSecond, seed)
}

// RunBatchHandtrapStressTestWithRoles incorporates explicit per-deck user role tags (Starter/Extender/Non-Engine/Brick)
// into the Monte Carlo handtrap stress-test.
func RunBatchHandtrapStressTestWithRoles(d *Deck, db *CardDB, roles map[uint32]CardRole, trials int, goSecond bool, seed uint64) BatchHandtrapStressReport {
	handSize := 5
	if goSecond {
		handSize = 6
	}
	if trials <= 0 {
		trials = 1000
	}
	if trials > 20000 {
		trials = 20000
	}
	rep := BatchHandtrapStressReport{
		Trials:   trials,
		HandSize: handSize,
	}
	if d == nil || len(d.Main) == 0 {
		return rep
	}
	deckSize := len(d.Main)
	rep.DeckSize = deckSize
	if handSize > deckSize {
		handSize = deckSize
		rep.HandSize = handSize
	}

	var tagsBuf [64]uint8
	var idxBuf [64]int
	var tags []uint8
	var idx []int
	if deckSize <= len(tagsBuf) {
		tags = tagsBuf[:deckSize]
		idx = idxBuf[:deckSize]
	} else {
		tags = make([]uint8, deckSize)
		idx = make([]int, deckSize)
	}

	tagCache := make(map[uint32]uint8, 24)
	for i, code := range d.Main {
		m, cached := tagCache[code]
		if !cached {
			m = classifyStressCardMask(code, db)
			if roles != nil {
				switch roles[code] {
				case RoleStarter:
					m |= stressTagStarter
				case RoleExtender:
					m |= stressTagExtender
				case RoleHandtrap:
					m &^= stressTagStarter | stressTagExtender | stressTagGYNonSrch
					m |= stressTagHandtrap
				case RoleBoardbreaker:
					m &^= stressTagStarter | stressTagExtender | stressTagGYNonSrch
					m |= stressTagAntiHT
				case RoleGarnet:
					m = 0
				}
			}
			tagCache[code] = m
		}
		tags[i] = m
		idx[i] = i
		if m&stressTagStarter != 0 {
			rep.StartersCount++
		}
		if m&stressTagExtender != 0 {
			rep.ExtendersCount++
		}
		if m&stressTagAntiHT != 0 {
			rep.AntiHTCount++
		}
		if m&stressTagHandtrap != 0 {
			rep.HandtrapsCount++
		}
		if m&(stressTagStarter|stressTagExtender|stressTagAntiHT|stressTagHandtrap) == 0 {
			rep.BricksCount++
		}
	}

	var pcg rand.PCG
	if seed != 0 {
		pcg.Seed(seed, seed^0x9e3779b97f4a7c15)
	} else {
		pcg.Seed(rand.Uint64(), rand.Uint64())
	}

	var playable, bricks, antiHTHands int
	var pass1HT, pass2HT, passMaxxC, passNibiru, passDroll int

	for t := 0; t < trials; t++ {
		// Partial Fisher-Yates shuffle for first handSize cards (O(handSize) per trial).
		var starters, extenders, antiHT, antiMaxx, gyNonSrch, hts int
		for k := 0; k < handSize; k++ {
			n := uint64(deckSize - k)
			j := k + int(pcg.Uint64()%n)
			pick := idx[j]
			idx[j] = idx[k]
			idx[k] = pick

			m := tags[pick]
			if m == 0 {
				continue
			}
			if m&stressTagStarter != 0 {
				starters++
			}
			if m&stressTagExtender != 0 {
				extenders++
			}
			if m&stressTagAntiHT != 0 {
				antiHT++
			}
			if m&stressTagAntiMaxxC != 0 {
				antiMaxx++
			}
			if m&stressTagGYNonSrch != 0 {
				gyNonSrch++
			}
			if m&stressTagHandtrap != 0 {
				hts++
			}
		}

		if starters >= 1 {
			playable++
		} else {
			bricks++
		}
		if antiHT >= 1 {
			antiHTHands++
		}

		// 1 Handtrap (Ash / Imperm / Veiler): need starter + (second engine/extender OR anti-HT)
		if starters >= 1 && (starters+extenders >= 2 || antiHT >= 1) {
			pass1HT++
		}
		// 2 Handtraps (Ash + Imperm): need starter + (3 engine/extenders OR 2 engine + anti-HT OR 2 anti-HT)
		if starters >= 1 && (starters+extenders >= 3 || (starters+extenders >= 2 && antiHT >= 1) || antiHT >= 2) {
			pass2HT++
		}
		// Maxx "C" / Fuwalos: answer directly with Ash/Called By/Crossout/Droll, or play starter + >=2 handtraps fallback
		if antiMaxx >= 1 || (starters >= 1 && hts >= 2) {
			passMaxxC++
		}
		// Nibiru (5th summon): starter + anti-HT OR starter + 2+ extenders to rebuild/negate before 5th summon
		if starters >= 1 && (antiHT >= 1 || extenders >= 2) {
			passNibiru++
		}
		// Droll & Lock Bird: starter + anti-HT OR starter + non-search GY/SS extender
		if starters >= 1 && (antiHT >= 1 || gyNonSrch >= 2) {
			passDroll++
		}
	}

	fTrials := float64(trials)
	rep.PlayableRate = float64(playable) / fTrials
	rep.BrickRate = float64(bricks) / fTrials
	rep.AntiHTRate = float64(antiHTHands) / fTrials
	rep.Scenarios = []HandtrapStressScenario{
		{
			ID:          "ht1",
			Label:       "1 Handtrap (Ash / Imperm)",
			Description: "Starter + Extender or Called By / Crossout",
			PassCount:   pass1HT,
			SurviveRate: float64(pass1HT) / fTrials,
		},
		{
			ID:          "ht2",
			Label:       "2 Handtraps (Ash + Imperm)",
			Description: "3+ Engine/Extenders or 2 Engine + Anti-HT",
			PassCount:   pass2HT,
			SurviveRate: float64(pass2HT) / fTrials,
		},
		{
			ID:          "maxxc",
			Label:       "Maxx \"C\" / Fuwalos",
			Description: "Ash / Called By / Crossout / Droll or Low-Commit + 2 HT",
			PassCount:   passMaxxC,
			SurviveRate: float64(passMaxxC) / fTrials,
		},
		{
			ID:          "nibiru",
			Label:       "Nibiru (5th Summon)",
			Description: "Anti-HT or 2+ Extenders to insulate/rebuild",
			PassCount:   passNibiru,
			SurviveRate: float64(passNibiru) / fTrials,
		},
		{
			ID:          "droll",
			Label:       "Droll & Lock Bird",
			Description: "Anti-HT or non-search SS/GY extenders",
			PassCount:   passDroll,
			SurviveRate: float64(passDroll) / fTrials,
		},
	}
	return rep
}
