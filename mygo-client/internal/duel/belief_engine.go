package duel

import (
	"math"
	"sort"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// Handtrap belief archetype tags.
const (
	BeliefTagAsh         = "ASH_BLOSSOM"
	BeliefTagMaxxC       = "MAXX_C"
	BeliefTagImpermVeil  = "IMPERM_VEILER"
	BeliefTagNibiru      = "NIBIRU"
	BeliefTagGhostOgre   = "GHOST_OGRE"
	BeliefTagGhostBelle  = "GHOST_BELLE"
	BeliefTagDroll       = "DROLL"
)

// HandtrapBelief tracks the Bayesian posterior probability that the opponent holds at least
// one live copy of a handtrap category, updated strictly from public windows and draws.
// Inspired by YZJEDG/ygo-duel-ai's belief_engine.cpp.
type HandtrapBelief struct {
	Tag                  string
	Label                string
	Probability          float64
	PassObservations     int
	NoWindowObservations int
}

// OpponentArchetypeProfile captures a 6-axis threat profile computed strictly from
// legally revealed opponent cards and observed public timing windows.
type OpponentArchetypeProfile struct {
	ReflectThreat   float64
	OTKThreat       float64
	BurnFTKThreat   float64
	HeavyTrapThreat float64
	ComboMetaThreat float64
	HandtrapDensity float64
}

// TimingWindowEvent summarizes a public priority window (or pass) observed during a duel.
type TimingWindowEvent struct {
	WindowPlayer     int    // 0 = local, 1 = opponent
	PlayerActivated  bool   // true if window player activated a card/effect
	ActivatedCode    uint32 // passcode activated when PlayerActivated == true
	HadOptionalChain bool   // true if window player had an optional chain prompt/window
	IsSummonWindow   bool   // true on summon-response window
	AfterDeckSearch  bool   // true right after a Deck -> Hand search in Main Phase
	LastChainCode    uint32 // passcode of the chain link being responded to (if any)
	LastChainLoc     uint32 // location of the chain link (e.g. LocMZone, LocGrave)
	TurnSummonCount  int    // cumulative summons by local player this turn
	Phase            uint16
}

// BeliefSnapshot is an immutable readout of fair hidden-info counts, sorted handtrap beliefs,
// and the 6-axis opponent archetype threat profile.
type BeliefSnapshot struct {
	OppUnknownHandCount    int
	OppFacedownFieldCount  int
	OppDeckCount           int
	OppRevealedUniqueCards int
	OppKnownCardCounts     map[uint32]int
	HandtrapBeliefs        []HandtrapBelief
	ArchetypeProfile       OpponentArchetypeProfile
}

// BeliefEngine maintains a fair hidden-information ledger and timing-window Bayesian
// posterior over opponent handtraps without ever peeking unrevealed cards.
type BeliefEngine struct {
	db                   *data.CardDB
	irCache              *CardIRCache
	oppUnknownHandCount  int
	oppFacedownCount     int
	oppDeckCount         int
	oppChainEvents       int
	oppSummonWindows     int
	oppBattleEvents      int
	maxTurnSummonsSeen   int
	oppKnownCardCounts   map[uint32]int
	beliefs              []HandtrapBelief
	priorDeckRate        map[string]float64
}

// NewBeliefEngine initializes a BeliefEngine with competitive default handtrap priors.
func NewBeliefEngine(db *data.CardDB, irCache *CardIRCache) *BeliefEngine {
	be := &BeliefEngine{
		db:                 db,
		irCache:            irCache,
		oppKnownCardCounts: map[uint32]int{},
	}
	be.initDefaultPriors()
	return be
}

func (b *BeliefEngine) initDefaultPriors() {
	b.beliefs = []HandtrapBelief{
		{Tag: BeliefTagAsh, Label: "Ash Blossom", Probability: 0.35},
		{Tag: BeliefTagMaxxC, Label: "Maxx \"C\" / Mulcharmy", Probability: 0.30},
		{Tag: BeliefTagImpermVeil, Label: "Imperm / Veiler", Probability: 0.30},
		{Tag: BeliefTagDroll, Label: "Droll & Lock Bird", Probability: 0.18},
		{Tag: BeliefTagGhostOgre, Label: "Ghost Ogre", Probability: 0.18},
		{Tag: BeliefTagNibiru, Label: "Nibiru", Probability: 0.15},
		{Tag: BeliefTagGhostBelle, Label: "Ghost Belle", Probability: 0.15},
	}
	b.priorDeckRate = map[string]float64{
		BeliefTagAsh:        0.075, // ~3/40
		BeliefTagMaxxC:      0.075, // ~3/40
		BeliefTagImpermVeil: 0.075, // ~3/40
		BeliefTagDroll:      0.050, // ~2/40
		BeliefTagGhostOgre:  0.050, // ~2/40
		BeliefTagNibiru:     0.035, // ~1-2/40
		BeliefTagGhostBelle: 0.035, // ~1-2/40
	}
}

// Reset clears duel-specific observations while preserving DB/IR pointers.
func (b *BeliefEngine) Reset() {
	if b == nil {
		return
	}
	b.oppUnknownHandCount = 0
	b.oppFacedownCount = 0
	b.oppDeckCount = 0
	b.oppChainEvents = 0
	b.oppSummonWindows = 0
	b.oppBattleEvents = 0
	b.maxTurnSummonsSeen = 0
	b.oppKnownCardCounts = map[uint32]int{}
	b.initDefaultPriors()
}

// ClassifyHandtrapTag maps a card passcode (and optional CardIR) to its belief bucket tag.
func ClassifyHandtrapTag(code uint32, irCache *CardIRCache) string {
	switch code {
	case 14558127: // Ash Blossom & Joyous Spring
		return BeliefTagAsh
	case 23434538, 42141493, 84192580, 87126721: // Maxx "C", Mulcharmy Fuwalos/Purulia/Meowls
		return BeliefTagMaxxC
	case 10045474, 97268402, 52038441: // Infinite Impermanence, Effect Veiler, Ghost Mourner
		return BeliefTagImpermVeil
	case 27204311: // Nibiru, the Primal Being
		return BeliefTagNibiru
	case 59438930: // Ghost Ogre & Snow Rabbit
		return BeliefTagGhostOgre
	case 73642296: // Ghost Belle & Haunted Mansion
		return BeliefTagGhostBelle
	case 94145021: // Droll & Lock Bird
		return BeliefTagDroll
	}
	if irCache == nil || code == 0 {
		return ""
	}
	ir := irCache.Get(code)
	if ir == nil || !ir.IsHandtrap {
		return ""
	}
	if ir.HasCategory("NEGATE") || ir.HasCategory("DISABLE") {
		return BeliefTagImpermVeil
	}
	if ir.HasCategory("DRAW") {
		return BeliefTagMaxxC
	}
	if ir.HasCategory("DESTROY") {
		return BeliefTagGhostOgre
	}
	return ""
}

// LoadOpponentPriorDeck calibrates initial handtrap probabilities from a known opponent decklist
// (e.g. practice/solo match or Game 2+ sideboard intelligence) using P(>=1 in 5) = 1 - (1-rate)^5.
func (b *BeliefEngine) LoadOpponentPriorDeck(deckCodes []uint32) {
	if b == nil || len(deckCodes) == 0 {
		return
	}
	counts := map[string]int{}
	for _, code := range deckCodes {
		if tag := ClassifyHandtrapTag(code, b.irCache); tag != "" {
			counts[tag]++
		}
	}
	total := float64(len(deckCodes))
	if total < 1 {
		total = 1
	}
	for i := range b.beliefs {
		tag := b.beliefs[i].Tag
		rate := clampFloat(float64(counts[tag])/total, 0.0, 0.5)
		b.priorDeckRate[tag] = rate
		b.beliefs[i].Probability = clampFloat(1.0-math.Pow(1.0-rate, 5.0), 0.01, 0.95)
	}
}

func (b *BeliefEngine) findBelief(tag string) *HandtrapBelief {
	for i := range b.beliefs {
		if b.beliefs[i].Tag == tag {
			return &b.beliefs[i]
		}
	}
	return nil
}

// Prob returns the current posterior probability for tag (0 if unknown).
func (b *BeliefEngine) Prob(tag string) float64 {
	if b == nil {
		return 0
	}
	if hb := b.findBelief(tag); hb != nil {
		return hb.Probability
	}
	return 0
}

func (b *BeliefEngine) cardTriggersAsh(code uint32) bool {
	if code == 0 {
		return false
	}
	if b.irCache != nil {
		if ir := b.irCache.Get(code); ir != nil && ir.HasScript {
			return ir.HasCategory("SEARCH") || ir.HasCategory("TOHAND") ||
				ir.HasCategory("DRAW") || ir.HasCategory("SPECIAL_SUMMON") ||
				ir.HasCategory("TOGRAVE")
		}
	}
	if b.db != nil {
		if c := b.db.Cards[code]; c != nil {
			low := strings.ToLower(c.DescEN)
			if low == "" {
				low = strings.ToLower(c.Desc)
			}
			return strings.Contains(low, "from your deck") ||
				strings.Contains(low, "from the deck") ||
				strings.Contains(low, "draw ")
		}
	}
	return false
}

func (b *BeliefEngine) cardTriggersSpecialSummon(code uint32) bool {
	if code == 0 {
		return false
	}
	if b.irCache != nil {
		if ir := b.irCache.Get(code); ir != nil && ir.HasScript {
			return ir.HasCategory("SPECIAL_SUMMON")
		}
	}
	if b.db != nil {
		if c := b.db.Cards[code]; c != nil {
			low := strings.ToLower(c.DescEN)
			if low == "" {
				low = strings.ToLower(c.Desc)
			}
			return strings.Contains(low, "special summon")
		}
	}
	return false
}

func (b *BeliefEngine) cardTriggersBelle(code uint32) bool {
	if code == 0 {
		return false
	}
	if b.irCache != nil {
		if ir := b.irCache.Get(code); ir != nil && ir.HasScript {
			return ir.HasActivateLocation("LOCATION_GRAVE") || ir.HasOpAction("SPECIAL_SUMMON_FROM_GRAVE") || ir.HasCostAction("BANISH_FROM_GRAVE")
		}
	}
	if b.db != nil {
		if c := b.db.Cards[code]; c != nil {
			low := strings.ToLower(c.DescEN)
			if low == "" {
				low = strings.ToLower(c.Desc)
			}
			return strings.Contains(low, "from your gy") || strings.Contains(low, "from either gy") || strings.Contains(low, "banish") && strings.Contains(low, "gy")
		}
	}
	return false
}

// ObserveTimingWindow updates posterior beliefs from an observed opponent timing window.
func (b *BeliefEngine) ObserveTimingWindow(evt TimingWindowEvent) {
	if b == nil || evt.WindowPlayer == 0 {
		return
	}
	if evt.PlayerActivated {
		b.oppChainEvents++
		if evt.ActivatedCode != 0 {
			if tag := ClassifyHandtrapTag(evt.ActivatedCode, b.irCache); tag != "" {
				if hb := b.findBelief(tag); hb != nil {
					// Opponent spent one copy; residual probability of holding ANOTHER copy drops.
					hb.Probability = clampFloat(hb.Probability*0.45, 0.01, 0.99)
				}
			}
		}
		return
	}
	if evt.IsSummonWindow {
		b.oppSummonWindows++
	}
	if evt.TurnSummonCount > b.maxTurnSummonsSeen {
		b.maxTurnSummonsSeen = evt.TurnSummonCount
	}
	if evt.Phase == PhaseBattleSt || evt.Phase == PhaseBattle || evt.Phase == PhaseDamage || evt.Phase == PhaseDamageCal || evt.Phase == PhaseBattleEnd {
		b.oppBattleEvents++
	}
	if !evt.HadOptionalChain {
		return
	}

	// 1. ASH_BLOSSOM: decay ONLY on search/draw/deck-send/deck-summon chains.
	if b.cardTriggersAsh(evt.LastChainCode) {
		if hb := b.findBelief(BeliefTagAsh); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.85, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 2. NIBIRU: NEVER decay before 5 summons in the turn!
	if evt.TurnSummonCount >= 5 {
		if hb := b.findBelief(BeliefTagNibiru); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.55, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 3. MAXX_C: decay on summon window or Special Summon chain pass.
	if evt.IsSummonWindow || b.cardTriggersSpecialSummon(evt.LastChainCode) {
		if hb := b.findBelief(BeliefTagMaxxC); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.88, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 4. IMPERM_VEILER: decay mildly on summon landing window or on-field monster activation.
	if evt.IsSummonWindow || evt.LastChainLoc == LocMZone {
		if hb := b.findBelief(BeliefTagImpermVeil); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.90, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 5. GHOST_OGRE: decay mildly when opponent passes on-field activation.
	if evt.LastChainLoc == LocMZone || evt.LastChainLoc == LocSZone {
		if hb := b.findBelief(BeliefTagGhostOgre); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.92, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 6. GHOST_BELLE: decay on GY interaction pass.
	if b.cardTriggersBelle(evt.LastChainCode) {
		if hb := b.findBelief(BeliefTagGhostBelle); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.86, 0.01, 0.99)
			hb.PassObservations++
		}
	}
	// 7. DROLL: decay if opponent passes right after a Main Phase search.
	if evt.AfterDeckSearch && (evt.Phase == PhaseMain1 || evt.Phase == PhaseMain2) {
		if hb := b.findBelief(BeliefTagDroll); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.75, 0.01, 0.99)
			hb.PassObservations++
		}
	}
}

// ObserveNoResponseOpportunity applies sharper Bayesian decay when our action resolved
// cleanly with NO opponent response window at all.
func (b *BeliefEngine) ObserveNoResponseOpportunity(myActionCode uint32, myActionLoc uint32, turnSummons int, afterSearch bool) {
	if b == nil {
		return
	}
	if turnSummons > b.maxTurnSummonsSeen {
		b.maxTurnSummonsSeen = turnSummons
	}
	if myActionCode != 0 {
		if b.cardTriggersAsh(myActionCode) {
			if hb := b.findBelief(BeliefTagAsh); hb != nil {
				hb.Probability = clampFloat(hb.Probability*0.55, 0.01, 0.99)
				hb.NoWindowObservations++
			}
		}
		if b.cardTriggersSpecialSummon(myActionCode) {
			if hb := b.findBelief(BeliefTagMaxxC); hb != nil {
				hb.Probability = clampFloat(hb.Probability*0.70, 0.01, 0.99)
				hb.NoWindowObservations++
			}
		}
		if myActionLoc == LocMZone {
			if hb := b.findBelief(BeliefTagImpermVeil); hb != nil {
				hb.Probability = clampFloat(hb.Probability*0.72, 0.01, 0.99)
				hb.NoWindowObservations++
			}
		}
		if b.cardTriggersBelle(myActionCode) {
			if hb := b.findBelief(BeliefTagGhostBelle); hb != nil {
				hb.Probability = clampFloat(hb.Probability*0.65, 0.01, 0.99)
				hb.NoWindowObservations++
			}
		}
	}
	if turnSummons >= 5 {
		if hb := b.findBelief(BeliefTagNibiru); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.40, 0.01, 0.99)
			hb.NoWindowObservations++
		}
	}
	if afterSearch {
		if hb := b.findBelief(BeliefTagDroll); hb != nil {
			hb.Probability = clampFloat(hb.Probability*0.45, 0.01, 0.99)
			hb.NoWindowObservations++
		}
	}
}

