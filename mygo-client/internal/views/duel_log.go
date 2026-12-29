package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderStructuredPlayLog renders a clean, newest-first, scannable, clickable Play Log.
func (dc *DuelController) renderStructuredPlayLog(st *duel.DuelState) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.MinHeight(0)).Children(func() {
		curFilter := dc.LogFilter.Get()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(3), s.Shrink(0)).Children(func() {
			for _, f := range []struct {
				id, label string
			}{
				{"all", dc.App.T("duel.log_all")},
				{"battle", dc.App.T("duel.log_battle")},
				{"chain", dc.App.T("duel.log_chain")},
				{"summon", dc.App.T("duel.log_summon")},
				{"lp", dc.App.T("duel.log_lp")},
			} {
				flt := f
				active := curFilter == flt.id
				bg := theme.NeosFieldGlass
				border := theme.NeosRim.Alpha(0.5)
				fg := theme.InkSecondary
				if active {
					bg = theme.BlueSubtle
					border = theme.NeosSignal
					fg = theme.NeosSignal
				}
				ui.Box().Style(
					s.Padding(4, 5), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(3),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.ColorSecondary.Alpha(0.85))),
				).OnClick(func() {
					dc.LogFilter.Set(flt.id)
				}).Children(func() {
					ui.Text(flt.label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}
		})

		// Filter structured entries and skip raw technical bot/handshake lines.
		var filtered []duel.LogEntry
		for _, e := range st.LogEntries {
			if e.Kind == duel.LogTurn || isNoisyInternalLog(e) {
				continue
			}
			if matchesLogFilter(e.Kind, curFilter) {
				filtered = append(filtered, e)
			}
		}
		if len(filtered) > 120 {
			filtered = filtered[len(filtered)-120:]
		}

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			// Keep the scroll view mounted when a link changes the selection
			// or a card thumbnail finishes loading.
			ui.Dynamic(func() {
				_ = dc.App.Art.Version.Get()
				ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
					if len(filtered) == 0 {
						ui.Text(dc.App.T("duel.log_empty")).Style(s.FontSize(12), s.TextColor(theme.InkSecondary), s.Padding(8, 4))
						return
					}

					// Show newest plays first so the latest action is always immediately readable at the top.
					lastTurnShown := -1
					for i := len(filtered) - 1; i >= 0; i-- {
						ev := filtered[i]
						if ev.Turn > 0 && ev.Turn != lastTurnShown {
							lastTurnShown = ev.Turn
							turnOwner := turnOwnerForTurn(st.LogEntries, ev.Turn)
							dc.renderLogTurnHeader(ev.Turn, turnOwner, st)
						}

						if ev.Kind == duel.LogPhase {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 4)).Children(func() {
								ui.Box().Style(
									s.Padding(1, 5), s.Radius(4),
									s.Background(theme.NeosFieldGlass), s.BorderWidth(1), s.BorderColor(theme.NeosRim.Alpha(0.6)),
								).Children(func() {
									ui.Text(ev.Phase).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								})
								ui.Text(ev.Text).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
							})
							continue
						}

						dc.renderLogEntry(ev)
					}
				})
			})
		})
	})
}

