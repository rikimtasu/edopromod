package duel

import (
	"encoding/binary"

	"edopromod/mygo-client/internal/data"
)

const (
	cardEvenlyMatched uint32 = 15693423
	cardRedReboot     uint32 = 23002292
	cardCrossout      uint32 = 65681983
	cardZeus          uint32 = 90448279
)

func botHasBattleEffect(st *DuelState, me int, a ActionOption) bool {
	if st == nil || a.Code == 0 {
		return false
	}
	if ir := st.CardIR(a.Code); ir != nil && ir.HasScript {
		if ir.HasTriggerEvent("EVENT_ATTACK_ANNOUNCE") ||
			ir.HasTriggerEvent("EVENT_BATTLE_START") ||
			ir.HasTriggerEvent("EVENT_PRE_DAMAGE_CALCULATE") ||
			ir.HasTriggerEvent("EVENT_BATTLED") ||
			ir.HasTriggerEvent("EVENT_DAMAGE_STEP_END") {
			return true
		}
	}
	// Respect low/0-ATK Xyz attacks when Divine Arsenal AA-ZEUS is in our Extra Deck.
	if st.DB != nil && me >= 0 && me <= 1 {
		if card := st.DB.Cards[a.Code]; card != nil && card.IsXyz() {
			for _, ex := range st.Extra[me] {
				if ex != nil && ex.Code == cardZeus {
					return true
				}
			}
		}
	}
	return false
}

func botHasLink1InExtra(st *DuelState, me int) bool {
	if st == nil || st.DB == nil || me < 0 || me > 1 {
		return false
	}
	for _, ex := range st.Extra[me] {
		if ex == nil || ex.Code == 0 {
			continue
		}
		if card := st.DB.Cards[ex.Code]; card != nil && card.IsLink() && card.Level() == 1 {
			return true
		}
	}
	return false
}

func botHasEvenlyMatchedAccess(st *DuelState, me int) bool {
	if st == nil || me < 0 || me > 1 {
		return false
	}
	for _, hc := range st.Hand[me] {
		if hc != nil && hc.Code == cardEvenlyMatched {
			return true
		}
	}
	for _, sc := range st.SZone[me] {
		if sc != nil && sc.Code == cardEvenlyMatched {
			return true
		}
	}
	return false
}

