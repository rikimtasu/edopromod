package duel

import "slices"

const (
	traptrixCularia     = 952523
	traptrixPinguicula  = 1688285
	traptrixRafflesia   = 6511113
	traptripGarden      = 12801833
	aromaseraphyJasmine = 21200905
	traptrixAtypus      = 48183890
	traptrixSera        = 73639099
)

// Garden's second effect banishes a monster as cost. Sera needs one
// non-Link Traptrix; Cularia and Jasmine each need two monsters. Leave
// the material choice alone if the board has enough other bodies.
func traptrixCommit(st *DuelState, me int, chosen ActionOption) (uint32, string) {
	id := botPrint(st, chosen.Code)
	extra := chosen.Category == 1 && chosen.Loc == LocExtra
	garden := id == traptripGarden && chosen.Category == 5 && chosen.Loc == LocSZone &&
		(chosen.Desc == traptripGarden<<4|1 || chosen.Desc == traptripGarden<<20|1)
	var need int
	switch {
	case garden, extra && id == traptrixSera:
		need = 1
	case extra && (id == traptrixCularia || id == aromaseraphyJasmine):
		need = 2
	default:
		return 0, ""
	}
	protected, spare := false, 0
	for _, fc := range st.MZone[me] {
		if fc == nil {
			continue
		}
		if !fc.IsFaceUp() {
			if garden {
				return 0, ""
			}
			continue
		}
		switch botPrint(st, fc.Code) {
		case traptrixPinguicula, traptrixRafflesia, traptrixAtypus:
			protected = true
		case traptrixSera:
			if garden {
				protected = true
			} else if id != traptrixSera {
				spare++
			}
		default:
			spare++
		}
	}
	if !protected || spare >= need {
		return 0, ""
	}
	p := st.ActivePrompt
	for _, a := range p.Actions {
		if a.Category != 0 || a.Con != me || a.Loc != LocHand || st.botReads.turn[me].redirected[a.redirectKey()] {
			continue
		}
		if c := botCard(st, a.Code); c != nil && c.Level() <= 4 && slices.Contains(c.SetcodeList(), 0x108a) {
			return idleWire(a), "Use the available Traptrix Normal Summon before spending the current monster."
		}
	}
	if p.CanBP && st.Phase == PhaseMain1 && botHasProfitableAttack(st, me) {
		return 6, "Attack with the Traptrix monsters before committing them in Main Phase 2."
	}
	return 0, ""
}
