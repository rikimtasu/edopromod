package views

import (
	"context"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
)

type deckCheckState struct {
	available bool
	progress  string
	preview   string
	validated string
	banlist   *data.Banlist
	db        *data.CardDB
	policy    data.BuildPolicy
}

// Keep the candidate and its original constraints available for another run.
// The worker clears DeckAIRunning only after the core and bots have stopped.
func (a *App) cancelPendingValidation() {
	if a.cancelDeckCheck == nil {
		return
	}
	a.cancelDeckCheck()
	check := a.deckCheck.Get()
	check.progress = "Stopping validation…"
	a.deckCheck.Set(check)
}

func (a *App) resetDeckCheck() {
	if a.cancelDeckCheck != nil {
		a.cancelDeckCheck()
	}
	a.deckCheck.Set(deckCheckState{})
}

// Generated decks are ready to apply immediately after sorting, trimming and
// Extra Deck backfill; live 8-duel validation stays available on demand.
func (a *App) stageGeneratedDeck(out *data.Deck, name, report string, pure bool) {
	a.stageDeckAIResult(out, name, report)
	d := a.DeckAIPending.Get()
	if d == nil {
		return
	}
	policy := data.BuildPolicy{Pure: pure, Mode: a.activeConstraintMode(), Keep: a.CurrentDeck.Get().Clone()}
	preview := data.BuildReadiness(d, a.GetDB()) + "\n" + a.DeckAIReport.Get()
	a.deckCheck.Set(deckCheckState{available: true, policy: policy, preview: preview})
	a.DeckAIReport.Set(preview)
}

func (a *App) isDeckValidated(d *data.Deck) bool {
	if d == nil {
		return false
	}
	c := a.deckCheck.Get()
	return c.validated != "" && c.db == a.GetDB() && c.banlist == a.activeDeckBanlist() && c.validated == d.Fingerprint()
}

func (a *App) canAcceptDeck(d *data.Deck) bool {
	if d == nil {
		return false
	}
	return a.deckCheck.Get().progress == "" && !a.DeckAIRunning.Get()
}

func (a *App) validatePendingDeck() {
	d := a.DeckAIPending.Get()
	if d == nil || a.DeckAIRunning.Get() || !a.deckCheck.Get().available {
		return
	}
	if a.DuelActive.Get() {
		a.ShowToast("Finish the current duel before validating a build.")
		return
	}
	db, bl := a.GetDB(), a.activeDeckBanlist()
	candidate := d.Clone()
	previous := a.deckCheck.Get()
	check := deckCheckState{available: true, policy: previous.policy, preview: previous.preview}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelDeckCheck = cancel
	a.DeckAIRunning.Set(true)
	showProgress := func(msg string) {
		state := check
		state.progress = msg
		a.deckCheck.Set(state)
	}
	showProgress("Starting live validation…")
	go func() {
		approved, result, err := duel.ValidateAndRepair(ctx, a.Root, db, bl, candidate, check.policy, func(progress string) {
			a.uiDo(func() {
				if a.DeckAIPending.Get() == d && ctx.Err() == nil {
					showProgress(progress)
				}
			})
		})
		a.uiDo(func() {
			defer cancel()
			a.cancelDeckCheck = nil
			a.DeckAIRunning.Set(false)
			if a.DeckAIPending.Get() != d || !a.deckCheck.Get().available {
				return
			}
			if ctx.Err() != nil {
				a.deckCheck.Set(check)
				a.DeckAIReport.Set(check.preview)
				a.ShowToast("Validation cancelled. Your preview is ready to retry.")
				return
			}
			if err != nil {
				result = "Validation failed: " + err.Error() + "\n" + result
			} else {
				check.db, check.banlist, check.validated = db, bl, approved.Fingerprint()
				if approved != candidate {
					before := a.CurrentDeck.Get()
					diff := data.CompareDeckBuilds(before, approved, db, nil)
					a.DeckAIDiff.Set(&diff)
					a.DeckAIPending.Set(approved)
					check.preview = data.BuildReadiness(approved, db)
				}
			}
			a.deckCheck.Set(check)
			a.DeckAIReport.Set(result + "\n" + check.preview)
		})
	}()
}
