package duel

// Outside battle there is no attack prompt yet. Only project ordinary attacks
// from visible Attack Position monsters. The core will supply the actual
// attackers and targets when battle starts.
func projectedBattle(st *DuelState, player int) battlePlan {
	var attacks [7]ActionOption
	n := 0
	pluginLocked := st.botReads.turn[player].ryzealPluginLock
	for seq, fc := range st.MZone[player] {
		if !fc.IsFaceUp() || fc.IsDefense() || (fc.ATK <= 0 && !botHasMoonMirrorShield(st, player, seq)) || st.botReads.turn[player].attacked[seq] {
			continue
		}
		if pluginLocked {
			if c := botCard(st, fc.Code); c == nil || !c.IsXyz() || c.Level() != 4 {
				continue
			}
		}
		if fc.Code == mathmechSubtraction && st.botReads.turn[player].activated[fc.Code] {
			continue // Cannot attack the turn it summons itself.
		}
		attacks[n] = ActionOption{Category: 8, Code: fc.Code, Con: player, Loc: LocMZone, Seq: seq, Index: n}
		n++
	}
	return planBattleSequence(st, player, 1-player, attacks[:n])
}

// Estimate the least ATK the Link could cost, allowing even combinations
// whose material restrictions may rule them out. Only defer a summon if
// even this optimistic choice loses damage and there is no obvious payoff.
func linkLosesDamage(st *DuelState, me int, a ActionOption) bool {
	if a.Loc != LocExtra || a.Category != 1 {
		return false
	}
	c := botCard(st, a.Code)
	if c == nil || !c.IsLink() || c.Level() == 0 || c.Level() > 6 || c.ATK < 0 || botMonsterNegate(st, a.Code) || botCardHasSummonValue(st, a.Code) {
		return false
	}
	if botCardDescHas(c, "gains ") || botCardDescHas(c, "second attack") || botCardDescHas(c, "special summon 1") {
		return false
	}
	const unreachable = 1 << 30
	var cost [7]int
	rating := int(c.Level())
	for i := 1; i <= rating; i++ {
		cost[i] = unreachable
	}
	for seq, fc := range st.MZone[me] {
		if !fc.IsFaceUp() {
			continue
		}
		value := 0
		if !fc.IsDefense() && !st.botReads.turn[me].attacked[seq] {
			value = max(0, int(fc.ATK))
		}
		link := 1
		if material := botCard(st, fc.Code); material != nil && material.IsLink() {
			link = int(material.Level())
		}
		for i := rating; i > 0; i-- {
			cost[i] = min(cost[i], cost[i-1]+value)
			if link > 1 && i >= link {
				cost[i] = min(cost[i], cost[i-link]+value)
			}
		}
	}
	return cost[rating] < unreachable && cost[rating] > int(c.ATK)
}

func preventLethal(st *DuelState, me int) (ActionOption, bool) {
	turn := &st.botReads.turn[me]
	var stop, fallbackHandtrapStop ActionOption
	openSeq := -1
	for i := 0; i < 5; i++ {
		if st.MZone[me][i] == nil {
			openSeq = i
			break
		}
	}
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || a.Code == 0 || turn.redirected[a.redirectKey()] {
			continue
		}
		switch a.Category {
		case 5:
			if (a.Loc == LocHand || a.Loc == LocSZone) && botPrint(st, a.Code) == 12580477 && !turn.activated[a.Code] {
				return a, true // Raigeki
			}
		case 2:
			fc := st.getCard(me, a.Loc, a.Seq)
			if a.Loc != LocMZone || !fc.IsFaceUp() || fc.IsDefense() || fc.Code != a.Code {
				continue
			}
			// Copy the card too: hint generation and simulations must never
			// mutate the live field through a shared pointer.
			trial, defender := *st, *fc
			defender.Pos = PosFaceUpDefense
			trial.MZone[me][a.Seq] = &defender
			if !projectedBattle(&trial, 1-me).Lethal {
				return a, true
			}
		case 4:
			if a.Loc == LocHand && battleStop(st, a.Code, LocSZone) {
				stop = a
			}
		case 3:
			c := botCard(st, a.Code)
			if openSeq < 0 || stop.Code != 0 || a.Loc != LocHand || c == nil || !c.IsMonster() || c.Level() > 4 || battleStop(st, a.Code, LocHand) {
				continue
			}
			// We know our own proposed Set's DEF. Model it after the flip so
			// the attacker can clear it and the next monster can attack directly.
			trial := *st
			trial.MZone[me][openSeq] = &FieldCard{Code: a.Code, Con: me, Loc: LocMZone, Seq: openSeq, Pos: PosFaceUpDefense, DEF: max(0, c.DEF)}
			if projectedBattle(&trial, 1-me).Lethal {
				continue
			}
			if !isKeepInHandHandtrap(a.Code) {
				stop = a
			} else if fallbackHandtrapStop.Code == 0 {
				fallbackHandtrapStop = a
			}
		}
	}
	if stop.Code == 0 {
		stop = fallbackHandtrapStop
	}
	return stop, stop.Code != 0
}

func battleStop(st *DuelState, code, loc uint32) bool {
	switch botPrint(st, code) {
	case 18964575, 19665973: // Swift Scarecrow, Battle Fader
		return loc == LocHand
	case 12607053, 14315573, 44095762, 5650082, 47475363, 40838625: // Waboku, Negate Attack, Mirror Forces
		return loc == LocSZone
	}
	return false
}

func lethalAttack(st *DuelState, me int) bool {
	a, d := st.activeAttackAtt, st.activeAttackDef
	if !st.activeAttackValid || st.TurnPlayer != 1-me || a.Con != 1-me || a.Loc != LocMZone || st.LP[me] <= 0 {
		return false
	}
	att := st.getCard(a.Con, a.Loc, a.Seq)
	if !att.IsFaceUp() || att.IsDefense() {
		return false
	}
	var def *FieldCard
	if d.Loc != 0 {
		def = st.getCard(d.Con, d.Loc, d.Seq)
		if d.Con != me || d.Loc != LocMZone || !def.IsFaceUp() {
			return false
		}
		if pierce, _ := battleEffects(st, a.Con, ActionOption{Seq: a.Seq}); pierce && def.IsDefense() && def.DEF >= 0 {
			return int(att.ATK-def.DEF) >= st.LP[me]
		}
	}
	return PreviewBattleDamage(att, def).OppDamage >= st.LP[me]
}
