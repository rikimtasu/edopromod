package views

import (
	"fmt"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"
)

const maxDeckUndoHistory = 50

// deckSnapshot stores a deep copy of a deck's Main/Extra/Side card lists for Undo/Redo.
type deckSnapshot struct {
	Main  []uint32
	Extra []uint32
	Side  []uint32
}

func snapshotDeck(d *data.Deck) deckSnapshot {
	if d == nil {
		return deckSnapshot{}
	}
	return deckSnapshot{
		Main:  append([]uint32(nil), d.Main...),
		Extra: append([]uint32(nil), d.Extra...),
		Side:  append([]uint32(nil), d.Side...),
	}
}

func applyDeckSnapshot(d *data.Deck, snap deckSnapshot) {
	if d == nil {
		return
	}
	d.Main = append([]uint32(nil), snap.Main...)
	d.Extra = append([]uint32(nil), snap.Extra...)
	d.Side = append([]uint32(nil), snap.Side...)
}

func (a *App) syncDeckHistorySignals() {
	a.DeckCanUndo.Set(len(a.deckUndoStack) > 0)
	a.DeckCanRedo.Set(len(a.deckRedoStack) > 0)
}

// pushDeckUndo captures the current deck state before a mutation.
func (a *App) pushDeckUndo() {
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	a.recordDeckUndo(snapshotDeck(d))
}

func (a *App) recordDeckUndo(before deckSnapshot) {
	a.deckUndoStack = append(a.deckUndoStack, before)
	if len(a.deckUndoStack) > maxDeckUndoHistory {
		a.deckUndoStack = a.deckUndoStack[len(a.deckUndoStack)-maxDeckUndoHistory:]
	}
	a.deckRedoStack = nil
	a.syncDeckHistorySignals()
}

// clearDeckHistory resets Undo/Redo stacks when switching decks.
func (a *App) clearDeckHistory() {
	a.deckUndoStack = nil
	a.deckRedoStack = nil
	a.syncDeckHistorySignals()
}

func (a *App) undoDeck() {
	if len(a.deckUndoStack) == 0 {
		return
	}
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	prev := a.deckUndoStack[len(a.deckUndoStack)-1]
	a.deckUndoStack = a.deckUndoStack[:len(a.deckUndoStack)-1]
	a.deckRedoStack = append(a.deckRedoStack, snapshotDeck(d))
	applyDeckSnapshot(d, prev)
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	a.syncDeckHistorySignals()
	a.Audio.PlaySFX(audio.SFXSet)
	a.ShowToast(a.T("deck.undo"))
}

func (a *App) redoDeck() {
	if len(a.deckRedoStack) == 0 {
		return
	}
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	next := a.deckRedoStack[len(a.deckRedoStack)-1]
	a.deckRedoStack = a.deckRedoStack[:len(a.deckRedoStack)-1]
	a.deckUndoStack = append(a.deckUndoStack, snapshotDeck(d))
	applyDeckSnapshot(d, next)
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	a.syncDeckHistorySignals()
	a.Audio.PlaySFX(audio.SFXSet)
	a.ShowToast(a.T("deck.redo"))
}

func (a *App) drawConsistencyHand(count int) {
	d := a.CurrentDeck.Get()
	if d == nil || len(d.Main) == 0 {
		a.OddsSampleHand.Set(nil)
		a.oddsSampleDeck = nil
		return
	}
	hand, rem := data.DrawSampleHand(d.Main, count)
	a.oddsSampleDeck = rem
	a.OddsSampleHand.Set(hand)
	a.Audio.PlaySFX(audio.SFXShuffle)
}

func (a *App) drawConsistencyPlusOne() {
	if len(a.oddsSampleDeck) == 0 {
		return
	}
	next := a.oddsSampleDeck[0]
	a.oddsSampleDeck = a.oddsSampleDeck[1:]
	cur := append([]uint32(nil), a.OddsSampleHand.Get()...)
	cur = append(cur, next)
	a.OddsSampleHand.Set(cur)
	a.Audio.PlaySFX(audio.SFXSet)
}