// ObserveDraw increases posterior handtrap probabilities whenever the opponent draws cards.
func (b *BeliefEngine) ObserveDraw(isOpponent bool, count int) {
	if b == nil || !isOpponent || count <= 0 {
		return
	}
	for i := range b.beliefs {
		tag := b.beliefs[i].Tag
		rate := b.priorDeckRate[tag]
		if rate <= 0 {
			continue
		}
		pDraw := 1.0 - math.Pow(1.0-rate, float64(count))
		b.beliefs[i].Probability = clampFloat(1.0-(1.0-b.beliefs[i].Probability)*(1.0-pDraw), 0.01, 0.99)
	}
}

// ObserveState syncs fair hidden-info counts strictly from legally public DuelState fields.
func (b *BeliefEngine) ObserveState(st *DuelState) {
	if b == nil || st == nil {
		return
	}
	if b.db == nil {
		b.db = st.DB
	}
	if b.irCache == nil {
		b.irCache = st.IRCache
	}
	b.oppDeckCount = st.DeckCount[1]
	unknownHand := 0
	for _, hc := range st.Hand[1] {
		if hc == nil || hc.Code == 0 {
			unknownHand++
		}
	}
	b.oppUnknownHandCount = unknownHand

	facedown := 0
	for _, fc := range st.MZone[1] {
		if fc != nil && !fc.IsFaceUp() {
			facedown++
		}
	}
	for _, fc := range st.SZone[1] {
		if fc != nil && !fc.IsFaceUp() {
			facedown++
		}
	}
	b.oppFacedownCount = facedown

	for code, cnt := range st.OpponentSeen {
		if code != 0 && cnt > b.oppKnownCardCounts[code] {
			b.oppKnownCardCounts[code] = cnt
		}
	}
}

