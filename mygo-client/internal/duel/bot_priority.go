package duel

import (
	"encoding/binary"
	"regexp"
	"strings"

	"edopromod/mygo-client/internal/data"
)

type chainThreat int

const (
	minorEffect chainThreat = iota
	unknownEffect
	priorityEffect
)

// Match the entire effect so a small gain followed by a search never
// qualifies just because its first clause looks harmless.
var minorEffectText = regexp.MustCompile(`^(?:once per turn: )?(?:you can )?(?:gain (?:[1-4]?[0-9]{1,2}|500) (?:lp|life points)|this card gains (?:[1-4]?[0-9]{1,2}|500) atk(?: until the end of this turn)?)\.?$`)
var botGYMention = regexp.MustCompile(`\b(?:gy|graveyard)\b`)

func botChainThreat(st *DuelState, me int, top ChainLink) chainThreat {
	if isKeepInHandHandtrap(top.Code) || top.Code == CardNibiru || top.Code == CardImpermanence || top.Code == cardCalledBy {
		return priorityEffect
	}
	for _, target := range top.Targets {
		if target.Con == me {
			return priorityEffect
		}
	}
	text := ""
	if st.DB != nil {
		if c := st.DB.Cards[top.Code]; c != nil {
			text = c.DescEN
			if text == "" {
				text = c.Desc
			}
		}
	}
	text = strings.ToLower(strings.TrimSpace(text))
	ir := st.CardIR(top.Code)
	if ir.IsPositiveTrigger() || ir.IsReactiveDisruption(top.Loc) || ir.HasCategory("SPECIAL_SUMMON") {
		return priorityEffect
	}
	for _, effect := range []string{strings.ToLower(top.DescText), text} {
		for _, phrase := range []string{"from your deck", "special summon", "draw ", "negate", "destroy", "banish", "cannot activate"} {
			if strings.Contains(effect, phrase) {
				return priorityEffect
			}
		}
	}
	// Short prompt labels alone can omit costs and follow-up effects.
	if len(st.ChainStack) != 1 || st.TurnPlayer == me || (st.Phase != PhaseMain1 && st.Phase != PhaseMain2) || !minorEffectText.MatchString(text) {
		return unknownEffect
	}
	if strings.Contains(text, "atk") {
		// Even a small boost may threaten lethal or beat a blocker.
		remaining := st.LP[me] - 500
		for _, fc := range st.MZone[top.Con] {
			if fc.IsFaceUp() && !fc.IsDefense() && fc.ATK > 0 {
				remaining -= int(fc.ATK)
			}
		}
		if count, _ := botFieldMonsterSummary(st, me); remaining <= 0 || count > 0 {
			return unknownEffect
		}
	}
	return minorEffect
}

// Narrow responses take priority over flexible negates and LP costs.
type interruptRank int

const (
	noInterrupt interruptRank = iota
	otherDisruption
	broadNegate
	conditionalNegate
	graveNegate
	fieldNegate
	veilerNegate
	directChainNegate
)

func botInterruptRank(st *DuelState, top ChainLink, ch CardChoice) interruptRank {
	switch ch.Code {
	case CardAshBlossom:
		if botAshCanStop(st, top) {
			return directChainNegate
		}
	case 73642296: // Ghost Belle
		if botGhostBelleCanStop(st, top) {
			return directChainNegate
		}
	case CardEffectVeiler, CardImpermanence:
		if !botLiveFieldSource(st, top) {
			return noInterrupt
		}
		if ch.Code == CardEffectVeiler {
			return veilerNegate
		}
		return fieldNegate
	case cardCalledBy:
		if botCanCallBy(st, top) {
			return graveNegate
		}
	case 40366667, 97045737: // Dominus Impulse / Purge
		return conditionalNegate
	case 41420027, 40605147, 84815190: // Judgment, Strike, Baronne
		return broadNegate
	case CardDrollLockBird, CardGhostOgre, 65681983, 29301450:
		return otherDisruption
	case CardNibiru, 91800273: // Separate proactive timing checks.
		return noInterrupt
	default:
		if !isLingeringDrawHandtrapCode(ch.Code) && botCardIsReactiveDisruption(st, ch) {
			ir := st.CardIR(ch.Code)
			if ir.HasCategory("NEGATE") || ir.HasCategory("DISABLE") || st.DB != nil && botCardDescHas(st.DB.Cards[ch.Code], "negate") {
				return broadNegate
			}
			return otherDisruption
		}
	}
	return noInterrupt
}

