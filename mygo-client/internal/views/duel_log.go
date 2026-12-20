package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderStructuredPlayLog renders a filterable, scannable, clickable Play Log for live matches & replays.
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
					s.Padding(2, 7),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(4),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					dc.LogFilter.Set(flt.id)
				}).Children(func() {
					ui.Text(flt.label).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}
		})

		// Filter structured entries (keeping Turn dividers when filtering so context stays readable)
		entries := st.LogEntries
		var filtered []duel.LogEntry
		for _, e := range entries {
			if matchesLogFilter(e.Kind, curFilter) {
				filtered = append(filtered, e)
			}
		}
		if len(filtered) > 120 {
			filtered = filtered[len(filtered)-120:]
		}

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				if len(filtered) == 0 {
					ui.Text(dc.App.T("duel.log_empty")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
					return
				}

				for _, item := range filtered {
					ev := item
					switch ev.Kind {
					case duel.LogTurn:
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(4, 6),
							s.Background(theme.AccentSubtle),
							s.BorderWidth(1, 0, 1, 0),
							s.BorderColor(theme.ColorAccent),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
						).Children(func() {
							ui.Text(strings.ToUpper(ev.Text)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							whoCol := s.Hex("#3FA982")
							whoTag := "YOU"
							if ev.Player == 1 {
								whoCol = s.Hex("#E06666")
								whoTag = "OPP"
							}
							ui.Text(whoTag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(whoCol))
						})

					case duel.LogPhase:
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(1, 2)).Children(func() {
							ui.Box().Style(
								s.Padding(1, 5), s.Radius(3),
								s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
							).Children(func() {
								ui.Text(ev.Phase).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
							})
							ui.Text(ev.Text).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
						})

					default:
						badge, badgeCol := logKindBadge(ev.Kind, ev.Text)
						clickable := ev.CardCode > 0
						row := ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(3, 4),
							s.Radius(4),
							s.Align(s.Center),
							s.Gap(6),
							s.Hover(s.Background(theme.ColorSurface)),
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
							// Mini clickable card art thumbnail when a card is involved
							if ev.CardCode > 0 && dc.App != nil && dc.App.Art != nil {
								ui.Image(dc.App.Art.Get(ev.CardCode)).Fit(ui.Cover).Style(s.Width(20), s.Height(29), s.Radius(2), s.Shrink(0))
							}
							// Color-coded category badge
							ui.Box().Style(
								s.Width(36),
								s.Padding(1, 3),
								s.Radius(3),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1),
								s.BorderColor(badgeCol),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Shrink(0),
							).Children(func() {
								ui.Text(badge).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(badgeCol))
							})
							// Event description + turn/phase tag
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								txtCol := theme.TextPrimary
								if ev.Kind == duel.LogMove || ev.Kind == duel.LogSystem {
									txtCol = theme.TextSecondary
								}
								ui.Text(ev.Text).Style(s.FontSize(11), s.LineHeight(1.3), s.TextColor(txtCol))
								if ev.Turn > 0 {
									ui.Text(fmt.Sprintf("T%d · %s", ev.Turn, ev.Phase)).Style(s.FontSize(9), s.TextColor(theme.TextDim))
								}
							})
						})
					}
				}
			})
		})
	})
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

func logKindBadge(kind duel.LogKind, text string) (string, s.Color) {
	switch kind {
	case duel.LogSummon:
		return "SUM", s.Hex("#5B9BD5")
	case duel.LogChain:
		return "CL", theme.DuelViolet
	case duel.LogNegate:
		return "NEG", s.Hex("#E06666")
	case duel.LogAttack:
		return "ATK", s.Hex("#E07A5F")
	case duel.LogLP:
		if strings.Contains(text, "+") {
			return "+LP", s.Hex("#3FA982")
		}
		return "LP", s.Hex("#E06666")
	case duel.LogDraw:
		return "DRW", s.Hex("#3FA982")
	case duel.LogMove:
		return "MOV", theme.InkMuted
	default:
		return "SYS", theme.ColorAccent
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
			s.Height(148),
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