// Snapshot returns a fair belief & 6-axis archetype threat snapshot sorted by descending probability.
func (b *BeliefEngine) Snapshot(st *DuelState) BeliefSnapshot {
	if st != nil {
		b.ObserveState(st)
	}
	snap := BeliefSnapshot{
		OppUnknownHandCount:    b.oppUnknownHandCount,
		OppFacedownFieldCount:  b.oppFacedownCount,
		OppDeckCount:           b.oppDeckCount,
		OppRevealedUniqueCards: len(b.oppKnownCardCounts),
		OppKnownCardCounts:     make(map[uint32]int, len(b.oppKnownCardCounts)),
		HandtrapBeliefs:        make([]HandtrapBelief, len(b.beliefs)),
	}
	for k, v := range b.oppKnownCardCounts {
		snap.OppKnownCardCounts[k] = v
	}
	copy(snap.HandtrapBeliefs, b.beliefs)
	sort.Slice(snap.HandtrapBeliefs, func(i, j int) bool {
		if snap.HandtrapBeliefs[i].Probability != snap.HandtrapBeliefs[j].Probability {
			return snap.HandtrapBeliefs[i].Probability > snap.HandtrapBeliefs[j].Probability
		}
		return snap.HandtrapBeliefs[i].Tag < snap.HandtrapBeliefs[j].Tag
	})

	snap.ArchetypeProfile = b.computeArchetypeProfile()
	return snap
}