// bestBotPreEndIdleAction checks whether an open zero-cost defensive improvement is available
// right before ending our turn (ported from trainmymat evaluation.py POSEE / interruptions.py):
//  1. Switch vulnerable face-up Attack-Position monsters (e.g. 0-ATK bodies) to Defense Position.
//  2. Set distinct Traps or opponent-turn Quick-Play disruptions that cannot activate from hand.
func bestBotPreEndIdleAction(st *DuelState, pr Prompt, me int) (uint32, bool) {
	if st == nil || me < 0 || me > 1 {
		return 0, false
	}

	// 1. Reposition vulnerable Attack-Position monsters to Defense before passing turn.
	bestReposCmd := uint32(0)
	bestReposGain := -1
	for _, a := range pr.Actions {
		if a.Category != 2 || a.Con != me || a.Loc != LocMZone {
			continue
		}
		fc := st.getCard(me, LocMZone, a.Seq)
		if fc == nil || !fc.IsFaceUp() || fc.IsDefense() {
			continue
		}
		vulnerable := fc.ATK <= 0 ||
			(fc.ATK <= 1000 && fc.DEF >= fc.ATK) ||
			(fc.DEF >= fc.ATK+500 && fc.ATK <= 1600)
		if !vulnerable {
			continue
		}
		gain := int(fc.DEF) - int(fc.ATK) + (1600 - int(fc.ATK))
		if gain > bestReposGain {
			bestReposGain = gain
			bestReposCmd = uint32(a.Index<<16 | 2)
		}
	}
	if bestReposGain >= 0 {
		return bestReposCmd, true
	}

	// 2. Set distinct Traps or opponent-turn Quick-Play disruptions instead of leaving them dead in hand.
	if st.DB == nil {
		return 0, false
	}
	occupiedMainST := 0
	myFieldCount := 0
	alreadyInST := map[uint32]bool{}
	for _, mc := range st.MZone[me] {
		if mc != nil && mc.Code != 0 {
			myFieldCount++
		}
	}
	for seq, sc := range st.SZone[me] {
		if sc != nil && sc.Code != 0 {
			myFieldCount++
			if seq < 5 {
				occupiedMainST++
			}
			alreadyInST[sc.Code] = true
		}
	}

	bestSetCmd := uint32(0)
	bestSetScore := -1
	for _, a := range pr.Actions {
		if a.Category != 4 || a.Code == 0 {
			continue
		}
		card := st.DB.Cards[a.Code]
		if card == nil {
			continue
		}
		ir := st.CardIR(a.Code)
		score := -1

		if card.IsTrap() {
			// Deduplicate HOPT Traps already on S/T so a second copy stays safe in hand against backrow wipes.
			if alreadyInST[a.Code] && (ir == nil || ir.HasHOPT) {
				continue
			}
			if a.Code == cardEvenlyMatched || a.Code == cardRedReboot {
				continue
			}
			if a.Code == CardImpermanence {
				// Infinite Impermanence only activates from hand while we control no cards.
				// Once we have board presence, it must be Set to function on opponent's turn.
				if myFieldCount == 0 {
					continue
				}
			} else if ir != nil && ir.CanActFromHand && len(st.Hand[me]) <= 6 {
				// Traps like Dominus Impulse / Purge are live from hand even with a board.
				continue
			}
			force := 0.5
			if a.Code == CardImpermanence {
				force = 1.0
			} else if ir != nil {
				if f := ir.InterruptForce(LocSZone, true, true, false); f > 0 {
					force = f
				}
			}
			// Traps cannot even be played from hand on our next turn if left unset,
			// so they always take Set priority ahead of Quick-Play Spells (max 150).
			score = 120 + int(force*100)
		} else if card.IsSpell() && card.Type&data.TypeQuickPlay != 0 {
			// Leave at least 1 Main S/T zone open when setting Quick-Play disruptions.
			if occupiedMainST >= 4 || alreadyInST[a.Code] {
				continue
			}
			var force float64
			switch a.Code {
			case cardCalledBy, cardCrossout:
				force = 1.0
			default:
				if ir != nil && !ir.HasBackrowOnlyRemoval {
					force = ir.InterruptForce(LocSZone, true, false, true)
				}
			}
			if force < 0.5 {
				continue
			}
			score = 50 + int(force*100)
		}

		if score > bestSetScore {
			bestSetScore = score
			bestSetCmd = uint32(a.Index<<16 | 4)
		}
	}
	if bestSetScore >= 0 {
		return bestSetCmd, true
	}
	return 0, false
}