// Ash Blossom only stops effects that draw, add from the Deck, send from the
// Deck to the GY, or Special Summon from the Deck. Use the active chain-link
// label first so unrelated effects on the same card do not make Ash look live.
func botAshCanStop(st *DuelState, top ChainLink) bool {
	text := strings.ToLower(strings.TrimSpace(top.DescText))
	if text == "" && st.DB != nil {
		if c := st.DB.Cards[top.Code]; c != nil {
			text = c.DescEN
			if text == "" {
				text = c.Desc
			}
			text = strings.ToLower(text)
		}
	}
	if text == "" {
		return false
	}
	fromDeck := strings.Contains(text, "from your deck") || strings.Contains(text, "from the deck")
	if strings.Contains(text, "draw ") {
		return true
	}
	return fromDeck && (strings.Contains(text, "add ") || strings.Contains(text, "special summon") ||
		strings.Contains(text, "send ") && (strings.Contains(text, "gy") || strings.Contains(text, "graveyard")))
}

// Ghost Belle covers effects that add from the GY, Special Summon from the GY,
// or banish from the GY. A current chain-link label takes precedence over the
// card's complete text, which may describe another unrelated effect.
func botGhostBelleCanStop(st *DuelState, top ChainLink) bool {
	text := strings.ToLower(strings.TrimSpace(top.DescText))
	if text == "" && st.DB != nil {
		if c := st.DB.Cards[top.Code]; c != nil {
			text = c.DescEN
			if text == "" {
				text = c.Desc
			}
			text = strings.ToLower(text)
		}
	}
	if text == "" || !botGYMention.MatchString(text) {
		return false
	}
	return strings.Contains(text, "special summon") || strings.Contains(text, "banish") ||
		strings.Contains(text, "add ") && strings.Contains(text, "hand")
}

func bestBotInterrupt(st *DuelState, pr Prompt, top ChainLink) (int, interruptRank) {
	best, rank := -1, noInterrupt
	for i, ch := range pr.Cards {
		if ch.ClientMode != 0 || botAlreadyChained(st, 1-top.Con, ch.Code) {
			continue
		}
		if r := botInterruptRank(st, top, ch); r > rank {
			best, rank = i, r
		}
	}
	return best, rank
}

func botAlreadyChained(st *DuelState, me int, code uint32) bool {
	for _, link := range st.ChainStack {
		if link.Con == me && link.Code == code {
			return true
		}
	}
	return false
}

// Never chain pure handtrap negates or GY disruption onto our own chain link.
func isOppOnlyResponseHandtrap(code uint32) bool {
	switch code {
	case CardAshBlossom, 73642296, CardEffectVeiler, CardImpermanence, cardCalledBy, cardDDCrow, 85215458, 52038441, CardGhostOgre:
		return true
	}
	return false
}

func isNonPersistentSpellOrTrap(st *DuelState, code uint32) bool {
	if st == nil || st.DB == nil || code == 0 {
		return false
	}
	c := st.DB.Cards[code]
	if c == nil || (!c.IsSpell() && !c.IsTrap()) {
		return false
	}
	persistentMask := uint32(data.TypeContinuous | data.TypeField | data.TypeEquip | data.TypePendulum)
	return (c.Type & persistentMask) == 0
}