func (a *App) renderDeckCurveCharts(rep *data.DeckConsistencyReport) {
	if rep == nil || rep.MainCount == 0 {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(10),
		s.Gap(8),
	).Children(func() {
		ui.Text(a.T("odds.curve_title")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))

		// Stacked Main Deck Type Ratio Bar (Monster / Spell / Trap)
		total := float32(rep.MainCount)
		mPct := float32(rep.Monsters) / total
		sPct := float32(rep.Spells) / total
		tPct := float32(rep.Traps) / total
		colMon := s.Hex("#D98C3F")
		colSpl := s.Hex("#3FA982")
		colTrp := s.Hex("#C85A8E")

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("odds.type_ratio")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
			ui.Row().Style(s.Gap(10)).Children(func() {
				ui.Text(fmt.Sprintf("M %d (%.0f%%)", rep.Monsters, mPct*100)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colMon))
				ui.Text(fmt.Sprintf("S %d (%.0f%%)", rep.Spells, sPct*100)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colSpl))
				ui.Text(fmt.Sprintf("T %d (%.0f%%)", rep.Traps, tPct*100)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colTrp))
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(10), s.Radius(4)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, theme.ColorBorder, 4)
			x := r.X
			if mPct > 0 {
				w := r.W * mPct
				p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, colMon, 2)
				x += w
			}
			if sPct > 0 {
				w := r.W * sPct
				p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, colSpl, 2)
				x += w
			}
			if tPct > 0 {
				w := r.W - (x - r.X)
				if w > 0 {
					p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, colTrp, 2)
				}
			}
		})

		// Main Deck Monster Level Curve Bar Chart (Lv 1 - Lv 12)
		if rep.MaxLevelCount > 0 && len(rep.LevelCurve) == 12 {
			ui.Text(a.T("odds.level_curve")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
			ui.Row().Style(s.Width(s.Fill), s.Height(74), s.Align(s.End), s.Gap(4)).Children(func() {
				for _, b := range rep.LevelCurve {
					bucket := b
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(2)).Children(func() {
						if bucket.Count > 0 {
							ui.Text(fmt.Sprintf("%d", bucket.Count)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						}
						barH := float32(3)
						barCol := theme.ColorBorder
						if bucket.Count > 0 {
							barH = 6 + (float32(bucket.Count)/float32(rep.MaxLevelCount))*38
							barCol = theme.ColorAccent
						}
						ui.Box().Style(s.Width(s.Fill), s.Height(barH), s.Radius(3), s.Background(barCol))
						ui.Text("L"+bucket.Label).Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
					})
				}
			})
		}

		// Attribute & Extra Deck Breakdown Pills
		if len(rep.AttrBreakdown) > 0 || len(rep.ExtraBreakdown) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				if len(rep.AttrBreakdown) > 0 {
					ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(a.T("odds.attributes")+":").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
						for _, ab := range rep.AttrBreakdown {
							col := s.Hex(ab.ColorHex)
							renderSmallPill(fmt.Sprintf("%s %d", ab.Label, ab.Count), col, col.Alpha(0.14), col.Alpha(0.45))
						}
					})
				}
				if len(rep.ExtraBreakdown) > 0 {
					ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Text(a.T("odds.extra_mix")+":").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
						for _, eb := range rep.ExtraBreakdown {
							col := s.Hex(eb.ColorHex)
							renderSmallPill(fmt.Sprintf("%s %d", eb.Label, eb.Count), col, col.Alpha(0.14), col.Alpha(0.45))
						}
					})
				}
			})
		}
	})
}

