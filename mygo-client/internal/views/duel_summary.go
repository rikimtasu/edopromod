package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A Solo match keeps the same opponent, even when game one used a random
// rival. Retry Same Hand and Play Again remain independent practice actions.
func (dc *DuelController) nextSoloGame(st *duel.DuelState) (DuelLaunchConfig, int, bool) {
	next := dc.LastConfig
	if dc.Session == nil || dc.Session.Mode != "solo" || st == nil || st.Winner < 0 || st.Winner > 2 || next.TowerFloor > 0 || (next.InjectOpponentHand && len(next.OpponentStartingHand) != 0) || next.DualControl || next.PassOnlyWall {
		return next, 0, false
	}
	if st.Winner < 2 {
		next.SoloWins[st.Winner]++
	}
	if next.SoloWins[0] >= 2 || next.SoloWins[1] >= 2 {
		return next, 0, false
	}
	player, bot, order, _, ok := dc.Session.SoloDealtDeal()
	if !ok {
		return next, 0, false
	}
	if next.soloMatchStart == nil {
		base := dc.LastConfig
		next.soloMatchStart = &base
	}
	if st.Winner == 0 {
		order = "second"
	} else if st.Winner == 1 {
		order = "first"
	}
	next.GoFirstMode = order
	next.soloResponses = st.SoloResponseHistory()
	next.PlayerDeck = player
	next.BotMode, next.BotArchetype, next.BotDeckPath = "deck", "", ""
	next.PlayerStartingHand, next.OpponentStartingHand = nil, nil
	next.RandomOpponent, next.NoShuffle, next.CasualAI, next.InjectOpponentHand = false, false, false, false
	var swaps int
	next.BotDeck, swaps = st.SideForNextGame(bot, 1, order == "second")
	if next.CPUvsCPU {
		p, n := st.SideForNextGame(player, 0, order == "first")
		next.PlayerDeck, swaps = p, swaps+n
	}
	return next, swaps, true
}

func (dc *DuelController) renderCPUReview(st *duel.DuelState) {
	sess := dc.Session
	if sess == nil || st == nil || (sess.Mode != "solo" && sess.Mode != "replay") {
		return
	}
	if sess.Mode == "solo" && dc.LastConfig.BotExplain {
		tel := sess.BotTelemetry()
		ui.Text(dc.App.Tf("solo.cpu_stats", tel.SidecarResponses, tel.FallbackResponses, tel.TacticalOverrides+tel.BattleReviewOverrides)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
	}
	next, swaps, canContinue := dc.nextSoloGame(st)
	if !st.CanLearnOpening() && !canContinue && dc.LastConfig.SoloWins == [2]int{} {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
		if canContinue || dc.LastConfig.SoloWins != [2]int{} {
			ui.Text(fmt.Sprintf("BO3 · %d – %d", next.SoloWins[0], next.SoloWins[1])).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccent))
			if canContinue {
				ui.Button(dc.App.Tf("solo.cpu_next", swaps)).OnClick(func() { dc.Start(next) })
			}
		}
		if st.CanLearnOpening() {
			ui.Button(dc.App.T("solo.learn_opening")).OnClick(func() {
				n, err := st.LearnOpening(dc.App.Root)
				if err != nil {
					dc.App.ShowToast(err.Error())
					return
				}
				dc.App.ShowToast(dc.App.Tf("solo.learned_opening", n))
			})
		}
	})
}