func (dc *DuelController) renderLogEntry(ev duel.LogEntry) {
	badge, badgeCol := logKindBadge(ev.Kind, ev.Text, ev.SummonMethod)
	badgeCol = badgeCol.Mix(theme.ColorInk, 0.22)
	sideCol := theme.ColorBorder
	whoLbl := ""
	switch ev.Player {
	case 0:
		sideCol = theme.NeosSignal
		whoLbl = "YOU"
	case 1:
		sideCol = theme.NeosRose
		whoLbl = "OPP"
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(3),
		s.Background(theme.BgInput),
		s.BorderWidth(1, 1, 1, 2.5),
		s.BorderColor(sideCol.Alpha(0.72)),
	).Children(func() {
		dc.logCardRow(ev.CardCode, ev.Player, 34, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Box().Style(
							s.Padding(1, 5),
							s.Radius(2),
							s.Background(badgeCol.Alpha(0.16)),
						).Children(func() {
							ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(badgeCol))
						})
						if whoLbl != "" {
							ui.Text(whoLbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(sideCol))
						}
					})
					if ev.Phase != "" && ev.Turn > 0 {
						ui.Text(ev.Phase).Style(s.FontSize(10.5), s.TextColor(theme.InkSecondary))
					}
				})
				txtCol := theme.ColorInk
				if ev.Kind == duel.LogMove || ev.Kind == duel.LogSystem {
					txtCol = theme.InkSecondary
				}
				var logSt *duel.DuelState
				if dc.Session != nil {
					logSt = dc.Session.State
				}
				text := dc.redactLogPlayerNames(cleanLogText(ev.Text), logSt)
				if ev.Target != nil {
					text = ev.Target.AttackerName
				}
				ui.Text(text).Style(s.FontSize(12.5), s.LineHeight(1.32), s.TextColor(txtCol))
			})
		})

		if target := ev.Target; target != nil {
			dc.logCardRow(target.Code, target.Player, 26, func() {
				ui.Text(dc.App.T("duel.log_target")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.NeosGold))
				ui.Text(target.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(theme.NeosGold))
			})
		}
		if len(ev.Materials) > 0 {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Padding(3, 4, 3, 14),
			).Children(func() {
				ui.Text(dc.App.Tf("duel.log_materials", len(ev.Materials))).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
				for _, m := range ev.Materials {
					dc.logCardRow(m.Code, ev.Player, 26, func() {
						name := m.Name
						if name == "" && m.Code > 0 {
							name = fmt.Sprintf("#%d", m.Code)
						}
						ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(theme.InkSecondary))
					})
				}
			})
		}
	})
}

// Use the recorded card, even after a field zone changes hands or empties.
// Only rows with an inspectable card get a pointer and a chevron.
func (dc *DuelController) logCardRow(code uint32, player int, height float32, content func()) {
	row := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Padding(5, 7), s.Radius(5))
	accent := theme.InkSecondary
	player = max(0, player)
	if code != 0 {
		row = row.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover))).OnClick(func() {
			dc.SelectedCard.Set(&duel.FieldCard{Code: code, Con: player, Pos: duel.PosFaceUpAttack})
		})
		if selected := dc.SelectedCard.Get(); selected != nil && selected.Code == code && selected.Con == player {
			accent = theme.MillenniumGoldBright
			row = row.Style(s.Background(theme.AccentSubtle))
		}
	}
	row.Children(func() {
		if code != 0 {
			ui.Image(dc.App.Art.Get(code)).Fit(ui.Contain).Style(s.Width(height*59/86), s.Height(height), s.Radius(2), s.Shrink(0))
		}
		content()
		if code != 0 {
			ui.Icon(theme.IconChevronRight).Style(s.Width(14), s.Height(14), s.Shrink(0), s.TextColor(accent))
		}
	})
}

func (dc *DuelController) renderLogTurnHeader(turn int, player int, st *duel.DuelState) {
	whoCol := theme.NeosSignal
	whoTag := "YOUR TURN"
	if player == 1 {
		whoCol = theme.NeosRose
		whoTag = "OPPONENT"
		if st != nil && st.PlayerNames[1] != "" {
			whoTag = strings.ToUpper(dc.App.DisplayPlayerName(st.PlayerNames[1], true))
		}
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(5, 9),
		s.Radius(7),
		s.Background(whoCol.Alpha(0.14)),
		s.BorderWidth(1),
		s.BorderColor(whoCol.Alpha(0.45)),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Text(dc.App.Tf("duel.turn_fmt", turn)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.NeosGold), s.Shrink(0))
		if player >= 0 {
			ui.Text(whoTag).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(whoCol), s.SingleLine(true), s.MinWidth(0))
		}
	})
}

