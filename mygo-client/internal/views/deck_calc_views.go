package views

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"
)

func defaultOppHTCountMap() map[string]int {
	out := make(map[string]int)
	for _, ht := range data.DefaultOpponentHandtraps() {
		out[ht.ID] = ht.Count
	}
	return out
}

func defaultOppHTChokeMap() map[string]bool {
	return map[string]bool{
		"search":    true,
		"monster":   true,
		"summon":    true,
		"summon5":   true,
		"multi_add": true,
	}
}

// renderComboExprAndOptimizerTab renders the card-level boolean/arithmetic combo odds evaluator
// and the 3-strategy target-consistency ratio optimizer (Keep / Expand / Trim).
func (a *App) renderComboExprAndOptimizerTab(d *data.Deck, db *data.CardDB, roleOverrides map[uint32]data.CardRole) {
	if d == nil || len(d.Main) == 0 {
		return
	}
	slots := data.ListDeckCardSlots(d, db, roleOverrides)

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		// 1. Boolean / Multi-Route Expression Card
		ui.Column().Style(
			s.Width(s.Fill), s.Background(theme.ColorCanvas),
			s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(6), s.Padding(10), s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(6)).Children(func() {
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Card-Level Multi-Route Combo Odds").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Text("Supports &&, ||, !, +, -, >=, <=, == with roles (Starter, Extender, Handtrap, Garnet), c1..cN, or card names").Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
				})
			})

			// Expression input
			if a.ComboExprInput != nil {
				ui.TextInput(a.ComboExprInput).Placeholder("e.g. (c1 + c2 >= 1) || (Starter >= 1 && Garnet == 0)").Style(s.Width(s.Fill))
			}

			// Preset expression templates
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
				presets := []struct{ lbl, expr string }{
					{"Clean Starter", "Starter >= 1 && Garnet == 0"},
					{"Starter + Extender", "Starter >= 1 && Extender >= 1"},
					{"Starter + HT", "Starter >= 1 && Handtrap >= 1"},
					{"2+ Engine", "Starter + Extender >= 2"},
				}
				if len(slots) >= 2 {
					presets = append(presets, struct{ lbl, expr string }{
						lbl:  fmt.Sprintf("%s || %s", slots[0].Alias, slots[1].Alias),
						expr: fmt.Sprintf("%s >= 1 || %s >= 1", slots[0].Alias, slots[1].Alias),
					})
				}
				for _, p := range presets {
					pr := p
					ui.Box().Style(
						s.Padding(2, 7), s.Radius(4), s.Background(theme.ColorSurface),
						s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(theme.ColorAccent)),
					).OnClick(func() {
						if a.ComboExprInput != nil {
							a.ComboExprInput.Set(pr.expr)
						}
						if a.ComboOptResult != nil {
							a.ComboOptResult.Set(nil)
						}
					}).Children(func() {
						ui.Text(pr.lbl).Style(s.FontSize(10), s.TextColor(theme.InkSecondary))
					})
				}
			})

			// Clickable card alias chips (c1..cN) for quick route building
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
				limit := len(slots)
				if limit > 16 {
					limit = 16
				}
				for _, sl := range slots[:limit] {
					item := sl
					short := item.Name
					if len(short) > 18 {
						short = short[:17] + "…"
					}
					ui.Box().Style(
						s.Padding(2, 6), s.Radius(4), s.Background(theme.ColorSurface),
						s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(theme.ColorAccent)),
					).OnClick(func() {
						if a.ComboExprInput == nil {
							return
						}
						cur := strings.TrimSpace(a.ComboExprInput.Get())
						tok := item.Alias + " >= 1"
						if cur == "" {
							a.ComboExprInput.Set(tok)
						} else {
							a.ComboExprInput.Set(cur + " || " + tok)
						}
					}).Children(func() {
						ui.Text(fmt.Sprintf("%s: %s (×%d)", item.Alias, short, item.Copies)).Style(s.FontSize(9.5), s.TextColor(theme.InkSecondary))
					})
				}
			})

			// Live evaluation output
			ui.Dynamic(func() {
				expr := ""
				if a.ComboExprInput != nil {
					expr = a.ComboExprInput.Get()
				}
				res, err := data.EvalComboExpr(d, db, roleOverrides, expr)
				if err != nil {
					ui.Text("Error: "+err.Error()).Style(s.FontSize(10.5), s.TextColor(theme.DuelCrimson))
					return
				}
				modeLbl := "Exact Hypergeometric"
				if !res.Exact {
					modeLbl = fmt.Sprintf("Monte Carlo (%dk trials)", res.Trials/1000)
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
					renderStatKPI("Going 1st (5 cards)", fmt.Sprintf("%.2f%%", res.FirstProb*100), theme.ColorAccent)
					renderStatKPI("Going 2nd (6 cards)", fmt.Sprintf("%.2f%%", res.SecondProb*100), psctEffColor)
					renderStatKPI("Method", modeLbl, theme.InkSecondary)
				})
				if len(res.Variables) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
						for _, v := range res.Variables {
							renderSmallPill(fmt.Sprintf("%s → %s (%d)", v.Token, v.Label, v.Copies), theme.InkSecondary, theme.ColorSurface, theme.ColorBorder)
						}
					})
				}
			})
		})

		// 2. Target-Consistency Ratio Optimizer (Keep / Expand / Trim)
		ui.Column().Style(
			s.Width(s.Fill), s.Background(theme.ColorCanvas),
			s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(6), s.Padding(10), s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Target-Consistency Ratio Optimizer").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(psctEffColor))
					ui.Text("Finds Keep-Size, Expand, and Trim copy adjustments to hit your target opening rate").Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
					target := 85
					if a.ComboOptTarget != nil {
						target = a.ComboOptTarget.Get()
					}
					drawCnt := 5
					if a.ComboOptDraw != nil {
						drawCnt = a.ComboOptDraw.Get()
					}
					ui.Text("Target:").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					ui.Button("-").Style(s.Padding(2, 6), s.FontSize(10)).OnClick(func() {
						if a.ComboOptTarget != nil && target > 50 {
							a.ComboOptTarget.Set(target - 5)
						}
					})
					ui.Text(fmt.Sprintf("%d%%", target)).Style(s.MinWidth(32), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Button("+").Style(s.Padding(2, 6), s.FontSize(10)).OnClick(func() {
						if a.ComboOptTarget != nil && target < 99 {
							a.ComboOptTarget.Set(target + 5)
						}
					})
					drawLbl := "5 (1st)"
					if drawCnt == 6 {
						drawLbl = "6 (2nd)"
					}
					ui.Button(drawLbl).Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if a.ComboOptDraw != nil {
							if drawCnt == 5 {
								a.ComboOptDraw.Set(6)
							} else {
								a.ComboOptDraw.Set(5)
							}
						}
					})
					ui.PrimaryButton("Optimize Ratios").Style(s.Padding(4, 10), s.FontSize(10.5)).OnClick(func() {
						expr := ""
						if a.ComboExprInput != nil {
							expr = a.ComboExprInput.Get()
						}
						var bl *data.Banlist
						if db != nil {
							bl = db.BanlistByName(a.SelectedBanlist.Get())
						}
						optRep, err := data.OptimizeDeckRatios(d, db, bl, roleOverrides, expr, drawCnt, float64(target)/100.0)
						if err != nil {
							a.ShowToast("Optimize failed: " + err.Error())
							return
						}
						if a.ComboOptResult != nil {
							a.ComboOptResult.Set(optRep)
						}
					})
				})
			})

			ui.Dynamic(func() {
				if a.ComboOptResult == nil {
					return
				}
				opt := a.ComboOptResult.Get()
				if opt == nil {
					ui.Text("Click Optimize Ratios to compute Keep / Expand / Trim copy-count plans for the expression above.").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					return
				}
				status := fmt.Sprintf("Current: %.2f%% → Target: ≥ %.0f%% (Draw %d)", opt.CurrentRate*100, opt.TargetRate*100, opt.DrawCount)
				statusCol := theme.MillenniumGoldBright
				if opt.Reached {
					status += " · Target already reached!"
					statusCol = theme.StatusEmerald
				}
				ui.Text(status).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(statusCol))

				renderBucket := func(title string, plans []data.RatioPlan) {
					if len(plans) == 0 {
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(title).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
						for _, pl := range plans {
							plan := pl
							var parts []string
							for _, ch := range plan.Changes {
								sign := "+"
								if ch.Delta < 0 {
									sign = ""
								}
								parts = append(parts, fmt.Sprintf("%s%d %s (%d→%d)", sign, ch.Delta, ch.Name, ch.From, ch.To))
							}
							summary := strings.Join(parts, " · ")
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true),
								s.Padding(5, 8), s.Radius(5), s.Background(theme.ColorSurface),
								s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Gap(6),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(2)).Children(func() {
									ui.Text(summary).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
									ui.Text(fmt.Sprintf("→ %.2f%% (+%.2f%%) · %d cards", plan.NewProb*100, plan.DeltaProb*100, plan.NewDeckSize)).Style(s.FontSize(9.5), s.TextColor(theme.StatusEmerald))
								})
								ui.Button("Apply").Style(s.Padding(3, 8), s.FontSize(10)).OnClick(func() {
									curDeck := a.CurrentDeck.Get()
									if curDeck == nil {
										return
									}
									a.pushDeckUndo()
									updated := data.ApplyRatioPlan(curDeck, plan)
									a.CurrentDeck.Set(updated)
									a.DeckDirty.Set(true)
									a.DeckVersion.Set(a.DeckVersion.Get() + 1)
									a.ComboOptResult.Set(nil)
									a.ShowToast(fmt.Sprintf("Applied ratio plan (%d Main · %.1f%%)", len(updated.Main), plan.NewProb*100))
								})
							})
						}
					})
				}

				if len(opt.KeepPlans) == 0 && len(opt.ExpandPlans) == 0 && len(opt.TrimPlans) == 0 {
					ui.Text("No copy-count adjustment improves this expression within legal limits (0–3 copies, 40–60 Main Deck).").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					return
				}
				renderBucket("Keep Deck Size (Swap Ratios)", opt.KeepPlans)
				renderBucket("Expand Deck (Add Copies)", opt.ExpandPlans)
				renderBucket("Trim Deck (Cut Non-Key Cards)", opt.TrimPlans)
			})
		})
	})
}

