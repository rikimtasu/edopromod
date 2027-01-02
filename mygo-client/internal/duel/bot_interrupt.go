package duel

import "bytes"

const (
	cardCalledBy = 24224830
	cardDDCrow   = 24508238
)

// A hand trap may have discarded itself as cost, or a graveyard effect may
// already have banished its source. Check the public pile after costs are paid.
func botCanCallBy(st *DuelState, link ChainLink) bool {
	if link.Code == 0 || link.Negated || link.Solved || link.Solving {
		return false
	}
	if st.DB != nil {
		if card := st.DB.Cards[link.Code]; card != nil && !card.IsMonster() {
			return false
		}
	}
	for _, fc := range st.Grave[link.Con] {
		if fc != nil && fc.Code == link.Code {
			return true
		}
	}
	return false
}

func botLiveFieldSource(st *DuelState, link ChainLink) bool {
	if link.Loc != LocMZone || link.Solved || link.Solving || link.Negated {
		return false
	}
	fc := st.getCard(link.Con, LocMZone, link.Seq)
	return fc != nil && fc.IsFaceUp() && !fc.Disabled && fc.Code == link.Code && link.Code != 0
}

// The core sends MSG_CHAINING before asking for the response card's target.
// Only correct a recognized single-target negate with a matching offered card.
func botInterruptTarget(st *DuelState, pr Prompt) (int, bool) {
	n := len(st.ChainStack)
	if pr.Kind != PromptSelectCard || pr.Min != 1 || pr.Max != 1 || len(pr.Cards) < 2 || n < 2 {
		return 0, false
	}
	me := st.mapPlayer(uint8(pr.Player))
	response, source := st.ChainStack[n-1], st.ChainStack[n-2]
	if response.Con != me || source.Con != 1-me || response.Negated || response.Solved || response.Solving {
		return 0, false
	}
	switch response.Code {
	case CardEffectVeiler, CardImpermanence:
		// Classic YGOPro uses DISABLE; extended format uses FACEUP or NEGATE.
		if pr.SelectHint != 573 && pr.SelectHint != 514 && pr.SelectHint != 575 || !botLiveFieldSource(st, source) {
			return 0, false
		}
	case cardCalledBy, cardDDCrow:
		if pr.SelectHint != 503 || !botCanCallBy(st, source) {
			return 0, false
		}
	default:
		return 0, false
	}
	for _, c := range pr.Cards {
		if c.Con != source.Con || c.Code != source.Code {
			continue
		}
		if response.Code == cardCalledBy || response.Code == cardDDCrow {
			if c.Loc == LocGrave {
				return c.Index, true
			}
		} else if c.Loc == LocMZone && c.Seq == source.Seq {
			return c.Index, true
		}
	}
	return 0, false
}

func reviewBotInterruptTarget(st *DuelState, resp []byte) []byte {
	pr := st.ActivePrompt
	if backrowResp, ok := reviewBotBackrowRemovalTarget(st, pr, resp); ok {
		return backrowResp
	}
	if hostileResp, ok := reviewBotHostileTarget(st, pr, resp); ok {
		return hostileResp
	}
	index, ok := botInterruptTarget(st, pr)
	if !ok {
		return resp
	}
	for _, c := range pr.Cards {
		if !bytes.Equal(resp, encodeCardSelection([]int{c.Index}, st.CompatMode)) {
			continue
		}
		// Respect an alternate live chain target or another matching graveyard copy.
		for _, link := range st.ChainStack {
			if link.Con == c.Con && link.Code == c.Code && !link.Negated && !link.Solved &&
				(c.Loc == LocGrave || c.Loc == link.Loc && c.Seq == link.Seq) {
				return resp
			}
		}
		return encodeCardSelection([]int{index}, st.CompatMode)
	}
	return resp // Cancel or unknown encoding.
}

func isHostileFieldTargetEffect(st *DuelState, link ChainLink, hint uint64) bool {
	code := botPrint(st, link.Code)
	switch code {
	case 93039339: // TY-PHON bounce
		return hint == 505
	case 92714517: // Big Welcome Labrynth GY bounce
		return link.Loc == LocGrave && hint == 505
	case 34909328, 86066372, 6983839, 2857636, 29479265, 53417695, 2347656, 68779682, 32785578, 33787730, 91812341, 43202238:
		// Detonator, Accesscode, Tornado Dragon, Phoenix, Abomination, Escape, Lovely, Farewelcome, Punishment, Plasma Hole, Myrmeleo, Yazi
		return hint == 502
	case 42741437, 197042, 59242457, 94722358, 21848500, 22850702, 45803070:
		// Mikailis, Returnia, Magnifica, Maliss MTP-07, Hearts Crypter, Chaos Angel, Traptrix Pudica
		return hint == 503
	case 38342335, 41524885: // Knightmare Unicorn, Exosister Asophiel
		return hint == 505
	case 5530780: // Exosister Gibrine
		return hint == 573 || hint == 514 || hint == 575
	}
	return false
}

