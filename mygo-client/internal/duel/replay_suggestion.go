package duel

import "edopromod/mygo-client/internal/data"

// ReplaySuggestion is a deliberately heuristic coaching hint for replay mode.
// It is never used to send a duel response or to claim that a move is legal.
type ReplaySuggestion struct {
	Title string
}

// SuggestReplayMove proposes a simple, visible line from the current replay
// position. Replay streams omit interactive prompt packets, so this must stay
// conservative and explicitly non-authoritative.
func SuggestReplayMove(st *DuelState) ReplaySuggestion {
	if st == nil || st.Winner >= 0 || st.Turn <= 0 || st.TurnPlayer < 0 || st.TurnPlayer > 1 {
		return ReplaySuggestion{}
	}
	player, opponent := st.TurnPlayer, 1-st.TurnPlayer

	if st.Phase == PhaseBattleSt || st.Phase == PhaseBattle {
		var strongest *FieldCard
		for _, card := range st.MZone[player] {
			if card == nil || !card.IsFaceUp() || card.IsDefense() {
				continue
			}
			if strongest == nil || card.ATK > strongest.ATK {
				strongest = card
			}
		}
		if strongest != nil {
			var target *FieldCard
			var hasAnyDefender bool
			for _, card := range st.MZone[opponent] {
				if card == nil {
					continue
				}
				hasAnyDefender = true
				if !card.IsFaceUp() {
					continue
				}
				preview := PreviewBattleDamage(strongest, card)
				if preview.DestroyDefender || preview.OppDamage > 0 {
					if target == nil || preview.OppDamage > PreviewBattleDamage(strongest, target).OppDamage {
						target = card
					}
				}
			}
			if target == nil && !hasAnyDefender {
				return ReplaySuggestion{Title: "Consider attacking directly with " + st.cardName(strongest.Code) + "."}
			}
			if target != nil {
				return ReplaySuggestion{Title: "Consider attacking " + st.cardName(target.Code) + " with " + st.cardName(strongest.Code) + "."}
			}
		}
	}

	if st.Phase == PhaseMain1 || st.Phase == PhaseMain2 {
		// Replay state retains both hands (RevealAll), but the replay board renders
		// the opponent hand as card backs. Never name cards from that hidden strip.
		if player != 0 {
			return ReplaySuggestion{}
		}
		openMonster := false
		for _, card := range st.MZone[player][:5] {
			if card == nil {
				openMonster = true
				break
			}
		}
		if openMonster {
			for _, card := range st.Hand[player] {
				if card == nil || card.Code == 0 || st.DB == nil || !st.IsCardVisibleToLocal(player, LocHand, card.Seq, card.Pos) {
					continue
				}
				if dbCard := st.DB.Cards[card.Code]; dbCard != nil && dbCard.IsMonster() &&
					dbCard.Type&(data.TypeRitual|data.TypeFusion|data.TypeSynchro|data.TypeXyz|data.TypeLink|data.TypeSpecialSum) == 0 {
					return ReplaySuggestion{Title: "Consider summoning " + st.cardName(card.Code) + " to an open Monster Zone."}
				}
			}
		}

		openBackrow := false
		for _, card := range st.SZone[player][:5] {
			if card == nil {
				openBackrow = true
				break
			}
		}
		if openBackrow && st.DB != nil {
			for _, card := range st.Hand[player] {
				if card == nil || card.Code == 0 || !st.IsCardVisibleToLocal(player, LocHand, card.Seq, card.Pos) {
					continue
				}
				dbCard := st.DB.Cards[card.Code]
				if dbCard != nil && (dbCard.IsSpell() || dbCard.IsTrap()) {
					return ReplaySuggestion{Title: "Consider setting or activating " + st.cardName(card.Code) + "."}
				}
			}
		}
	}

	return ReplaySuggestion{}
}