func turnOwnerForTurn(entries []duel.LogEntry, turn int) int {
	for _, e := range entries {
		if e.Kind == duel.LogTurn && e.Turn == turn {
			return e.Player
		}
	}
	return -1
}

func isNoisyInternalLog(e duel.LogEntry) bool {
	if e.Kind != duel.LogSystem {
		return false
	}
	t := strings.TrimSpace(e.Text)
	if strings.HasPrefix(t, "[edopbot]") || strings.HasPrefix(t, "[edopro]") || strings.HasPrefix(t, "[core]") {
		return true
	}
	return false
}

func (dc *DuelController) redactLogPlayerNames(text string, st *duel.DuelState) string {
	if dc == nil || dc.App == nil || st == nil || text == "" {
		return text
	}
	for idx, isOpp := range []bool{false, true} {
		realName := strings.TrimSpace(st.PlayerNames[idx])
		if realName == "" {
			continue
		}
		shown := dc.App.DisplayPlayerName(realName, isOpp)
		if shown != realName {
			text = strings.ReplaceAll(text, realName, shown)
		}
	}
	return text
}

func cleanLogText(text string) string {
	t := strings.TrimSpace(text)
	t = strings.TrimPrefix(t, "[puzzle] ")
	return t
}

func matchesLogFilter(kind duel.LogKind, filter string) bool {
	if filter == "" || filter == "all" {
		return true
	}
	switch filter {
	case "battle":
		return kind == duel.LogAttack || kind == duel.LogAttackNegated
	case "chain":
		return kind == duel.LogChain || kind == duel.LogChainDetail || kind == duel.LogNegate
	case "summon":
		return kind == duel.LogSummon
	case "lp":
		return kind == duel.LogLP
	default:
		return true
	}
}

func logKindBadge(kind duel.LogKind, text string, summonMethod string) (string, s.Color) {
	switch kind {
	case duel.LogSummon:
		switch summonMethod {
		case "Link":
			return "LINK", s.Hex("#3B82F6")
		case "Synchro":
			return "SYNCHRO", s.Hex("#CBD5E1")
		case "Xyz":
			return "XYZ", s.Hex("#A78BFA")
		case "Fusion":
			return "FUSION", s.Hex("#C084FC")
		case "Ritual":
			return "RITUAL", s.Hex("#60A5FA")
		case "Tribute":
			return "TRIBUTE", s.Hex("#F59E0B")
		default:
			return "SUMMON", s.Hex("#5B9BD5")
		}
	case duel.LogChain, duel.LogChainDetail:
		return "CHAIN", theme.DuelViolet
	case duel.LogNegate, duel.LogAttackNegated:
		return "NEGATE", s.Hex("#E06666")
	case duel.LogAttack:
		return "ATTACK", s.Hex("#E07A5F")
	case duel.LogLP:
		if strings.Contains(text, "+") {
			return "+LP", s.Hex("#3FA982")
		}
		return "DAMAGE", s.Hex("#E06666")
	case duel.LogDraw:
		return "DRAW", s.Hex("#3FA982")
	case duel.LogMove:
		return "MOVE", theme.InkMuted
	default:
		return "INFO", theme.ColorAccent
	}
}

