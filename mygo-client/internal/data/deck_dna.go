package data

import (
	"fmt"
	"math"
	"math/bits"
	"slices"
	"sort"
	"strings"
	"sync"
)

var cardDNAMu [64]sync.RWMutex

var dnaRaceKeywords = [...]struct {
	kw   string
	race uint32
}{
	{"warrior", 0x1}, {"spellcaster", 0x2}, {"fairy", 0x4}, {"fiend", 0x8},
	{"zombie", 0x10}, {"machine", 0x20}, {"aqua", 0x40}, {"pyro", 0x80},
	{"rock", 0x100}, {"winged beast", 0x200}, {"plant", 0x400}, {"insect", 0x800},
	{"thunder", 0x1000}, {"dragon", 0x2000}, {"beast-warrior", 0x8000}, {"beast", 0x4000},
	{"dinosaur", 0x10000}, {"fish", 0x20000}, {"sea serpent", 0x40000}, {"reptile", 0x80000},
	{"psychic", 0x100000}, {"wyrm", 0x800000}, {"cyberse", 0x1000000}, {"illusion", 0x2000000},
}

// ConstraintMode defines creative deck-building rules for out-of-the-box formats.
type ConstraintMode string

const (
	ConstraintNone        ConstraintMode = "Standard"
	ConstraintHighlander  ConstraintMode = "Highlander (1-of)"
	ConstraintNoExtra     ConstraintMode = "No Extra Deck"
	ConstraintSingleAttr  ConstraintMode = "Single-Attribute"
	ConstraintMonsterMash ConstraintMode = "Monster Mash"
	ConstraintLowATK      ConstraintMode = "Low ATK (<=1500)"
)

// ConstraintModes lists all selectable constraint modes for UI dropdowns.
var ConstraintModes = []string{
	string(ConstraintNone),
	string(ConstraintHighlander),
	string(ConstraintNoExtra),
	string(ConstraintSingleAttr),
	string(ConstraintMonsterMash),
	string(ConstraintLowATK),
}

// DNA axis indices for a 14-dimensional Mechanical DNA vector.
const (
	dnaGYTrigger = iota
	dnaMillSendGY
	dnaSelfDestroy
	dnaDiscardFodder
	dnaBanishSynergy
	dnaTributeSynergy
	dnaLPDrain
	dnaFieldSpell
	dnaBackrowHeavy
	dnaSwarmSpecial
	dnaTunerSynchro
	dnaXyzOverlap
	dnaFusionPolymer
	dnaFlipControl
	dnaDimCount
)

var dnaAxisNames = [dnaDimCount]string{
	"GY Triggers",
	"Mill / Send to GY",
	"Self-Destroy",
	"Discard Synergy",
	"Banish Synergy",
	"Tribute Synergy",
	"LP Pay / Gain",
	"Field Spell Engine",
	"Backrow / Traps",
	"Special Summon Swarm",
	"Tuner / Synchro",
	"Xyz Level Overlap",
	"Fusion / Polymer",
	"Flip / Face-Down",
}

// DeckDNA summarizes a card group's mechanical profile, dominant stats, and detected xenolocks.
type DeckDNA struct {
	Vec           [dnaDimCount]float64
	DominantAttr  uint32
	DominantRace  uint32
	DominantLevel uint32
	LockAttr      uint32 // Non-zero if deck cards lock Special Summons to an Attribute
	LockRace      uint32 // Non-zero if deck cards lock Special Summons to a Race
	CardCount     int
}

func cardLowerText(c *Card) string {
	if c == nil {
		return ""
	}
	if c.DescEN != "" {
		return strings.ToLower(c.DescEN)
	}
	return strings.ToLower(c.Desc)
}

func cardDisplayName(c *Card) string {
	if c == nil {
		return "?"
	}
	if c.Name != "" {
		return c.Name
	}
	if c.NameEN != "" {
		return c.NameEN
	}
	return fmt.Sprintf("#%d", c.ID)
}

