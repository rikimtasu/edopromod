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

// The core asks for an attacker, direct attack permission and a target in
// separate prompts. Keep every winning opening, keyed by zone, not wire index.
type battleTargets struct {
	direct   bool
	monsters uint8
}

type battlePlan struct {
	Found         bool
	Lethal        bool
	TotalDamage   int
	Score         int
	FirstAttacker ActionOption
	FirstTarget   int // opponent MZone seq, or -1 for direct attack
	winning       [7]battleTargets
}

// Damage and board value can favor different continuations. A trade costs
// board value but can still open the way to a winning direct attack.
type battleValue struct {
	maxDamage   int
	score       int
	scoreDamage int
}

// Only count unconditional battle effects. A newly offered attacker after
// an attack declaration gets its remaining attack, never another full pair.
func battleEffects(st *DuelState, me int, a ActionOption) (pierce, twice bool) {
	fc := st.MZone[me][a.Seq]
	if !fc.IsFaceUp() || fc.Disabled {
		return false, false
	}
	code := fc.Code
	if c := botCard(st, code); c != nil {
		code = c.CanonicalID()
	}
	switch code {
	case 1546123, 83104731, 49003716: // Cyber End, Ancient Gear Golem, Bora
		pierce = true
	case 74157028, 21015833, 59242457: // Cyber Twin, Hayabusa Knight, Exosisters Magnifica
		twice = !st.botReads.turn[me].attacked[a.Seq]
	}
	return pierce, twice
}

