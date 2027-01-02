package duel

import (
	"bytes"
	"encoding/binary"

	"edopromod/mygo-client/internal/data"
)

const (
	mathmechSubtraction = 16360142
	transcodeTalker     = 46947713
	cyberseRace         = 0x1000000
	pikariIgnister      = 16020923
	doshinIgnister      = 78751195
	hiyariIgnister      = 41306080
	aiConnect           = 79015062
	cyberseWicckid      = 52698008
)

// Connect can shuffle away Subtraction; Hiyari's field search tributes a
// material. Also check for a starter before leading with Subtraction.
func checkBlockerOffer(st *DuelState, chosen ActionOption, own int, ending bool) bool {
	if ending {
		return true
	}
	switch chosen.Category {
	case 1:
		return chosen.Loc == LocExtra && (botPrint(st, chosen.Code) == cyberseWicckid || smallLink(st, chosen))
	case 5:
		id := botPrint(st, chosen.Code)
		return chosen.Loc == LocMZone && id == hiyariIgnister || chosen.Loc == LocHand && (id == aiConnect || own == 0 && id == mathmechSubtraction)
	}
	return false
}

func loneBlocker(st *DuelState, opp int) *FieldCard {
	var target *FieldCard
	for _, fc := range st.MZone[opp] {
		if fc == nil {
			continue
		}
		if target != nil || !fc.IsFaceUp() || fc.Code == 0 || fc.IsDefense() || fc.ATK <= 0 {
			return nil
		}
		c := botCard(st, fc.Code)
		if c == nil || !fc.Disabled && (botCardDescHas(c, "cannot be destroyed by battle") || botCardDescHas(c, "unaffected by") || botCardDescHas(c, "cannot be targeted")) {
			return nil
		}
		ir := st.CardIR(fc.Code)
		if !fc.Disabled && (botMonsterNegate(st, fc.Code) || botCardDescHas(c, "(quick effect)") || ir.InterruptForce(LocMZone, false, false, false) > 0 || ir.FloodgateForce(LocMZone, false) > 0) {
			return nil
		}
		target = fc
	}
	return target
}

// Re-evaluate every prompt. Subtraction locks the Extra Deck to Cyberse
// and cannot attack itself. Only commit it with a known Transcode route.
func (t *botTactics) breakBlocker(st *DuelState, me int, plan battlePlan, ending bool) (uint32, string) {
	opp := 1 - me
	target := loneBlocker(st, opp)
	if target == nil {
		return 0, ""
	}
	if ending && plan.Found && plan.TotalDamage > 0 && plan.Score > 0 && plan.FirstTarget >= 0 && botPrint(st, plan.FirstAttacker.Code) == transcodeTalker {
		return 6, "Attack the exposed monster before ending the turn."
	}
	if plan.Found && !st.botReads.turn[me].activated[mathmechSubtraction] {
		return 0, ""
	}
	if st.botReads.turn[opp].maxxC {
		return 0, ""
	}
	// Each body has one Link rating. Avoid spending live interaction or
	// assuming which subset of monsters a larger field would consume.
	bodies := 0
	for _, fc := range st.MZone[me] {
		if fc == nil {
			continue
		}
		c := botCard(st, fc.Code)
		if !fc.IsFaceUp() || c == nil || c.IsLink() || c.Race != cyberseRace || c.Type&data.TypeEffect == 0 {
			return 0, ""
		}
		ir := st.CardIR(fc.Code)
		if !fc.Disabled && (botMonsterNegate(st, fc.Code) || ir.InterruptForce(LocMZone, false, false, false) > 0 || ir.FloodgateForce(LocMZone, false) > 0) {
			return 0, ""
		}
		bodies++
	}
	remainingSummons := (3 - bodies) + 1 // Missing materials plus Transcode itself.
	if bodies > 3 || st.TurnSummons[me]+remainingSummons >= 5 && !st.botReads.turn[opp].activated[CardNibiru] {
		return 0, ""
	}
	turn := &st.botReads.turn[me]
	var extender, subtraction, pikari ActionOption
	hasExtender := false
	for _, a := range st.ActivePrompt.Actions {
		if a.Con != me || turn.redirected[a.redirectKey()] {
			continue
		}
		if bodies == 3 && a.Category == 1 && a.Loc == LocExtra && botPrint(st, a.Code) == transcodeTalker {
			if c := botCard(st, a.Code); c != nil && int(c.ATK-target.ATK) > plan.TotalDamage {
				t.breakthroughs[me]++
				return idleWire(a), "Summon Transcode Talker to attack over the opposing monster."
			}
		}
		if a.Category == 0 && a.Loc == LocHand {
			switch botPrint(st, a.Code) {
			case pikariIgnister:
				pikari = a
			case doshinIgnister, hiyariIgnister:
				hasExtender = true
			}
		}
		if a.Category != 5 || a.Loc != LocHand || turn.activated[a.Code] {
			continue
		}
		switch botPrint(st, a.Code) {
		case mathmechSubtraction:
			subtraction = a
		case doshinIgnister, hiyariIgnister:
			if freeSummonOffer(st, me, a) {
				extender = a
			}
		}
	}
	if subtraction.Code == 0 || bodies == 3 || bodies == 1 && extender.Code == 0 || bodies == 0 && (!hasExtender || pikari.Code == 0) {
		return 0, ""
	}
	for _, fc := range st.Extra[me] {
		if fc == nil || botPrint(st, fc.Code) != transcodeTalker {
			continue
		}
		if c := botCard(st, fc.Code); c != nil && c.ATK > target.ATK-1000 {
			t.blockerSetups[me]++
			if bodies == 0 {
				return idleWire(pikari), "Start with Pikari to unlock the @Ignister extender before using Subtraction."
			}
			if bodies == 1 {
				return idleWire(extender), "Keep Subtraction for the opposing monster and summon the free extender first."
			}
			return idleWire(subtraction), "Lower the opposing monster's ATK and gain a third material for Transcode Talker."
		}
	}
	return 0, ""
}

