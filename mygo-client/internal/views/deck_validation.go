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
}

func (a *App) resetDeckCheck() {
	if a.cancelDeckCheck != nil {
		a.cancelDeckCheck()
	}
	a.deckCheck.Set(deckCheckState{})
}

// Package edits and individual card tools remain manual. Generated decks must
// pass validation after sorting, trimming and any Extra Deck backfill.
func (a *App) stageGeneratedDeck(out *data.Deck, name, report string) {
	a.stageDeckAIResult(out, name, report)
	d := a.DeckAIPending.Get()
	if d == nil {
		return
	}
	a.deckCheck.Set(deckCheckState{required: true})
	a.DeckAIReport.Set("Live validation requires 8 completed duels and at least 1 win.\n" + data.BuildReadiness(d, a.GetDB()) + "\n" + a.DeckAIReport.Get())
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
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelDeckCheck = cancel
	a.DeckAIRunning.Set(true)
	a.deckCheck.Set(deckCheckState{required: true, progress: "Starting live validation…"})
	report := a.DeckAIReport.Get()
	go func() {
		result, err := duel.ValidateAutoBuild(ctx, a.Root, db, bl, candidate, func(progress string) {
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
			check := deckCheckState{required: true}
			if err != nil {
				result = "Validation failed: " + err.Error() + "\n" + result
			} else {
				check.db, check.banlist, check.validated = db, bl, candidate.Fingerprint()
			}
			a.deckCheck.Set(check)
			a.DeckAIReport.Set(result + "\n" + report)
		})
	}()
}
