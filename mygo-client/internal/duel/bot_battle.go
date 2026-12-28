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

// battlePlan holds the optimal first attack from a multi-attacker sequence
// search using strictly public board information.
type battlePlan struct {
	Found         bool
	Lethal        bool
	TotalDamage   int
	Score         int
	FirstAttacker ActionOption
	FirstTarget   int // opponent MZone seq, or -1 for direct attack
}

// planBattleSequence searches multi-attacker sequences (e.g. small attacker clears
// a face-up Defense/Attack blocker so bigger attackers swing directly for lethal
// or maximum damage). Face-down defenders are treated as opaque blockers (never
// reading hidden DEF) and never assumed clearable for guaranteed lethal.
func planBattleSequence(st *DuelState, me, opp int, attackers []ActionOption) battlePlan {
	if st == nil || len(attackers) == 0 {
		return battlePlan{}
	}
	// Limit branch-and-bound width to 6 attackers (max legal monsters on MR5 field).
	if len(attackers) > 6 {
		attackers = attackers[:6]
	}
	type simAttacker struct {
		opt ActionOption
		atk int32
	}
	type simDefender struct {
		seq    int
		fc     *FieldCard
		faceUp bool
	}
	atts := make([]simAttacker, 0, len(attackers))
	for _, a := range attackers {
		atk := botActionATK(st, a)
		if atk < 0 {
			atk = 0
		}
		atts = append(atts, simAttacker{opt: a, atk: atk})
	}
	defs := make([]simDefender, 0, 7)
	hasFaceDown := false
	for seq, fc := range st.MZone[opp] {
		if fc == nil {
			continue
		}
		fu := fc.IsFaceUp()
		if !fu {
			hasFaceDown = true
		}
		defs = append(defs, simDefender{seq: seq, fc: fc, faceUp: fu})
	}

	oppLP := st.LP[opp]
	fullDefMask := (1 << len(defs)) - 1
	best := battlePlan{Score: -1 << 30}

	// State evaluation: prioritize guaranteed lethal first, then maximize
	// (oppDamage + 1200*cleared - selfDamage - 1500*lostAttackers).
	betterPlan := func(cand, cur battlePlan) bool {
		if !cur.Found {
			return true
		}
		if cand.Lethal != cur.Lethal {
			return cand.Lethal
		}
		if cand.Score != cur.Score {
			return cand.Score > cur.Score
		}
		if cand.TotalDamage != cur.TotalDamage {
			return cand.TotalDamage > cur.TotalDamage
		}
		// Tie-breaker: when both start with direct attacks on an open board, prefer higher ATK first
		// (consistent with single-attacker lethal/direct conventions); when clearing a defender,
		// prefer using the smaller attacker so bigger bodies remain available.
		candATK := botActionATK(st, cand.FirstAttacker)
		curATK := botActionATK(st, cur.FirstAttacker)
		if cand.FirstTarget < 0 && cur.FirstTarget < 0 {
			return candATK > curATK
		}
		if cand.FirstTarget >= 0 && cur.FirstTarget >= 0 {
			return candATK < curATK
		}
		return cand.FirstTarget >= 0
	}

	nodes := 0
	const maxNodes = 4096

	var dfs func(attMask, defMask, dmg, selfDmg, cleared, lost int, hasFirst bool, firstAtt ActionOption, firstTarget int)
	dfs = func(attMask, defMask, dmg, selfDmg, cleared, lost int, hasFirst bool, firstAtt ActionOption, firstTarget int) {
		nodes++
		if nodes > maxNodes {
			return
		}
		if hasFirst {
			lethal := oppLP > 0 && dmg >= oppLP
			score := dmg + cleared*1200 - selfDmg - lost*1500
			if lethal {
				// Prefer clean lethal with minimal self-loss.
				score = 1_000_000 + dmg - selfDmg - lost*500
			}
			cand := battlePlan{
				Found:         true,
				Lethal:        lethal,
				TotalDamage:   dmg,
				Score:         score,
				FirstAttacker: firstAtt,
				FirstTarget:   firstTarget,
			}
			if betterPlan(cand, best) {
				best = cand
			}
			if lethal {
				return
			}
		}
		// Remaining maximum possible direct damage pruning when lethal is already found.
		if best.Lethal {
			remATK := 0
			for i, a := range atts {
				if attMask&(1<<i) == 0 {
					remATK += int(a.atk)
				}
			}
			if dmg+remATK < oppLP {
				return
			}
		}

		// If no defenders remain, all unused attackers can swing directly!
		if defMask == 0 {
			addDmg := 0
			bestDirectIdx := -1
			for i, a := range atts {
				if attMask&(1<<i) != 0 || a.atk <= 0 {
					continue
				}
				addDmg += int(a.atk)
				if bestDirectIdx < 0 || a.atk > atts[bestDirectIdx].atk {
					bestDirectIdx = i
				}
			}
			if addDmg > 0 {
				fa, ft := firstAtt, firstTarget
				if !hasFirst && bestDirectIdx >= 0 {
					fa = atts[bestDirectIdx].opt
					ft = -1
				}
				totalDmg := dmg + addDmg
				lethal := oppLP > 0 && totalDmg >= oppLP
				score := totalDmg + cleared*1200 - selfDmg - lost*1500
				if lethal {
					score = 1_000_000 + totalDmg - selfDmg - lost*500
				}
				cand := battlePlan{
					Found:         true,
					Lethal:        lethal,
					TotalDamage:   totalDmg,
					Score:         score,
					FirstAttacker: fa,
					FirstTarget:   ft,
				}
				if betterPlan(cand, best) {
					best = cand
				}
			}
			return
		}

		for i, a := range atts {
			if attMask&(1<<i) != 0 {
				continue
			}
			nextAttMask := attMask | (1 << i)
			// Option A: attacker has built-in direct attack permission even through blockers.
			if a.opt.Direct && a.atk > 0 {
				fa, ft := firstAtt, firstTarget
				if !hasFirst {
					fa, ft = a.opt, -1
				}
				dfs(nextAttMask, defMask, dmg+int(a.atk), selfDmg, cleared, lost, true, fa, ft)
			}
			// Option B: attack each remaining face-up defender where we either deal damage,
			// cleanly destroy it, or trade favourably.
			for j, d := range defs {
				if defMask&(1<<j) == 0 || !d.faceUp {
					continue
				}
				pv := PreviewBattleDamage(&FieldCard{ATK: a.atk}, d.fc)
				if !pv.DestroyDefender && pv.OppDamage <= 0 {
					continue
				}
				// Skip pure losing/equal crashes unless they clear the way for lethal.
				if pv.DestroyAttacker && pv.OppDamage <= 0 && !pv.DestroyDefender {
					continue
				}
				nextDefMask := defMask
				nextCleared := cleared
				if pv.DestroyDefender {
					nextDefMask &^= 1 << j
					nextCleared++
				}
				nextLost := lost
				if pv.DestroyAttacker {
					nextLost++
				}
				fa, ft := firstAtt, firstTarget
				if !hasFirst {
					fa, ft = a.opt, d.seq
				}
				dfs(nextAttMask, nextDefMask, dmg+pv.OppDamage, selfDmg+pv.SelfDamage, nextCleared, nextLost, true, fa, ft)
			}
		}
	}

	dfs(0, fullDefMask, 0, 0, 0, 0, false, ActionOption{}, -1)

	// Face-down defenders cannot be guaranteed lethal (hidden DEF), so only mark
	// Lethal if the winning sequence bypassed them via Direct or cleared only face-up blockers.
	if hasFaceDown && best.Found && !best.Lethal {
		// Keep best face-up plan if positive.
		if best.Score <= 0 {
			best.Found = false
		}
	}
	return best
}

