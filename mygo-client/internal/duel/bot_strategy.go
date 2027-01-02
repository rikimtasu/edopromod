package duel

// Only use offers from the CPU's own prompt. Alternate prints have the same
// plan, but we must send the wire index for the actual card.
func botPrint(st *DuelState, id uint32) uint32 {
	if c := botCard(st, id); c != nil && c.Alias != 0 {
		return c.CanonicalID()
	}
	return id
}

func botMonsterNegate(st *DuelState, code uint32) bool {
	switch botPrint(st, code) {
	case 84815190, 4280258, 79606837, 90809975: // Baronne, Apollousa, Herald, Toad
		return true
	}
	return false
}

func (t *botTactics) pressure(st *DuelState, me int, chosen ActionOption, ending bool) (uint32, string) {
	p := st.ActivePrompt
	opp := 1 - me
	turn := &st.botReads.turn[me]
	foes, _ := botFieldMonsterSummary(st, opp)
	own, _ := botFieldMonsterSummary(st, me)
	// Both the fallback policy and the sidecar can propose TY-PHON.
	// With no opposing monsters its bounce can only hit our own field.
	if !st.IsOnline && foes == 0 && botPrint(st, chosen.Code) == 93039339 &&
		(chosen.Category == 5 && chosen.Loc == LocMZone || chosen.Category == 1 && chosen.Loc == LocExtra) {
		if p.CanBP && st.Phase == PhaseMain1 && botHasProfitableAttack(st, me) {
			return 6, "Attack while TY-PHON has no opposing monster to return."
		}
		if cmd, ok := bestBotPreEndIdleAction(st, p, me); ok {
			return cmd, "Prepare defenses while TY-PHON has no opposing monster to return."
		}
		if p.CanEP {
			return 7, "Keep the current field while TY-PHON has no opposing monster to return."
		}
	}
	protection := false
	for _, fc := range st.MZone[me] {
		if !fc.IsFaceUp() {
			continue
		}
		if !fc.Disabled && !turn.activated[fc.Code] && botMonsterNegate(st, fc.Code) {
			protection = true
		}
	}
	for _, a := range p.Actions {
		if a.Con != me || a.Category != 5 || turn.activated[a.Code] || turn.redirected[a.redirectKey()] {
			continue
		}
		if botPrint(st, a.Code) == 12014404 && a.Loc == LocMZone && st.LP[opp] > 0 && st.LP[opp] <= 800 {
			fc := st.getCard(me, LocMZone, a.Seq)
			if fc.IsFaceUp() && fc.IsDefense() && fc.Code == a.Code && !fc.Disabled {
				return idleWire(a), "Use Gagaga Cowboy's Defense Position effect for the last 800 LP."
			}
		}
	}
	checkBlocker := t.style == "Combo" && t.level >= 400 && foes == 1 && checkBlockerOffer(st, chosen, own, ending)
	if (ending || chosen.Category == 1 || checkBlocker) && p.CanBP && st.Phase == PhaseMain1 && st.LP[opp] > 0 {
		plan := projectedBattle(st, me)
		if plan.Lethal {
			return 6, "Attack now: the current attackers can deal lethal damage."
		}
		if checkBlocker {
			if cmd, why := t.breakBlocker(st, me, plan, ending); why != "" {
				return cmd, why
			}
		}
		if foes == 0 && plan.TotalDamage > 0 && t.style == "Aggressive" && ending {
			return 6, "Take the available direct attacks before committing more cards."
		}
		if foes == 0 && !ending && linkLosesDamage(st, me, chosen) {
			return 6, "Attack before trading away damage for a Link Summon in Main Phase 2."
		}
	}
	if ending && foes > 0 && st.LP[me] > 0 && projectedBattle(st, opp).Lethal {
		if a, ok := preventLethal(st, me); ok {
			return idleWire(a), "Prevent lethal damage from the opponent's visible attackers."
		}
	}
	if t.level >= 400 && !st.botReads.turn[opp].maxxC {
		if cmd, why := malissContinuation(st, me, chosen, ending); why != "" {
			return cmd, why
		}
	}
	if ending || t.level < 400 {
		return 0, ""
	}
	if (chosen.Category == 0 || chosen.Category == 3) && exodiaPiece(botPrint(st, chosen.Code)) != 0 {
		for _, a := range p.Actions {
			if a.Con == me && a.Category == 5 && a.Loc == LocHand && !turn.redirected[a.redirectKey()] && !turn.activated[a.Code] && st.DeckCount[me] >= 2 && (a.Code == 55144522 || a.Code == 70368879) {
				return idleWire(a), "Draw before committing an Exodia piece to the field."
			}
		}
	}
	if own == 0 && (chosen.Category == 0 || chosen.Category == 1 || t.starter(st, me, chosen)) {
		// Clear a developed board before investing our first resource. Never
		// use a two-sided wipe here or reveal identities of set cards.
		for _, a := range p.Actions {
			if a.Con != me || a.Category != 5 || a.Loc != LocHand || turn.redirected[a.redirectKey()] {
				continue
			}
			switch botPrint(st, a.Code) {
			case 18144506:
				if botFieldSTCount(st, opp) >= 2 {
					return idleWire(a), "Clear multiple back-row cards before starting the combo."
				}
			case 12580477:
				if foes >= 2 || (foes == 1 && botOppHasLiveDisruptionOrFloodgate(st, opp)) {
					return idleWire(a), "Clear the monster board before committing the starter."
				}
			}
		}
	}
	if chosen.Category != 1 || botMonsterNegate(st, chosen.Code) {
		return 0, ""
	}
	// Passing under Maxx "C" is only a compromise on a defended first
	// turn. Don't cut off an attack, a recovery, or an Extra Deck payoff.
	if st.Turn == 1 && chosen.Loc == LocHand && st.botReads.turn[opp].maxxC && protection && foes == 0 && p.CanEP && t.style != "Combo" && t.style != "Aggressive" {
		if cmd, ok := bestBotPreEndIdleAction(st, p, me); ok {
			return cmd, "Set up defense without giving Maxx C another draw."
		}
		return 7, "Preserve the extender and stop giving Maxx C draws behind a negate."
	}
	if !protection && st.TurnSummons[me] >= 4 && !st.botReads.turn[opp].activated[CardNibiru] &&
		(st.botReads.revealed[opp] == CardNibiru || (len(st.Hand[opp]) > 0 && (t.level >= 1200 || t.style == "Defensive" || t.style == "Competitive"))) {
		for _, a := range p.Actions {
			if a.Con == me && a.Category == 1 && a.Loc == LocExtra && !turn.redirected[a.redirectKey()] && botMonsterNegate(st, a.Code) {
				return idleWire(a), "Prioritize a monster negate at the fifth-summon Nibiru window."
			}
		}
	}
	return 0, ""
}

// Rank real offers, not a fixed combo script. In particular, leave the
// Striker main zones clear for Engage and establish Sangen before Paidra.
func (t *botTactics) opening(st *DuelState, me int) (ActionOption, bool) {
	var best ActionOption
	bestScore := 0
	turn := &st.botReads.turn[me]
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || a.Loc != LocHand || turn.activated[a.Code] || turn.redirected[a.redirectKey()] {
			continue
		}
		code := botPrint(st, a.Code)
		score := 0
		switch a.Category {
		case 0:
			switch code {
			case 62962630, 1225009, 73956664, 40044919, 39931513, 20001443, 8240199:
				// Aluber, Arianna, Reinoheart, Stratos, Paidra, Mo Ye, Sage.
				score = 60
			}
		case 5:
			switch code {
			case 63166095, 30336082, 38943357, 17725109: // Engage, Sangen, Spell Power Mastery, Roar
				score = 90
			case 44362883: // Lead with Aluber when both are available.
				score = 50
			default:
				if t.chokes[code].Must {
					score = 45
				}
			}
		default:
			continue
		}
		if score > bestScore {
			best, bestScore = a, score
		}
	}
	return best, bestScore > 0
}
