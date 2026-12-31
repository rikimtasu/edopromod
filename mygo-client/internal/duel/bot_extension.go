package duel

import (
	"slices"

	"edopromod/mygo-client/internal/data"
)

// Only infer the offered effect when the script has one manually activatable
// effect in this zone. A free hand effect can have a costly field counterpart.
func freeSummonOffer(st *DuelState, me int, a ActionOption) bool {
	if a.Con != me || a.Category != 5 || a.Code == 0 || st.botReads.turn[me].redirected[a.redirectKey()] {
		return false
	}
	var zone string
	switch a.Loc {
	case LocMZone:
		fc := st.getCard(me, LocMZone, a.Seq)
		if !fc.IsFaceUp() || fc.Disabled || fc.Code != a.Code {
			return false
		}
		zone = "LOCATION_MZONE"
	case LocHand:
		if isKeepInHandHandtrap(a.Code) {
			return false
		}
		zone = "LOCATION_HAND"
	default:
		return false
	}
	c := botCard(st, a.Code)
	if c == nil || !c.IsMonster() {
		return false
	}
	ir := st.CardIR(a.Code)
	if ir == nil || !ir.HasScript || ir.ParseConfidence != "full" {
		return false
	}
	found := false
	for _, e := range ir.Effects {
		if !slices.Contains(e.EffectTypes, "IGNITION") && !slices.Contains(e.EffectTypes, "QUICK_O") {
			continue
		}
		if !slices.Contains(e.Ranges, zone) {
			if len(e.Ranges) == 0 || a.Loc == LocMZone && (slices.Contains(e.Ranges, "LOCATION_ONFIELD") || slices.Contains(e.Ranges, "LOCATION_MMZONE") || slices.Contains(e.Ranges, "LOCATION_EMZONE")) {
				return false
			}
			continue
		}
		if found || !e.FreeExtension {
			return false
		}
		found = true
	}
	return found
}

// With several possible material sets the offer doesn't tell us which
// monster the proposed play consumes. Limit intervention to small boards.
func extensionBeforeCommit(st *DuelState, me int, chosen ActionOption, ending bool) (ActionOption, bool) {
	if !ending && (chosen.Category != 1 || chosen.Loc != LocExtra || botMonsterNegate(st, chosen.Code)) {
		return ActionOption{}, false
	}
	if st.TurnSummons[me] >= 4 && !st.botReads.turn[1-me].activated[CardNibiru] {
		return ActionOption{}, false
	}
	bodies := 0
	for _, fc := range st.MZone[me] {
		if fc.IsFaceUp() {
			bodies++
		}
	}
	if bodies == 0 || bodies > 2 {
		return ActionOption{}, false
	}
	if !ending {
		c := botCard(st, chosen.Code)
		if c == nil || !(c.IsLink() || c.Type&data.TypeSynchro != 0 || c.IsXyz()) || c.IsLink() && c.Level() == 1 && bodies > 1 {
			return ActionOption{}, false
		}
	}
	var hand ActionOption
	for _, a := range st.ActivePrompt.Actions {
		if !freeSummonOffer(st, me, a) {
			continue
		}
		if a.Loc == LocMZone {
			return a, true
		}
		// A lone monster may be the prerequisite for a hand extender. Keep
		// the hand intact when passing with no further material play offered.
		if !ending && bodies == 1 && hand.Code == 0 {
			hand = a
		}
	}
	return hand, hand.Code != 0
}
