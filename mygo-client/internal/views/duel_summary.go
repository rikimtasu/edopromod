package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (dc *DuelController) renderPostDuelSummary(st *duel.DuelState) {
	if st == nil {
		return
	}
	useJA := strings.HasPrefix(strings.ToLower(dc.App.SetLanguage.Get()), "ja")
	sum := duel.ComputeMatchSummary(st, useJA)

	outcomeText := dc.App.T("summary.draw")
	outcomeCol := theme.ColorAccent
	switch sum.Winner {
	case 0:
		outcomeText = dc.App.T("summary.victory")
		outcomeCol = s.Hex("#3FA982")
	case 1:
		outcomeText = dc.App.T("summary.defeat")
		outcomeCol = s.Hex("#E06666")
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		// Outcome + Win Reason + Turns + Played Time + Final LP Banner
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(outcomeCol),
			s.Radius(6),
			s.Padding(10, 12),
			s.Gap(8),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Box().Style(
						s.Padding(3, 10), s.Radius(4),
						s.Background(outcomeCol),
					).Children(func() {
						ui.Text(outcomeText).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorCanvas))
					})
					if sum.WinReasonText != "" {
						renderSmallPill(sum.WinReasonText, outcomeCol, outcomeCol.Alpha(0.14), outcomeCol.Alpha(0.5))
					}
					renderSmallPill(fmt.Sprintf("%d %s", sum.TotalTurns, dc.App.T("summary.turns")), theme.ColorInk, theme.ColorSurface, theme.ColorBorder)
					renderSmallPill("⏱ "+duel.FormatMatchDuration(sum.Duration), theme.ColorAccent, theme.AccentSubtle, theme.AccentBorder)
					if sum.MaxChain > 0 {
						renderSmallPill(fmt.Sprintf("Max CL%d", sum.MaxChain), psctCondColor, psctCondColor.Alpha(0.14), psctCondColor.Alpha(0.5))
					}
				})
				ui.Text(fmt.Sprintf("%s %d  —  %d %s",
					sum.Players[0].Name, sum.Players[0].FinalLP,
					sum.Players[1].FinalLP, sum.Players[1].Name,
				)).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
			})

			// Quick Board & Resource Snapshot Row
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(fmt.Sprintf("%s · Deck %d · Hand %d · GY %d · Ban %d · Min/Max LP %d/%d",
					sum.Players[0].Name, sum.Players[0].DeckLeft, sum.Players[0].HandLeft,
					sum.Players[0].GraveCount, sum.Players[0].BanishedCount,
					sum.Players[0].LowestLP, sum.Players[0].HighestLP,
				)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
				ui.Text(fmt.Sprintf("%s · Deck %d · Hand %d · GY %d · Ban %d · Min/Max LP %d/%d",
					sum.Players[1].Name, sum.Players[1].DeckLeft, sum.Players[1].HandLeft,
					sum.Players[1].GraveCount, sum.Players[1].BanishedCount,
					sum.Players[1].LowestLP, sum.Players[1].HighestLP,
				)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
			})
		})

		// Head-to-Head Stat Comparison
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(6),
			s.Padding(10, 12),
			s.Gap(6),
		).Children(func() {
			renderSummaryStatBar(dc.App.T("summary.damage"), sum.Players[0].DamageDealt, sum.Players[1].DamageDealt, s.Hex("#3FA982"), s.Hex("#E06666"))
			renderSummaryStatBar(dc.App.T("summary.summons"), sum.Players[0].Summons, sum.Players[1].Summons, theme.ColorAccent, s.Hex("#5B9BD5"))
			renderSummaryStatBar(dc.App.T("summary.chains"), sum.Players[0].Chains, sum.Players[1].Chains, s.Hex("#D98C3F"), s.Hex("#C85A8E"))
			renderSummaryStatBar(dc.App.T("summary.attacks"), sum.Players[0].Attacks, sum.Players[1].Attacks, s.Hex("#E06666"), theme.InkMuted)
			renderSummaryStatBar("Cards Drawn", sum.Players[0].Draws, sum.Players[1].Draws, psctCondColor, theme.CatLavender)
			renderSummaryStatBar("Graveyard", sum.Players[0].GraveCount, sum.Players[1].GraveCount, theme.CatTeal, theme.CatPeach)
			if sum.Players[0].Negates > 0 || sum.Players[1].Negates > 0 {
				renderSummaryStatBar(dc.App.T("summary.negates"), sum.Players[0].Negates, sum.Players[1].Negates, s.Hex("#5B9BD5"), s.Hex("#C85A8E"))
			}
		})

		// MVP Card Spotlight + Key Runner-Up Cards (click art to open full lightbox)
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
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(6),
				s.Padding(10),
				s.Align(s.Center),
				s.Gap(12),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(theme.ColorSurface)),
			).OnClick(func() {
				dc.SelectedCard.Set(&duel.FieldCard{Code: mvp.Code, Con: mvp.Player})
				dc.App.OpenCardArtLightbox(mvp.Code)
			}).Children(func() {
				ui.Image(dc.App.Art.Get(mvp.Code)).Fit(ui.Cover).Style(
					s.Width(54), s.Height(78), s.Radius(4), s.Shrink(0),
				)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						ui.Box().Style(
							s.Padding(2, 6), s.Radius(4), s.Background(theme.ColorAccent),
						).Children(func() {
							ui.Text("★ "+dc.App.T("summary.mvp")).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorCanvas))
						})
						ui.Box().Style(
							s.Padding(2, 6), s.Radius(4),
							s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(whoCol),
						).Children(func() {
							ui.Text(who).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(whoCol))
						})
					})
					ui.Text(mvp.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
					ui.Text(dc.formatMVPCardActions(mvp)).Style(s.FontSize(11), s.TextColor(theme.InkMuted), s.SingleLine(true))
				})
			})
		}

		if len(sum.TopCards) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(dc.App.T("summary.top_cards")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, tc := range sum.TopCards {
						card := tc
						ui.Row().Style(
							s.Grow(1), s.MinWidth(160),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
							s.Radius(5), s.Padding(5, 7),
							s.Align(s.Center), s.Gap(6),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.ColorAccent)),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: card.Code, Con: card.Player})
							dc.App.OpenCardArtLightbox(card.Code)
						}).Children(func() {
							ui.Image(dc.App.Art.Get(card.Code)).Fit(ui.Cover).Style(s.Width(26), s.Height(38), s.Radius(2), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
								ui.Text(card.Name).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
								ui.Text(dc.formatMVPCardActions(card)).Style(s.FontSize(9.5), s.TextColor(theme.InkMuted), s.SingleLine(true))
							})
						})
					}
				})
			})
		}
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
			ui.Text(fmt.Sprintf("%d", v0)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(col0))
			ui.Text(label).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
			ui.Text(fmt.Sprintf("%d", v1)).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(col1))
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(5), s.Radius(3), s.Overflow(s.Clip), s.Background(theme.ColorSurface)).Children(func() {
			if total == 0 {
				return
			}
			if v0 > 0 {
				ui.Box().Style(s.Grow(p0), s.Height(5), s.Background(col0))
			}
			if v1 > 0 {
				ui.Box().Style(s.Grow(1-p0), s.Height(5), s.Background(col1))
			}
		})
	})
}
