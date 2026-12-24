package views

import (
	"fmt"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderBatchHandtrapStressSection renders the 1,000-hand Monte Carlo Handtrap Stress-Test panel
// inside the Deck Consistency modal.
func (a *App) renderBatchHandtrapStressSection(d *data.Deck, db *data.CardDB) {
	if d == nil || len(d.Main) == 0 {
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
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("Batch Handtrap Stress-Test (1,000 Hands)").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Text("Monte Carlo resilience against 1 HT, 2 HTs, Maxx \"C\" / Fuwalos, Nibiru & Droll").Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Dynamic(func() {
					go2nd := a.StressGoSecond.Get()
					lbl := "Go 1st (5)"
					if go2nd {
						lbl = "Go 2nd (6)"
					}
					ui.Button(lbl).Style(s.Padding(4, 8), s.FontSize(10)).OnClick(func() {
						next := !go2nd
						a.StressGoSecond.Set(next)
						rep := data.RunBatchHandtrapStressTestWithRoles(d, db, data.LoadDeckRoles(a.Root, d.Name), 1000, next, 0)
						a.StressReport.Set(&rep)
					})
				})
				ui.PrimaryButton("Run 1,000-Hand Stress Test").Style(s.Padding(4, 10), s.FontSize(10), s.FontWeight(s.Semibold)).OnClick(func() {
					rep := data.RunBatchHandtrapStressTestWithRoles(d, db, data.LoadDeckRoles(a.Root, d.Name), 1000, a.StressGoSecond.Get(), 0)
					a.StressReport.Set(&rep)
				})
			})
		})

		ui.Dynamic(func() {
			_ = a.DeckRolesRev.Get()
			rep := a.StressReport.Get()
			if rep == nil || rep.DeckSize != len(d.Main) {
				auto := data.RunBatchHandtrapStressTestWithRoles(d, db, data.LoadDeckRoles(a.Root, d.Name), 1000, a.StressGoSecond.Get(), 1337)
				rep = &auto
			}
			// Top summary KPI row
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for _, kpi := range []struct {
					lbl, val string
					col      s.Color
				}{
					{"Playable", fmt.Sprintf("%.1f%%", rep.PlayableRate*100), theme.StatusEmerald},
					{"Brick Rate", fmt.Sprintf("%.1f%%", rep.BrickRate*100), s.Hex("#BF616A")},
					{"Anti-HT Open", fmt.Sprintf("%.1f%%", rep.AntiHTRate*100), theme.ColorAccent},
					{"Starters / Ext", fmt.Sprintf("%d / %d", rep.StartersCount, rep.ExtendersCount), theme.InkSecondary},
				} {
					item := kpi
					ui.Column().Style(
						s.Grow(1),
						s.MinWidth(100),
						s.Padding(5, 8),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(4),
						s.Gap(2),
					).Children(func() {
						ui.Text(item.lbl).Style(s.FontSize(9), s.TextColor(theme.InkMuted))
						ui.Text(item.val).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(item.col))
					})
				}
			})

			// Scenario survival bars
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				for _, sc := range rep.Scenarios {
					item := sc
					pct := item.SurviveRate * 100
					barCol := theme.StatusEmerald
					if pct < 45 {
						barCol = s.Hex("#BF616A")
					} else if pct < 70 {
						barCol = s.Hex("#EBCB8B")
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Text(item.Label).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
							ui.Text(fmt.Sprintf("%.1f%% (%d/%d)", pct, item.PassCount, rep.Trials)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(barCol))
						})
						ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(theme.ColorSurface), s.Overflow(s.Clip), s.Gap(0)).Children(func() {
							w := float32(pct)
							if w < 1 {
								w = 1
							}
							if w > 100 {
								w = 100
							}
							ui.Box().Style(s.Grow(w), s.Height(6), s.Radius(3), s.Background(barCol))
							if w < 100 {
								ui.Box().Style(s.Grow(100-w), s.Height(6))
							}
						})
					})
				}
			})
		})
	})
}

// renderRNGMillMathSection renders an interactive exact hypergeometric RNG Mill / Excavate calculator
// (Tearlaments, Lightsworn, Chaos Ruler, Prosperity, That Grass Looks Greener).
func (a *App) renderRNGMillMathSection(d *data.Deck) {
	deckSize := 40
	if d != nil && len(d.Main) > 0 {
		deckSize = len(d.Main)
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
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("RNG Mill & Excavate Math").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#B48EAD")))
				ui.Text(fmt.Sprintf("Exact hypergeometric mill odds on your %d-card Main Deck", deckSize)).Style(s.FontSize(9.5), s.TextColor(theme.InkMuted))
			})
			// Quick mill presets
			ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
				for _, p := range data.DefaultMillPresets() {
					pr := p
					ui.Dynamic(func() {
						active := a.MillCount.Get() == pr.MillCount
						bg := theme.ColorSurface
						bc := theme.ColorBorder
						fg := theme.InkSecondary
						if active {
							bg = theme.AccentSubtle
							bc = theme.ColorAccent
							fg = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(2, 6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Radius(4),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.MillCount.Set(pr.MillCount)
						}).Children(func() {
							ui.Text(fmt.Sprintf("Mill %d", pr.MillCount)).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					})
				}
			})
		})

		ui.Dynamic(func() {
			targets := a.MillTargets.Get()
			if targets < 1 {
				targets = 1
			}
			if targets > deckSize {
				targets = deckSize
			}
			mills := a.MillCount.Get()
			if mills < 1 {
				mills = 1
			}
			res := data.ComputeMillOdds(deckSize, targets, mills)

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(10)).Children(func() {
				// Target Copies Stepper
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("Targets in Deck:").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					ui.Button("-").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if targets > 1 {
							a.MillTargets.Set(targets - 1)
						}
					})
					ui.Text(fmt.Sprintf("%d", targets)).Style(s.MinWidth(22), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Button("+").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if targets < deckSize {
							a.MillTargets.Set(targets + 1)
						}
					})
				})
				// Mill Count Stepper
				ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
					ui.Text("Mill / Excavate:").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					ui.Button("-").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if mills > 1 {
							a.MillCount.Set(mills - 1)
						}
					})
					ui.Text(fmt.Sprintf("%d", mills)).Style(s.MinWidth(22), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Button("+").Style(s.Padding(2, 7), s.FontSize(10)).OnClick(func() {
						if mills < deckSize {
							a.MillCount.Set(mills + 1)
						}
					})
				})
			})

			// Exact probability result cards
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
				for _, m := range []struct {
					lbl, val string
					col      s.Color
				}{
					{"Hit ≥ 1", fmt.Sprintf("%.1f%%", res.HitAtLeast1*100), theme.StatusEmerald},
					{"Hit ≥ 2", fmt.Sprintf("%.1f%%", res.HitAtLeast2*100), theme.ColorAccent},
					{"Whiff (0)", fmt.Sprintf("%.1f%%", res.HitZero*100), s.Hex("#BF616A")},
					{"Expected Hits", fmt.Sprintf("%.2f", res.ExpectedHits), s.Hex("#EBCB8B")},
				} {
					item := m
					ui.Column().Style(
						s.Grow(1),
						s.MinWidth(90),
						s.Padding(5, 8),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(4),
						s.Gap(2),
					).Children(func() {
						ui.Text(item.lbl).Style(s.FontSize(9), s.TextColor(theme.InkMuted))
						ui.Text(item.val).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(item.col))
					})
				}
			})
		})
	})
}
