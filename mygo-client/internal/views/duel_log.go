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
		// Quick filter chips: All | Chain | Summon | LP
		curFilter := dc.LogFilter.Get()
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Shrink(0)).Children(func() {
			for _, f := range []struct {
				id, label string
			}{
				{"all", dc.App.T("duel.log_all")},
				{"chain", dc.App.T("duel.log_chain")},
				{"summon", dc.App.T("duel.log_summon")},
				{"lp", dc.App.T("duel.log_lp")},
			} {
				flt := f
				active := curFilter == flt.id
				bg := theme.ColorCanvas
				border := theme.ColorBorder
				fg := theme.InkMuted
				if active {
					bg = theme.AccentSubtle
					border = theme.ColorAccent
					fg = theme.ColorAccent
				}
				ui.Box().Style(
					s.Padding(2, 8),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(4),
					s.Cursor(s.CursorPointer),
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
			if isNoisyInternalLog(e) {
				continue
			}
			if matchesLogFilter(e.Kind, curFilter) {
				filtered = append(filtered, e)
			}
		}
		if len(filtered) > 120 {
			filtered = filtered[len(filtered)-120:]
		}

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				if len(filtered) == 0 {
					ui.Text(dc.App.T("duel.log_empty")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
					return
				}

				// Show newest plays first so the latest action is always immediately readable at the top.
				lastTurnShown := -1
				for i := len(filtered) - 1; i >= 0; i-- {
					ev := filtered[i]
					if ev.Kind == duel.LogTurn {
						continue
					}
					if ev.Turn > 0 && ev.Turn != lastTurnShown {
						lastTurnShown = ev.Turn
						turnOwner := turnOwnerForTurn(filtered, ev.Turn)
						dc.renderLogTurnHeader(ev.Turn, turnOwner, st)
					}

					if ev.Kind == duel.LogPhase {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(2, 4)).Children(func() {
							ui.Box().Style(
								s.Padding(1, 5), s.Radius(3),
								s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
							).Children(func() {
								ui.Text(ev.Phase).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							})
							ui.Text(ev.Text).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
						})
						continue
					}

					badge, badgeCol := logKindBadge(ev.Kind, ev.Text, ev.SummonMethod)
					sideCol := theme.ColorBorder
					whoLbl := ""
					switch ev.Player {
					case 0:
						sideCol = s.Hex("#3FA982")
						whoLbl = "YOU"
					case 1:
						sideCol = s.Hex("#E06666")
						whoLbl = "OPP"
					}

					clickable := ev.CardCode > 0
					cardBox := ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(5, 7),
						s.Radius(5),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1, 1, 1, 3),
						s.BorderColor(sideCol.Alpha(0.75)),
						s.Gap(5),
					)
					cardBox.Children(func() {
						row := ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Gap(7),
							s.Radius(4),
							s.Hover(s.Background(theme.BgElevated)),
						)
						if clickable {
							code := ev.CardCode
							player := ev.Player
							if player < 0 {
								player = 0
							}
							row = row.Style(s.Cursor(s.CursorPointer)).OnClick(func() {
								dc.SelectedCard.Set(&duel.FieldCard{
									Code: code,
									Con:  player,
									Pos:  duel.PosFaceUpAttack,
								})
							})
						}
						row.Children(func() {
							if ev.CardCode > 0 && dc.App != nil && dc.App.Art != nil {
								ui.Image(dc.App.Art.Get(ev.CardCode)).Fit(ui.Cover).Style(s.Width(22), s.Height(32), s.Radius(2), s.Shrink(0))
							}
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
										ui.Box().Style(
											s.Padding(1, 5),
											s.Radius(3),
											s.Background(badgeCol.Alpha(0.16)),
											s.BorderWidth(1),
											s.BorderColor(badgeCol.Alpha(0.6)),
										).Children(func() {
											ui.Text(badge).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(badgeCol))
										})
										if whoLbl != "" {
											ui.Text(whoLbl).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(sideCol))
										}
									})
									if ev.Phase != "" && ev.Turn > 0 {
										ui.Text(ev.Phase).Style(s.FontSize(9), s.TextColor(theme.TextDim))
									}
								})
								txtCol := theme.ColorInk
								if ev.Kind == duel.LogMove || ev.Kind == duel.LogSystem {
									txtCol = theme.InkSecondary
								}
								ui.Text(cleanLogText(ev.Text)).Style(s.FontSize(12), s.LineHeight(1.35), s.TextColor(txtCol))
							})
						})

						// Nested Summon Materials (Master Duel-style indented material tree under Fusion/Synchro/Xyz/Link/Ritual/Tribute Summons)
						if len(ev.Materials) > 0 {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(3, 0, 1, 8),
								s.BorderWidth(0, 0, 0, 2),
								s.BorderColor(badgeCol.Alpha(0.55)),
								s.Gap(3),
							).Children(func() {
								ui.Text(fmt.Sprintf("└ Materials (%d)", len(ev.Materials))).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
									for _, mat := range ev.Materials {
										m := mat
										mPlayer := ev.Player
										if mPlayer < 0 {
											mPlayer = 0
										}
										chip := ui.Row().Style(
											s.Align(s.Center),
											s.Gap(4),
											s.Padding(2, 5),
											s.Radius(4),
											s.Background(theme.BgElevated),
											s.BorderWidth(1),
											s.BorderColor(theme.ColorBorder),
											s.Hover(s.BorderColor(badgeCol.Alpha(0.8))),
										)
										if m.Code > 0 {
											chip = chip.Style(s.Cursor(s.CursorPointer)).OnClick(func() {
												dc.SelectedCard.Set(&duel.FieldCard{
													Code: m.Code,
													Con:  mPlayer,
													Pos:  duel.PosFaceUpAttack,
												})
											})
										}
										chip.Children(func() {
											if m.Code > 0 && dc.App != nil && dc.App.Art != nil {
												ui.Image(dc.App.Art.Get(m.Code)).Fit(ui.Cover).Style(s.Width(14), s.Height(20), s.Radius(2), s.Shrink(0))
											}
											matLabel := m.Name
											if matLabel == "" && m.Code > 0 {
												matLabel = fmt.Sprintf("#%d", m.Code)
											}
											ui.Text(matLabel).Style(s.FontSize(10), s.TextColor(theme.InkSecondary), s.SingleLine(true))
										})
									}
								})
							})
						}
					})
				}
			})
		})
	})
}