// renderConsistencyModal renders the hypergeometric deck probability calculator and sample hand simulator.
func (a *App) renderConsistencyModal() {
	ui.Dialog(a.OddsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(720),
			s.MaxHeight(680),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(8),
			s.Padding(18),
			s.Gap(10),
		)

		ui.Dynamic(func() {
			_ = a.SetUILang.Get()
			_ = a.DeckVersion.Get()
			_ = a.Art.Version.Get()
			_ = a.DeckRolesVersion.Get()

			d := a.CurrentDeck.Get()
			db := a.GetDB()
			rep := data.AnalyzeDeckConsistency(d, db)
			deckName := ""
			if d != nil {
				deckName = d.Name
			}
			roleOverrides := data.LoadDeckRoles(a.Root, deckName)
			mvRep := data.ComputeMultivariateReport(d, db, roleOverrides)

			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				title := a.T("odds.title")
				if d != nil && d.Name != "" {
					title = title + " · " + d.Name
				}
				ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Button(a.T("common.close")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.OddsOpen.Set(false)
				}).KeyShortcuts(0, ui.KeyEscape)
			})

			if rep.MainCount == 0 {
				ui.Text(a.T("odds.empty_deck")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkSecondary))
				return
			}

			// Summary KPI pills
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
				renderSmallPill(fmt.Sprintf("%s %d", a.T("deck.main"), rep.MainCount), theme.ColorAccent, theme.AccentSubtle, theme.AccentBorder)
				renderSmallPill(fmt.Sprintf("%dM · %dS · %dT", rep.Monsters, rep.Spells, rep.Traps), theme.ColorInk, theme.ColorCanvas, theme.ColorBorder)
				renderSmallPill(fmt.Sprintf("Starters: %d", mvRep.RoleCounts[data.RoleStarter]), psctEffColor, psctEffColor.Alpha(0.14), psctEffColor.Alpha(0.5))
				renderSmallPill(fmt.Sprintf("Extenders: %d", mvRep.RoleCounts[data.RoleExtender]), psctCondColor, psctCondColor.Alpha(0.14), psctCondColor.Alpha(0.5))
				renderSmallPill(fmt.Sprintf("Handtraps: %d", mvRep.RoleCounts[data.RoleHandtrap]), psctQuickColor, psctQuickColor.Alpha(0.14), psctQuickColor.Alpha(0.5))
				renderSmallPill(fmt.Sprintf("Breakers: %d", mvRep.RoleCounts[data.RoleBoardbreaker]), psctHOPTColor, psctHOPTColor.Alpha(0.14), psctHOPTColor.Alpha(0.5))
				renderSmallPill(fmt.Sprintf("Garnets: %d", mvRep.RoleCounts[data.RoleGarnet]), s.Hex("#E06666"), s.Hex("#E06666").Alpha(0.14), s.Hex("#E06666").Alpha(0.5))
			})

			// Sub-tab bar: Overview | Combo & Optimizer | Brick Rate | HT Risk
			activeSub := "overview"
			if a.OddsSubTab != nil {
				if v := a.OddsSubTab.Get(); v != "" {
					activeSub = v
				}
			}
			ui.Row().Style(s.Width(s.Fill), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(6), s.Padding(3), s.Gap(4), s.Wrap(true)).Children(func() {
				for _, tab := range []struct{ id, lbl string }{
					{"overview", "Overview & Sample Hand"},
					{"combo", "Combo Expr & Ratio Optimizer"},
					{"bricks", "HOPT Brick Rate"},
					{"interruption", "Opp Handtrap Risk"},
				} {
					tItem := tab
					isAct := activeSub == tItem.id
					bg, fg := s.Transparent, theme.InkSecondary
					if isAct {
						bg, fg = theme.AccentSubtle, theme.ColorAccentBright
					}
					ui.Box().Style(
						s.Padding(4, 10), s.Radius(4), s.Background(bg), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
					).OnClick(func() {
						if a.OddsSubTab != nil {
							a.OddsSubTab.Set(tItem.id)
						}
					}).Children(func() {
						ui.Text(tItem.lbl).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})

			if activeSub == "combo" {
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					a.renderComboExprAndOptimizerTab(d, db, roleOverrides)
				})
				return
			}
			if activeSub == "bricks" {
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					a.renderDuplicateBrickTab(d, db)
				})
				return
			}
			if activeSub == "interruption" {
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					a.renderInterruptionRiskTab()
				})
				return
			}

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					// 0. Exact Multivariate Competitive Combo Odds
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(6),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 0, 4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder)).Children(func() {
							ui.Text(a.T("odds.multivariate")).Style(s.Grow(1), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Text(a.T("odds.going_first")).Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Text(a.T("odds.going_second")).Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(psctEffColor))
						})
						for _, combo := range mvRep.Combos {
							col := s.Hex(combo.AccentHex)
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(3, 0)).Children(func() {
								ui.Text(combo.Label).Style(s.Grow(1), s.FontSize(11.5), s.TextColor(theme.ColorInk))
								renderOddsBarCell(combo.First, col, 120)
								renderOddsBarCell(combo.Second, col, 120)
							})
						}
					})

					// 0b. Interactive Card Role Tagger (click role pill to cycle & live-recompute)
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(6),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(a.T("odds.role_tags")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Button(a.T("odds.reset_roles")).Style(s.Padding(2, 8), s.FontSize(10)).OnClick(func() {
								_ = data.SaveDeckRoles(a.Root, deckName, map[uint32]data.CardRole{})
								a.DeckRolesVersion.Set(a.DeckRolesVersion.Get() + 1)
							})
						})
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
							for _, item := range mvRep.Cards {
								cardItem := item
								roleCol := s.Hex(data.CardRoleColorHex(cardItem.Role))
								name := cardItem.Name
								if name == "" {
									name = fmt.Sprintf("#%d", cardItem.CardID)
								}
								ui.Row().Style(
									s.Padding(3, 7),
									s.Background(theme.ColorSurface),
									s.BorderWidth(1),
									s.BorderColor(roleCol.Alpha(0.55)),
									s.Radius(4),
									s.Align(s.Center),
									s.Gap(5),
									s.Cursor(s.CursorPointer),
								).OnClick(func() {
									nextRole := data.NextCardRole(cardItem.Role)
									updated := data.LoadDeckRoles(a.Root, deckName)
									updated[cardItem.CardID] = nextRole
									_ = data.SaveDeckRoles(a.Root, deckName, updated)
									a.DeckRolesVersion.Set(a.DeckRolesVersion.Get() + 1)
								}).Children(func() {
									ui.Text(fmt.Sprintf("%dx %s", cardItem.Copies, name)).Style(s.FontSize(10.5), s.TextColor(theme.ColorInk), s.MaxWidth(150), s.SingleLine(true))
									ui.Text(data.CardRoleLabel(cardItem.Role)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(roleCol))
								})
							}
						})
					})

					// 1. Auto-computed Hypergeometric Table
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(6),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(0, 0, 4, 0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder)).Children(func() {
							ui.Text(a.T("odds.category")).Style(s.Grow(1), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
							ui.Text(a.T("odds.copies")).Style(s.Width(58), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
							ui.Text(a.T("odds.going_first")).Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Text(a.T("odds.going_second")).Style(s.Width(120), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(psctEffColor))
						})

						for _, m := range rep.Metrics {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(3, 0)).Children(func() {
								ui.Text(m.Label).Style(s.Grow(1), s.FontSize(12), s.TextColor(theme.ColorInk))
								ui.Text(fmt.Sprintf("%d", m.Copies)).Style(s.Width(58), s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
								renderOddsBarCell(m.First, theme.ColorAccent, 120)
								renderOddsBarCell(m.Second, psctEffColor, 120)
							})
						}
					})

					// 1b. Deck Level Curve & Type/Attribute Breakdown Charts
					a.renderDeckCurveCharts(rep)

					// 1c. Deck Gameplan Flowchart (EDOPBot Standard: Starters -> Extenders -> Extra Payoffs -> Disruption)
					a.renderDeckGameplanFlow(d, db, mvRep)
					a.renderBatchHandtrapStressSection(d, db)
					a.renderRNGMillMathSection(d)

					// 1d. Small World Bridge Finder (EDOPBot Standard: Exact 1-Trait Monster Bridges)
					a.renderSmallWorldBridges(d, db)

					// 2. Interactive Custom Hypergeometric Calculator
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(8),
					).Children(func() {
						ui.Text(a.T("odds.custom_calc")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Dynamic(func() {
							copies := a.OddsCustomCopies.Get()
							minWant := a.OddsCustomMin.Get()
							if copies > rep.MainCount {
								copies = rep.MainCount
							}
							if copies < 1 {
								copies = 1
							}
							if minWant < 1 {
								minWant = 1
							}
							if minWant > 5 {
								minWant = 5
							}
							p1 := data.HypergeomAtLeast(rep.MainCount, copies, 5, minWant)
							p2 := data.HypergeomAtLeast(rep.MainCount, copies, 6, minWant)
							p0 := data.HypergeomZero(rep.MainCount, copies, 5)

							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text(a.T("odds.copies")+":").Style(s.FontSize(11.5), s.TextColor(theme.InkSecondary))
									ui.Button("-").Style(s.Padding(2, 8), s.FontSize(11)).OnClick(func() {
										if c := a.OddsCustomCopies.Get(); c > 1 {
											a.OddsCustomCopies.Set(c - 1)
										}
									})
									ui.Text(fmt.Sprintf("%d / %d", copies, rep.MainCount)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
									ui.Button("+").Style(s.Padding(2, 8), s.FontSize(11)).OnClick(func() {
										if c := a.OddsCustomCopies.Get(); c < rep.MainCount {
											a.OddsCustomCopies.Set(c + 1)
										}
									})
								})

								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text(a.T("odds.min_in_hand")+":").Style(s.FontSize(11.5), s.TextColor(theme.InkSecondary))
									ui.Button("-").Style(s.Padding(2, 8), s.FontSize(11)).OnClick(func() {
										if m := a.OddsCustomMin.Get(); m > 1 {
											a.OddsCustomMin.Set(m - 1)
										}
									})
									ui.Text(fmt.Sprintf("≥ %d", minWant)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
									ui.Button("+").Style(s.Padding(2, 8), s.FontSize(11)).OnClick(func() {
										if m := a.OddsCustomMin.Get(); m < 5 {
											a.OddsCustomMin.Set(m + 1)
										}
									})
								})
							})

							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
								renderStatKPI(a.T("odds.going_first"), fmt.Sprintf("%.1f%%", p1*100), theme.ColorAccent)
								renderStatKPI(a.T("odds.going_second"), fmt.Sprintf("%.1f%%", p2*100), psctEffColor)
								renderStatKPI(a.T("odds.zero_copies"), fmt.Sprintf("%.1f%%", p0*100), psctCondColor)
							})
						})
					})

					// 2b. Multi-Condition Combo Odds Calculator (Multivariate Hypergeometric AND/OR)
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
							ui.Text(a.T("odds.multi_cond")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Button(a.T("odds.auto_fill")).Style(s.Padding(2, 8), s.FontSize(10.5)).OnClick(func() {
								sC, eC, hC, gC := 0, 0, 0, 0
								for _, m := range rep.Metrics {
									switch m.Key {
									case "starter":
										sC = m.Copies
									case "extender":
										eC = m.Copies
									case "handtrap":
										hC = m.Copies
									case "brick", "garnet":
										gC = m.Copies
									}
								}
								if sC+eC+hC+gC <= rep.MainCount {
									a.ComboStarterCopies.Set(sC)
									a.ComboExtenderCopies.Set(eC)
									a.ComboHandtrapCopies.Set(hC)
									a.ComboGarnetCopies.Set(gC)
								}
							})
						})

						ui.Dynamic(func() {
							sC, sMin := a.ComboStarterCopies.Get(), a.ComboStarterMin.Get()
							eC, eMin := a.ComboExtenderCopies.Get(), a.ComboExtenderMin.Get()
							hC, hMin := a.ComboHandtrapCopies.Get(), a.ComboHandtrapMin.Get()
							gC, gMax := a.ComboGarnetCopies.Get(), a.ComboGarnetMax.Get()

							conds := []data.ComboCondition{
								{Name: "Starters", Copies: sC, Min: sMin, Max: -1},
								{Name: "Extenders", Copies: eC, Min: eMin, Max: -1},
								{Name: "Handtraps", Copies: hC, Min: hMin, Max: -1},
								{Name: "Garnets", Copies: gC, Min: 0, Max: gMax},
							}
							combo := data.ComputeComboOdds(rep.MainCount, conds)
							totalPool := sC + eC + hC + gC

							renderPoolRow := func(label string, copiesSig, boundSig *ui.Signal[int], isMax bool, col s.Color) {
								cVal := copiesSig.Get()
								bVal := boundSig.Get()
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
									ui.Text(label).Style(s.Width(86), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(col))
									ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
										ui.Text(a.T("odds.copies_label")).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
										ui.Button("-").Style(s.Padding(1, 7), s.FontSize(10.5)).OnClick(func() {
											if v := copiesSig.Get(); v > 0 {
												copiesSig.Set(v - 1)
											}
										})
										ui.Text(fmt.Sprintf("%2d", cVal)).Style(s.Width(22), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
										ui.Button("+").Style(s.Padding(1, 7), s.FontSize(10.5)).OnClick(func() {
											if v := copiesSig.Get(); v < rep.MainCount {
												copiesSig.Set(v + 1)
											}
										})
									})
									ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
										prefix := "Min:"
										op := "≥"
										if isMax {
											prefix = "Max:"
											op = "≤"
										}
										ui.Text(prefix).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
										ui.Button("-").Style(s.Padding(1, 7), s.FontSize(10.5)).OnClick(func() {
											if v := boundSig.Get(); v > 0 {
												boundSig.Set(v - 1)
											}
										})
										ui.Text(fmt.Sprintf("%s %d", op, bVal)).Style(s.Width(32), s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
										ui.Button("+").Style(s.Padding(1, 7), s.FontSize(10.5)).OnClick(func() {
											if v := boundSig.Get(); v < 5 {
												boundSig.Set(v + 1)
											}
										})
									})
								})
							}

							ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
								renderPoolRow("Starters", a.ComboStarterCopies, a.ComboStarterMin, false, theme.ColorAccent)
								renderPoolRow("Extenders", a.ComboExtenderCopies, a.ComboExtenderMin, false, psctEffColor)
								renderPoolRow("Handtraps", a.ComboHandtrapCopies, a.ComboHandtrapMin, false, theme.DuelCyan)
								renderPoolRow("Garnets", a.ComboGarnetCopies, a.ComboGarnetMax, true, theme.DuelCrimson)
							})

							if totalPool > rep.MainCount {
								ui.Text(fmt.Sprintf("Pool sum (%d) exceeds Main Deck (%d) — reduce copy counts.", totalPool, rep.MainCount)).Style(s.FontSize(10.5), s.TextColor(theme.DuelCrimson))
							} else {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
									renderStatKPI("Combo Going 1st (5)", fmt.Sprintf("%.1f%%", combo.First*100), theme.ColorAccent)
									renderStatKPI("Combo Going 2nd (6)", fmt.Sprintf("%.1f%%", combo.Second*100), psctEffColor)
								})
							}
						})
					})

					// 3. Inline Sample Hand Simulator
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(10),
						s.Gap(8),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(a.T("odds.sample_hand")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.Row().Style(s.Gap(6)).Children(func() {
								ui.PrimaryButton(a.T("odds.draw_5")).Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() { a.drawConsistencyHand(5) })
								ui.Button(a.T("odds.draw_6")).Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() { a.drawConsistencyHand(6) })
								ui.Button(a.T("odds.draw_plus_1")).Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() { a.drawConsistencyPlusOne() })
							})
						})

						ui.Dynamic(func() {
							hand := a.OddsSampleHand.Get()
							if len(hand) == 0 {
								return
							}
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
								for _, cid := range hand {
									cardID := cid
									bm := a.Art.Get(cardID)
									ui.Box().Style(
										s.Width(76),
										s.Height(110),
										s.Radius(4),
										s.Overflow(s.Clip),
										s.BorderWidth(1),
										s.BorderColor(theme.ColorBorder),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Y(-3), s.Scale(1.04)),
										ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
									).OnClick(func() {
										if db != nil {
											if c := db.Cards[cardID]; c != nil {
												a.InspectedCard.Set(c)
											}
										}
									}).Children(func() {
										ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
									})
								}
							})
						})
					})
				})
			})
		})
	})
}