// Recheck the actual battle offer. The opposing board or ATK may have
// changed since Main Phase, or the Link may be unable to attack.
func transcodeAttack(st *DuelState, resp []byte) ([]byte, string) {
	p := st.ActivePrompt
	if len(resp) != 4 || p.Player < 0 || p.Player > 1 {
		return resp, ""
	}
	cmd := binary.LittleEndian.Uint32(resp)
	if !(cmd == 2 && p.CanM2 || cmd == 3 && p.CanEP) {
		return resp, ""
	}
	me := st.mapPlayer(uint8(p.Player))
	target := loneBlocker(st, 1-me)
	if st.TurnPlayer != me || target == nil || len(st.ChainStack) != 0 {
		return resp, ""
	}
	for _, a := range p.Actions {
		if a.Category == 8 && a.Con == me && a.Loc == LocMZone && botPrint(st, a.Code) == transcodeTalker && botActionATK(st, a) > target.ATK {
			return comboInt(a.Index<<16 | 1), "Attack the weaker monster with Transcode Talker before leaving battle."
		}
	}
	return resp, ""
}

// Only correct an explicit friendly target for Subtraction's hand effect.
func subtractionTarget(st *DuelState, resp []byte) ([]byte, string) {
	p := st.ActivePrompt
	if p.SelectHint != 514 || p.Min != 1 || p.Max != 1 || len(st.ChainStack) != 1 || p.Player < 0 || p.Player > 1 {
		return resp, ""
	}
	me := st.mapPlayer(uint8(p.Player))
	link := st.ChainStack[0]
	if link.Con != me || link.Loc != LocHand || link.Solved || link.Solving || link.Negated || botPrint(st, link.Code) != mathmechSubtraction {
		return resp, ""
	}
	target := loneBlocker(st, 1-me)
	friendly, index := false, -1
	bestATK := int32(-1)
	for _, ch := range p.Cards {
		if ch.Loc != LocMZone {
			continue
		}
		if ch.Con == me && bytes.Equal(resp, encodeCardSelection([]int{ch.Index}, st.CompatMode)) {
			friendly = true
		}
		if ch.Con == 1-me {
			fc := st.getCard(ch.Con, ch.Loc, ch.Seq)
			if target != nil {
				if fc == target {
					index = ch.Index
				}
			} else if fc != nil && fc.IsFaceUp() && fc.ATK > bestATK {
				bestATK = fc.ATK
				index = ch.Index
			} else if index < 0 {
				index = ch.Index
			}
		}
	}
	if friendly && index >= 0 {
		return encodeCardSelection([]int{index}, st.CompatMode), "Use Mathmech Subtraction on the opposing attacker."
	}
	return resp, ""
}