// renderDuplicateBrickTab renders exact per-card and whole-deck HOPT duplicate opening brick rates.
func (a *App) renderDuplicateBrickTab(d *data.Deck, db *data.CardDB) {
	rep := data.ComputeDuplicateBrickReport(d, db)
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			renderStatKPI("Any Duplicate (Going 1st · 5)", fmt.Sprintf("%.2f%%", rep.AnyDupFirst*100), theme.DuelCrimson)
			renderStatKPI("Any Duplicate (Going 2nd · 6)", fmt.Sprintf("%.2f%%", rep.AnyDupSec*100), psctQuickColor)
			renderStatKPI("Multi-Copy Cards", fmt.Sprintf("%d unique", len(rep.Rows)), theme.ColorAccent)
		})

		ui.Column().Style(
			s.Width(s.Fill), s.Background(theme.ColorCanvas),
			s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(6), s.Padding(10), s.Gap(5),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 0, 4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder)).Children(func() {
				ui.Text("Card (2–3 copies)").Style(s.Grow(1), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Text("Qty").Style(s.Width(36), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
				ui.Text("≥2 in 5").Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelCrimson))
				ui.Text("≥2 in 6").Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(psctQuickColor))
			})
			if len(rep.Rows) == 0 {
				ui.Text("No multi-copy cards in Main Deck (0% duplicate brick rate).").Style(s.FontSize(11), s.TextColor(theme.InkMuted))
				return
			}
			for _, row := range rep.Rows {
				r := row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(2, 0)).Children(func() {
					ui.Text(r.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(theme.ColorInk), s.SingleLine(true))
					ui.Text(fmt.Sprintf("×%d", r.Copies)).Style(s.Width(36), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
					renderOddsBarCell(r.DupFirst, theme.DuelCrimson, 120)
					renderOddsBarCell(r.DupSec, psctQuickColor, 120)
				})
			}
		})
	})
}

