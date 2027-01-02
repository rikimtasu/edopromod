package duel

import "edopromod/mygo-client/internal/data"

const psychicEndPunisher = 60465049

func yangZingMonster(code uint32) bool {
	switch code {
	case yangZingBixi, yangZingJiaotu, yangZingSuanni, yangZingPulao, yangZingZefraniu, yangZingChiwen, yangZingBian:
		return true
	}
	return false
}

func (t *botTactics) yangZingCommit(st *DuelState, me int, chosen ActionOption) (uint32, string) {
	turn := &st.botReads.turn[me]
	id := botPrint(st, chosen.Code)
	if chosen.Category == 5 && chosen.Loc == LocMZone && id == psychicEndPunisher {
		return keepPunisher(st, me, chosen)
	}
	if chosen.Category == 1 && chosen.Loc == LocExtra {
		// The two monsters recruited by Jiaotu leave at the End Phase.
		// Bi'an also gives the Synchro Monster battle protection.
		if turn.activated[yangZingJiaotu] {
			for _, a := range st.ActivePrompt.Actions {
				if a.Con == me && a.Category == 1 && a.Loc == LocExtra && a.Code == psychicEndPunisher && !turn.redirected[a.redirectKey()] {
					return idleWire(a), "Use Jiaotu's monsters for Psychic End Punisher."
				}
			}
		}
		switch id {
		case 29301450, 2857636, 93039339: // S:P Little Knight, Knightmare Phoenix, TY-PHON
			return keepPunisher(st, me, chosen)
		}
	}
	if chosen.Loc != LocHand || !yangZingMonster(id) || turn.activated[yangZingJiaotu] ||
		st.botReads.turn[1-me].maxxC || st.botReads.turn[1-me].fuwalos || !t.hasExtra(st, me, psychicEndPunisher) {
		return 0, ""
	}
	return startJiaotu(st, me)
}

// Jiaotu must be alone and send two other Yang Zing cards from the hand.
// Count hand slots: a single card may be offered for both Summon and Set.
func startJiaotu(st *DuelState, me int) (uint32, string) {
	p := st.ActivePrompt
	n, _ := botFieldMonsterSummary(st, me)
	if n > 1 {
		return 0, ""
	}
	var normal ActionOption
	slots := make(map[int]bool)
	var draw bool
	canWait := n == 0 && st.Turn == 1 && p.CanEP && st.DeckCount[me] > 18 && botFieldSTCount(st, me) == 0
	for _, a := range p.Actions {
		if a.Con != me {
			continue
		}
		if a.Code == yangZingJiaotu && a.Category == 5 && a.Loc == LocMZone && n == 1 {
			fc := st.getCard(me, LocMZone, a.Seq)
			if fc.IsFaceUp() && !fc.Disabled && fc.Code == a.Code {
				return idleWire(a), "Use Jiaotu while it is the only monster and its cost is available."
			}
		}
		if a.Loc != LocHand || a.Category == 1 {
			canWait = false
			continue
		}
		switch {
		case yangZingMonster(a.Code):
			slots[a.Seq] = true
			if a.Code == yangZingJiaotu && a.Category == 0 {
				normal = a
			}
		case isKeepInHandHandtrap(a.Code):
			if a.Category == 5 && (a.Code == CardMulcharmyFuwa || a.Code == cardMulcharmyPurulia) {
				draw = true
			}
		case a.Category == 4:
			// A normal Spell can stay in hand. Keep an offered defensive Set.
			if c := botCard(st, a.Code); c == nil || !c.IsSpell() || c.Type&data.TypeQuickPlay != 0 {
				canWait = false
			}
		default:
			canWait = false
		}
	}
	if n == 0 && normal.Code != 0 && len(slots) >= 3 {
		return idleWire(normal), "Normal Summon Jiaotu while two other Yang Zing cards are available."
	}
	if canWait && draw {
		return 7, "Leave the field empty for Mulcharmy while the Yang Zing opening lacks a follow-up."
	}
	return 0, ""
}

// Punisher's removal needs a friendly monster and an opposing card. With
// no other friendly monster it pays 1000 LP to banish itself.
func keepPunisher(st *DuelState, me int, chosen ActionOption) (uint32, string) {
	n, _ := botFieldMonsterSummary(st, me)
	if n > 2 || n == 2 && (chosen.Category == 5 || chosen.Code == 93039339) {
		return 0, ""
	}
	var boss *FieldCard
	for _, fc := range st.MZone[me] {
		if fc.IsFaceUp() && fc.Code == psychicEndPunisher {
			boss = fc
		}
	}
	if boss == nil || chosen.Category == 5 && st.getCard(me, LocMZone, chosen.Seq) != boss {
		return 0, ""
	}
	p := st.ActivePrompt
	if chosen.Category == 5 {
		for _, a := range p.Actions {
			if a.Con == me && a.Category == 0 && a.Loc == LocHand && yangZingMonster(a.Code) && a.Code != yangZingZefraniu && !st.botReads.turn[me].redirected[a.redirectKey()] {
				return idleWire(a), "Summon another monster so Psychic End Punisher can stay on the field."
			}
		}
	}
	if p.CanBP && st.Phase == PhaseMain1 {
		if !boss.IsDefense() {
			return 6, "Keep Psychic End Punisher for its Battle Phase ATK gain."
		}
		for _, a := range p.Actions {
			if a.Con == me && a.Category == 2 && a.Loc == LocMZone && a.Code == boss.Code && st.getCard(me, LocMZone, a.Seq) == boss &&
				bestBattleRank(st, 1-me, boss.ATK, false).outcome >= clearMonster {
				return idleWire(a), "Switch Psychic End Punisher to Attack Position for the available attack."
			}
		}
	}
	if p.CanEP {
		if cmd, ok := bestBotPreEndIdleAction(st, p, me); ok {
			return cmd, "Prepare defenses while keeping Psychic End Punisher."
		}
		return 7, "Keep Psychic End Punisher on the field."
	}
	return 0, ""
}