func renderOddsBarCell(prob float64, accent s.Color, width float32) {
	pct := prob * 100
	ui.Row().Style(s.Width(width), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Box().Style(s.Width(54), s.Height(6), s.Radius(3), s.Background(theme.ColorSurface), s.Overflow(s.Clip)).Children(func() {
			fillW := float32(prob) * 54
			if fillW > 0 && fillW < 2 {
				fillW = 2
			}
			ui.Box().Style(s.Width(fillW), s.Height(6), s.Radius(3), s.Background(accent))
		})
		ui.Text(fmt.Sprintf("%4.1f%%", pct)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
	})
}

func renderStatKPI(label, value string, accent s.Color) {
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(140),
		s.Background(theme.ColorSurface),
		s.BorderWidth(1),
		s.BorderColor(accent.Alpha(0.45)),
		s.Radius(5),
		s.Padding(8, 10),
		s.Gap(2),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
		ui.Text(value).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(accent))
	})
}

// renderShortcutsModal is implemented in keybinds.go (interactive Keybind Remapper).

// renderLegalityBanner displays live deck-size and banlist violations with clickable card jumps and 1-click Trim.
func (a *App) renderLegalityBanner(d *data.Deck, db *data.CardDB, bl *data.Banlist, val *data.DeckValidation) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(psctQuickColor.Alpha(0.10)),
		s.BorderWidth(1),
		s.BorderColor(psctQuickColor.Alpha(0.55)),
		s.Radius(6),
		s.Padding(theme.Sp2, theme.Sp3),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Wrap(true),
		s.Gap(theme.Sp2),
	).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
			renderSmallPill(a.Tf("deck.illegal_count", val.IssueCount()), psctQuickColor, psctQuickColor.Alpha(0.18), psctQuickColor.Alpha(0.65))
			for _, issue := range val.SizeIssues {
				renderSmallPill(issue, theme.ColorInk, theme.ColorCanvas, theme.ColorBorder)
			}
			maxShow := len(val.CardViolations)
			if maxShow > 6 {
				maxShow = 6
			}
			for i := 0; i < maxShow; i++ {
				v := val.CardViolations[i]
				ui.Box().Style(
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(psctQuickColor.Alpha(0.5)),
					s.Radius(4),
					s.Padding(2, 6),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if db != nil {
						if c := db.Cards[v.CardID]; c != nil {
							a.InspectedCard.Set(c)
						}
					}
				}).Children(func() {
					ui.Text(fmt.Sprintf("%s (%d/%d)", v.Name, v.Count, v.Limit)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
				})
			}
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
			if len(val.CardViolations) > 0 {
				ui.Button(a.T("deck.fix_banlist")).Style(s.Padding(3, 10), s.FontSize(10.5)).OnClick(func() {
					a.pushDeckUndo()
					removed := data.TrimBanlistViolations(d, db, bl)
					if removed > 0 {
						a.DeckDirty.Set(true)
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
						a.Audio.PlaySFX(audio.SFXSet)
						a.ShowToast(a.Tf("deck.trimmed_fmt", removed))
					}
				})
				ui.PrimaryButton(a.T("odds.trim_fill_40")).Style(s.Padding(3, 10), s.FontSize(10.5)).OnClick(func() {
					a.pushDeckUndo()
					removed := data.TrimBanlistViolations(d, db, bl)
					added := fillDeckToMinimum(d, db, bl, 40)
					if removed > 0 || added > 0 {
						a.DeckDirty.Set(true)
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
						a.Audio.PlaySFX(audio.SFXSet)
						a.ShowToast(fmt.Sprintf("Trimmed %d illegal · Filled %d legal card(s)", removed, added))
					}
				})
			}
			if len(d.Main) < 40 {
				ui.PrimaryButton(a.Tf("odds.fill_40_fmt", len(d.Main))).Style(s.Padding(3, 10), s.FontSize(10.5)).OnClick(func() {
					a.pushDeckUndo()
					added := fillDeckToMinimum(d, db, bl, 40)
					if added > 0 {
						a.DeckDirty.Set(true)
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
						a.Audio.PlaySFX(audio.SFXSet)
						a.ShowToast(fmt.Sprintf("Filled deck with %d banlist-legal card(s)", added))
					} else {
						a.ShowToast("No additional legal cards found to fill deck")
					}
				})
			}
		})
	})
}