// reviewBotIdle applies trainmymat-combo-solver's Turn-1 handtrap retention (retenue),
// pre-End-Phase disruption/defense hygiene, and empty Battle Phase guards to EDOPBot's
// Main Phase command selection without referencing any hidden opponent information.
func reviewBotIdle(st *DuelState, resp []byte) []byte {
	if st == nil || len(resp) != 4 {
		return resp
	}
	pr := st.ActivePrompt
	if pr.Kind != PromptIdleCmd {
		return resp
	}
	raw := binary.LittleEndian.Uint32(resp)
	cat := int(raw & 0xffff)
	idx := int(raw >> 16)
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - (me & 0x1)

	// 1. Pre-End-Phase hygiene: switch vulnerable Attack monsters to Defense and set live Traps/Quick-Plays.
	if cat == 7 {
		if cmd, ok := bestBotPreEndIdleAction(st, pr, me); ok {
			return binary.LittleEndian.AppendUint32(nil, cmd)
		}
		return resp
	}

	// 2. Empty / 0-ATK Battle Phase guard: don't enter Battle Phase with zero profitable or battle-effect attackers.
	if cat == 6 {
		hasBattlePlay := botHasProfitableAttack(st, me) || botHasEvenlyMatchedAccess(st, me)
		if !hasBattlePlay {
			for seq, fc := range st.MZone[me] {
				if fc != nil && fc.IsFaceUp() && !fc.IsDefense() &&
					botHasBattleEffect(st, me, ActionOption{Code: fc.Code, Con: me, Loc: LocMZone, Seq: seq}) {
					hasBattlePlay = true
					break
				}
			}
		}
		if !hasBattlePlay {
			if cmd, ok := bestBotPreEndIdleAction(st, pr, me); ok {
				return binary.LittleEndian.AppendUint32(nil, cmd)
			}
			if pr.CanEP {
				return binary.LittleEndian.AppendUint32(nil, 7)
			}
		}
		return resp
	}

	var chosen *ActionOption
	for i := range pr.Actions {
		if pr.Actions[i].Category == cat && pr.Actions[i].Index == idx {
			chosen = &pr.Actions[i]
			break
		}
	}
	if chosen == nil {
		return resp
	}

	myMonsters, _ := botFieldMonsterSummary(st, me)
	oppMonsters, oppMaxATK := botFieldMonsterSummary(st, opp)

	// 3. Turn-1 handtrap retention (retenue in trainmymat/solver/bot/recherche.py):
	//    - Never Set a handtrap monster face-down on Turn 1.
	//    - Never Normal Summon a hand-only handtrap onto an empty Turn-1 board when no Link-1 can convert it.
	if st.Turn == 1 {
		if cat == 3 {
			ir := st.CardIR(chosen.Code)
			if isComboTurn1WastedHandtrap(st, chosen.Code) || (ir != nil && ir.IsHandtrap) {
				if cmd, ok := bestBotPreEndIdleAction(st, pr, me); ok {
					return binary.LittleEndian.AppendUint32(nil, cmd)
				}
				if pr.CanEP {
					return binary.LittleEndian.AppendUint32(nil, 7)
				}
			}
		} else if cat == 0 && isComboTurn1WastedHandtrap(st, chosen.Code) && myMonsters == 0 && !botHasLink1InExtra(st, me) {
			// Prefer any non-handtrap proactive activation, special summon, or real normal summon first.
			for _, a := range pr.Actions {
				switch a.Category {
				case 5:
					if !isLingeringDrawHandtrapCode(a.Code) && !isKeepInHandHandtrap(a.Code) && a.Code != CardNibiru && a.Code != cardCalledBy && a.Code != CardImpermanence {
						return binary.LittleEndian.AppendUint32(nil, uint32(a.Index<<16|5))
					}
				case 1:
					return binary.LittleEndian.AppendUint32(nil, uint32(a.Index<<16|1))
				case 0:
					if !isComboTurn1WastedHandtrap(st, a.Code) {
						return binary.LittleEndian.AppendUint32(nil, uint32(a.Index<<16|0))
					}
				}
			}
			if cmd, ok := bestBotPreEndIdleAction(st, pr, me); ok {
				return binary.LittleEndian.AppendUint32(nil, cmd)
			}
			if pr.CanEP {
				return binary.LittleEndian.AppendUint32(nil, 7)
			}
		}
	}

	// 4. Avoid Normal Summoning a 0-ATK non-starter in face-up Attack Position into an armed opponent board
	//    when Set Monster (face-down Defense) is legal and no Link-1 / on-summon trigger can convert it.
	if cat == 0 && st.Turn > 1 && oppMonsters > 0 && oppMaxATK >= 1200 && myMonsters <= 1 && !botHasLink1InExtra(st, me) && st.DB != nil {
		if card := st.DB.Cards[chosen.Code]; card != nil && card.ATK == 0 && !botCardHasNormalSummonValue(st, card) && !botCardHasSummonValue(st, chosen.Code) {
			for _, a := range pr.Actions {
				if a.Category == 3 && a.Code == chosen.Code {
					return binary.LittleEndian.AppendUint32(nil, uint32(a.Index<<16|3))
				}
			}
		}
	}

	return resp
}
