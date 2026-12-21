package duel

// BoardLethalSummary summarizes the local player's on-board Attack-position damage potential.
type BoardLethalSummary struct {
	TotalATK       int
	AttackerCount  int
	OppLP          int
	OppMonsters    int
	HasOpenLethal  bool // TotalATK >= OppLP and opponent controls 0 monsters
	HasRawLethal   bool // TotalATK >= OppLP regardless of blockers
	DamageShortage int  // max(0, OppLP - TotalATK)
}

// ComputeBoardLethal calculates total attackable face-up ATK on the local player's field
// compared against the opponent's remaining LP.
func ComputeBoardLethal(st *DuelState) BoardLethalSummary {
	var out BoardLethalSummary
	if st == nil {
		return out
	}
	out.OppLP = st.LP[1]
	for _, fc := range st.MZone[0] {
		if fc == nil || !fc.IsFaceUp() || fc.IsDefense() {
			continue
		}
		atk := int(fc.ATK)
		if atk < 0 {
			atk = 0
		}
		out.TotalATK += atk
		out.AttackerCount++
	}
	for _, fc := range st.MZone[1] {
		if fc != nil {
			out.OppMonsters++
		}
	}
	out.HasRawLethal = out.OppLP > 0 && out.TotalATK >= out.OppLP
	out.HasOpenLethal = out.HasRawLethal && out.OppMonsters == 0
	if out.OppLP > out.TotalATK {
		out.DamageShortage = out.OppLP - out.TotalATK
	}
	return out
}

// BattlePreview describes the estimated outcome of attacking a specific monster or directly.
type BattlePreview struct {
	OppDamage       int
	SelfDamage      int
	DestroyDefender bool
	DestroyAttacker bool
	Direct          bool
}

// PreviewBattleDamage estimates battle damage and monster destruction for attacker vs defender.
// Passing nil defender computes a direct attack.
func PreviewBattleDamage(attacker, defender *FieldCard) BattlePreview {
	var pv BattlePreview
	if attacker == nil {
		return pv
	}
	atk := int(attacker.ATK)
	if atk < 0 {
		atk = 0
	}
	if defender == nil {
		pv.Direct = true
		pv.OppDamage = atk
		return pv
	}
	if defender.IsDefense() {
		if !defender.IsFaceUp() {
			return pv
		}
		def := int(defender.DEF)
		if def < 0 {
			def = 0
		}
		if atk > def {
			pv.DestroyDefender = true
		} else if def > atk {
			pv.SelfDamage = def - atk
		}
		return pv
	}
	// Attack vs Attack
	dAtk := int(defender.ATK)
	if dAtk < 0 {
		dAtk = 0
	}
	switch {
	case atk > dAtk:
		pv.OppDamage = atk - dAtk
		pv.DestroyDefender = true
	case atk < dAtk:
		pv.SelfDamage = dAtk - atk
		pv.DestroyAttacker = true
	default:
		pv.DestroyAttacker = true
		pv.DestroyDefender = true
	}
	return pv
}

// ShouldAutoPassMutedCard reports whether a cancelable prompt can be auto-declined because
// the player muted every activatable card option for the rest of this turn.
func ShouldAutoPassMutedCard(st *DuelState, mutedCodes map[uint32]bool) bool {
	if st == nil || len(mutedCodes) == 0 {
		return false
	}
	if st.ActivePrompt.Kind != PromptSelectChain || !st.ActivePrompt.Cancelable || st.ActivePrompt.Forced {
		return false
	}
	if len(st.ActivePrompt.Cards) == 0 {
		return false
	}
	for _, ch := range st.ActivePrompt.Cards {
		if ch.Code == 0 || !mutedCodes[ch.Code] {
			return false
		}
	}
	return true
}