// fillDeckToMinimum tops up a Main Deck to targetSize using banlist-legal cards:
// (1) additional copies of existing Main Deck cards below their limit,
// (2) legal cards sharing the deck's dominant archetype setcode, and
// (3) legal universal competitive staples.
func fillDeckToMinimum(d *data.Deck, db *data.CardDB, bl *data.Banlist, targetSize int) int {
	if d == nil || db == nil || len(d.Main) >= targetSize {
		return 0
	}
	counts := make(map[uint32]int)
	countCard := func(id uint32) uint32 {
		if c := db.Cards[id]; c != nil && c.Alias != 0 {
			return c.Alias
		}
		return id
	}
	for _, id := range d.Main {
		counts[countCard(id)]++
	}
	for _, id := range d.Extra {
		counts[countCard(id)]++
	}
	for _, id := range d.Side {
		counts[countCard(id)]++
	}

	canAdd := func(c *data.Card) bool {
		if c == nil || c.IsExtra() || (c.Type&0x4000) != 0 {
			return false
		}
		lim := 3
		if bl != nil {
			lim = bl.LimitOf(c)
		}
		if lim <= 0 {
			return false
		}
		return counts[countCard(c.ID)] < lim
	}

	added := 0
	addOne := func(c *data.Card) bool {
		if len(d.Main) >= targetSize || !canAdd(c) {
			return false
		}
		d.Main = append(d.Main, c.ID)
		counts[countCard(c.ID)]++
		added++
		return true
	}

	// Pass 1: Top up existing Main Deck cards that are below their banlist limit.
	seen := make(map[uint32]bool)
	existing := append([]uint32(nil), d.Main...)
	for _, id := range existing {
		if len(d.Main) >= targetSize {
			return added
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		c := db.Cards[id]
		for addOne(c) {
		}
	}

	// Pass 2: Legal cards from the deck's dominant archetype setcode.
	setFreq := make(map[uint16]int)
	for _, id := range existing {
		if c := db.Cards[id]; c != nil && c.Setcode != 0 {
			for sc := c.Setcode; sc != 0; sc >>= 16 {
				code := uint16(sc & 0xFFFF)
				if code != 0 {
					setFreq[code]++
				}
			}
		}
	}
	var topSet uint16
	topFreq := 0
	for sc, f := range setFreq {
		if f > topFreq {
			topFreq = f
			topSet = sc
		}
	}
	if topSet != 0 {
		for _, c := range db.Cards {
			if len(d.Main) >= targetSize {
				return added
			}
			if c == nil || c.Setcode == 0 {
				continue
			}
			matches := false
			for sc := c.Setcode; sc != 0; sc >>= 16 {
				if uint16(sc&0xFFFF) == topSet {
					matches = true
					break
				}
			}
			if matches {
				addOne(c)
			}
		}
	}

	// Pass 3: Universal banlist-legal staples.
	staples := []uint32{
		14558127, // Ash Blossom & Joyous Spring
		10045474, // Infinite Impermanence
		97268402, // Effect Veiler
		24224830, // Called by the Grave
		65681983, // Crossout Designator
		24299458, // Forbidden Droplet
		25311006, // Triple Tactics Talent
		27204311, // Nibiru, the Primal Being
		94145021, // Droll & Lock Bird
		59438930, // Ghost Ogre & Snow Rabbit
		54693926, // Dark Ruler No More
		18144506, // Harpie's Feather Duster
		14532163, // Lightning Storm
		70368879, // Upstart Goblin
		83764718, // Monster Reborn
	}
	for _, sid := range staples {
		if len(d.Main) >= targetSize {
			return added
		}
		if c := db.Cards[sid]; c != nil {
			for addOne(c) {
			}
		}
	}
	return added
}

// renderDeckGameplanFlow renders an EDOPBot-style 4-column Deck Gameplan Flowchart
// (Starters -> Extenders -> Extra Deck Payoffs -> Disruption) with opening-hand odds and clickable cards.
func (a *App) renderDeckGameplanFlow(d *data.Deck, db *data.CardDB, mvRep *data.MultivariateReport) {
	if d == nil || db == nil || mvRep == nil {
		return
	}
	type flowItem struct {
		ID     uint32
		Name   string
		Copies int
	}
	var starters, extenders, disruption []flowItem
	for _, item := range mvRep.Cards {
		fi := flowItem{ID: item.CardID, Name: item.Name, Copies: item.Copies}
		if fi.Name == "" {
			fi.Name = fmt.Sprintf("#%d", item.CardID)
		}
		switch item.Role {
		case data.RoleStarter:
			starters = append(starters, fi)
		case data.RoleExtender:
			extenders = append(extenders, fi)
		case data.RoleHandtrap, data.RoleBoardbreaker:
			disruption = append(disruption, fi)
		}
	}
	var extras []flowItem
	extraCounts := make(map[uint32]int, len(d.Extra))
	var extraOrder []uint32
	for _, cid := range d.Extra {
		if extraCounts[cid] == 0 {
			extraOrder = append(extraOrder, cid)
		}
		extraCounts[cid]++
	}
	for _, cid := range extraOrder {
		name := fmt.Sprintf("#%d", cid)
		if c := db.Cards[cid]; c != nil && c.Name != "" {
			name = c.Name
		}
		extras = append(extras, flowItem{ID: cid, Name: name, Copies: extraCounts[cid]})
	}

	mainN := len(d.Main)
	starterCopies := mvRep.RoleCounts[data.RoleStarter]
	extCopies := mvRep.RoleCounts[data.RoleExtender]
	disruptCopies := mvRep.RoleCounts[data.RoleHandtrap] + mvRep.RoleCounts[data.RoleBoardbreaker]
	pStarter := data.HypergeomAtLeast(mainN, starterCopies, 5, 1) * 100
	pExt := data.HypergeomAtLeast(mainN, extCopies, 5, 1) * 100
	pDisrupt := data.HypergeomAtLeast(mainN, disruptCopies, 5, 1) * 100

	renderCol := func(title, stat string, accent s.Color, items []flowItem) {
		ui.Column().Style(
			s.Grow(1), s.MinWidth(0),
			s.Background(theme.ColorSurface),
			s.BorderWidth(3, 1, 1, 1),
			s.BorderColor(accent),
			s.Radius(6),
			s.Padding(8),
			s.Gap(5),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
				ui.Text(title).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				if stat != "" {
					ui.Text(stat).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(accent))
				}
			})
			if len(items) == 0 {
				ui.Text(a.T("odds.none_tagged")).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
				return
			}
			maxShow := len(items)
			if maxShow > 6 {
				maxShow = 6
			}
			for i := 0; i < maxShow; i++ {
				it := items[i]
				ui.Row().Style(
					s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4),
					s.Padding(3, 6), s.Radius(4), s.Background(theme.ColorCanvas),
					s.BorderWidth(1), s.BorderColor(theme.BorderSubtle),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover)),
				).OnClick(func() {
					if c := db.Cards[it.ID]; c != nil {
						a.InspectedCard.Set(c)
					}
				}).Children(func() {
					ui.Text(it.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(theme.InkSecondary), s.SingleLine(true))
					ui.Text(fmt.Sprintf("×%d", it.Copies)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent), s.Shrink(0))
				})
			}
			if len(items) > maxShow {
				ui.Text(fmt.Sprintf("+%d more", len(items)-maxShow)).Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
			}
		})
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(10),
		s.Gap(8),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("odds.flowchart")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			ui.Text(a.T("card.click_inspect")).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
			renderCol("1. Starters", fmt.Sprintf("%.0f%%", pStarter), theme.CatGreen, starters)
			renderCol("2. Extenders", fmt.Sprintf("%.0f%%", pExt), theme.CatSky, extenders)
			renderCol("3. Extra Payoffs", fmt.Sprintf("%d", len(d.Extra)), theme.CatMauve, extras)
			renderCol("4. Disruption", fmt.Sprintf("%.0f%%", pDisrupt), theme.CatPeach, disruption)
		})
	})
}

