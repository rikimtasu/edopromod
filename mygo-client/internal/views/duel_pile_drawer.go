package views

import (
	"fmt"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (dc *DuelController) openLivePile(player int, zone duel.PileZone) {
	dc.PilePlayer.Set(player)
	dc.PileZone.Set(zone)
	dc.PileQuery.Set("")
	dc.PileType.Set("ALL")
	dc.PileModalOpen.Set(true)
}

func (dc *DuelController) openCustomPile(title string, cards []*duel.FieldCard) {
	dc.PileZone.Set(duel.PileZoneCustom)
	dc.PileModalTitle.Set(title)
	dc.PileModalCards.Set(cards)
	dc.PileQuery.Set("")
	dc.PileType.Set("ALL")
	dc.PileModalOpen.Set(true)
}

func (dc *DuelController) renderPileModal() {
	ui.Dialog(dc.PileModalOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(720),
			s.MaxHeight(640),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorAccent),
			s.Radius(10),
			s.Padding(16),
			s.Gap(10),
		)

		ui.Dynamic(func() {
			_ = dc.Version.Get()
			_ = dc.App.Art.Version.Get()
			_ = dc.App.SetUILang.Get()

			zone := dc.PileZone.Get()
			player := dc.PilePlayer.Get()
			query := dc.PileQuery.Get()
			typeFilter := dc.PileType.Get()
			preferOCG := dc.App.SetPreferOCG.Get()
			db := dc.App.GetDB()

			var st *duel.DuelState
			if dc.Session != nil {
				st = dc.Session.State
			}

			var rawCards []*duel.FieldCard
			title := dc.PileModalTitle.Get()
			if zone == duel.PileZoneCustom {
				rawCards = dc.PileModalCards.Get()
			} else {
				rawCards = duel.PileCards(st, player, zone)
				who := dc.App.T("pile.you")
				if player == 1 {
					who = dc.App.T("pile.opponent")
				}
				zLbl := dc.pileZoneLabel(zone)
				title = fmt.Sprintf("%s · %s (%d)", who, zLbl, len(rawCards))
			}

			filtered := duel.FilterPileCards(rawCards, db, query, typeFilter)

			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Button(dc.App.T("common.close")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
					dc.PileModalOpen.Set(false)
				}).KeyShortcuts(0, ui.KeyEscape)
			})

			// Live Player + Zone switcher strip
			if zone != duel.PileZoneCustom && st != nil {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					// Player toggle: You / Opponent
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						dc.renderPileTabBtn(dc.App.T("pile.you"), player == 0, func() { dc.PilePlayer.Set(0) })
						dc.renderPileTabBtn(dc.App.T("pile.opponent"), player == 1, func() { dc.PilePlayer.Set(1) })
					})
					// Zone tabs with live counts
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						gyLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.gy"), len(st.Grave[player]))
						banLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.banished"), len(st.Removed[player]))
						exLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.extra"), len(st.Extra[player]))
						dc.renderPileTabBtn(gyLbl, zone == duel.PileZoneGrave, func() { dc.PileZone.Set(duel.PileZoneGrave) })
						dc.renderPileTabBtn(banLbl, zone == duel.PileZoneRemoved, func() { dc.PileZone.Set(duel.PileZoneRemoved) })
						dc.renderPileTabBtn(exLbl, zone == duel.PileZoneExtra, func() { dc.PileZone.Set(duel.PileZoneExtra) })
					})
				})
			}

			// Search + Type Filter Bar
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.TextInput(dc.PileQuery).Placeholder(dc.App.T("pile.search_hint")).Style(s.Grow(1), s.MinWidth(180))
				dc.renderPileTypeBtn(dc.App.T("deck.all"), "ALL", typeFilter)
				dc.renderPileTypeBtn(dc.App.T("deck.monsters"), "MONSTER", typeFilter)
				dc.renderPileTypeBtn(dc.App.T("deck.spells"), "SPELL", typeFilter)
				dc.renderPileTypeBtn(dc.App.T("deck.traps"), "TRAP", typeFilter)
				ui.Text(fmt.Sprintf("%d / %d", len(filtered), len(rawCards))).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
			})

			// Body
			if len(rawCards) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(dc.App.T("pile.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
				})
				return
			}
			if len(filtered) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(dc.App.T("pile.no_matches")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
				})
				return
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(430)).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
					for i := len(filtered) - 1; i >= 0; i-- {
						card := filtered[i]
						bm := dc.App.Art.CardBack()
						cardName := dc.App.T("pile.facedown")
						if card.Code != 0 {
							bm = dc.App.Art.Get(card.Code)
							cardName = fmt.Sprintf("#%d", card.Code)
							if db != nil {
								if c := db.Cards[card.Code]; c != nil {
									if preferOCG && c.NameJA != "" {
										cardName = c.NameJA
									} else if c.Name != "" {
										cardName = c.Name
									}
								}
							}
						}
						isFaceDown := card.Code == 0 || (card.Pos&duel.PosFaceDown != 0)
						ui.Column().Style(
							s.Width(86),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(4),
							s.Gap(4),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.ColorAccent)),
						).OnClick(func() {
							dc.SelectedCard.Set(card)
							dc.PileModalOpen.Set(false)
						}).Children(func() {
							ui.Box().Style(
								s.Width(76), s.Height(110), s.Radius(4), s.Overflow(s.Clip),
								s.Direction(s.Stacked),
							).Children(func() {
								ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
								if isFaceDown {
									ui.Box().Style(
										s.Position(s.Absolute), s.Bottom(2), s.Left(2), s.Right(2),
										s.Background(theme.ColorCanvas.Alpha(0.85)),
										s.Radius(3), s.Padding(1, 3), s.Align(s.Center),
									).Children(func() {
										ui.Text(dc.App.T("pile.facedown")).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
									})
								}
							})
							ui.Text(cardName).Style(s.Width(s.Fill), s.FontSize(10), s.TextColor(theme.ColorInk), s.SingleLine(true))
						})
					}
				})
			})
		})
	})
}

func (dc *DuelController) pileZoneLabel(z duel.PileZone) string {
	switch z {
	case duel.PileZoneGrave:
		return dc.App.T("pile.gy")
	case duel.PileZoneRemoved:
		return dc.App.T("pile.banished")
	case duel.PileZoneExtra:
		return dc.App.T("pile.extra")
	default:
		return string(z)
	}
}

func (dc *DuelController) renderPileTabBtn(label string, active bool, onClick func()) {
	attrs := []s.Attr{
		s.Padding(4, 9),
		s.FontSize(11),
		s.Radius(4),
		s.BorderWidth(1),
	}
	if active {
		attrs = append(attrs, s.Background(theme.ColorAccent), s.BorderColor(theme.ColorAccent), s.TextColor(theme.ColorCanvas), s.FontWeight(s.Bold))
	} else {
		attrs = append(attrs, s.Background(theme.ColorCanvas), s.BorderColor(theme.ColorBorder), s.TextColor(theme.ColorInk))
	}
	ui.Button(label).Style(attrs...).OnClick(onClick)
}

func (dc *DuelController) renderPileTypeBtn(label, val, active string) {
	dc.renderPileTabBtn(label, val == active, func() {
		dc.PileType.Set(val)
	})
}
