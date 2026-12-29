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
		styleDuelDialog(panel, 816)
		sz := ui.Current().Size().Get()
		compact := sz.Width < 620
		availableW := min32(816, sz.Width-24) - 54
		cols := max(2, min(6, int((availableW+10)/110)))
		tileW := (availableW+10)/float32(cols) - 10
		artW := min32(108, tileW-18)
		listH := min32(460, sz.Height-216)
		if compact {
			listH = min32(450, sz.Height-320)
		}

		ui.Dynamic(func() {
			_ = dc.Version.Get()
			_ = dc.App.Art.Version.Get()
			_ = dc.App.SetUILang.Get()

			zone := dc.PileZone.Get()
			player := dc.PilePlayer.Get()
			query := dc.PileQuery.Get()
			typeFilter := dc.PileType.Get()
			lang := dc.App.SetLanguage.Get()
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

			// Order newest-first, pinning any cards with live Activatable / Special Summon actions right at the top!
			var playableCards, otherCards []*duel.FieldCard
			for i := len(filtered) - 1; i >= 0; i-- {
				fc := filtered[i]
				if fc == nil {
					continue
				}
				if st != nil && len(st.ActionsForCard(fc.Con, fc.Loc, fc.Seq)) > 0 {
					playableCards = append(playableCards, fc)
				} else {
					otherCards = append(otherCards, fc)
				}
			}
			ordered := append(playableCards, otherCards...)

			// Header
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				duelDialogHeading(theme.IconLayers, title, theme.ColorAccentBright)
				if len(playableCards) > 0 && !compact {
					renderSmallPill(fmt.Sprintf("%d playable", len(playableCards)), theme.DuelEmerald, theme.DuelEmerald.Alpha(0.1), theme.DuelEmerald.Alpha(0.3))
				}
				ui.Button(dc.App.T("common.close")).Style(s.Shrink(0), s.Padding(6, 12), s.FontSize(theme.TypeSM)).OnClick(func() {
					dc.PileModalOpen.Set(false)
				}).KeyShortcuts(0, ui.KeyEscape)
			})

			// Live Player + Zone switcher strip
			if zone != duel.PileZoneCustom && st != nil {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						dc.renderPileTabBtn(dc.App.T("pile.you"), player == 0, func() { dc.PilePlayer.Set(0) })
						dc.renderPileTabBtn(dc.App.T("pile.opponent"), player == 1, func() { dc.PilePlayer.Set(1) })
					})
					ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(4)).Children(func() {
						gyAct := len(st.ActionsForLoc(player, duel.LocGrave))
						banAct := len(st.ActionsForLoc(player, duel.LocRemoved))
						exAct := len(st.ActionsForLoc(player, duel.LocExtra))
						gyLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.gy"), len(st.Grave[player]))
						if gyAct > 0 {
							gyLbl = "⚡ " + gyLbl
						}
						banLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.banished"), len(st.Removed[player]))
						if banAct > 0 {
							banLbl = "⚡ " + banLbl
						}
						exLbl := fmt.Sprintf("%s (%d)", dc.App.T("pile.extra"), len(st.Extra[player]))
						if exAct > 0 {
							exLbl = "⚡ " + exLbl
						}
						dc.renderPileTabBtn(gyLbl, zone == duel.PileZoneGrave, func() { dc.PileZone.Set(duel.PileZoneGrave) })
						dc.renderPileTabBtn(banLbl, zone == duel.PileZoneRemoved, func() { dc.PileZone.Set(duel.PileZoneRemoved) })
						dc.renderPileTabBtn(exLbl, zone == duel.PileZoneExtra, func() { dc.PileZone.Set(duel.PileZoneExtra) })
					})
				})
			}

			// Search + Type Filter Bar
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				search := ui.TextInput(dc.PileQuery).Placeholder(dc.App.T("pile.search_hint")).Style(s.Grow(1), s.MinWidth(180))
				if compact {
					search.Style(s.Width(s.Fill))
				}
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Wrap(true)).Children(func() {
					dc.renderPileTypeBtn("All", "ALL", typeFilter)
					dc.renderPileTypeBtn("Monsters", "MONSTER", typeFilter)
					dc.renderPileTypeBtn("Spells", "SPELL", typeFilter)
					dc.renderPileTypeBtn("Traps", "TRAP", typeFilter)
				})
				if len(ordered) != len(rawCards) {
					ui.Text(fmt.Sprintf("%d / %d", len(ordered), len(rawCards))).Style(s.FontSize(12), s.TextColor(theme.TextSecondary))
				}
			})

			// Body
			if len(rawCards) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(theme.IconCards).Style(s.Width(30), s.Height(30), s.TextColor(theme.InkMuted), s.MarginBottom(10))
					ui.Text(dc.App.T("pile.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextSecondary))
				})
				return
			}
			if len(ordered) == 0 {
				ui.Box().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(dc.App.T("pile.no_matches")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextSecondary))
					ui.Button(dc.App.T("duel.pile_clear_filters")).Style(s.MarginTop(10), s.Padding(6, 12), s.FontSize(12)).OnClick(func() {
						dc.PileQuery.Set("")
						dc.PileType.Set("ALL")
					})
				})
				return
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(max32(90, listH)), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10)).Children(func() {
					for _, fc := range ordered {
						card := fc
						var actions []duel.ActionOption
						if st != nil {
							actions = st.ActionsForCard(card.Con, card.Loc, card.Seq)
						}
						isHidden := card.Code == 0 || (st != nil && !st.IsCardVisibleToLocal(card.Con, card.Loc, card.Seq, card.Pos))
						bm := dc.App.Art.CardBackForPlayer(card.Con)
						cardName := dc.App.T("pile.facedown")
						if !isHidden {
							bm = dc.App.Art.Get(card.Code)
							cardName = fmt.Sprintf("#%d", card.Code)
							if db != nil {
								if c := db.Cards[card.Code]; c != nil {
									if dn := c.DisplayName(lang); dn != "" {
										cardName = dn
									}
								}
							}
						}
						isFaceDown := isHidden || (card.Pos&duel.PosFaceDown != 0)
						borderCol := theme.ColorBorder
						bgCol := theme.ColorCanvas
						bw := float32(1)
						if len(actions) > 0 {
							borderCol = theme.MillenniumGoldBright
							bgCol = s.RGBA(48, 38, 20, 0.72)
							bw = 2
						}
						ui.Column().Style(
							s.Width(tileW),
							s.Background(bgCol),
							s.BorderWidth(bw),
							s.BorderColor(borderCol),
							s.Radius(7),
							s.Padding(6),
							s.Gap(5),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.MillenniumGoldBright), s.Background(theme.ColorSurfaceHover)),
						).OnHover(func(in bool) {
							if in && !isHidden {
								dc.SelectedCard.Set(card)
							}
						}).OnClick(func() {
							if !isHidden {
								dc.SelectedCard.Set(card)
							}
							if len(actions) == 1 && st != nil {
								dc.PileModalOpen.Set(false)
								dc.executeAction(st, actions[0])
								return
							}
							if len(actions) == 0 && !isHidden {
								dc.App.OpenCardArtLightbox(card.Code)
							}
						}).Children(func() {
							ui.Box().Style(
								s.Width(artW), s.Height(artW*86/59), s.Radius(4), s.Overflow(s.Clip),
								s.Direction(s.Stacked),
							).Children(func() {
								ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
								if !isHidden && card.NotProperlySummoned {
									ui.Box().Style(
										s.Position(s.Absolute), s.Top(2), s.Left(2),
										s.Background(s.RGBA(180, 48, 36, 0.94)),
										s.Radius(3), s.Padding(1, 4),
									).Children(func() {
										ui.Text("NO REBORN").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
									})
								} else if !isHidden && card.Disabled {
									ui.Box().Style(
										s.Position(s.Absolute), s.Top(2), s.Left(2),
										s.Background(s.RGBA(185, 28, 28, 0.94)),
										s.Radius(3), s.Padding(1, 4),
									).Children(func() {
										ui.Text("NEG").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
									})
								}
								if isFaceDown {
									bgFD := theme.ColorCanvas.Alpha(0.85)
									txtFD := dc.App.T("pile.facedown")
									fgFD := theme.InkMuted
									if card.Loc == duel.LocRemoved {
										bgFD = s.RGBA(88, 42, 148, 0.94)
										txtFD = "FD BANISHED"
										fgFD = theme.TextPrimary
									}
									ui.Box().Style(
										s.Position(s.Absolute), s.Bottom(2), s.Left(2), s.Right(2),
										s.Background(bgFD),
										s.Radius(3), s.Padding(1, 3), s.Align(s.Center),
									).Children(func() {
										ui.Text(txtFD).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(fgFD))
									})
								}
							})
							ui.Text(cardName).Style(s.Width(s.Fill), s.Height(30), s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.MaxLines(2), s.TextAlign(s.Center))
							// Direct 1-click Activate / Special Summon buttons right on playable GY/Extra/Banished cards!
							if len(actions) > 0 && st != nil {
								for _, act := range actions {
									a := act
									lbl := shortActionLabel(a.Label)
									if len(actions) > 1 && len(a.Label) <= 16 {
										lbl = a.Label
									}
									ui.PrimaryButton(lbl).Style(s.Width(s.Fill), s.Padding(3, 5), s.FontSize(10)).OnClick(func() {
										dc.PileModalOpen.Set(false)
										dc.executeAction(st, a)
									})
								}
							}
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
		s.Padding(5, 11),
		s.FontSize(11.5),
		s.Radius(5),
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