func botBattleCommand(st *DuelState) int32 {
	pr := st.ActivePrompt
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - me

	var attackers []ActionOption
	for _, a := range pr.Actions {
		if a.Category == 8 && a.Con == me {
			attackers = append(attackers, a)
		}
	}
	if plan := planBattleSequence(st, me, opp, attackers); plan.Found && (plan.Lethal || plan.Score > 0) {
		// When the plan clears a blocker or deals lethal, use its exact first attacker.
		if plan.Lethal || plan.FirstTarget >= 0 {
			return int32(plan.FirstAttacker.Index<<16 | 1)
		}
	}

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
	attacker      *ActionOption
	plannedTarget int // planned opponent MZone seq for lethal/clear sequence (-1 if none)
}

func (b *botAttack) review(st *DuelState, resp []byte, sidecar bool) []byte {
	pr := st.ActivePrompt
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - me
	prev := b.attacker
	prevPlannedTarget := b.plannedTarget
	b.attacker = nil
	b.plannedTarget = -1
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

		// Track best available attacker, multi-attacker lethal plan, and open-board lethal potential.
		var chosenAttacker *ActionOption
		var bestDirectLethal *ActionOption
		var bestDirectATK int32 = -1
		totalOpenDirectATK := 0
		bestWinRank := battleRank{outcome: -1}
		var bestWinAttacker *ActionOption
		var attackers []ActionOption

		for i := range pr.Actions {
			a := &pr.Actions[i]
			if a.Category == 5 && cmd == uint32(a.Index<<16) {
				return resp // Keep EDOPBot's effect sequencing.
			}
			if a.Category != 8 || a.Con != me {
				continue
			}
			attackers = append(attackers, *a)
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

		plan := planBattleSequence(st, me, opp, attackers)

		// If the bot committed an attack: check for guaranteed suicide (every legal target is a
		// face-up losing battle) when a clean win or phase pass exists.
		if chosenAttacker != nil {
			if sidecar && oppMonsters > 0 && !chosenAttacker.Direct {
				chosenRank := bestBattleRank(st, opp, botActionATK(st, *chosenAttacker), false)
				if chosenRank.outcome == losingAttack {
					if plan.Found && (plan.Lethal || plan.Score > 0) {
						attCopy := plan.FirstAttacker
						b.attacker = &attCopy
						b.plannedTarget = plan.FirstTarget
						return binary.LittleEndian.AppendUint32(nil, uint32(attCopy.Index<<16|1))
					}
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
			if plan.Found && plan.Lethal && plan.FirstAttacker.Index == chosenAttacker.Index {
				b.plannedTarget = plan.FirstTarget
			}
			return resp
		}

		// A pass can miss an immediately winning attack (direct lethal, open-board multi-attacker
		// lethal, single-attacker lethal through a blocker, or multi-attacker clear-then-lethal).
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
			if plan.Found && plan.Lethal {
				attCopy := plan.FirstAttacker
				b.attacker = &attCopy
				b.plannedTarget = plan.FirstTarget
				return binary.LittleEndian.AppendUint32(nil, uint32(attCopy.Index<<16|1))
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
			b.plannedTarget = prevPlannedTarget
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
	plannedIdx := -1
	for _, c := range pr.Cards {
		if c.Con != opp || c.Loc != LocMZone {
			return resp
		}
		target := st.getCard(opp, c.Loc, c.Seq)
		if target == nil {
			return resp
		}
		if prevPlannedTarget >= 0 && c.Seq == prevPlannedTarget {
			plannedIdx = c.Index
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
	// only for apparent lethal, planned lethal clear, or a losing/zero-value attack with a clean alternative.
	if sidecar {
		if chosen.outcome < 0 {
			return resp
		}
		missedLethal := best.outcome == lethalDamage && chosen.outcome != lethalDamage
		avoidableLoss := (chosen.outcome == losingAttack || chosen.outcome == blockedAttack) && best.outcome >= clearMonster
		if missedLethal || avoidableLoss {
			return encodeCardSelection([]int{index}, st.CompatMode)
		}
		if plannedIdx >= 0 && chosen.outcome < clearMonster {
			return encodeCardSelection([]int{plannedIdx}, st.CompatMode)
		}
		return resp
	}
	if plannedIdx >= 0 && best.outcome < lethalDamage {
		return encodeCardSelection([]int{plannedIdx}, st.CompatMode)
	}
	return encodeCardSelection([]int{index}, st.CompatMode)
}