// renderSmallWorldBridges renders an EDOPBot-style Small World Bridge Finder showing
// exact 1-shared-trait Monster -> Bridge -> Target paths in the active Main Deck.
func (a *App) renderSmallWorldBridges(d *data.Deck, db *data.CardDB) {
	sum := data.ComputeSmallWorldBridges(d, db)
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(10),
		s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("odds.small_world")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			renderSmallPill(
				fmt.Sprintf("%d paths · %d monsters", sum.TotalPaths, sum.MonsterCount),
				theme.CatTeal, theme.CatTeal.Alpha(0.14), theme.CatTeal.Alpha(0.45),
			)
		})
		if sum.TotalPaths == 0 {
			ui.Text(a.T("odds.small_world_none")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
			return
		}
		maxShow := len(sum.TopBridges)
		if maxShow > 12 {
			maxShow = 12
		}
		for i := 0; i < maxShow; i++ {
			b := sum.TopBridges[i]
			ui.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(4, 6),
				s.Radius(4), s.Background(theme.ColorSurface),
				s.BorderWidth(1), s.BorderColor(theme.BorderSubtle),
			).Children(func() {
				ui.Text(b.RevealName).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.TextColor(theme.ColorInk), s.SingleLine(true), s.Cursor(s.CursorPointer)).OnClick(func() {
					if c := db.Cards[b.RevealID]; c != nil {
						a.InspectedCard.Set(c)
					}
				})
				ui.Text("─ "+b.RevealTrait+" →").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.CatSky), s.Shrink(0))
				ui.Text(b.BridgeName).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent), s.SingleLine(true), s.Cursor(s.CursorPointer)).OnClick(func() {
					if c := db.Cards[b.BridgeID]; c != nil {
						a.InspectedCard.Set(c)
					}
				})
				ui.Text("─ "+b.TargetTrait+" →").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.CatGreen), s.Shrink(0))
				ui.Text(b.TargetName).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.TextColor(theme.ColorInk), s.SingleLine(true), s.Cursor(s.CursorPointer)).OnClick(func() {
					if c := db.Cards[b.TargetID]; c != nil {
						a.InspectedCard.Set(c)
					}
				})
			})
		}
	})
}

// exportCurrentDeckPNG renders the active deck to a shareable PNG in deck/exports/ without blocking the UI.
func (a *App) exportCurrentDeckPNG() {
	d := a.CurrentDeck.Get()
	if d == nil || (len(d.Main) == 0 && len(d.Extra) == 0 && len(d.Side) == 0) {
		return
	}
	cp := &data.Deck{
		Name:  d.Name,
		Main:  append([]uint32(nil), d.Main...),
		Extra: append([]uint32(nil), d.Extra...),
		Side:  append([]uint32(nil), d.Side...),
	}
	db := a.GetDB()
	var bl *data.Banlist
	if db != nil {
		bl = db.BanlistByName(a.SelectedBanlist.Get())
	}
	root := a.Root
	artStyle := a.Art.EffectiveStyle()

	go func() {
		outPath, err := data.ExportDeckPNGWithStyle(cp, db, bl, root, artStyle, "")
		if a.Dispatch == nil {
			return
		}
		a.Dispatch(func() {
			if err != nil {
				a.ShowToast("PNG export failed: " + err.Error())
				return
			}
			a.Audio.PlaySFX(audio.SFXActivate)
			a.ShowToast(a.Tf("deck.exported_png", filepath.Base(outPath)))
		})
	}()
}
