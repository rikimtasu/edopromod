package duel

import "strings"

// The three Mulcharmies cover different groups of summon locations.
type botMove uint8

const (
	fromHand botMove = 1 << iota
	fromDeckOrExtra
	fromGraveOrBanished
	addFromDeck
	anySpecialSummon = fromHand | fromDeckOrExtra | fromGraveOrBanished
)

type botEffectKey struct {
	player int
	code   uint32
	loc    uint32
	desc   uint64
}

type botMoveHistory struct {
	responses SoloResponses
	revealed  [2]uint32 // last hand card shown to the other seat this turn, no slot information
	equips    [2][8]ZoneRef
	turn      [2]botTurn
	game      [2]botGamePlan
	resolving botMove
	outcomes  map[botEffectKey]botMove
}

func (h *botMoveHistory) setEquip(eqCon, eqSeq int, target ZoneRef) {
	if eqCon >= 0 && eqCon <= 1 && eqSeq >= 0 && eqSeq < len(h.equips[eqCon]) {
		h.equips[eqCon][eqSeq] = target
	}
}

func (h *botMoveHistory) clearEquipFromZone(con int, baseLoc uint32, seq int) {
	if con < 0 || con > 1 || seq < 0 {
		return
	}
	if baseLoc == LocSZone && seq < len(h.equips[con]) {
		h.equips[con][seq] = ZoneRef{}
	}
	if baseLoc == LocMZone {
		for p := range 2 {
			for s := range h.equips[p] {
				t := h.equips[p][s]
				if t.Loc == LocMZone && t.Con == con && t.Seq == seq {
					h.equips[p][s] = ZoneRef{}
				}
			}
		}
	}
}

// Keep activations separate by seat: an opponent using a card in a mirror
// match does not spend our copy. Only a resolved Maxx "C" imposes a cost.
type botTurn struct {
	activated        map[uint32]bool
	activations      int                  // two activations of the same card are separate interruption windows
	redirected       map[botRedirect]bool // do not retry a suggested action after cancellation
	attacked         [7]bool
	banishedEffect   map[uint32]bool // separate from the same monster's field effect
	negated          uint32
	negations        int // remains monotonic when tactics consume the last negated card
	maxxC            bool
	fuwalos          bool
	ryzealPluginLock bool
}

// A summon and a subsequent ignition effect are distinct decisions.
type botRedirect struct {
	code     uint32
	category int
	loc      uint32
}

func (a ActionOption) redirectKey() botRedirect { return botRedirect{a.Code, a.Category, a.Loc} }

func (t *botTurn) activate(code uint32) {
	t.activations++
	if t.activated == nil {
		t.activated = make(map[uint32]bool)
	}
	t.activated[code] = true
}

// Learn from zones alone. In particular, the native core may include a secret
// card code on a Deck -> Hand move even when the bot never sees that card.
func (h *botMoveHistory) observeMove(chain []ChainLink, player int, src, dst, reason uint32) {
	var move botMove
	switch {
	case src == LocDeck && dst == LocHand:
		move = addFromDeck
	case dst == LocMZone && reason&ReasonSpSummon != 0:
		switch src {
		case LocHand:
			move = fromHand
		case LocDeck, LocExtra:
			move = fromDeckOrExtra
		case LocGrave, LocRemoved:
			move = fromGraveOrBanished
		}
	default:
		return
	}
	for _, link := range chain {
		if link.Solving && link.Con == player && !link.Negated {
			h.resolving |= move
			return
		}
	}
}

// Keep only outcomes common to all successful resolutions of this effect.
// A negated activation says nothing about what the opponent intended to do.
func (h *botMoveHistory) finish(link ChainLink) {
	if !link.Solving || link.Negated || link.Code == 0 {
		return
	}
	if h.outcomes == nil {
		h.outcomes = make(map[botEffectKey]botMove)
	}
	key := botEffectKey{link.Con, link.Code, link.Loc, link.Desc}
	result := h.resolving
	if previous, ok := h.outcomes[key]; ok {
		result &= previous
	}
	h.outcomes[key] = result
}