func (b *BeliefEngine) computeArchetypeProfile() OpponentArchetypeProfile {
	var totalKnown int
	var reflectHits, otkHits, burnHits, trapHits, comboHits, htHits float64

	for code, cnt := range b.oppKnownCardCounts {
		totalKnown += cnt
		w := float64(cnt)
		var card *data.Card
		if b.db != nil {
			card = b.db.Cards[code]
		}
		var ir *CardIR
		if b.irCache != nil {
			ir = b.irCache.Get(code)
		}
		name := ""
		var isMon, isTrap, isCounter, isEquip bool
		var atk, def int32
		if card != nil {
			name = card.Name + " " + card.NameEN + " " + card.NameZH
			isMon = card.IsMonster()
			isTrap = card.IsTrap()
			isCounter = isTrap && card.Type&data.TypeCounter != 0
			isEquip = card.IsSpell() && card.Type&data.TypeEquip != 0
			atk, def = card.ATK, card.DEF
		}
		// 1. Reflect threat (Mikanko, Yubel, 0/0 reflect bodies)
		if nameHasAny(name, "Mikanko", "Yubel", "御巫", "于贝尔", "尤贝尔") ||
			(isMon && atk == 0 && def == 0 && ir.HasCategory("DAMAGE")) {
			reflectHits += w * 2.0
		} else if isEquip && ir.HasCategory("DAMAGE") {
			reflectHits += w
		}
		// 2. OTK threat (Tenpai, Lunalight, high ATK beaters)
		if nameHasAny(name, "Tenpai", "Lunalight", "天杯", "月光") {
			otkHits += w * 2.0
		} else if (isMon && atk >= 2400) || ir.HasCategory("ATKCHANGE") {
			otkHits += w * 0.7
		}
		// 3. Burn / FTK threat
		if (!isEquip && ir.HasCategory("DAMAGE")) || nameHasAny(name, "Chain Strike", "Wave-Motion Cannon", "Ring of Destruction", "连锁爆击", "波动加农") {
			burnHits += w * 1.8
		}
		// 4. Heavy trap threat (Labrynth, Traptrix, Eldlich, counter/normal traps)
		if nameHasAny(name, "Labrynth", "Traptrix", "Eldlich", "白银", "拉比林斯", "虫惑魔", "黄金卿") {
			trapHits += w * 1.8
		} else if isCounter {
			trapHits += w * 1.5
		} else if isTrap {
			trapHits += w
		}
		// 5. Combo / meta expansion density
		if ir.HasCategory("SPECIAL_SUMMON") || ir.HasCategory("SEARCH") || ir.HasCategory("TOHAND") || ir.HasCategory("FUSION_SUMMON") {
			comboHits += w
		} else if card != nil {
			low := strings.ToLower(card.DescEN)
			if strings.Contains(low, "special summon") || strings.Contains(low, "add 1 ") {
				comboHits += w * 0.8
			}
		}
		// 6. Observed handtrap count
		if (ir != nil && ir.IsHandtrap) || ClassifyHandtrapTag(code, b.irCache) != "" {
			htHits += w
		}
	}

	denom := math.Max(4.0, float64(totalKnown))
	var beliefMean float64
	if len(b.beliefs) > 0 {
		for _, hb := range b.beliefs {
			beliefMean += hb.Probability
		}
		beliefMean /= float64(len(b.beliefs))
	}
	battleSig := clampFloat(float64(b.oppBattleEvents)/6.0, 0, 1)
	chainSig := clampFloat(float64(b.oppChainEvents)/10.0, 0, 1)
	summonSig := clampFloat(float64(b.maxTurnSummonsSeen)/8.0, 0, 1)
	facedownSig := clampFloat(float64(b.oppFacedownCount)/5.0, 0, 1)

	return OpponentArchetypeProfile{
		ReflectThreat:   clampFloat(reflectHits/denom, 0, 1),
		OTKThreat:       clampFloat(0.75*(otkHits/denom)+0.25*battleSig, 0, 1),
		BurnFTKThreat:   clampFloat(0.80*(burnHits/denom)+0.20*chainSig, 0, 1),
		HeavyTrapThreat: clampFloat(0.70*(trapHits/denom)+0.30*facedownSig, 0, 1),
		ComboMetaThreat: clampFloat(0.60*(comboHits/denom)+0.40*summonSig, 0, 1),
		HandtrapDensity: clampFloat(0.45*(htHits/denom)+0.55*beliefMean, 0, 1),
	}
}

func nameHasAny(s string, needles ...string) bool {
	if s == "" {
		return false
	}
	low := strings.ToLower(s)
	for _, n := range needles {
		if strings.Contains(low, strings.ToLower(n)) {
			return true
		}
	}
	return false
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