// Redirect single-target removal/bounce away from our own cards or an opponent's
// already-resolving non-persistent Normal/Quick-Play Spell or Normal Trap onto a real opponent card.
func reviewBotHostileTarget(st *DuelState, pr Prompt, resp []byte) ([]byte, bool) {
	n := len(st.ChainStack)
	if st == nil || st.IsOnline || pr.Kind != PromptSelectCard || pr.Min != 1 || pr.Max != 1 || len(pr.Cards) < 2 || n < 1 {
		return nil, false
	}
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)

	var active ChainLink
	found := false
	for i := n - 1; i >= 0; i-- {
		if st.ChainStack[i].Solving && !st.ChainStack[i].Solved && !st.ChainStack[i].Negated {
			active = st.ChainStack[i]
			found = true
			break
		}
	}
	if !found {
		top := st.ChainStack[n-1]
		if !top.Solved && !top.Negated {
			active = top
			found = true
		}
	}
	if !found || active.Con != me || !isHostileFieldTargetEffect(st, active, pr.SelectHint) {
		return nil, false
	}

	isResolvingNonPersistent := func(c CardChoice) bool {
		if c.Con != opp || c.Loc != LocSZone {
			return false
		}
		code := c.effectiveCode()
		if code == 0 {
			if fc := st.getCard(opp, LocSZone, c.Seq); fc != nil {
				code = fc.Code
			}
		}
		if !isNonPersistentSpellOrTrap(st, code) {
			return false
		}
		for _, link := range st.ChainStack {
			if link.Con == opp && link.Loc == LocSZone && link.Seq == c.Seq && !link.Solved {
				return true
			}
		}
		return false
	}

	var picked *CardChoice
	for i := range pr.Cards {
		if bytes.Equal(resp, encodeCardSelection([]int{pr.Cards[i].Index}, st.CompatMode)) {
			picked = &pr.Cards[i]
			break
		}
	}
	if picked == nil || (picked.Con == opp && !isResolvingNonPersistent(*picked)) {
		return nil, false
	}

	bestIdx := -1
	bestScore := -1
	for _, c := range pr.Cards {
		if c.Con != opp || (c.Loc != LocMZone && c.Loc != LocSZone) || isResolvingNonPersistent(c) {
			continue
		}
		score := 100
		fc := st.getCard(opp, c.Loc, c.Seq)
		if c.Loc == LocMZone {
			score = 500 + botActiveChainTargetBonus(st, opp, c)
			if fc != nil && fc.IsFaceUp() {
				score += 200 + int(max(fc.ATK, 0))/10
				if card := botCard(st, fc.Code); card != nil && card.IsExtra() {
					score += 300
				}
			}
		} else if fc != nil && fc.IsFaceUp() {
			score = 350
		}
		if score > bestScore {
			bestScore = score
			bestIdx = c.Index
		}
	}
	if bestIdx >= 0 {
		return encodeCardSelection([]int{bestIdx}, st.CompatMode), true
	}
	return nil, false
}

// Redirect pure backrow destruction (e.g. MST / Cosmic Cyclone) away from our own S/T
// or an opponent's already-resolving Normal/Quick-Play Spell onto a real opponent S/T card.
func reviewBotBackrowRemovalTarget(st *DuelState, pr Prompt, resp []byte) ([]byte, bool) {
	n := len(st.ChainStack)
	if pr.Kind != PromptSelectCard || pr.Min != 1 || pr.Max != 1 || len(pr.Cards) < 2 || n < 1 {
		return nil, false
	}
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)
	top := st.ChainStack[n-1]
	if top.Con != me || top.Negated || top.Solved {
		return nil, false
	}
	ir := st.CardIR(top.Code)
	isPureBackrowPop := top.Code == 5318639 || top.Code == 8267140 ||
		(ir != nil && ir.HasBackrowOnlyRemoval && !ir.HasCategory("NEGATE") && !ir.HasCategory("DISABLE"))
	if !isPureBackrowPop {
		return nil, false
	}
	isResolvingNonPersistent := func(c CardChoice) bool {
		if c.Con != opp || c.Loc != LocSZone || !isNonPersistentSpellOrTrap(st, c.Code) {
			return false
		}
		for _, link := range st.ChainStack {
			if link.Con == opp && link.Loc == LocSZone && link.Seq == c.Seq && !link.Solved {
				return true
			}
		}
		return false
	}
	var picked *CardChoice
	for i := range pr.Cards {
		if bytes.Equal(resp, encodeCardSelection([]int{pr.Cards[i].Index}, st.CompatMode)) {
			picked = &pr.Cards[i]
			break
		}
	}
	if picked == nil || (picked.Con == opp && !isResolvingNonPersistent(*picked)) {
		return nil, false
	}
	for _, c := range pr.Cards {
		if c.Con == opp && c.Loc == LocSZone && !isResolvingNonPersistent(c) {
			return encodeCardSelection([]int{c.Index}, st.CompatMode), true
		}
	}
	return nil, false
}

// When the only monster is about to become Link-1 material, first use an
// available search, draw or deck-banish effect. Reconsider after resolution.
func botHasUnusedStarter(st *DuelState, me int, a ActionOption) bool {
	if a.Loc != LocMZone || a.Con != me || a.Code == 0 || st.UsedThisTurn[a.Code] != 0 {
		return false
	}
	fc := st.getCard(me, LocMZone, a.Seq)
	if fc == nil || !fc.IsFaceUp() || fc.Disabled || fc.Code != a.Code {
		return false
	}
	ir := st.CardIR(a.Code)
	if ir.HasCategory("SEARCH") || ir.HasCategory("DRAW") || ir.HasOpAction("SEARCH_DECK") {
		return true
	}
	if st.DB == nil {
		return false
	}
	c := st.DB.Cards[a.Code]
	return botCardDescHas(c, "draw 1") || botCardDescHas(c, "draw 2") ||
		botCardDescHas(c, "from your deck") && (botCardDescHas(c, "add 1 ") || botCardDescHas(c, "banish 1 "))
}