// ExtractCardDNA derives a 14-axis mechanical vector plus any detected Attribute/Race xenolock.
func ExtractCardDNA(c *Card) ([dnaDimCount]float64, uint32, uint32) {
	var v [dnaDimCount]float64
	if c == nil {
		return v, 0, 0
	}
	mu := &cardDNAMu[c.ID&63]
	mu.RLock()
	if c.dna != nil {
		res := *c.dna
		mu.RUnlock()
		return res.vec, res.lockAttr, res.lockRace
	}
	mu.RUnlock()
	txt := cardLowerText(c)

	if strings.Contains(txt, "sent to the gy") || strings.Contains(txt, "in your gy") || strings.Contains(txt, "from your gy") || strings.Contains(txt, "墓地") {
		v[dnaGYTrigger] += 1.0
	}
	if strings.Contains(txt, "send") && strings.Contains(txt, "from your deck to the gy") || strings.Contains(txt, "excavate") || strings.Contains(txt, "top") && strings.Contains(txt, "to the gy") {
		v[dnaMillSendGY] += 1.2
	}
	if strings.Contains(txt, "destroyed by battle or card effect") || strings.Contains(txt, "destroy 1") && (strings.Contains(txt, "you control") || strings.Contains(txt, "in your hand")) {
		v[dnaSelfDestroy] += 1.3
	}
	if strings.Contains(txt, "discard") || strings.Contains(txt, "sent from the hand to the gy") {
		v[dnaDiscardFodder] += 1.0
	}
	if strings.Contains(txt, "banish") {
		v[dnaBanishSynergy] += 1.0
	}
	if strings.Contains(txt, "tribute") {
		v[dnaTributeSynergy] += 1.0
	}
	if strings.Contains(txt, "pay ") && strings.Contains(txt, "lp") || strings.Contains(txt, "gain ") && strings.Contains(txt, "lp") {
		v[dnaLPDrain] += 1.0
	}
	if c.Type&TypeField != 0 || strings.Contains(txt, "field spell") {
		v[dnaFieldSpell] += 1.4
	}
	if c.IsTrap() || strings.Contains(txt, "trap card") || strings.Contains(txt, "set 1") && strings.Contains(txt, "from your deck") {
		v[dnaBackrowHeavy] += 1.1
	}
	if strings.Contains(txt, "special summon this card") || strings.Contains(txt, "special summon 1") {
		v[dnaSwarmSpecial] += 0.9
	}
	if c.Type&TypeTuner != 0 || c.Type&TypeSynchro != 0 || strings.Contains(txt, "synchro summon") || strings.Contains(txt, "tuner") {
		v[dnaTunerSynchro] += 1.2
	}
	if c.Type&TypeXyz != 0 || strings.Contains(txt, "xyz summon") || strings.Contains(txt, "xyz material") {
		v[dnaXyzOverlap] += 1.2
	}
	if c.Type&TypeFusion != 0 || strings.Contains(txt, "fusion summon") || strings.Contains(txt, "polymerization") {
		v[dnaFusionPolymer] += 1.2
	}
	if c.Type&TypeFlip != 0 || strings.Contains(txt, "face-down defense position") || strings.Contains(txt, "flipped face-up") {
		v[dnaFlipControl] += 1.3
	}

	// Detect common xenolocks ("cannot Special Summon ... except DARK/FIRE/...").
	var lockAttr, lockRace uint32
	if idx := strings.Index(txt, "cannot special summon"); idx >= 0 {
		seg := txt[idx:]
		if len(seg) > 120 {
			seg = seg[:120]
		}
		if strings.Contains(seg, "except") {
			switch {
			case strings.Contains(seg, "dark"):
				lockAttr = AttrDark
			case strings.Contains(seg, "light"):
				lockAttr = AttrLight
			case strings.Contains(seg, "fire"):
				lockAttr = AttrFire
			case strings.Contains(seg, "water"):
				lockAttr = AttrWater
			case strings.Contains(seg, "earth"):
				lockAttr = AttrEarth
			case strings.Contains(seg, "wind"):
				lockAttr = AttrWind
			}
			for _, rk := range dnaRaceKeywords {
				if strings.Contains(seg, rk.kw) {
					lockRace = rk.race
					break
				}
			}
		}
	}
	cached := &cardDNACache{
		vec:      v,
		lockAttr: lockAttr,
		lockRace: lockRace,
	}
	mu.Lock()
	c.dna = cached
	mu.Unlock()
	return v, lockAttr, lockRace
}

func bestBitKey(counts []int) uint32 {
	var bk uint32
	bv := 0
	for bit, cnt := range counts {
		if cnt > bv {
			bv = cnt
			bk = uint32(1) << uint(bit)
		}
	}
	return bk
}

// ProfileCardsDNA aggregates mechanical DNA, dominant Attribute/Race/Level, and locks across a slice of cards.
func ProfileCardsDNA(cards []*Card) DeckDNA {
	var dna DeckDNA
	var attrFreq [8]int
	var raceFreq [32]int
	var lvlFreq [13]int
	var lockAttrFreq [8]int
	var lockRaceFreq [32]int

	for _, c := range cards {
		if c == nil {
			continue
		}
		dna.CardCount++
		v, la, lr := ExtractCardDNA(c)
		for i := 0; i < dnaDimCount; i++ {
			dna.Vec[i] += v[i]
		}
		if la != 0 {
			if b := bits.TrailingZeros32(la); b < len(lockAttrFreq) {
				lockAttrFreq[b]++
			}
		}
		if lr != 0 {
			if b := bits.TrailingZeros32(lr); b < len(lockRaceFreq) {
				lockRaceFreq[b]++
			}
		}
		if c.IsMonster() && !c.IsExtra() {
			if c.Attribute != 0 {
				if b := bits.TrailingZeros32(c.Attribute); b < len(attrFreq) {
					attrFreq[b]++
				}
			}
			if c.Race != 0 {
				if b := bits.TrailingZeros32(c.Race); b < len(raceFreq) {
					raceFreq[b]++
				}
			}
			if lv := c.Level(); lv > 0 && lv <= 12 {
				lvlFreq[lv]++
			}
		}
	}
	if dna.CardCount > 0 {
		inv := 1.0 / float64(dna.CardCount)
		for i := 0; i < dnaDimCount; i++ {
			dna.Vec[i] *= inv
		}
	}
	dna.DominantAttr = bestBitKey(attrFreq[:])
	dna.DominantRace = bestBitKey(raceFreq[:])
	bestLv, bestLvCnt := uint32(0), 0
	for lv := 1; lv <= 12; lv++ {
		if lvlFreq[lv] > bestLvCnt {
			bestLvCnt = lvlFreq[lv]
			bestLv = uint32(lv)
		}
	}
	dna.DominantLevel = bestLv
	dna.LockAttr = bestBitKey(lockAttrFreq[:])
	dna.LockRace = bestBitKey(lockRaceFreq[:])
	return dna
}

