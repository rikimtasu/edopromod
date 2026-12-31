package views

import (
	"context"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
)

type deckCheckState struct {
	required  bool
	progress  string
	validated string
	banlist   *data.Banlist
	db        *data.CardDB
	policy    data.BuildPolicy
}

func (a *App) resetDeckCheck() {
	if a.cancelDeckCheck != nil {
		a.cancelDeckCheck()
	}
	a.deckCheck.Set(deckCheckState{})
}

// Package edits and individual card tools remain manual. Generated decks must
// pass validation after sorting, trimming and any Extra Deck backfill.
func (a *App) stageGeneratedDeck(out *data.Deck, name, report string, pure bool) {
	a.stageDeckAIResult(out, name, report)
	d := a.DeckAIPending.Get()
	if d == nil {
		return
	}
	policy := data.BuildPolicy{Pure: pure, Mode: a.activeConstraintMode(), Keep: a.CurrentDeck.Get().Clone()}
	a.deckCheck.Set(deckCheckState{required: true, policy: policy})
	a.DeckAIReport.Set("Requires 8 completed duels and 1 win. A winless build may be revised and tested once more.\n" + data.BuildReadiness(d, a.GetDB()) + "\n" + a.DeckAIReport.Get())
}

func (a *App) canAcceptDeck(d *data.Deck) bool {
	c := a.deckCheck.Get()
	return !c.required || c.validated != "" && c.db == a.GetDB() && c.banlist == a.activeDeckBanlist() && c.validated == d.Fingerprint()
}

func (a *App) validatePendingDeck() {
	d := a.DeckAIPending.Get()
	if d == nil || a.DeckAIRunning.Get() || !a.deckCheck.Get().required {
		return
	}
	if a.DuelActive.Get() {
		a.ShowToast("Finish the current duel before validating a build.")
		return
	}
	db, bl := a.GetDB(), a.activeDeckBanlist()
	candidate := d.Clone()
	policy := a.deckCheck.Get().policy
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelDeckCheck = cancel
	a.DeckAIRunning.Set(true)
	a.deckCheck.Set(deckCheckState{required: true, progress: "Starting live validation…"})
	report := a.DeckAIReport.Get()
	go func() {
		approved, result, err := duel.ValidateAndRepair(ctx, a.Root, db, bl, candidate, policy, func(progress string) {
			a.uiDo(func() {
				if a.DeckAIPending.Get() == d && ctx.Err() == nil {
					a.deckCheck.Set(deckCheckState{required: true, progress: progress})
				}
			})
		})
		a.uiDo(func() {
			defer cancel()
			a.cancelDeckCheck = nil
			a.DeckAIRunning.Set(false)
			if ctx.Err() != nil || a.DeckAIPending.Get() != d {
				return
			}
			check := deckCheckState{required: true, policy: policy}
			if err != nil {
				result = "Validation failed: " + err.Error() + "\n" + result
			} else {
				check.db, check.banlist, check.validated = db, bl, approved.Fingerprint()
				if approved != candidate {
					before := a.CurrentDeck.Get()
					diff := data.CompareDeckBuilds(before, approved, db, nil)
					a.DeckAIDiff.Set(&diff)
					a.DeckAIPending.Set(approved)
					report = data.BuildReadiness(approved, db)
				}
			}
			a.deckCheck.Set(check)
			a.DeckAIReport.Set(result + "\n" + report)
		})
	}()
}