// renderInterruptionRiskTab renders the configurable Opponent Handtrap Interruption Risk Estimator.
func (a *App) renderInterruptionRiskTab() {
	oppDeck := 40
	if a.OppHTDeckSize != nil {
		oppDeck = a.OppHTDeckSize.Get()
	}
	oppHand := 5
	if a.OppHTHandSize != nil {
		oppHand = a.OppHTHandSize.Get()
	}
	countsMap := defaultOppHTCountMap()
	if a.OppHTCounts != nil && a.OppHTCounts.Get() != nil {
		countsMap = a.OppHTCounts.Get()
	}
	chokesMap := defaultOppHTChokeMap()
	if a.OppHTChokes != nil && a.OppHTChokes.Get() != nil {
		chokesMap = a.OppHTChokes.Get()
	}

	specs := data.DefaultOpponentHandtraps()
	for i := range specs {
		if v, ok := countsMap[specs[i].ID]; ok {
			specs[i].Count = v
		}
	}
	rep := data.ComputeInterruptionRisk(oppDeck, oppHand, specs, chokesMap)

	riskCol := theme.StatusEmerald
	if rep.RiskLevel == "high" {
		riskCol = theme.DuelCrimson
	} else if rep.RiskLevel == "medium" {
		riskCol = theme.MillenniumGoldBright
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		// Summary KPIs
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			renderStatKPI("Interrupted (≥1 HT)", fmt.Sprintf("%.1f%%", rep.InterruptProb*100), riskCol)
			renderStatKPI("Multi-HT (≥2 HT)", fmt.Sprintf("%.1f%%", rep.MultiInterrupt*100), psctQuickColor)
			renderStatKPI("Clean Play-Through", fmt.Sprintf("%.1f%%", rep.CleanPlayProb*100), theme.StatusEmerald)
		})

		// Opponent Deck/Hand & Chokepoint Controls
		ui.Column().Style(
			s.Width(s.Fill), s.Background(theme.ColorCanvas),
			s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(6), s.Padding(10), s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("Opp Deck:").Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
					ui.Button("-").Style(s.Padding(2, 6), s.FontSize(10)).OnClick(func() {
						if a.OppHTDeckSize != nil && oppDeck > 40 {
							a.OppHTDeckSize.Set(oppDeck - 5)
						}
					})
					ui.Text(fmt.Sprintf("%d", oppDeck)).Style(s.MinWidth(24), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Button("+").Style(s.Padding(2, 6), s.FontSize(10)).OnClick(func() {
						if a.OppHTDeckSize != nil && oppDeck < 60 {
							a.OppHTDeckSize.Set(oppDeck + 5)
						}
					})
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("Opp Hand:").Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
					ui.Button("5").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if a.OppHTHandSize != nil {
							a.OppHTHandSize.Set(5)
						}
					})
					ui.Button("6").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if a.OppHTHandSize != nil {
							a.OppHTHandSize.Set(6)
						}
					})
					ui.Text(fmt.Sprintf("(%d active HTs)", rep.ActiveCopies)).Style(s.FontSize(10), s.TextColor(theme.InkSecondary))
				})
			})

			// Chokepoint toggles
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text("Deck Chokepoints:").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
				for _, ck := range []struct{ id, lbl string }{
					{"search", "Search / Deck"},
					{"monster", "Monster Eff"},
					{"summon", "Special Summons"},
					{"summon5", "5+ Summons (Nib)"},
					{"multi_add", "Multi-Add (Droll)"},
				} {
					item := ck
					on := chokesMap[item.id]
					bg, fg, bc := theme.ColorSurface, theme.InkMuted, theme.ColorBorder
					if on {
						bg, fg, bc = theme.AccentSubtle, theme.ColorAccentBright, theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(2, 7), s.Radius(4), s.Background(bg),
						s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if a.OppHTChokes == nil {
							return
						}
						next := make(map[string]bool, len(chokesMap))
						for k, v := range chokesMap {
							next[k] = v
						}
						next[item.id] = !on
						a.OppHTChokes.Set(next)
					}).Children(func() {
						ui.Text(item.lbl).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})

			// Handtrap lineups with live open probability
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, sp := range specs {
					ht := sp
					active := chokesMap[ht.Category]
					prob := data.HypergeomAtLeast(oppDeck, ht.Count, oppHand, 1)
					rowCol := theme.ColorInk
					if !active {
						rowCol = theme.InkMuted
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(2, 0), s.Gap(8)).Children(func() {
						ui.Text(ht.Name).Style(s.Grow(1), s.FontSize(11), s.TextColor(rowCol))
						ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Button("-").Style(s.Padding(1, 6), s.FontSize(10)).OnClick(func() {
								if a.OppHTCounts == nil || ht.Count <= 0 {
									return
								}
								next := make(map[string]int, len(countsMap))
								for k, v := range countsMap {
									next[k] = v
								}
								next[ht.ID] = ht.Count - 1
								a.OppHTCounts.Set(next)
							})
							ui.Text(fmt.Sprintf("×%d", ht.Count)).Style(s.MinWidth(24), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Button("+").Style(s.Padding(1, 6), s.FontSize(10)).OnClick(func() {
								if a.OppHTCounts == nil || ht.Count >= 6 {
									return
								}
								next := make(map[string]int, len(countsMap))
								for k, v := range countsMap {
									next[k] = v
								}
								next[ht.ID] = ht.Count + 1
								a.OppHTCounts.Set(next)
							})
						})
						if active {
							renderOddsBarCell(prob, riskCol, 120)
						} else {
							ui.Text("Inactive").Style(s.Width(120), s.FontSize(10), s.TextColor(theme.InkMuted))
						}
					})
				}
			})
		})
	})
}