// renderDuelLPGraph renders a live & post-duel GPU line chart of both players' LP plus a turn-by-turn delta timeline.
func (dc *DuelController) renderDuelLPGraph(st *duel.DuelState) {
	colP0 := theme.StatusEmerald
	colP1 := theme.DuelCrimson
	history := st.LPHistory
	if len(history) == 0 {
		history = []duel.LPSnapshot{{Turn: st.Turn, Phase: st.PhaseLabel(), LP0: st.LP[0], LP1: st.LP[1], Note: "Start"}}
	}
	peak := st.PeakLP()
	startLP := st.StartLP
	if startLP <= 0 {
		startLP = 8000
	}

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8), s.MinHeight(0)).Children(func() {
		// Legend with current LP & net delta from start
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Shrink(0)).Children(func() {
			d0 := st.LP[0] - startLP
			d1 := st.LP[1] - startLP
			p0Name := dc.App.DisplayPlayerName(st.PlayerNames[0], false)
			p1Name := dc.App.DisplayPlayerName(st.PlayerNames[1], true)
			ui.Text(fmt.Sprintf("%s: %d (%+d)", p0Name, st.LP[0], d0)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(colP0), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%s: %d (%+d)", p1Name, st.LP[1], d1)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(colP1), s.SingleLine(true))
		})

		// GPU Line Chart
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(136),
			s.Shrink(0),
			s.Background(theme.ColorCanvas.Alpha(0.75)),
			s.BorderWidth(1),
			s.BorderColor(theme.NeosRim.Alpha(0.65)),
			s.Radius(8),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			padX := float32(10)
			padY := float32(10)
			plotW := r.W - padX*2
			plotH := r.H - padY*2
			if plotW <= 4 || plotH <= 4 {
				return
			}
			// Horizontal grid hairlines (25%, 50%, 75%)
			for _, frac := range []float32{0.25, 0.5, 0.75} {
				gy := r.Y + padY + plotH*frac
				var gPath ui.Path
				gPath.MoveTo(r.X+padX, gy)
				gPath.LineTo(r.X+r.W-padX, gy)
				p.StrokePath(&gPath, 1.0, theme.ColorBorder.Alpha(0.55))
			}

			pts := history
			if len(pts) == 1 {
				pts = []duel.LPSnapshot{pts[0], pts[0]}
			}
			n := len(pts)
			toXY := func(i int, lp int) (float32, float32) {
				x := r.X + padX + plotW*float32(i)/float32(n-1)
				ratio := float32(lp) / float32(peak)
				if ratio < 0 {
					ratio = 0
				}
				if ratio > 1 {
					ratio = 1
				}
				y := r.Y + padY + plotH*(1.0-ratio)
				return x, y
			}

			var path0, path1 ui.Path
			for i, snap := range pts {
				x0, y0 := toXY(i, snap.LP0)
				x1, y1 := toXY(i, snap.LP1)
				if i == 0 {
					path0.MoveTo(x0, y0)
					path1.MoveTo(x1, y1)
				} else {
					path0.LineTo(x0, y0)
					path1.LineTo(x1, y1)
				}
			}
			p.StrokePath(&path1, 2.0, colP1)
			p.StrokePath(&path0, 2.2, colP0)

			// Plot crisp end-point markers
			lx0, ly0 := toXY(n-1, pts[n-1].LP0)
			lx1, ly1 := toXY(n-1, pts[n-1].LP1)
			p.Fill(ui.Rect{X: lx1 - 3, Y: ly1 - 3, W: 6, H: 6}, colP1, 3)
			p.Fill(ui.Rect{X: lx0 - 3, Y: ly0 - 3, W: 6, H: 6}, colP0, 3)
		})

		// Scrollable Turn-by-Turn LP Timeline
		ui.Text(dc.App.T("duel.lp_timeline")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.Shrink(0))
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				if len(st.LPHistory) <= 1 {
					ui.Text(dc.App.T("duel.lp_no_changes")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
					return
				}
				// Show newest first so latest LP swings are immediately visible
				for i := len(st.LPHistory) - 1; i >= 0; i-- {
					snap := st.LPHistory[i]
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(4, 6),
						s.Background(theme.ColorCanvas.Alpha(0.65)),
						s.BorderWidth(1),
						s.BorderColor(theme.NeosRim.Alpha(0.45)),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(6),
					).Children(func() {
						ui.Text(fmt.Sprintf("T%d %s", snap.Turn, snap.Note)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(theme.TextSecondary), s.SingleLine(true))
						ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(func() {
							ui.Text(fmt.Sprintf("%d", snap.LP0)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colP0))
							ui.Text("/").Style(s.FontSize(9.5), s.TextColor(theme.TextDim))
							ui.Text(fmt.Sprintf("%d", snap.LP1)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(colP1))
						})
					})
				}
			})
		})
	})
}
