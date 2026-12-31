package views

import (
	"context"
	"fmt"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/duel"
)

type soloBuildKey struct {
	db                *data.CardDB
	bl                *data.Banlist
	archetype, format string
	casual            bool
}

type soloApprovedDeck struct {
	key  soloBuildKey
	deck *data.Deck
}

type soloBuildJob struct{ cancel context.CancelFunc }

func (key soloBuildKey) candidate(ctx context.Context, runner *deckopt.Runner) (*data.Deck, error) {
	build := data.AutoBuildArchetypeNative
	switch key.format {
	case "ocg":
		build = data.AutoBuildArchetypeNativeWithOCGMeta
	case "tcg":
		build = data.AutoBuildArchetypeNativeWithTCGMeta
	case "md":
		build = data.AutoBuildArchetypeNativeWithMDMeta
	}
	d, _ := build(key.archetype, key.db, key.bl, 40, 15, false)
	// Catalog aliases and small engines may only have a complete deckopt list.
	if !data.ValidateDeck(d, key.db, key.bl).Legal && runner != nil && runner.Available() {
		r := runner.Run(ctx, deckopt.Request{Action: deckopt.ActionAutoBuild, Query: key.archetype, Format: key.format, MainSize: 40, SideSize: 15, SimHands: 32})
		if r.Success && r.OutputDeck != nil {
			d = r.OutputDeck
			data.FillExtraDeck(d, key.db, key.bl, data.ConstraintNone)
		}
	}
	if key.casual && d != nil {
		d, _ = duel.TrimCompetitiveStaplesWithBanlist(d, key.db, key.bl)
	}
	if !data.ValidateDeck(d, key.db, key.bl).Legal {
		return nil, fmt.Errorf("could not build a legal %s list under this banlist", key.archetype)
	}
	d.SortDeck(key.db)
	return d, nil
}

// Start only with the exact approved list. Re-read the launch settings on the
// UI thread after validation, so leaving Solo cannot launch a stale match.
func (a *App) prepareSoloBuild(key soloBuildKey) {
	if a.DeckAIRunning.Get() || a.DuelActive.Get() {
		a.SoloStatus.Set("Finish the current duel or deck check first.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &soloBuildJob{cancel: cancel}
	a.soloBuild.Set(job)
	a.DeckAIRunning.Set(true)
	a.SoloStatus.Set("Building " + key.archetype + " for eight live duels…")
	root, runner := a.Root, a.DeckOpt
	progress := func(msg string) {
		a.uiDo(func() {
			if a.soloBuild.Get() == job && ctx.Err() == nil {
				a.SoloStatus.Set(msg)
			}
		})
	}
	go func() {
		d, err := key.candidate(ctx, runner)
		if err == nil && ctx.Err() == nil {
			d, _, err = duel.ValidateAndRepair(ctx, root, key.db, key.bl, d, data.BuildPolicy{Pure: key.casual}, progress)
		}
		a.uiDo(func() {
			defer cancel()
			a.soloBuild.Set(nil)
			a.DeckAIRunning.Set(false)
			if ctx.Err() != nil {
				a.SoloStatus.Set("Validation cancelled.")
				return
			}
			if err != nil {
				a.SoloStatus.Set("Opponent rejected: " + err.Error())
				return
			}
			a.soloApproved = &soloApprovedDeck{key: key, deck: d}
			a.SoloStatus.Set("Validated " + key.archetype + ". Ready to play.")
			_, arch := a.soloOpponent()
			_, bl := a.soloBanlists()
			if a.ActiveTab.Get() == TabSolo && !a.DuelActive.Get() && a.SoloBotMode.Get() == "AI Auto-Build" && arch == key.archetype && a.SoloFormat.Get() == key.format && key.bl == bl && a.SoloCasualAI.Get() == key.casual && key.db == a.GetDBForProfile(a.soloCoreKind().DBProfile()) {
				a.startSoloDuel()
			}
		})
	}()
}