// Each move spends an attack and may remove a face-up blocker. Budget two
// bonus attacks per search to bound the memo to at most 2^16 states.
func planBattleSequence(st *DuelState, me, opp int, attackers []ActionOption) battlePlan {
	if st == nil || len(attackers) == 0 || len(attackers) > len(st.MZone[me]) {
		return battlePlan{}
	}
	type move struct {
		target int
		bit    int
		damage int
		score  int
		trade  bool
	}
	var moves [7][]move
	var atks [7]int32
	var defenders []int
	for seq, fc := range st.MZone[opp] {
		if fc != nil {
			defenders = append(defenders, seq)
		}
	}
	var seen [7]bool
	var bonus [7]int
	bits := len(attackers)
	for i, a := range attackers {
		// A missing or duplicate zone would count an attacker twice or
		// associate a winning target with the wrong command.
		if a.Con != me || a.Loc != LocMZone || a.Seq < 0 || a.Seq >= len(seen) || seen[a.Seq] {
			return battlePlan{}
		}
		seen[a.Seq] = true
		atk := botActionATK(st, a)
		moonShield := botHasMoonMirrorShield(st, me, a.Seq)
		if atk <= 0 && !moonShield {
			continue
		}
		atks[i] = atk
		pierce, twice := battleEffects(st, me, a)
		if twice && bits < len(attackers)+2 {
			bonus[i] = 1 << bits
			bits++
		}
		for j, seq := range defenders {
			fc := st.MZone[opp][seq]
			if moonShield {
				dmg := 0
				if fc.IsFaceUp() && !fc.IsDefense() {
					dmg = 100
				}
				bonusVal := 1500
				if fc.IsFaceUp() && fc.ATK > 0 {
					bonusVal += int(fc.ATK) / 2
				}
				moves[i] = append(moves[i], move{seq, 1 << j, dmg, dmg + bonusVal, false})
				continue
			}
			if !fc.IsFaceUp() {
				continue // Stays in the mask; never read hidden stats.
			}
			pv := PreviewBattleDamage(&FieldCard{ATK: atk}, fc)
			if !pv.DestroyDefender {
				continue
			}
			if pierce && fc.IsDefense() && fc.DEF >= 0 {
				pv.OppDamage = int(atk - fc.DEF)
			}
			score := pv.OppDamage + 1200
			if pv.DestroyAttacker {
				score -= 1500
			}
			moves[i] = append(moves[i], move{seq, 1 << j, pv.OppDamage, score, pv.DestroyAttacker})
		}
	}

	lp := st.LP[opp]
	var plan battlePlan
	var firstATK int32
	immediate := false
	// Only the root needs to remember moves. Prefer an immediate finish,
	// then the strongest direct attack or smallest sufficient clearer.
	record := func(i int, m move, v battleValue) {
		a := attackers[i]
		lethal := lp > 0 && v.maxDamage >= lp
		if lethal {
			targets := &plan.winning[a.Seq]
			if m.target < 0 {
				targets.direct = true
			} else {
				targets.monsters |= 1 << m.target
			}
		}
		winsNow := lethal && m.damage >= lp
		damage := v.scoreDamage
		if lethal {
			damage = v.maxDamage
		}
		better := false
		switch {
		case !plan.Found:
			better = true
		case lethal != plan.Lethal:
			better = lethal
		case winsNow != immediate:
			better = winsNow
		case !lethal && v.score != plan.Score:
			better = v.score > plan.Score
		case damage != plan.TotalDamage:
			better = damage > plan.TotalDamage
		case m.target < 0 && plan.FirstTarget < 0:
			better = atks[i] > firstATK
		case m.target >= 0 && plan.FirstTarget >= 0:
			better = atks[i] < firstATK
		default:
			better = m.target < 0 && winsNow || m.target >= 0 && !winsNow
		}
		if better {
			plan.Found, plan.Lethal = true, lethal
			plan.TotalDamage, plan.Score = damage, v.score
			plan.FirstAttacker, plan.FirstTarget = a, m.target
			firstATK, immediate = atks[i], winsNow
		}
	}

	all := 1<<bits - 1
	memo := make([]struct {
		value battleValue
		ready bool
	}, 1<<(bits+len(defenders)))
	var search func(int, int) battleValue
	search = func(available, blocked int) battleValue {
		if available == 0 {
			return battleValue{}
		}
		key := available<<len(defenders) | blocked
		if memo[key].ready {
			return memo[key].value
		}
		var best battleValue // Stopping is always worth zero.
		consider := func(i int, m move) {
			spend := 1<<i | bonus[i]
			if !m.trade && available&bonus[i] != 0 {
				spend = bonus[i]
			}
			v := search(available&^spend, blocked&^m.bit)
			v.maxDamage += m.damage
			v.score += m.score
			v.scoreDamage += m.damage
			if available == all {
				record(i, m, v)
			}
			best.maxDamage = max(best.maxDamage, v.maxDamage)
			if v.score > best.score || v.score == best.score && v.scoreDamage > best.scoreDamage {
				best.score, best.scoreDamage = v.score, v.scoreDamage
			}
		}
		for i, a := range attackers {
			if available&(1<<i) == 0 || atks[i] == 0 {
				continue
			}
			if blocked == 0 || a.Direct {
				consider(i, move{target: -1, damage: int(atks[i]), score: int(atks[i])})
			}
			for _, m := range moves[i] {
				if blocked&m.bit != 0 {
					consider(i, m)
				}
			}
		}
		memo[key].value = best
		memo[key].ready = true
		return best
	}
	search(all, 1<<len(defenders)-1)
	return plan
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
	for _, a := range attackers {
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
	winning  battleTargets
}

// The sidecar can pass with a printed 0 ATK Fusion or Token whose ATK
// was set on summon. Require both the core's direct attack offer and a
// positive live value. Never infer that a face-down blocker can be bypassed.
func missedDirectAttack(st *DuelState, me int, a ActionOption) bool {
	if st.IsOnline || st.IsRushDuel() || st.TurnPlayer != me || !a.Direct || len(st.ChainStack) != 0 {
		return false
	}
	fc := st.getCard(me, LocMZone, a.Seq)
	if !fc.IsFaceUp() || fc.IsDefense() || fc.Code != a.Code || fc.ATK <= 0 {
		return false
	}
	c := botCard(st, a.Code)
	if c == nil || c.ATK > 0 {
		return false
	}
	n, _ := botFieldMonsterSummary(st, 1-me)
	return n == 0
}

func (b *botAttack) review(st *DuelState, resp []byte, sidecar bool) []byte {
	pr := st.ActivePrompt
	me := st.mapPlayer(uint8(pr.Player))
	opp := 1 - me
	prev := *b
	*b = botAttack{}
	if pr.Kind == PromptBattleCmd {
		cmd := uint32(0xffffffff)
		if len(resp) == 4 {
			cmd = binary.LittleEndian.Uint32(resp)
		}
		pass := cmd == 2 && pr.CanM2 || cmd == 3 && pr.CanEP
		var chosen *ActionOption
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
			if cmd == uint32(a.Index<<16|1) {
				chosen = a
			}
		}
		if chosen == nil && !pass {
			if sidecar {
				return b.review(st, computeBotResponse(st, 0), false)
			}
			return resp
		}
		plan := planBattleSequence(st, me, opp, attackers)
		if plan.Lethal {
			if chosen == nil || plan.winning[chosen.Seq] == (battleTargets{}) {
				chosen = &plan.FirstAttacker
				resp = binary.LittleEndian.AppendUint32(nil, uint32(chosen.Index<<16|1))
			}
			b.winning = plan.winning[chosen.Seq]
		} else if sidecar && pass && plan.Found && missedDirectAttack(st, me, plan.FirstAttacker) {
			chosen = &plan.FirstAttacker
			resp = binary.LittleEndian.AppendUint32(nil, uint32(chosen.Index<<16|1))
		} else if sidecar && chosen != nil && !botHasBattleEffect(st, me, *chosen) {
			atk := botActionATK(st, *chosen)
			zeroOrBad := atk <= 0 || (!chosen.Direct && bestBattleRank(st, opp, atk, false).outcome <= blockedAttack)
			if zeroOrBad {
				// 0-ATK direct attacks deal 0 damage while locking the monster in Attack Position,
				// and losing/blocked attacks against visible targets waste board or LP.
				if plan.Found && plan.Score > 0 {
					chosen = &plan.FirstAttacker
					resp = binary.LittleEndian.AppendUint32(nil, uint32(chosen.Index<<16|1))
				} else if pr.CanM2 {
					return binary.LittleEndian.AppendUint32(nil, 2)
				} else if pr.CanEP {
					return binary.LittleEndian.AppendUint32(nil, 3)
				}
			}
		}
		b.attacker = chosen
		return resp
	}
	if prev.attacker == nil || prev.attacker.Con != me {
		return resp
	}
	// Question 31 asks whether to bypass blockers. Only override a known
	// answer when exactly one branch keeps lethal available.
	if pr.Kind == PromptSelectYesNo && len(pr.Options) == 1 && pr.Options[0] == 31 && prev.attacker.Direct {
		if len(resp) != 4 || binary.LittleEndian.Uint32(resp) > 1 {
			return resp
		}
		switch {
		case prev.winning.direct && prev.winning.monsters == 0:
			return binary.LittleEndian.AppendUint32(nil, 1)
		case !prev.winning.direct && prev.winning.monsters != 0:
			resp = binary.LittleEndian.AppendUint32(nil, 0)
		}
		if binary.LittleEndian.Uint32(resp) == 0 {
			*b = prev
		}
		return resp
	}
	const hintAttackTarget = 549
	if pr.Kind != PromptSelectCard || pr.SelectHint != hintAttackTarget || pr.Min != 1 || pr.Max != 1 || len(pr.Cards) < 2 {
		return resp
	}
	atk := botActionATK(st, *prev.attacker)
	moonShield := prev.attacker.Loc == LocMZone && botHasMoonMirrorShield(st, me, prev.attacker.Seq)
	best, chosen := battleRank{outcome: -1}, battleRank{outcome: -1}
	var index int
	winningIndex := -1
	chosenWins := false
	for _, c := range pr.Cards {
		if c.Con != opp || c.Loc != LocMZone {
			return resp
		}
		target := st.getCard(opp, c.Loc, c.Seq)
		if target == nil {
			return resp
		}
		wins := prev.winning.monsters&(1<<c.Seq) != 0
		if wins && winningIndex < 0 {
			winningIndex = c.Index
		}
		r := rankBattle(atk, target, st.LP[opp])
		if moonShield {
			dmg := 0
			if target.IsFaceUp() && !target.IsDefense() {
				dmg = 100
			}
			if st.LP[opp] > 0 && dmg >= st.LP[opp] {
				r = battleRank{lethalDamage, dmg}
			} else if target.IsFaceUp() {
				r = battleRank{dealDamage, dmg + int(max(target.ATK, target.DEF))}
			} else {
				r = battleRank{clearMonster, 0}
			}
		}
		if r.better(best) {
			best, index = r, c.Index
		}
		if sidecar && bytes.Equal(resp, encodeCardSelection([]int{c.Index}, st.CompatMode)) {
			chosen, chosenWins = r, wins
		}
	}
	// Preserve unknown encodings, cancels and alternate winning lines.
	if sidecar && (chosen.outcome < 0 || chosenWins) {
		return resp
	}
	if best.outcome == lethalDamage {
		return encodeCardSelection([]int{index}, st.CompatMode)
	}
	if winningIndex >= 0 {
		return encodeCardSelection([]int{winningIndex}, st.CompatMode)
	}
	// A Shield attack can clear the largest threat for the other attackers
	// even when the proposed target would also lose the battle.
	avoidLoss := (chosen.outcome == losingAttack || chosen.outcome == blockedAttack) && best.outcome >= clearMonster
	if !sidecar || avoidLoss || moonShield && best.better(chosen) {
		return encodeCardSelection([]int{index}, st.CompatMode)
	}
	return resp
}