func (dc *DuelController) renderPostDuelSummary(st *duel.DuelState) {
	if st == nil {
		return
	}
	useJA := strings.HasPrefix(strings.ToLower(dc.App.SetLanguage.Get()), "ja")
	sum := duel.ComputeMatchSummary(st, useJA)

	outcomeText := dc.App.T("summary.draw")
	outcomeCol := theme.ColorAccent
	outcomeBg := theme.ColorAccent.Alpha(0.14)
	switch sum.Winner {
	case -1:
		outcomeText = dc.App.T("summary.no_result")
	case 0:
		outcomeText = dc.App.T("summary.victory")
		outcomeCol = s.Hex("#3FA982")
		outcomeBg = s.RGBA(63, 169, 130, 0.14)
	case 1:
		outcomeText = dc.App.T("summary.defeat")
		outcomeCol = s.Hex("#E06666")
		outcomeBg = s.RGBA(224, 102, 102, 0.14)
	}

	metaParts := []string{dc.App.Tf("duel.turn_fmt", sum.TotalTurns)}
	special := sum.Winner >= 0 && sum.WinReason >= 0x10
	if sum.WinReasonText != "" && !special {
		metaParts = append(metaParts, sum.WinReasonText)
	}
	if dur := duel.FormatMatchDuration(sum.Duration); dur != "" && dur != "00:00" {
		metaParts = append(metaParts, dur)
	}
	if sum.MaxChain > 0 {
		metaParts = append(metaParts, fmt.Sprintf("Max CL%d", sum.MaxChain))
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		compact := ui.Current().Size().Get().Width < 760
		direction := s.Horizontal
		if compact {
			direction = s.Vertical
		}
		ui.Row().Style(
			s.Direction(direction),
			s.Width(s.Fill),
			s.Background(outcomeBg),
			s.BorderWidth(1.5),
			s.BorderColor(outcomeCol.Alpha(0.75)),
			s.Radius(10),
			s.Padding(12, 16),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(12),
		).Children(func() {
			ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
				ui.Text(outcomeText).Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(outcomeCol), s.LetterSpacing(1.4))
				if special {
					ui.Text(sum.WinReasonText).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
				}
				ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary))
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.MaxWidth(s.Fill), s.Shrink(0)).Children(func() {
				p0Name := dc.App.DisplayPlayerName(sum.Players[0].Name, false)
				p1Name := dc.App.DisplayPlayerName(sum.Players[1].Name, true)
				ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
					ui.Text(p0Name).Style(s.MaxWidth(112), s.SingleLine(true), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
					ui.Text(fmt.Sprintf("%d LP", sum.Players[0].FinalLP)).Style(s.FontSize(24), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(theme.StatusEmerald))
				})
				ui.Text("vs").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
				ui.Column().Style(s.Align(s.Start), s.Gap(2)).Children(func() {
					ui.Text(p1Name).Style(s.MaxWidth(112), s.SingleLine(true), s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
					ui.Text(fmt.Sprintf("%d LP", sum.Players[1].FinalLP)).Style(s.FontSize(24), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(theme.DuelCrimson))
				})
			})
		})

		if compact && special && st.Turn == 0 {
			return
		}
		statsDir := s.Horizontal
		if compact {
			statsDir = s.Vertical
		}
		ui.Box().Style(s.Direction(statsDir), s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
			// Left Column: Head-to-Head Stats + Final Board Counts
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(10, 12),
				s.Gap(6),
			).Children(func() {
				renderSummaryStatBar(dc.App.T("summary.damage"), sum.Players[0].DamageDealt, sum.Players[1].DamageDealt, s.Hex("#3FA982"), s.Hex("#E06666"))
				renderSummaryStatBar(dc.App.T("summary.summons"), sum.Players[0].Summons, sum.Players[1].Summons, theme.ColorAccent, s.Hex("#5B9BD5"))
				renderSummaryStatBar(dc.App.T("summary.chains"), sum.Players[0].Chains, sum.Players[1].Chains, s.Hex("#D98C3F"), s.Hex("#C85A8E"))
				renderSummaryStatBar(dc.App.T("summary.attacks"), sum.Players[0].Attacks, sum.Players[1].Attacks, s.Hex("#E06666"), theme.InkMuted)
				renderSummaryStatBar("Draws", sum.Players[0].Draws, sum.Players[1].Draws, psctCondColor, theme.CatLavender)
				if sum.Players[0].Negates > 0 || sum.Players[1].Negates > 0 {
					renderSummaryStatBar(dc.App.T("summary.negates"), sum.Players[0].Negates, sum.Players[1].Negates, s.Hex("#5B9BD5"), s.Hex("#C85A8E"))
				}

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.ColorBorder))
				for p := 0; p < 2; p++ {
					pl := sum.Players[p]
					col := s.Hex("#3FA982")
					lbl := dc.App.T("pile.you")
					if p == 1 {
						col = s.Hex("#E06666")
						lbl = dc.App.T("pile.opponent")
					}
					deck, extra := fmt.Sprint(pl.DeckLeft), fmt.Sprint(pl.ExtraLeft)
					if st.ReplayMissingSetup {
						deck, extra = "?", "?"
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Text(lbl).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(col))
						ui.Text(fmt.Sprintf("Deck %s · EX %s · Hand %d · GY %d · Ban %d",
							deck, extra, pl.HandLeft, pl.GraveCount, pl.BanishedCount,
						)).Style(s.FontSize(13.5), s.TextColor(theme.InkSecondary))
					})
				}
			})

			// Right Column: Match MVP + Top Key Cards (up to 3 compact rows)
			if sum.MVP != nil || len(sum.TopCards) > 0 {
				ui.Column().Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(8),
					s.Padding(10, 12),
					s.Gap(6),
				).Children(func() {
					if sum.MVP != nil {
						mvp := *sum.MVP
						who := dc.App.T("pile.you")
						whoCol := s.Hex("#3FA982")
						if mvp.Player == 1 {
							who = dc.App.T("pile.opponent")
							whoCol = s.Hex("#E06666")
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorAccent.Alpha(0.75)),
							s.Radius(6),
							s.Padding(6, 8),
							s.Align(s.Center),
							s.Gap(10),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: mvp.Code, Con: mvp.Player})
							dc.App.OpenCardArtLightbox(mvp.Code)
						}).Children(func() {
							ui.Image(dc.App.Art.Get(mvp.Code)).Fit(ui.Cover).Style(s.Width(48), s.Height(70), s.Radius(4), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text("★ "+dc.App.T("summary.mvp")).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
									ui.Text("· "+who).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(whoCol))
								})
								ui.Text(mvp.Name).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
								ui.Text(dc.formatMVPCardActions(mvp)).Style(s.FontSize(13.5), s.TextColor(theme.TextSecondary), s.SingleLine(true))
							})
						})
					}

					// Compact Key Cards list (max 3 so the modal never needs to scroll)
					shown := 0
					for _, tc := range sum.TopCards {
						if sum.MVP != nil && tc.Code == sum.MVP.Code && tc.Player == sum.MVP.Player {
							continue
						}
						if shown >= 3 {
							break
						}
						shown++
						card := tc
						who := dc.App.T("pile.you")
						whoCol := s.Hex("#3FA982")
						if card.Player == 1 {
							who = dc.App.T("pile.opponent")
							whoCol = s.Hex("#E06666")
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(4, 8),
							s.Align(s.Center),
							s.Gap(8),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.ColorAccent)),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: card.Code, Con: card.Player})
							dc.App.OpenCardArtLightbox(card.Code)
						}).Children(func() {
							ui.Image(dc.App.Art.Get(card.Code)).Fit(ui.Cover).Style(s.Width(36), s.Height(52), s.Radius(3), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									ui.Text(card.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
									ui.Text(who).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(whoCol), s.Shrink(0))
								})
								ui.Text(dc.formatMVPCardActions(card)).Style(s.FontSize(13), s.TextColor(theme.InkSecondary), s.SingleLine(true))
							})
						})
					}
				})
			}
		})
	})
}