// Review optional chain activations selected by EDOPBot. Only reconsider a
// pass when every option is a draw hand trap or Droll and a follow-up matches.
func reviewBotChain(st *DuelState, resp []byte) []byte {
	pr := st.ActivePrompt
	if pr.Kind != PromptSelectChain || pr.Forced || !pr.Cancelable || pr.SpeCount == 0x7f || len(resp) != 4 {
		return resp
	}
	chosen := binary.LittleEndian.Uint32(resp)
	me := st.mapPlayer(uint8(pr.Player))
	if chosen == ^uint32(0) {
		for _, ch := range pr.Cards {
			if ch.ClientMode != 0 || (!isLingeringDrawHandtrapCode(ch.Code) && ch.Code != CardDrollLockBird) {
				return resp
			}
		}
		if i := predictedBotInterrupt(st, pr, me, -1); i >= 0 {
			return binary.LittleEndian.AppendUint32(nil, uint32(i))
		}
		return resp
	}
	if chosen >= uint32(len(pr.Cards)) {
		return resp
	}
	opp := 1 - (me & 0x1)
	ch := pr.Cards[chosen]
	if ch.ClientMode != 0 {
		return resp
	}
	pass := binary.LittleEndian.AppendUint32(nil, ^uint32(0))

	// 1. Never chain a second copy of the exact same card onto the same chain (e.g. double Mulcharmy Fuwalos).
	if ch.Code != 0 && botAlreadyChained(st, me, ch.Code) {
		return pass
	}
	// 2. Lingering draw handtraps (Maxx "C", Mulcharmies): never fire on our own turn or when deck is low (<= 18).
	if isLingeringDrawHandtrapCode(ch.Code) {
		if st.TurnPlayer == me || (st.DeckCount[me] > 0 && st.DeckCount[me] <= 18) {
			return pass
		}
		if i := predictedBotInterrupt(st, pr, me, int(chosen)); i >= 0 && i != int(chosen) {
			return binary.LittleEndian.AppendUint32(nil, uint32(i))
		}
		alreadyDrawing := false
		for _, lock := range st.ActiveTurnLocks {
			if lock.Player == me && isLingeringDrawHandtrapCode(lock.SourceCode) {
				alreadyDrawing = true
				break
			}
		}
		if !alreadyDrawing {
			for _, link := range st.ChainStack {
				if link.Con == me && !link.Negated && isLingeringDrawHandtrapCode(link.Code) {
					alreadyDrawing = true
					break
				}
			}
		}
		if ch.Code == cardMulcharmyMeowls && alreadyDrawing && len(st.Grave[opp]) == 0 && len(st.Removed[opp]) == 0 && predictBotOpponentMove(st, opp)&fromGraveOrBanished == 0 {
			return pass
		}
		if ch.Code == cardMulcharmyPurulia && len(st.Hand[opp]) == 0 && predictBotOpponentMove(st, opp)&(fromHand|addFromDeck) == 0 {
			return pass
		}
		return resp
	}
	if len(st.ChainStack) == 0 {
		return resp
	}
	top := st.ChainStack[len(st.ChainStack)-1]
	// 3. Never Ash / Belle / Veiler / Imperm / Crow / Called-by our own resolving effect!
	if top.Con == me && isOppOnlyResponseHandtrap(ch.Code) {
		return pass
	}
	if top.Con != opp || top.Solved || top.Solving || top.Negated {
		return resp
	}
	if ch.Code == CardAshBlossom {
		if i := botSaveAshForSearch(st, pr, top); i >= 0 {
			return binary.LittleEndian.AppendUint32(nil, uint32(i))
		}
	}
	// 4. MST does not negate: don't chain pure non-negating backrow destruction to a non-persistent
	//    Spell/Trap when opponent controls no other backrow target.
	ir := st.CardIR(ch.Code)
	isPureBackrowPop := ch.Code == 5318639 || ch.Code == 8267140 ||
		(ir != nil && ir.HasBackrowOnlyRemoval && !ir.HasCategory("NEGATE") && !ir.HasCategory("DISABLE"))
	if isPureBackrowPop && top.Loc == LocSZone && isNonPersistentSpellOrTrap(st, top.Code) {
		otherOppST := 0
		for seq, sc := range st.SZone[opp] {
			if sc != nil && sc.Code != 0 && !(seq == top.Seq && sc.Code == top.Code) {
				otherOppST++
			}
		}
		if otherOppST == 0 {
			return pass
		}
	}

	chosenRank := botInterruptRank(st, top, ch)
	switch chosenRank {
	case broadNegate, conditionalNegate, fieldNegate, veilerNegate:
	default:
		return resp
	}
	switch botChainThreat(st, me, top) {
	case minorEffect:
		return pass
	case priorityEffect:
		if chosenRank == broadNegate {
			if i, rank := bestBotInterrupt(st, pr, top); rank == directChainNegate {
				return binary.LittleEndian.AppendUint32(nil, uint32(i))
			}
		}
	}
	return resp
}