func botEffectMove(st *DuelState, code uint32, label string) botMove {
	// A chain label identifies the selected effect more precisely than the
	// whole card. Only use script operations when there is one effect.
	if label == "" {
		if ir := st.CardIR(code); ir != nil && len(ir.Effects) > 0 {
			if len(ir.Effects) != 1 {
				return 0
			}
			var move botMove
			for _, op := range ir.Effects[0].OpActions {
				switch op {
				case "SPECIAL_SUMMON_FROM_HAND":
					move |= fromHand
				case "SPECIAL_SUMMON_FROM_DECK":
					move |= fromDeckOrExtra
				case "SPECIAL_SUMMON_FROM_GRAVE", "SPECIAL_SUMMON_FROM_BANISHED":
					move |= fromGraveOrBanished
				case "DRAW", "SEARCH_DECK":
					move |= addFromDeck
				}
			}
			// Operation parsing can see several locations in one Lua
			// function (e.g. a choice between the hand and the Deck).
			if sources := move & anySpecialSummon; sources&(sources-1) != 0 {
				return 0
			}
			if move != 0 {
				return move
			}
		}
		if st.DB == nil || st.DB.Cards[code] == nil {
			return 0
		}
		card := st.DB.Cards[code]
		label = card.DescEN
		if label == "" {
			label = card.Desc
		}
		if strings.ContainsAny(strings.TrimSuffix(strings.TrimSpace(label), "."), ".\n•") {
			return 0
		}
	}
	text := strings.ToLower(strings.TrimSpace(label))
	if strings.Contains(text, "opponent") || strings.Contains(text, "cannot") || strings.Contains(text, "negate") || strings.Contains(text, " or ") {
		return 0
	}
	if _, action, ok := strings.Cut(text, "special summon "); ok {
		switch {
		case strings.Contains(action, "from your deck"), strings.Contains(action, "from the deck"), strings.Contains(action, "from your extra deck"):
			return fromDeckOrExtra
		case strings.Contains(action, "from your hand"):
			return fromHand
		case strings.Contains(action, "from your gy"), strings.Contains(action, "from your graveyard"), strings.Contains(action, "your banished"):
			return fromGraveOrBanished
		}
	}
	if strings.HasPrefix(text, "draw ") || strings.Contains(text, "add ") && strings.Contains(text, "from your deck to your hand") {
		return addFromDeck
	}
	return 0
}

func predictBotOpponentMove(st *DuelState, opp int) botMove {
	if n := len(st.ChainStack); n > 0 {
		top := st.ChainStack[n-1]
		if top.Con != opp || top.Negated || top.Solved || top.Solving || top.Code == 0 {
			return 0
		}
		if move, seen := st.botReads.outcomes[botEffectKey{opp, top.Code, top.Loc, top.Desc}]; seen {
			return move
		}
		return botEffectMove(st, top.Code, top.DescText)
	}
	return predictedBotFollowUp(st, opp)
}

func predictedBotFollowUp(st *DuelState, opp int) botMove {
	// A searched Spell can continue the combo immediately. Avoid assuming a
	// revealed monster has a free Normal Summon or a Trap can activate in hand.
	code := st.botReads.revealed[opp]
	if code == 0 || st.DB == nil || st.botReads.turn[opp].activated[code] {
		return 0
	}
	if card := st.DB.Cards[code]; card != nil && card.IsSpell() {
		return botEffectMove(st, code, "")
	}
	return 0
}