func (dc *DuelController) formatMVPCardActions(c duel.MVPCardStat) string {
	var parts []string
	if c.Summons > 0 {
		parts = append(parts, fmt.Sprintf("%dx %s", c.Summons, dc.App.T("summary.summons")))
	}
	if c.Chains > 0 {
		parts = append(parts, fmt.Sprintf("%dx %s", c.Chains, dc.App.T("summary.chains")))
	}
	if c.Negates > 0 {
		parts = append(parts, fmt.Sprintf("%dx %s", c.Negates, dc.App.T("summary.negates")))
	}
	if c.Attacks > 0 {
		parts = append(parts, fmt.Sprintf("%dx %s", c.Attacks, dc.App.T("summary.attacks")))
	}
	return strings.Join(parts, " · ")
}

func renderSummaryStatBar(label string, v0, v1 int, col0, col1 s.Color) {
	total := v0 + v1
	p0 := float32(0.5)
	if total > 0 {
		p0 = float32(v0) / float32(total)
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(fmt.Sprintf("%d", v0)).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(col0))
			ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
			ui.Text(fmt.Sprintf("%d", v1)).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(col1))
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Background(theme.ColorSurface)).Children(func() {
			if total == 0 {
				return
			}
			if v0 > 0 {
				ui.Box().Style(s.Grow(p0), s.Height(6), s.Background(col0))
			}
			if v1 > 0 {
				ui.Box().Style(s.Grow(1-p0), s.Height(6), s.Background(col1))
			}
		})
	})
}
