package views

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type solverPanel struct {
	open, deep, sample, busy *ui.Signal[bool]
	goal, trap, target       *ui.Signal[string]
	goals, traps, deck       []string
	goalByLabel              map[string]duel.ComboGoal
	codes                    map[string]uint32
	targets                  *ui.Signal[[]uint32]
	result                   *ui.Signal[*duel.ComboResult]
	selected                 *ui.Signal[int]
	cancel                   context.CancelFunc
	db                       *data.CardDB
}

func (p *solverPanel) names(codes []uint32) string {
	names := make([]string, len(codes))
	for i, code := range codes {
		names[i] = fmt.Sprintf("#%d", code)
		if p.db != nil {
			if c := p.db.Cards[code]; c != nil && c.Name != "" {
				names[i] = c.Name
			}
		}
	}
	return strings.Join(names, " · ")
}

func newSolverPanel(a *App, sess *duel.Session, cfg DuelLaunchConfig) *solverPanel {
	p := &solverPanel{open: ui.NewSignal(cfg.OpenComboSolver), deep: ui.NewSignal(false), sample: ui.NewSignal(false), busy: ui.NewSignal(false),
		result: ui.NewSignal[*duel.ComboResult](nil), selected: ui.NewSignal(0), targets: newSliceSignal([]uint32{}),
		goalByLabel: map[string]duel.ComboGoal{}, codes: map[string]uint32{}, db: sess.State.DB}
	for _, goal := range []duel.ComboGoal{duel.ComboBoard, duel.ComboInteractions, duel.ComboResources, duel.ComboShortest, duel.ComboWin} {
		label := a.T("solver." + string(goal))
		p.goals = append(p.goals, label)
		p.goalByLabel[label] = goal
	}
	p.goal = ui.NewSignal(p.goals[0])
	label := func(code uint32) string {
		name := fmt.Sprintf("%s · %d", p.names([]uint32{code}), code)
		p.codes[name] = code
		return name
	}
	p.traps = []string{a.T("solver.pass")}
	for _, code := range []uint32{duel.CardAshBlossom, duel.CardEffectVeiler, duel.CardImpermanence, duel.CardNibiru, duel.CardDrollLockBird, duel.CardGhostOgre, duel.CardMaxxC} {
		p.traps = append(p.traps, label(code))
	}
	for _, code := range cfg.OpponentStartingHand {
		if code != 0 && !slices.Contains(p.traps, label(code)) {
			p.traps = append(p.traps, label(code))
		}
	}
	p.trap = ui.NewSignal(p.traps[0])
	if len(cfg.OpponentStartingHand) > 0 && cfg.OpponentStartingHand[0] != 0 {
		p.trap.Set(label(cfg.OpponentStartingHand[0]))
	}
	if d := sess.ActiveDeck; d != nil {
		for _, code := range slices.Concat(d.Main, d.Extra) {
			p.deck = append(p.deck, label(code))
		}
	}
	slices.Sort(p.deck)
	p.deck = slices.Compact(p.deck)
	p.deck = append([]string{a.T("solver.target")}, p.deck...)
	p.target = ui.NewSignal(p.deck[0])
	return p
}

func (dc *DuelController) resetSolver() {
	if p := dc.solver; p != nil && p.cancel != nil {
		p.cancel()
	}
	dc.solver = nil
}

func (dc *DuelController) runSolver(p *solverPanel) {
	sess, dispatch := dc.Session, dc.App.Dispatch
	if p.busy.Get() || sess == nil || dc.solver != p || dispatch == nil {
		return
	}
	opts := duel.ComboOptions{Goal: p.goalByLabel[p.goal.Get()], HandTrap: p.codes[p.trap.Get()], Targets: slices.Clone(p.targets.Get()), Deep: p.deep.Get(), Sample: p.sample.Get()}
	if code := p.codes[p.target.Get()]; code != 0 {
		opts.Targets = append(opts.Targets, code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.busy.Set(true)
	p.result.Set(nil)
	p.selected.Set(0)
	go func() {
		r, err := sess.SolveCombos(ctx, opts)
		dispatch(func() {
			defer cancel()
			if dc.Session != sess || dc.solver != p {
				return
			}
			p.cancel = nil
			p.busy.Set(false)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				dc.App.ShowToast(err.Error())
				return
			}
			p.result.Set(r)
		})
	}()
}

func (dc *DuelController) renderSolver() {
	p, a := dc.solver, dc.App
	ui.Dialog(p.open, func(panel ui.Element) {
		styleDuelDialog(panel, 780)
		panel.Style(s.Height(min32(660, ui.Current().Size().Get().Height-24)))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("solver.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			ui.Button(a.T("common.close")).OnClick(func() { p.open.Set(false) })
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Text(a.T("solver.hint")).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Select(p.goal, p.goals).Style(s.Width(200))
					ui.Select(p.trap, p.traps).Style(s.Grow(1), s.MinWidth(180))
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					ui.Select(p.target, p.deck).Style(s.Grow(1), s.MinWidth(180))
					ui.Button(a.T("solver.add")).OnClick(func() {
						if code := p.codes[p.target.Get()]; code != 0 && len(p.targets.Get()) < 14 {
							p.targets.Set(append(slices.Clone(p.targets.Get()), code))
							p.target.Set(p.deck[0])
						}
					})
				})
				ui.Dynamic(func() {
					if codes := p.targets.Get(); len(codes) > 0 {
						ui.Row().Style(s.Wrap(true), s.Width(s.Fill), s.Gap(5)).Children(func() {
							for i, code := range codes {
								ui.Button(p.names([]uint32{code}) + " ×").OnClick(func() { p.targets.Set(slices.Delete(slices.Clone(codes), i, i+1)) })
							}
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Switch(p.deep, a.T("solver.deep"))
					ui.Switch(p.sample, a.T("solver.sample"))
					ui.Dynamic(func() {
						if p.busy.Get() {
							ui.Button(a.T("solver.cancel")).OnClick(func() {
								if p.cancel != nil {
									p.cancel()
								}
							})
							return
						}
						ui.PrimaryButton(a.T("solver.run")).OnClick(func() { dc.runSolver(p) })
					})
				})
				ui.Dynamic(func() {
					if r := p.result.Get(); r != nil {
						dc.renderSolverResults(p, r)
					}
				})
			})
		})
	})
}