// A field negate can answer this monster but cannot stop the search Spell
// shown earlier. Require a single face-up target so the offer of Veiler or
// Imperm actually tells us the source can be targeted.
func botSaveAshForSearch(st *DuelState, pr Prompt, top ChainLink) int {
	if pr.Forced || pr.SpeCount == 0x7f || st.TurnPlayer != top.Con || len(st.ChainStack) != 1 ||
		(st.Phase != PhaseMain1 && st.Phase != PhaseMain2) || !botLiveFieldSource(st, top) ||
		predictedBotFollowUp(st, top.Con)&addFromDeck == 0 || !botAshCanStop(st, top) {
		return -1
	}
	for _, lock := range st.ActiveTurnLocks {
		if lock.SourceCode == CardDrollLockBird {
			return -1
		}
	}
	for seq, fc := range st.MZone[top.Con] {
		if seq != top.Seq && fc.IsFaceUp() {
			return -1
		}
	}
	best := -1
	for i, ch := range pr.Cards {
		if ch.ClientMode != 0 || ch.Con != 1-top.Con {
			continue
		}
		if ch.Code == CardEffectVeiler && ch.Loc == LocHand {
			return i
		}
		if ch.Code == CardImpermanence && (ch.Loc == LocHand || ch.Loc == LocSZone) {
			best = i
		}
	}
	return best
}

const (
	cardMulcharmyPurulia = 84192580
	cardMulcharmyMeowls  = 87126721
)

// Only two Mulcharmy activations are available. Before the opponent's first
// Main Phase, prefer covering the Deck and Extra Deck over empty piles.
func openingFuwalos(st *DuelState, me int, chosen CardChoice) int {
	opp := 1 - me
	if chosen.Con != me || chosen.Loc != LocHand || chosen.ClientMode != 0 || st.TurnPlayer != opp ||
		(st.Turn != 1 && st.Turn != 2) || (st.Phase != PhaseDraw && st.Phase != PhaseStandby) {
		return -1
	}
	if st.DeckCount[me] <= 18 || st.ExtraCount[opp] == 0 || len(st.Grave[opp]) != 0 || len(st.Removed[opp]) != 0 || st.botReads.turn[me].activated[CardMulcharmyFuwa] {
		return -1
	}
	// Preserve responses to a live effect. Purulia can be our first discard.
	if len(st.ChainStack) != 0 && (len(st.ChainStack) != 1 || st.ChainStack[0].Con != me || st.ChainStack[0].Code != cardMulcharmyPurulia) {
		return -1
	}
	for i, c := range st.ActivePrompt.Cards {
		if c.Con == me && c.Loc == LocHand && c.ClientMode == 0 && c.Code == CardMulcharmyFuwa {
			return i
		}
	}
	return -1
}

func botDrawCoverage(code uint32) botMove {
	switch code {
	case CardMaxxC:
		return anySpecialSummon
	case CardMulcharmyFuwa:
		return fromDeckOrExtra
	case cardMulcharmyPurulia:
		return fromHand
	case cardMulcharmyMeowls:
		return fromGraveOrBanished
	}
	return 0
}

// Only recommend a different response in a normal optional Main Phase window.
// Keep direct negates and other tactical choices under the existing policy.
func predictedBotInterrupt(st *DuelState, pr Prompt, me, chosen int) int {
	if pr.Forced || pr.SpeCount == 0x7f || st.TurnPlayer == me || (st.Phase != PhaseMain1 && st.Phase != PhaseMain2) {
		return -1
	}
	if len(pr.Cards) == 0 {
		return -1
	}
	for _, lock := range st.ActiveTurnLocks {
		if lock.SourceCode == CardDrollLockBird || lock.Player == me && isLingeringDrawHandtrapCode(lock.SourceCode) {
			return -1
		}
	}
	for _, link := range st.ChainStack {
		if link.Code == CardDrollLockBird || link.Con == me && isLingeringDrawHandtrapCode(link.Code) {
			return -1
		}
	}
	move := predictBotOpponentMove(st, 1-me)
	if chosen >= 0 && move&botDrawCoverage(pr.Cards[chosen].Code) != 0 {
		return chosen
	}
	best := -1
	for i, ch := range pr.Cards {
		if ch.ClientMode != 0 || ch.Con != me || ch.Loc != LocHand {
			continue
		}
		if ch.Code == CardDrollLockBird && move&addFromDeck != 0 {
			return i
		}
		if st.DeckCount[me] > 18 && move&botDrawCoverage(ch.Code) != 0 && (best < 0 || ch.Code == CardMaxxC) {
			best = i
		}
	}
	return best
}