func (dc *DuelController) renderLogTurnHeader(turn int, player int, st *duel.DuelState) {
	whoCol := s.Hex("#3FA982")
	whoTag := "YOUR TURN"
	if player == 1 {
		whoCol = s.Hex("#E06666")
		whoTag = "OPPONENT"
		if st != nil && st.PlayerNames[1] != "" {
			whoTag = strings.ToUpper(st.PlayerNames[1])
		}
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(4, 8),
		s.Radius(4),
		s.Background(theme.AccentSubtle),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorAccent.Alpha(0.55)),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Text(fmt.Sprintf("TURN %d", turn)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
		ui.Text(whoTag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(whoCol))
	})
}

func turnOwnerForTurn(entries []duel.LogEntry, turn int) int {
	for _, e := range entries {
		if e.Kind == duel.LogTurn && e.Turn == turn {
			return e.Player
		}
	}
	return 0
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

func cleanLogText(text string) string {
	t := strings.TrimSpace(text)
	t = strings.TrimPrefix(t, "[puzzle] ")
	return t
}

func matchesLogFilter(kind duel.LogKind, filter string) bool {
	if filter == "" || filter == "all" {
		return true
	}
	if kind == duel.LogTurn {
		return true
	}
	switch filter {
	case "chain":
		return kind == duel.LogChain || kind == duel.LogNegate
	case "summon":
		return kind == duel.LogSummon || kind == duel.LogAttack
	case "lp":
		return kind == duel.LogLP || kind == duel.LogAttack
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
	case duel.LogChain:
		return "CHAIN", theme.DuelViolet
	case duel.LogNegate:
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
	colP0 := s.Hex("#3FA982")
	colP1 := s.Hex("#E06666")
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
			ui.Text(fmt.Sprintf("%s: %d (%+d)", st.PlayerNames[0], st.LP[0], d0)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colP0), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%s: %d (%+d)", st.PlayerNames[1], st.LP[1], d1)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(colP1), s.SingleLine(true))
		})

		// GPU Line Chart
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(136),
			s.Shrink(0),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(6),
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
						s.Padding(3, 5),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(4),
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