func (dc *DuelController) renderSolverResults(p *solverPanel, r *duel.ComboResult) {
	a := dc.App
	note := func(text string) {
		ui.Text(text).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
	}
	stats := a.Tf("solver.stats", r.Runs, r.Merged, r.Rejected, r.Elapsed.Seconds())
	if r.Limited {
		stats += " · " + a.T("solver.limited")
	}
	note(stats)
	if len(r.Targets) > 0 {
		note(a.T("solver."+string(r.Goal)) + " · " + p.names(r.Targets))
	}
	note(a.Tf("solver.opening", p.names(r.Opening)))
	if r.Trap != 0 {
		base := "—"
		if r.Baseline != nil {
			base = fmt.Sprint(r.Baseline.Score)
		}
		note(a.Tf("solver.compare", p.names([]uint32{r.Trap}), base))
	}
	if r.Samples > 0 {
		note(a.Tf("solver.hits", r.Hits, r.Samples, float64(r.TotalScore)/float64(max(1, r.Hits))))
		note(a.Tf("solver.roles", r.WithStarter.Hits, r.WithStarter.Hands, r.WithExtender.Hits, r.WithExtender.Hands, r.Samples-r.Hits))
		if r.Trap != 0 {
			note(a.Tf("solver.retained", r.Retained.Hits, r.Retained.Hands))
		}
	}
	if len(r.Lines) == 0 {
		note(a.T("solver.empty"))
		return
	}
	idx := p.selected.Get()
	line := r.Lines[idx]
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
		for i, l := range r.Lines {
			title := fmt.Sprintf("#%d · %d", i+1, l.Score)
			if i == idx {
				ui.PrimaryButton(title)
			} else {
				ui.Button(title).OnClick(func() { p.selected.Set(i) })
			}
		}
		ui.Button(a.T("duel.save_combo")).OnClick(func() {
			store := data.LoadComboGuides(a.Root)
			store.AddGuide(line.Guide)
			if err := data.SaveComboGuides(a.Root, store); err != nil {
				a.ShowToast(a.Tf("common.save_failed", err.Error()))
				return
			}
			a.ComboGuidesRev.Set(a.ComboGuidesRev.Get() + 1)
			a.ShowToast(a.Tf("common.saved_fmt", line.Guide.DeckName))
		})
	})
	info := a.Tf("solver.line", len(line.Guide.Steps), line.Hand, line.Interactions)
	if line.Won {
		info += " · " + a.T("solver.win")
	}
	if r.Trap != 0 && !line.Interrupted {
		info += " · " + a.T("solver.unused")
	}
	ui.Text(info).Style(s.Width(s.Fill), s.FontWeight(s.Bold), s.TextColor(theme.StatusEmerald))
	note(a.Tf("solver.boardnames", p.names(line.Guide.Endboard)))
	note(a.T("solver.practice"))
	// Show each alternate at the first differing decision. Selecting a branch
	// updates the whole path and its practice buttons, including shared prefixes.
	for i := 0; i <= len(line.Guide.Steps); i++ {
		if i < len(line.Guide.Steps) {
			step := line.Guide.Steps[i]
			actor := ""
			if step.Player == 1 {
				actor = a.T("solver.opp") + " · "
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button(fmt.Sprintf("▶ %02d", i+1)).OnClick(func() {
					if dc.solver != p || dc.Session == nil {
						return
					}
					if err := dc.Session.PracticeCombo(r, idx, i); err != nil {
						a.ShowToast(err.Error())
						return
					}
					dc.TakeOverOpp.Set(dc.Session.TakeOverOpponent())
					dc.PeekOppHand.Set(dc.Session.PeekOpponentHand())
					dc.SelectedCard.Set(nil)
					dc.SelectedPlaces = nil
					dc.MenuCardKey.Set("")
					dc.PromptPeekBoard.Set(false)
					p.open.Set(false)
					dc.bump()
				})
				ui.Text(actor+a.T("solver.step."+step.Kind)+"  "+step.CardName).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk))
			})
		}
		for j, alt := range r.Lines {
			if j == idx || line.Fork(alt) != i {
				continue
			}
			label := a.T("solver.stop")
			if i < len(alt.Guide.Steps) {
				next := alt.Guide.Steps[i]
				label = a.T("solver.step."+next.Kind) + " " + next.CardName
			}
			ui.Button(fmt.Sprintf("↳ #%d   %s", j+1, label)).Style(s.FontSize(theme.TypeXS)).OnClick(func() { p.selected.Set(j) })
		}
	}
}
