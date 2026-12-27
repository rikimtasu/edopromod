package duel

import (
	"bytes"
	"encoding/binary"
)

// Rank only actions the core offered, keeping the original wire indices on
// ties. As in sts2_coaching's combat features, use public information only.
type battleRank struct {
	outcome int
	value   int
}

const (
	losingAttack = iota
	blockedAttack
	trade
	probeSetMonster
	clearMonster
	dealDamage
	lethalDamage
)

func (r battleRank) better(other battleRank) bool {
	return r.outcome > other.outcome || r.outcome == other.outcome && r.value > other.value
}

func rankBattle(atk int32, target *FieldCard, lp int) battleRank {
	if target != nil && !target.IsFaceUp() {
		if atk >= 1500 {
			return battleRank{probeSetMonster, int(atk)}
		}
		return battleRank{blockedAttack, 0}
	}
	p := PreviewBattleDamage(&FieldCard{ATK: atk}, target)
	switch {
	case lp > 0 && p.OppDamage >= lp:
		return battleRank{lethalDamage, p.OppDamage}
	case p.OppDamage > 0:
		return battleRank{dealDamage, p.OppDamage}
	case p.DestroyDefender && !p.DestroyAttacker:
		// Save the bigger attacker for a subsequent direct attack.
		return battleRank{clearMonster, -int(atk)}
	case p.DestroyDefender && atk >= 2000:
		return battleRank{trade, int(atk)}
	case p.SelfDamage > 0 || p.DestroyAttacker:
		return battleRank{losingAttack, -p.SelfDamage}
	default:
		return battleRank{blockedAttack, 0}
	}
}

// The actual target list arrives after the attacker has been committed.
func bestBattleRank(st *DuelState, opp int, atk int32, direct bool) battleRank {
	best := battleRank{outcome: -1}
	for _, fc := range st.MZone[opp] {
		if fc != nil {
			if r := rankBattle(atk, fc, st.LP[opp]); r.better(best) {
				best = r
			}
		}
	}
	if direct || best.outcome < 0 {
		return rankBattle(atk, nil, st.LP[opp])
	}
	return best
}

func botBattleCommand(st *DuelState) int32 {
	pr := st.ActivePrompt
	opp := 1 - st.mapPlayer(uint8(pr.Player))
	best := battleRank{outcome: -1}
	var cmd int32
	for _, a := range pr.Actions {
		if a.Category != 8 {
			continue
		}
		if r := bestBattleRank(st, opp, botActionATK(st, a), a.Direct); r.better(best) {
			best, cmd = r, int32(a.Index<<16|1)
		}
	}
	if best.outcome >= trade {
		return cmd
	}
	if pr.CanM2 {
		return 2
	}
	if pr.CanEP {
		return 3
	}
	// Forced Battle Phase: neither pass command is legal. If only
	// activations are offered, command 0 activates the first one.
	return cmd
}

// Scoped to a single local pump, never shared between duels or CPU seats.
type botAttack struct {
	attacker *ActionOption
}

