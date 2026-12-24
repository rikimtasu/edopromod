package data

import (
	"math"
	"math/rand/v2"
	"sort"
)

var combU64 [67][67]uint64

func init() {
	for n := 0; n < len(combU64); n++ {
		combU64[n][0] = 1
		combU64[n][n] = 1
		for k := 1; k < n; k++ {
			combU64[n][k] = combU64[n-1][k-1] + combU64[n-1][k]
		}
	}
}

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
	if deckSize < len(combU64) {
		den := combU64[deckSize][handSize]
		if den == 0 {
			return 0
		}
		p := float64(combU64[copies][want]*combU64[deckSize-copies][handSize-want]) / float64(den)
		if p > 1 {
			return 1
		}
		return p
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

// ComboCondition specifies one disjoint card pool requirement in an opening hand
// (e.g., >=1 Starter, >=1 Extender, >=1 Handtrap, and 0 Garnets).
// Max < 0 means no upper bound; Max == 0 means draw 0 copies (avoiding bricks/garnets).
type ComboCondition struct {
	Name   string
	Copies int
	Min    int
	Max    int // <0 = unbounded
}

// ComboOddsResult holds exact multivariate hypergeometric opening-hand odds.
type ComboOddsResult struct {
	First  float64 // 5-card opening hand
	Second float64 // 6-card opening hand
}

// MultivariateHypergeomCombo computes the exact probability of simultaneously satisfying
// all disjoint ComboConditions when drawing `handSize` cards from a `deckSize`-card deck.
func MultivariateHypergeomCombo(deckSize, handSize int, conds []ComboCondition) float64 {
	if deckSize <= 0 || handSize < 0 {
		return 0
	}
	if handSize > deckSize {
		handSize = deckSize
	}
	// Filter active conditions (Copies > 0 or Min > 0).
	active := make([]ComboCondition, 0, len(conds))
	totalCopies := 0
	minSum := 0
	for _, c := range conds {
		if c.Copies < 0 {
			c.Copies = 0
		}
		if c.Min < 0 {
			c.Min = 0
		}
		if c.Max >= 0 && c.Max < c.Min {
			return 0
		}
		if c.Min > c.Copies {
			return 0
		}
		if c.Copies == 0 {
			// 0 copies in deck satisfies Min==0 regardless of Max.
			continue
		}
		totalCopies += c.Copies
		minSum += c.Min
		active = append(active, c)
	}
	if len(active) == 0 {
		return 1
	}
	if totalCopies > deckSize || minSum > handSize {
		return 0
	}

	remDeck := deckSize - totalCopies
	logDenom := logChoose(deckSize, handSize)
	totalProb := 0.0

	var dfs func(idx, usedHand int, logNum float64)
	dfs = func(idx, usedHand int, logNum float64) {
		if idx == len(active) {
			needRem := handSize - usedHand
			if needRem >= 0 && needRem <= remDeck {
				totalProb += math.Exp(logNum + logChoose(remDeck, needRem) - logDenom)
			}
			return
		}
		c := active[idx]
		// Remaining minimum required by later conditions
		laterMin := 0
		for j := idx + 1; j < len(active); j++ {
			laterMin += active[j].Min
		}
		upper := c.Copies
		if c.Max >= 0 && c.Max < upper {
			upper = c.Max
		}
		maxHere := handSize - usedHand - laterMin
		if maxHere < upper {
			upper = maxHere
		}
		for k := c.Min; k <= upper; k++ {
			dfs(idx+1, usedHand+k, logNum+logChoose(c.Copies, k))
		}
	}
	dfs(0, 0, 0)
	if totalProb < 0 {
		return 0
	}
	if totalProb > 1 {
		return 1
	}
	return totalProb
}

// ComputeComboOdds computes exact Going 1st (5) and Going 2nd (6) probabilities for a multi-condition combo.
func ComputeComboOdds(deckSize int, conds []ComboCondition) ComboOddsResult {
	return ComboOddsResult{
		First:  MultivariateHypergeomCombo(deckSize, 5, conds),
		Second: MultivariateHypergeomCombo(deckSize, 6, conds),
	}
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

// RoleConstraint specifies an inclusive [Min, Max] count range for a CardRole in a drawn hand.
// A negative Max means unbounded (up to handSize / group count).
type RoleConstraint struct {
	Role CardRole
	Min  int
	Max  int
}

func cardRoleIdx(r CardRole) int {
	switch r {
	case RoleStarter:
		return 0
	case RoleExtender:
		return 1
	case RoleHandtrap:
		return 2
	case RoleBoardbreaker:
		return 3
	case RoleGarnet:
		return 4
	default:
		return 5
	}
}

// MultivariateComboProb computes the exact probability of drawing a hand of size `handSize`
// from a deck of size `deckSize` partitioned by mutually exclusive `groupCounts` that satisfies
// all `constraints` simultaneously, using exact dynamic programming.
func MultivariateComboProb(deckSize int, groupCounts map[CardRole]int, handSize int, constraints []RoleConstraint) float64 {
	if deckSize <= 0 || handSize <= 0 {
		return 0
	}
	if handSize > deckSize {
		handSize = deckSize
	}

	// Build constraint bounds per role (default [0, handSize]) on the stack.
	var minReq [6]int
	var maxReq [6]int
	for i := range maxReq {
		maxReq[i] = handSize
	}
	for _, c := range constraints {
		i := cardRoleIdx(c.Role)
		if c.Min > minReq[i] {
			minReq[i] = c.Min
		}
		if c.Max >= 0 && c.Max < maxReq[i] {
			maxReq[i] = c.Max
		}
	}

	// Partition deckSize across the 5 named roles + RoleNone ("Other").
	var counts [6]int
	namedTotal := 0
	for i := 0; i < 5; i++ {
		cnt := groupCounts[AllCardRoles[i]]
		if cnt < 0 {
			cnt = 0
		}
		counts[i] = cnt
		namedTotal += cnt
	}
	if namedTotal > deckSize {
		return 0
	}
	counts[5] = deckSize - namedTotal

	// Fast exact zero-allocation uint64 DP path for standard Yu-Gi-Oh! decks (deckSize <= 66, handSize <= 15).
	if deckSize < len(combU64) && handSize <= 15 {
		den := combU64[deckSize][handSize]
		if den == 0 {
			return 0
		}
		var dp, next [16]uint64
		dp[0] = 1
		for i := 0; i < 6; i++ {
			n := counts[i]
			lo := minReq[i]
			hi := maxReq[i]
			if hi > n {
				hi = n
			}
			if hi > handSize {
				hi = handSize
			}
			if lo > hi {
				return 0
			}
			for j := 0; j <= handSize; j++ {
				next[j] = 0
			}
			for drawn := 0; drawn <= handSize; drawn++ {
				ways := dp[drawn]
				if ways == 0 {
					continue
				}
				maxK := hi
				if handSize-drawn < maxK {
					maxK = handSize - drawn
				}
				for k := lo; k <= maxK; k++ {
					next[drawn+k] += ways * combU64[n][k]
				}
			}
			dp = next
		}
		p := float64(dp[handSize]) / float64(den)
		if p > 1 {
			return 1
		}
		return p
	}

	// Fallback log-space DP for arbitrarily large decks or hands.
	negInf := math.Inf(-1)
	dp := make([]float64, handSize+1)
	for i := range dp {
		dp[i] = negInf
	}
	dp[0] = 0 // log(1)

	logAdd := func(a, b float64) float64 {
		if math.IsInf(a, -1) {
			return b
		}
		if math.IsInf(b, -1) {
			return a
		}
		if a < b {
			a, b = b, a
		}
		return a + math.Log1p(math.Exp(b-a))
	}

	for i := 0; i < 6; i++ {
		n := counts[i]
		lo := minReq[i]
		hi := maxReq[i]
		if hi > n {
			hi = n
		}
		if hi > handSize {
			hi = handSize
		}
		if lo > hi {
			return 0
		}
		next := make([]float64, handSize+1)
		for j := range next {
			next[j] = negInf
		}
		for drawn := 0; drawn <= handSize; drawn++ {
			if math.IsInf(dp[drawn], -1) {
				continue
			}
			for k := lo; k <= hi && drawn+k <= handSize; k++ {
				w := dp[drawn] + logChoose(n, k)
				next[drawn+k] = logAdd(next[drawn+k], w)
			}
		}
		dp = next
	}

	if math.IsInf(dp[handSize], -1) {
		return 0
	}
	p := math.Exp(dp[handSize] - logChoose(deckSize, handSize))
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// MultivariateComboRow represents one exact joint-probability competitive opening scenario.
type MultivariateComboRow struct {
	Key       string
	Label     string
	First     float64
	Second    float64
	AccentHex string
}

// CardRoleSummary holds one unique Main Deck card's copy count and effective competitive role.
type CardRoleSummary struct {
	CardID   uint32
	Name     string
	Copies   int
	Role     CardRole
	IsCustom bool
}

// MultivariateReport holds per-role counts, exact multivariate combo odds, and card role tags.
type MultivariateReport struct {
	MainCount  int
	RoleCounts map[CardRole]int
	Combos     []MultivariateComboRow
	Cards      []CardRoleSummary
}

// ComputeMultivariateReport evaluates a deck's exact Going 1st (5) and Going 2nd (6) joint
// opening hand odds across competitive roles (Starter, Extender, Handtrap, Breaker, Garnet).
func ComputeMultivariateReport(d *Deck, db *CardDB, overrides map[uint32]CardRole) *MultivariateReport {
	rep := &MultivariateReport{
		RoleCounts: make(map[CardRole]int, len(AllCardRoles)),
	}
	if d == nil || len(d.Main) == 0 {
		return rep
	}
	rep.MainCount = len(d.Main)

	copyMap := make(map[uint32]int, len(d.Main))
	var uniqueOrder []uint32
	for _, cid := range d.Main {
		if copyMap[cid] == 0 {
			uniqueOrder = append(uniqueOrder, cid)
		}
		copyMap[cid]++
	}

	for _, cid := range uniqueOrder {
		cnt := copyMap[cid]
		var card *Card
		name := ""
		if db != nil {
			card = db.Cards[cid]
			if card != nil {
				name = card.Name
			}
		}
		role, isCustom := overrides[cid]
		if !isCustom {
			role = InferDefaultCardRole(card, db)
		}
		rep.RoleCounts[role] += cnt
		rep.Cards = append(rep.Cards, CardRoleSummary{
			CardID:   cid,
			Name:     name,
			Copies:   cnt,
			Role:     role,
			IsCustom: isCustom,
		})
	}

	sort.Slice(rep.Cards, func(i, j int) bool {
		if rep.Cards[i].Copies != rep.Cards[j].Copies {
			return rep.Cards[i].Copies > rep.Cards[j].Copies
		}
		return rep.Cards[i].Name < rep.Cards[j].Name
	})

	addCombo := func(key, label, hex string, constraints []RoleConstraint) {
		rep.Combos = append(rep.Combos, MultivariateComboRow{
			Key:       key,
			Label:     label,
			First:     MultivariateComboProb(rep.MainCount, rep.RoleCounts, 5, constraints),
			Second:    MultivariateComboProb(rep.MainCount, rep.RoleCounts, 6, constraints),
			AccentHex: hex,
		})
	}

	addCombo("clean_combo", "Clean Combo (≥1 Starter & 0 Garnets)", "#3FA982", []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
		{Role: RoleGarnet, Min: 0, Max: 0},
	})
	addCombo("play_through", "Play Through (≥1 Starter & ≥1 Extender)", "#5B9BD5", []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
		{Role: RoleExtender, Min: 1, Max: -1},
	})
	addCombo("combo_interact", "Combo + Handtrap (≥1 Starter & ≥1 Handtrap)", "#E5BC61", []RoleConstraint{
		{Role: RoleStarter, Min: 1, Max: -1},
		{Role: RoleHandtrap, Min: 1, Max: -1},
	})
	addCombo("going2_crack", "Going-2nd Crack (≥1 Handtrap & ≥1 Breaker)", "#C586C0", []RoleConstraint{
		{Role: RoleHandtrap, Min: 1, Max: -1},
		{Role: RoleBoardbreaker, Min: 1, Max: -1},
	})
	addCombo("no_garnet", "No Garnets Drawn (0 Garnets)", "#3FA982", []RoleConstraint{
		{Role: RoleGarnet, Min: 0, Max: 0},
	})
	addCombo("brick_rate", "Brick Rate (0 Starters & 0 Extenders)", "#E06666", []RoleConstraint{
		{Role: RoleStarter, Min: 0, Max: 0},
		{Role: RoleExtender, Min: 0, Max: 0},
	})

	return rep
}