func dnaCosine(a, b [dnaDimCount]float64) float64 {
	var dot, na, nb float64
	for i := 0; i < dnaDimCount; i++ {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	c := dot / (math.Sqrt(na) * math.Sqrt(nb))
	if math.IsNaN(c) || c < 0 {
		return 0
	}
	if c > 1 {
		return 1
	}
	return c
}

func sharedDNATraits(a, b [dnaDimCount]float64) []string {
	type pair struct {
		name string
		w    float64
	}
	var out []pair
	for i := 0; i < dnaDimCount; i++ {
		if a[i] >= 0.15 && b[i] >= 0.15 {
			out = append(out, pair{dnaAxisNames[i], a[i] * b[i]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].w > out[j].w })
	var names []string
	for i, p := range out {
		if i >= 4 {
			break
		}
		names = append(names, p.name)
	}
	return names
}

func cardMatchesConstraint(c *Card, mode ConstraintMode, targetAttr uint32) bool {
	if c == nil || c.Type&TypeToken != 0 {
		return false
	}
	switch mode {
	case ConstraintNoExtra:
		return !c.IsExtra()
	case ConstraintSingleAttr:
		if c.IsMonster() && targetAttr != 0 {
			return c.Attribute == targetAttr
		}
		return true
	case ConstraintMonsterMash:
		return c.IsMonster()
	case ConstraintLowATK:
		if c.IsMonster() && !c.IsExtra() {
			return c.ATK >= 0 && c.ATK <= 1500
		}
		return true
	default:
		return true
	}
}

func constraintCopyCap(lim int, mode ConstraintMode) int {
	if mode == ConstraintHighlander && lim > 1 {
		return 1
	}
	return lim
}

func constraintAttribute(d *Deck, db *CardDB, mode ConstraintMode) uint32 {
	if mode != ConstraintSingleAttr {
		return 0
	}
	var cards []*Card
	for _, code := range d.Main {
		if c := db.Cards[code]; c != nil {
			cards = append(cards, c)
		}
	}
	return ProfileCardsDNA(cards).DominantAttr
}

// EnforceDeckConstraint trims or caps a deck to obey the selected ConstraintMode.
func EnforceDeckConstraint(d *Deck, db *CardDB, mode ConstraintMode) int {
	if d == nil || db == nil || mode == ConstraintNone || mode == "" {
		return 0
	}
	targetAttr := constraintAttribute(d, db, mode)
	removed := 0
	seen := map[uint32]int{}
	filter := func(in []uint32) []uint32 {
		out := make([]uint32, 0, len(in))
		for _, code := range in {
			c := db.Cards[code]
			if !cardMatchesConstraint(c, mode, targetAttr) {
				removed++
				continue
			}
			if mode == ConstraintHighlander && seen[c.CanonicalID()] >= 1 {
				removed++
				continue
			}
			seen[c.CanonicalID()]++
			out = append(out, code)
		}
		return out
	}
	d.Main = filter(d.Main)
	if mode == ConstraintNoExtra {
		removed += len(d.Extra)
		d.Extra = nil
	} else {
		d.Extra = filter(d.Extra)
	}
	d.Side = filter(d.Side)
	return removed
}

// AutoBuildWildHybridNative discovers an unexpected cross-archetype "DNA Twin" partner from cards.cdb
// that shares mechanical triggers, stats, or Extra Deck overlap with the seed without violating xenolocks.
func AutoBuildWildHybridNative(query string, seedDeck *Deck, db *CardDB, bl *Banlist, targetMain, targetSide int, casual bool, mode ConstraintMode, partnerRank int) (*Deck, string) {
	if db == nil {
		return nil, "Card database not loaded"
	}
	if targetMain < 40 {
		targetMain = 40
	}
	if targetMain > 60 {
		targetMain = 60
	}

	db.ensureSearchIndex()

	// 1. Collect seed cards + seed setcodes (from query if provided, else from seedDeck).
	seedSetcodes := map[uint16]bool{}
	var seedCards []*Card
	seedLabel := strings.TrimSpace(query)

	if seedLabel != "" {
		low := strings.ToLower(seedLabel)
		for sc, name := range db.Setnames {
			if strings.Contains(strings.ToLower(name), low) {
				seedSetcodes[sc] = true
			}
		}
		seenSeed := make(map[uint32]bool, 64)
		for sc := range seedSetcodes {
			for _, c := range db.setcodeCards[sc] {
				if !seenSeed[c.ID] && legalMaxCopies(c.ID, db, bl) > 0 {
					seenSeed[c.ID] = true
					seedCards = append(seedCards, c)
				}
			}
		}
		// Also include cards whose display name contains the query (use trigram index when possible).
		if cands, ok := db.trigramCandidates([]string{low}); ok {
			for _, idx := range cands {
				c := db.Sorted[idx]
				if c == nil || seenSeed[c.ID] || c.Type&TypeToken != 0 || legalMaxCopies(c.ID, db, bl) == 0 {
					continue
				}
				if strings.Contains(strings.ToLower(cardDisplayName(c)), low) {
					seenSeed[c.ID] = true
					seedCards = append(seedCards, c)
				}
			}
		} else {
			for _, c := range db.Sorted {
				if c == nil || seenSeed[c.ID] || c.Type&TypeToken != 0 || legalMaxCopies(c.ID, db, bl) == 0 {
					continue
				}
				if strings.Contains(strings.ToLower(cardDisplayName(c)), low) {
					seenSeed[c.ID] = true
					seedCards = append(seedCards, c)
				}
			}
		}
	} else if seedDeck != nil {
		seedLabel = seedDeck.Name
		if seedLabel == "" {
			seedLabel = "CurrentDeck"
		}
		seen := map[uint32]bool{}
		for _, code := range append(append([]uint32(nil), seedDeck.Main...), seedDeck.Extra...) {
			if c := db.Cards[code]; c != nil && !seen[code] {
				seen[code] = true
				seedCards = append(seedCards, c)
				for sc := c.Setcode; sc != 0; sc >>= 16 {
					if v := uint16(sc & 0xffff); v != 0 {
						seedSetcodes[v] = true
					}
				}
			}
		}
	}

	if len(seedCards) == 0 {
		return nil, "Enter an archetype or load a deck first to run Wild Hybrid DNA discovery"
	}
	seedDNA := ProfileCardsDNA(seedCards)

	// 2. Score all OTHER archetypes in cards.cdb directly from db.setcodeCards.
	type partnerCand struct {
		sc     uint16
		name   string
		cards  []*Card
		dna    DeckDNA
		score  float64
		traits []string
	}
	var partners []partnerCand
	var filteredBuf []*Card
	for sc, allCards := range db.setcodeCards {
		if seedSetcodes[sc] || len(allCards) < 4 {
			continue
		}
		pName := db.Setnames[sc]
		if strings.TrimSpace(pName) == "" {
			continue
		}
		cards := allCards
		if bl != nil || (mode != ConstraintNone && mode != "") {
			filteredBuf = filteredBuf[:0]
			for _, c := range allCards {
				if legalMaxCopies(c.ID, db, bl) == 0 {
					continue
				}
				if !cardMatchesConstraint(c, mode, seedDNA.DominantAttr) {
					continue
				}
				filteredBuf = append(filteredBuf, c)
			}
			cards = filteredBuf
		}
		mainCount := 0
		for _, c := range cards {
			if !c.IsExtra() {
				mainCount++
			}
		}
		if mainCount < 4 {
			continue
		}
		pDNA := ProfileCardsDNA(cards)
		sim := dnaCosine(seedDNA.Vec, pDNA.Vec)
		score := sim * 60.0

		// Reward shared Level / Attribute / Race overlap
		if seedDNA.DominantLevel != 0 && pDNA.DominantLevel == seedDNA.DominantLevel {
			score += 18.0
		}
		if seedDNA.DominantAttr != 0 && pDNA.DominantAttr == seedDNA.DominantAttr {
			score += 14.0
		}
		if seedDNA.DominantRace != 0 && pDNA.DominantRace == seedDNA.DominantRace {
			score += 14.0
		}
		// Strictly penalize violating detected xenolocks!
		if seedDNA.LockAttr != 0 && pDNA.DominantAttr != 0 && pDNA.DominantAttr != seedDNA.LockAttr {
			score -= 45.0
		}
		if seedDNA.LockRace != 0 && pDNA.DominantRace != 0 && pDNA.DominantRace != seedDNA.LockRace {
			score -= 45.0
		}
		if pDNA.LockAttr != 0 && seedDNA.DominantAttr != 0 && seedDNA.DominantAttr != pDNA.LockAttr {
			score -= 35.0
		}
		if pDNA.LockRace != 0 && seedDNA.DominantRace != 0 && seedDNA.DominantRace != pDNA.LockRace {
			score -= 35.0
		}
		if score <= 10.0 {
			continue
		}
		savedCards := cards
		if bl != nil || (mode != ConstraintNone && mode != "") {
			savedCards = append([]*Card(nil), cards...)
		}
		partners = append(partners, partnerCand{
			sc:     sc,
			name:   pName,
			cards:  savedCards,
			dna:    pDNA,
			score:  score,
			traits: sharedDNATraits(seedDNA.Vec, pDNA.Vec),
		})
	}
	if len(partners) == 0 {
		return nil, "No compatible cross-archetype partner found under current banlist & constraints"
	}
	sort.Slice(partners, func(i, j int) bool {
		if partners[i].score != partners[j].score {
			return partners[i].score > partners[j].score
		}
		return partners[i].name < partners[j].name
	})

	topN := len(partners)
	if topN > 8 {
		topN = 8
	}
	chosen := partners[partnerRank%topN]

	// 3. Synthesize the Hybrid Deck: ~20 Seed Main + ~14 Partner Main + Staples/Backfill + Shared Extra Deck.
	d := &Deck{Name: SanitizeDeckName(seedLabel + "_x_" + chosen.name)}
	rankCards := func(pool []*Card) ([]*Card, []*Card) {
		var m, e []*Card
		for _, c := range pool {
			if !cardMatchesConstraint(c, mode, seedDNA.DominantAttr) {
				continue
			}
			if c.IsExtra() {
				e = append(e, c)
			} else {
				m = append(m, c)
			}
		}
		scoreFn := func(c *Card) int {
			s := 10
			switch InferDefaultCardRole(c, db) {
			case RoleStarter:
				s += 35
			case RoleExtender:
				s += 22
			case RoleBoardbreaker:
				s += 10
			case RoleGarnet:
				s -= 8
			}
			return s
		}
		sort.Slice(m, func(i, j int) bool { return scoreFn(m[i]) > scoreFn(m[j]) })
		sort.Slice(e, func(i, j int) bool { return scoreFn(e[i]) > scoreFn(e[j]) })
		return m, e
	}

	seedMain, seedExtra := rankCards(seedCards)
	partMain, partExtra := rankCards(chosen.cards)

	addPool := func(dst *[]uint32, pool []*Card, capTotal int, defaultWant int) int {
		added := 0
		for _, c := range pool {
			if len(*dst) >= capTotal {
				break
			}
			lim := constraintCopyCap(legalMaxCopies(c.ID, db, bl), mode)
			if lim == 0 {
				continue
			}
			want := defaultWant
			if InferDefaultCardRole(c, db) == RoleStarter && defaultWant < 3 {
				want = 3
			}
			if want > lim {
				want = lim
			}
			for d.CountCopies(db, c.ID) < want && len(*dst) < capTotal {
				*dst = append(*dst, c.ID)
				added++
			}
		}
		return added
	}

	seedCap := targetMain / 2
	partCap := seedCap + 14
	if partCap > targetMain {
		partCap = targetMain
	}
	seedAdded := addPool(&d.Main, seedMain, seedCap, 2)
	partAdded := addPool(&d.Main, partMain, partCap, 2)

	// Fill remaining Main slots with legal staples (if competitive & allowed) or archetype backfill.
	if !casual && mode != ConstraintMonsterMash && len(d.Main) < targetMain {
		_, _ = ApplyStaplePackage(d, db, bl, PackageHandtraps, targetMain)
		EnforceDeckConstraint(d, db, mode)
	}
	if len(d.Main) < targetMain {
		_ = addPool(&d.Main, seedMain, targetMain, 3)
	}
	if len(d.Main) < targetMain {
		_ = addPool(&d.Main, partMain, targetMain, 3)
	}

	if mode != ConstraintNoExtra {
		if !HasRushCards(d, db) && !isRushBanlist(bl) {
			strategy := strategyFor(d.Main, db, nil)
			missing := func(c *Card) bool {
				_, reason := strategy.materialScore(c, d.Extra)
				return reason != ""
			}
			seedExtra = slices.DeleteFunc(seedExtra, missing)
			partExtra = slices.DeleteFunc(partExtra, missing)
		}
		_ = addPool(&d.Extra, seedExtra, 8, 2)
		_ = addPool(&d.Extra, partExtra, 13, 2)
	}
	if targetSide > 0 && !casual {
		fillSideStaples(d, db, bl, min(targetSide, 15))
		EnforceDeckConstraint(d, db, mode)
	}
	if !casual {
		FillExtraDeck(d, db, bl, mode)
	}
	d.SortDeck(db)

	traitStr := "Shared Stat / Extra Deck Synergy"
	if len(chosen.traits) > 0 {
		traitStr = strings.Join(chosen.traits, " · ")
	}
	lockNote := "None detected"
	if seedDNA.LockAttr != 0 || seedDNA.LockRace != 0 {
		lockNote = "Respected seed Attribute/Race xenolock"
	}
	rep := fmt.Sprintf(
		"Wild Hybrid DNA Brew: %s × %s\nSynergy Score: %.1f · Shared DNA: %s\nXenolock Check: %s · Constraint: %s\nComposition: %d Seed + %d Partner Main (%d/%d/%d total)\nTip: Click 'Wild Hybrid' again to cycle through the top %d unexpected DNA partners.",
		seedLabel, chosen.name, chosen.score, traitStr, lockNote, mode, seedAdded, partAdded, len(d.Main), len(d.Extra), len(d.Side), topN,
	)
	return d, rep
}

// SmallWorldConnected returns true iff two Main Deck monsters share EXACTLY ONE of
// {Attribute, Race, Level, ATK, DEF}, matching the official Small World (89558743) rule.
func SmallWorldConnected(a, b *Card) bool {
	if a == nil || b == nil || !a.IsMonster() || !b.IsMonster() || a.IsExtra() || b.IsExtra() {
		return false
	}
	matches := 0
	if a.Attribute != 0 && a.Attribute == b.Attribute {
		matches++
	}
	if a.Race != 0 && a.Race == b.Race {
		matches++
	}
	if a.Level() != 0 && a.Level() == b.Level() {
		matches++
	}
	// Per OCG/TCG rulings, "?" ATK/DEF (< 0 in cards.cdb) never matches any value,
	// but the monster can still bridge via Attribute, Race, or Level.
	if a.ATK >= 0 && b.ATK >= 0 && a.ATK == b.ATK {
		matches++
	}
	if a.DEF >= 0 && b.DEF >= 0 && a.DEF == b.DEF {
		matches++
	}
	return matches == 1
}

// SmallWorldSolution holds the optimal Universal Bridge monster and sample bridge paths.
type SmallWorldSolution struct {
	Bridge     *Card
	InDeck     bool
	PathCount  int
	SamplePath []string
}

const smallWorldCardID uint32 = 89558743

// SolveSmallWorldBridges scans the deck and entire cards.cdb to find the single highest-coverage
// Small World bridge connecting your deck's monsters (especially handtraps/bricks) to your starters.
func SolveSmallWorldBridges(d *Deck, db *CardDB, bl *Banlist, roles map[uint32]CardRole) *SmallWorldSolution {
	if d == nil || db == nil || len(d.Main) == 0 {
		return nil
	}
	inDeck := map[uint32]bool{}
	var sources, targets []*Card
	seen := map[uint32]bool{}
	for _, code := range d.Main {
		inDeck[code] = true
		if seen[code] {
			continue
		}
		seen[code] = true
		c := db.Cards[code]
		if c == nil || !c.IsMonster() || c.IsExtra() {
			continue
		}
		sources = append(sources, c)
		r := InferDefaultCardRole(c, db)
		if roles != nil {
			if ov, ok := roles[code]; ok && ov != RoleNone {
				r = ov
			}
		}
		if r == RoleStarter {
			targets = append(targets, c)
		}
	}
	if len(sources) < 2 {
		return nil
	}
	if len(targets) == 0 {
		// Fall back to lowest-level effect monsters in deck as starter targets.
		for _, c := range sources {
			if c.Level() > 0 && c.Level() <= 4 {
				targets = append(targets, c)
			}
		}
		if len(targets) == 0 {
			targets = sources
		}
	}

	// Compact stack-friendly arrays of source/target stats to avoid pointer chasing and allocations.
	type swMon struct {
		card     *Card
		id       uint32
		attr     uint32
		race     uint32
		level    uint32
		atk      int32
		def      int32
		isTarget bool
	}
	targetIDs := make(map[uint32]bool, len(targets))
	for _, t := range targets {
		targetIDs[t.ID] = true
	}
	mons := make([]swMon, len(sources))
	for i, s := range sources {
		mons[i] = swMon{
			card:     s,
			id:       s.ID,
			attr:     s.Attribute,
			race:     s.Race,
			level:    s.Level(),
			atk:      s.ATK,
			def:      s.DEF,
			isTarget: targetIDs[s.ID],
		}
	}

	var bestBridge *Card
	bestPaths := 0
	bestScore := 0

	for _, bridge := range db.Sorted {
		if bridge == nil || !bridge.IsMonster() || bridge.IsExtra() || bridge.Type&TypeToken != 0 {
			continue
		}
		if bl != nil && legalMaxCopies(bridge.ID, db, bl) == 0 {
			continue
		}
		bID := bridge.ID
		bAttr := bridge.Attribute
		bRace := bridge.Race
		bLv := bridge.Level()
		bATK := bridge.ATK
		bDEF := bridge.DEF

		srcCount := 0
		tgtCount := 0
		bothCount := 0
		for i := range mons {
			m := &mons[i]
			if m.id == bID {
				continue
			}
			matches := 0
			if m.attr != 0 && m.attr == bAttr {
				matches++
			}
			if m.race != 0 && m.race == bRace {
				matches++
			}
			if m.level != 0 && m.level == bLv {
				matches++
			}
			if m.atk >= 0 && bATK >= 0 && m.atk == bATK {
				matches++
			}
			if m.def >= 0 && bDEF >= 0 && m.def == bDEF {
				matches++
			}
			if matches == 1 {
				srcCount++
				if m.isTarget {
					tgtCount++
					bothCount++
				}
			}
		}
		if srcCount == 0 || tgtCount == 0 {
			continue
		}
		paths := srcCount*tgtCount - bothCount
		if paths == 0 {
			continue
		}
		score := paths * 10
		if inDeck[bID] {
			score += 25 // Prefer bridges you already run!
		}
		if score+15 <= bestScore {
			continue
		}
		if InferDefaultCardRole(bridge, db) == RoleHandtrap {
			score += 15 // Bonus if the bridge itself is a playable handtrap!
		}
		if score > bestScore {
			bestScore = score
			bestPaths = paths
			bestBridge = bridge
		}
	}
	if bestBridge == nil {
		return nil
	}
	var samples []string
	for _, s := range sources {
		if s.ID == bestBridge.ID || !SmallWorldConnected(s, bestBridge) {
			continue
		}
		for _, t := range targets {
			if t.ID == bestBridge.ID || s.ID == t.ID || !SmallWorldConnected(bestBridge, t) {
				continue
			}
			samples = append(samples, fmt.Sprintf("%s -> [%s] -> %s", cardDisplayName(s), cardDisplayName(bestBridge), cardDisplayName(t)))
			if len(samples) >= 4 {
				break
			}
		}
		if len(samples) >= 4 {
			break
		}
	}
	return &SmallWorldSolution{
		Bridge:     bestBridge,
		InDeck:     inDeck[bestBridge.ID],
		PathCount:  bestPaths,
		SamplePath: samples,
	}
}

// AutoInjectSmallWorldPackage injects legal copies of Small World + the optimal Universal Bridge
// into the deck and returns a formatted Bridge Map report.
func AutoInjectSmallWorldPackage(d *Deck, db *CardDB, bl *Banlist, roles map[uint32]CardRole) (int, string) {
	if d == nil || db == nil {
		return 0, "No active deck or card database"
	}
	sol := SolveSmallWorldBridges(d, db, bl, roles)
	if sol == nil || sol.Bridge == nil {
		return 0, "No valid Small World bridge found for current Main Deck monsters"
	}
	counts := deckCardCopies(d)
	added := 0
	swLim := legalMaxCopies(smallWorldCardID, db, bl)
	for counts[smallWorldCardID] < swLim && len(d.Main) < 60 {
		d.Main = append(d.Main, smallWorldCardID)
		counts[smallWorldCardID]++
		added++
	}
	if !sol.InDeck && counts[sol.Bridge.ID] == 0 && len(d.Main) < 60 {
		d.Main = append(d.Main, sol.Bridge.ID)
		counts[sol.Bridge.ID]++
		added++
	}
	status := "already in your deck"
	if !sol.InDeck {
		status = "injected as 1-of hidden bridge"
	}
	rep := fmt.Sprintf(
		"Small World Bridge Solver\nOptimal Bridge: %s (%s)\nVerified Bridge Paths: %d\nSample Routes:\n  - %s",
		cardDisplayName(sol.Bridge), status, sol.PathCount, strings.Join(sol.SamplePath, "\n  - "),
	)
	return added, rep
}

// AutoBuildCounterTechNative reads an opponent archetype's cards from cards.cdb, diagnoses its
// Mechanical DNA weaknesses, and injects a banlist-legal Silver-Bullet counter package.
func AutoBuildCounterTechNative(d *Deck, oppQuery string, db *CardDB, bl *Banlist) (int, string) {
	if d == nil || db == nil {
		return 0, "No active deck or card database"
	}
	oppQuery = strings.TrimSpace(oppQuery)
	if oppQuery == "" {
		return 0, "Enter an opponent archetype in the search box (e.g. Tearlaments, Labrynth, Snake-Eye)"
	}
	low := strings.ToLower(oppQuery)
	oppSets := map[uint16]bool{}
	for sc, name := range db.Setnames {
		if strings.Contains(strings.ToLower(name), low) {
			oppSets[sc] = true
		}
	}
	var oppCards []*Card
	for _, c := range db.Sorted {
		if c == nil || c.Type&TypeToken != 0 {
			continue
		}
		matched := false
		for _, sc := range c.SetcodeList() {
			if oppSets[sc] {
				matched = true
				break
			}
		}
		if !matched && strings.Contains(strings.ToLower(cardDisplayName(c)), low) {
			matched = true
		}
		if matched {
			oppCards = append(oppCards, c)
		}
	}
	if len(oppCards) == 0 {
		return 0, fmt.Sprintf("No cards found for opponent archetype %q", oppQuery)
	}
	oppDNA := ProfileCardsDNA(oppCards)

	type hatePack struct {
		reason string
		score  float64
		codes  []uint32
	}
	packs := []hatePack{
		{
			reason: "Heavy GY / Mill reliance -> GY lockdowns & Bystials",
			score:  oppDNA.Vec[dnaGYTrigger] + oppDNA.Vec[dnaMillSendGY],
			codes:  []uint32{91800273, 33854624, 6637331, 99177923, 73544866}, // Shifter, Magnamhut, Druiswurm, D.D. Crow, Soul Drain
		},
		{
			reason: "Backrow / Field Spell reliance -> Spell/Trap wipes",
			score:  oppDNA.Vec[dnaBackrowHeavy] + oppDNA.Vec[dnaFieldSpell],
			codes:  []uint32{18144506, 14532163, 8267140, 23002292, 15693423}, // Duster, Lightning Storm, Cosmic Cyclone, Red Reboot, Evenly
		},
		{
			reason: "High Special Summon swarm -> Swarm punisher package",
			score:  oppDNA.Vec[dnaSwarmSpecial] + oppDNA.Vec[dnaTunerSynchro],
			codes:  []uint32{27204311, 94145021, 42141493, 23434538}, // Nibiru, Droll, Fuwalos, Maxx C
		},
		{
			reason: "Extra Deck (Fusion/Synchro/Xyz) focus -> Extra Deck floodgates",
			score:  oppDNA.Vec[dnaFusionPolymer] + oppDNA.Vec[dnaXyzOverlap] + oppDNA.Vec[dnaTunerSynchro],
			codes:  []uint32{83326048, 48130397, 54693926}, // Dimensional Barrier, Super Poly, DRNM
		},
		{
			reason: "Banish-reliant engine -> Banish denial",
			score:  oppDNA.Vec[dnaBanishSynergy],
			codes:  []uint32{34267821, 30459350}, // Artifact Lancea, Imperial Iron Wall
		},
	}
	sort.Slice(packs, func(i, j int) bool { return packs[i].score > packs[j].score })

	counts := deckCardCopies(d)
	added := 0
	var pickedReasons []string
	for _, p := range packs {
		if p.score < 0.12 && len(pickedReasons) >= 2 {
			break
		}
		packAdded := 0
		for _, code := range p.codes {
			if len(d.Side) >= 15 {
				break
			}
			lim := legalMaxCopies(code, db, bl)
			if lim == 0 {
				continue
			}
			want := 2
			if code == 18144506 || code == 33854624 || code == 6637331 || code == 23002292 {
				want = 1
			}
			if want > lim {
				want = lim
			}
			for counts[code] < want && len(d.Side) < 15 && packAdded < 5 {
				d.Side = append(d.Side, code)
				counts[code]++
				added++
				packAdded++
			}
		}
		if packAdded > 0 {
			pickedReasons = append(pickedReasons, fmt.Sprintf("%s (+%d)", p.reason, packAdded))
		}
	}
	if added == 0 {
		return 0, fmt.Sprintf("Side Deck is already full (15/15) or counters for %q are already present", oppQuery)
	}
	rep := fmt.Sprintf(
		"Counter-Meta Assassin vs %s (%d opponent cards analyzed)\nInjected %d Side Deck silver bullet(s):\n  - %s",
		oppQuery, len(oppCards), added, strings.Join(pickedReasons, "\n  - "),
	)
	return added, rep
}

// SecretTechHit describes a non-archetype, non-generic-handtrap hidden synergy card from cards.cdb.
type SecretTechHit struct {
	Card   *Card
	Score  float64
	Reason string
}

// DiscoverSecretTechs scans the entire cards.cdb for non-archetype hidden gems whose Mechanical DNA
// matches the current deck while respecting detected xenolocks and optional constraints.
func DiscoverSecretTechs(d *Deck, db *CardDB, bl *Banlist, mode ConstraintMode, limit int) []SecretTechHit {
	if d == nil || db == nil || len(d.Main) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = 5
	}
	deckSets := map[uint16]bool{}
	inDeck := map[uint32]bool{}
	var deckCards []*Card
	for _, code := range append(append([]uint32(nil), d.Main...), d.Extra...) {
		inDeck[code] = true
		if c := db.Cards[code]; c != nil {
			deckCards = append(deckCards, c)
			for _, sc := range c.SetcodeList() {
				deckSets[sc] = true
			}
		}
	}
	dna := ProfileCardsDNA(deckCards)

	// Exclude standard generic handtraps so Secret Tech Radar surfaces genuinely creative techs.
	genericSkip := map[uint32]bool{}
	for _, code := range handtrapPackageCodes {
		genericSkip[code] = true
	}
	for _, code := range antiHTPackageCodes {
		genericSkip[code] = true
	}

	var hits []SecretTechHit
	for _, c := range db.Sorted {
		if c == nil || c.Type&TypeToken != 0 || c.IsExtra() || inDeck[c.ID] || genericSkip[c.ID] {
			continue
		}
		if legalMaxCopies(c.ID, db, bl) == 0 {
			continue
		}
		if !cardMatchesConstraint(c, mode, dna.DominantAttr) {
			continue
		}
		// Skip cards already belonging to the deck's own archetype(s).
		sameArch := false
		for _, sc := range c.SetcodeList() {
			if deckSets[sc] {
				sameArch = true
				break
			}
		}
		if sameArch {
			continue
		}
		// Respect detected xenolocks!
		if c.IsMonster() {
			if dna.LockAttr != 0 && c.Attribute != dna.LockAttr {
				continue
			}
			if dna.LockRace != 0 && c.Race != dna.LockRace {
				continue
			}
		}

		cv, _, _ := ExtractCardDNA(c)
		sim := dnaCosine(dna.Vec, cv)
		if sim < 0.35 {
			continue
		}
		score := sim * 50.0
		var reasons []string
		if traits := sharedDNATraits(dna.Vec, cv); len(traits) > 0 {
			reasons = append(reasons, strings.Join(traits, " + "))
		}
		if c.IsMonster() {
			if dna.DominantAttr != 0 && c.Attribute == dna.DominantAttr {
				score += 10.0
				reasons = append(reasons, "Matches Attribute")
			}
			if dna.DominantRace != 0 && c.Race == dna.DominantRace {
				score += 10.0
				reasons = append(reasons, "Matches Type")
			}
			if dna.DominantLevel != 0 && c.Level() == dna.DominantLevel {
				score += 10.0
				reasons = append(reasons, fmt.Sprintf("Lv%d Xyz/Synchro match", c.Level()))
			}
		}
		if InferDefaultCardRole(c, db) == RoleExtender || InferDefaultCardRole(c, db) == RoleStarter {
			score += 8.0
		}
		hits = append(hits, SecretTechHit{
			Card:   c,
			Score:  score,
			Reason: strings.Join(reasons, " · "),
		})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Card.ID < hits[j].Card.ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// InjectSecretTechsNative discovers and injects the top non-archetype Secret Tech cards into the deck.
func InjectSecretTechsNative(d *Deck, db *CardDB, bl *Banlist, mode ConstraintMode) (int, string) {
	if d == nil || db == nil || len(d.Main) == 0 {
		return 0, "Add cards to your deck first so Secret Tech Radar can profile its Mechanical DNA"
	}
	hits := DiscoverSecretTechs(d, db, bl, mode, 4)
	if len(hits) == 0 {
		return 0, "No matching non-archetype secret techs found under current banlist & constraints"
	}
	counts := deckCardCopies(d)
	added := 0
	var lines []string
	for _, h := range hits {
		lim := constraintCopyCap(legalMaxCopies(h.Card.ID, db, bl), mode)
		if lim == 0 || len(d.Main) >= 60 {
			continue
		}
		want := 2
		if want > lim {
			want = lim
		}
		cAdded := 0
		for counts[h.Card.ID] < want && len(d.Main) < 60 {
			d.Main = append(d.Main, h.Card.ID)
			counts[h.Card.ID]++
			added++
			cAdded++
		}
		if cAdded > 0 {
			lines = append(lines, fmt.Sprintf("+%dx %s (%s)", cAdded, cardDisplayName(h.Card), h.Reason))
		}
	}
	if added == 0 {
		return 0, "Main Deck is already at 60 cards"
	}
	rep := fmt.Sprintf("Secret Tech Radar (Non-Archetype Mechanical DNA Matches):\n  - %s", strings.Join(lines, "\n  - "))
	return added, rep
}