func (b *botAttack) review(st *DuelState, resp []byte, sidecar bool) []byte {
	pr := st.ActivePrompt
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - me
	prev := b.attacker
	b.attacker = nil
	if pr.Kind == PromptBattleCmd {
		cmd := uint32(0xffffffff)
		if len(resp) == 4 {
			cmd = binary.LittleEndian.Uint32(resp)
		}
		valid := cmd == 2 && pr.CanM2 || cmd == 3 && pr.CanEP
		oppMonsters := 0
		for _, fc := range st.MZone[opp] {
			if fc != nil {
				oppMonsters++
			}
		}

		// Track best available attacker and total direct-attack lethal potential on open board.
		var chosenAttacker *ActionOption
		var bestDirectLethal *ActionOption
		var bestDirectATK int32 = -1
		totalOpenDirectATK := 0
		bestWinRank := battleRank{outcome: -1}
		var bestWinAttacker *ActionOption

		for i := range pr.Actions {
			a := &pr.Actions[i]
			if a.Category == 5 && cmd == uint32(a.Index<<16) {
				return resp // Keep EDOPBot's effect sequencing.
			}
			if a.Category != 8 || a.Con != me {
				continue
			}
			attack := uint32(a.Index<<16 | 1)
			fc := st.getCard(me, LocMZone, a.Seq)
			atk := botActionATK(st, *a)
			if fc != nil && fc.IsFaceUp() && !fc.IsDefense() && a.Direct && st.LP[opp] > 0 {
				if int(fc.ATK) >= st.LP[opp] && (bestDirectLethal == nil || fc.ATK > bestDirectATK) {
					bestDirectLethal = a
					bestDirectATK = fc.ATK
				}
				if oppMonsters == 0 && fc.ATK > 0 {
					totalOpenDirectATK += int(fc.ATK)
					if bestDirectLethal == nil || fc.ATK > bestDirectATK {
						bestDirectLethal = a
						bestDirectATK = fc.ATK
					}
				}
			}
			if r := bestBattleRank(st, opp, atk, a.Direct); r.better(bestWinRank) {
				bestWinRank = r
				bestWinAttacker = a
			}
			if cmd == attack {
				chosenAttacker = a
			}
		}

		// If the bot committed an attack: check for guaranteed suicide (every legal target is a
		// face-up losing battle) when a clean win or phase pass exists.
		if chosenAttacker != nil {
			if sidecar && oppMonsters > 0 && !chosenAttacker.Direct {
				chosenRank := bestBattleRank(st, opp, botActionATK(st, *chosenAttacker), false)
				if chosenRank.outcome == losingAttack {
					if bestWinAttacker != nil && bestWinRank.outcome >= clearMonster {
						b.attacker = bestWinAttacker
						return binary.LittleEndian.AppendUint32(nil, uint32(bestWinAttacker.Index<<16|1))
					}
					if pr.CanM2 {
						return binary.LittleEndian.AppendUint32(nil, 2)
					}
					if pr.CanEP {
						return binary.LittleEndian.AppendUint32(nil, 3)
					}
				}
			}
			b.attacker = chosenAttacker
			return resp
		}

		// A pass can miss an immediately winning attack (direct lethal, open-board multi-attacker
		// lethal, or lethal battle damage through a weaker face-up Attack-position monster).
		if valid && st.LP[opp] > 0 {
			if bestDirectLethal != nil {
				hasSingleLethal := int(bestDirectATK) >= st.LP[opp]
				hasOpenMultiLethal := oppMonsters == 0 && totalOpenDirectATK >= st.LP[opp]
				if hasSingleLethal || hasOpenMultiLethal {
					b.attacker = bestDirectLethal
					return binary.LittleEndian.AppendUint32(nil, uint32(bestDirectLethal.Index<<16|1))
				}
			}
			if bestWinAttacker != nil && bestWinRank.outcome == lethalDamage {
				b.attacker = bestWinAttacker
				return binary.LittleEndian.AppendUint32(nil, uint32(bestWinAttacker.Index<<16|1))
			}
		}
		if !valid && sidecar {
			return b.review(st, computeBotResponse(st, 0), false)
		}
		return resp
	}
	if prev == nil || prev.Con != me {
		return resp
	}
	// Core question 31 asks whether to bypass blockers. A refusal leads
	// directly to the same target selection as an ordinary attack.
	if pr.Kind == PromptSelectYesNo && len(pr.Options) == 1 && pr.Options[0] == 31 && prev.Direct {
		if len(resp) == 4 && binary.LittleEndian.Uint32(resp) == 0 {
			b.attacker = prev
		}
		return resp
	}
	const hintAttackTarget = 549
	if pr.Kind != PromptSelectCard || pr.SelectHint != hintAttackTarget || pr.Min != 1 || pr.Max != 1 || len(pr.Cards) < 2 {
		return resp
	}
	atk := botActionATK(st, *prev)
	best, chosen := battleRank{outcome: -1}, battleRank{outcome: -1}
	var index int
	for _, c := range pr.Cards {
		if c.Con != opp || c.Loc != LocMZone {
			return resp
		}
		target := st.getCard(opp, c.Loc, c.Seq)
		if target == nil {
			return resp
		}
		r := rankBattle(atk, target, st.LP[opp])
		if r.better(best) {
			best, index = r, c.Index
		}
		if sidecar && bytes.Equal(resp, encodeCardSelection([]int{c.Index}, st.CompatMode)) {
			chosen = r
		}
	}
	// Preserve cancels, unknown encodings, and strategic choices. Intervene
	// only for apparent lethal or a losing/zero-value attack with a clean alternative.
	if sidecar {
		missedLethal := best.outcome == lethalDamage && chosen.outcome != lethalDamage
		avoidableLoss := (chosen.outcome == losingAttack || chosen.outcome == blockedAttack) && best.outcome >= clearMonster
		if chosen.outcome < 0 || !(missedLethal || avoidableLoss) {
			return resp
		}
	}
	return encodeCardSelection([]int{index}, st.CompatMode)
}
