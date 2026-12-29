package views

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"
)

// Semantic flat accents tuned to Catppuccin Mocha (soft pastel contrast, easy on the eyes).
var (
	psctCondColor  = theme.CatBlue     // Condition (:)
	psctCostColor  = theme.CatYellow   // Cost / Target (;)
	psctEffColor   = theme.CatGreen    // Effect / Resolution
	psctQuickColor = theme.CatPeach    // Quick Effect badge
	psctHOPTColor  = theme.CatMauve    // HOPT / Restriction badge
	psctMatColor   = theme.CatLavender // Summoning Materials badge

	frameNormal   = s.Hex("#F9E2AF") // Yellow
	frameEffect   = s.Hex("#FAB387") // Peach
	frameRitual   = s.Hex("#89B4FA") // Blue
	frameFusion   = s.Hex("#CBA6F7") // Mauve
	frameSynchro  = s.Hex("#CDD6F4") // Text
	frameXyz      = s.Hex("#9399B2") // Overlay2
	frameLink     = s.Hex("#74C7EC") // Sapphire
	framePendulum = s.Hex("#94E2D5") // Teal
	frameSpell    = s.Hex("#94E2D5") // Teal
	frameTrap     = s.Hex("#F5C2E7") // Pink
)

func cardFrameAccent(cardType uint32) s.Color {
	switch {
	case cardType&data.TypeSpell != 0:
		return frameSpell
	case cardType&data.TypeTrap != 0:
		return frameTrap
	case cardType&data.TypeLink != 0:
		return frameLink
	case cardType&data.TypeXyz != 0:
		return frameXyz
	case cardType&data.TypeSynchro != 0:
		return frameSynchro
	case cardType&data.TypeFusion != 0:
		return frameFusion
	case cardType&data.TypeRitual != 0:
		return frameRitual
	case cardType&data.TypeEffect != 0:
		return frameEffect
	case cardType&data.TypeNormal != 0:
		return frameNormal
	default:
		return theme.ColorAccent
	}
}

func attributeAccent(attr uint32) s.Color {
	switch attr {
	case data.AttrDark:
		return s.Hex("#9B6BC9")
	case data.AttrLight:
		return s.Hex("#E5BC61")
	case data.AttrFire:
		return s.Hex("#E06C53")
	case data.AttrWater:
		return s.Hex("#4FA3D1")
	case data.AttrWind:
		return s.Hex("#4DB68B")
	case data.AttrEarth:
		return s.Hex("#C69760")
	case data.AttrDivine:
		return s.Hex("#F0C85A")
	default:
		return theme.InkSecondary
	}
}

// renderCardFrameBar draws a crisp flat 3px card-frame indicator (dual-split for Pendulum).
func renderCardFrameBar(card *data.Card) {
	primary := cardFrameAccent(card.Type)
	if card.IsPendulum() {
		ui.Row().Style(s.Width(s.Fill), s.Height(3), s.Shrink(0), s.Gap(0)).Children(func() {
			ui.Box().Style(s.Grow(1), s.Height(3), s.Background(primary))
			ui.Box().Style(s.Grow(1), s.Height(3), s.Background(framePendulum))
		})
		return
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(primary), s.Shrink(0))
}

// renderLinkMarkerGrid paints a crisp 3x3 directional Link Arrow diagram for Link Monsters.
func renderLinkMarkerGrid(markers uint32, linkRating uint32, size float32) {
	ui.Box().Style(
		s.Width(size),
		s.Height(size),
		s.Shrink(0),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(4),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Draw(func(p *ui.Painter, bounds ui.Rect) {
		cellW := bounds.W / 3
		cellH := bounds.H / 3

		type dirSpec struct {
			bit uint32
			col int
			row int
			ang float64 // pointing angle in radians
		}
		dirs := []dirSpec{
			{data.LinkTL, 0, 0, -3 * math.Pi / 4},
			{data.LinkT, 1, 0, -math.Pi / 2},
			{data.LinkTR, 2, 0, -math.Pi / 4},
			{data.LinkL, 0, 1, math.Pi},
			{data.LinkR, 2, 1, 0},
			{data.LinkBL, 0, 2, 3 * math.Pi / 4},
			{data.LinkB, 1, 2, math.Pi / 2},
			{data.LinkBR, 2, 2, math.Pi / 4},
		}

		for _, d := range dirs {
			cx := bounds.X + (float32(d.col)+0.5)*cellW
			cy := bounds.Y + (float32(d.row)+0.5)*cellH
			active := markers&d.bit != 0
			if !active {
				p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 1.5, W: 3, H: 3}, theme.ColorBorder, 1.5)
				continue
			}
			// Directional triangle arrow pointing along d.ang
			rTip := minf(cellW, cellH) * 0.36
			rBase := minf(cellW, cellH) * 0.24
			tipX := cx + float32(math.Cos(d.ang))*rTip
			tipY := cy + float32(math.Sin(d.ang))*rTip
			leftX := cx + float32(math.Cos(d.ang+2.35))*rBase
			leftY := cy + float32(math.Sin(d.ang+2.35))*rBase
			rightX := cx + float32(math.Cos(d.ang-2.35))*rBase
			rightY := cy + float32(math.Sin(d.ang-2.35))*rBase

			var tri ui.Path
			tri.MoveTo(tipX, tipY)
			tri.LineTo(leftX, leftY)
			tri.LineTo(rightX, rightY)
			tri.Close()
			p.FillPath(&tri, theme.ColorAccent)
		}

		// Center core highlight
		centerRect := ui.Rect{
			X: bounds.X + cellW + 2,
			Y: bounds.Y + cellH + 2,
			W: cellW - 4,
			H: cellH - 4,
		}
		p.Fill(centerRect, frameLink.Alpha(0.28), 3)
	}).Children(func() {
		ui.Text(fmt.Sprintf("%d", linkRating)).Style(
			s.FontSize(maxf(9, size*0.2)),
			s.FontWeight(s.Bold),
			s.TextColor(theme.ColorInk),
		)
	})
}

func renderSmallPill(text string, fg s.Color, bg s.Color, border s.Color) {
	bw := float32(0)
	if border.A > 0 {
		bw = 1
	}
	ui.Box().Style(
		s.Background(bg),
		s.BorderWidth(bw),
		s.BorderColor(border),
		s.Radius(2),
		s.Padding(2, 6),
		s.Shrink(0),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.MaxLines(1))
	})
}

// renderUpgradedCardInspector renders the full YGOCardCompiler-inspired Deck Studio card inspector.
func (a *App) renderUpgradedCardInspector(fullWidth bool) {
	colW := s.Width(304)
	borderR := s.BorderWidth(1)
	radius := s.Radius(4)
	if fullWidth {
		colW = s.Width(s.Fill)
		borderR = s.BorderWidth(0)
		radius = s.Radius(0)
	}
	ui.Column().Style(
		colW,
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.ColorSurface),
		borderR, radius, s.Overflow(s.Clip),
		s.BorderColor(theme.ColorBorder),
		s.Padding(0),
		s.Gap(0),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.SetUILang.Get()
			psctMode := a.InspectorPSCT.Get()
			readerMode := a.InspectorReader != nil && a.InspectorReader.Get()
			rulingsMode := a.InspectorRulings != nil && a.InspectorRulings.Get()
			card := a.InspectedCard.Get()
			if card == nil {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(theme.Sp5), s.Gap(theme.Sp2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(theme.IconCards).Style(s.Width(28), s.Height(28), s.TextColor(theme.ColorAccentBright))
					ui.Text(a.T("deck.tab_inspect")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
					ui.Text(a.T("deck.inspect_empty")).Style(s.MaxWidth(260), s.TextAlign(s.Center), s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
				})
				return
			}

			frameCol := cardFrameAccent(card.Type)
			cardID := card.ID
			db := a.GetDB()
			lim := 3
			if db != nil {
				if bl := db.BanlistByName(a.SelectedBanlist.Get()); bl != nil {
					lim = bl.LimitOf(card)
				}
			}
			analysis := data.AnalyzeCard(card, db)

			// 1. Frame-colored top bar (dual-split for Pendulum)
			renderCardFrameBar(card)

			// 2. Scrollable inspector body sized so even Endymion's full text fits on one screen
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp3), s.Gap(theme.Sp2)).Children(func() {
					header, align, artWidth := ui.Row, s.Start, float32(96)
					if !fullWidth {
						header, align, artWidth = ui.Column, s.Center, min32(144, ui.Current().Size().Get().Height*.16)
					}
					header().Style(s.Width(s.Fill), s.Align(align), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(
							s.Direction(s.Stacked),
							s.Shrink(0),
						).Children(func() {
							ui.Box().Style(
								s.BorderWidth(1.5),
								s.BorderColor(frameCol.Alpha(0.85)),
								s.Radius(3),
								s.Padding(3),
								s.Background(theme.ColorCanvas),
								s.Cursor(s.CursorPointer),
								s.Hover(s.BorderColor(theme.ColorAccent)),
							).DrawOver(func(p *ui.Painter, r ui.Rect) {
								theme.PaintCornerBrackets(p, r, 9, 1.4, frameCol)
							}).OnClick(func() {
								a.OpenCardArtLightbox(cardID)
							}).Children(func() {
								// Reuse the already-cached crisp 261x380 card bitmap for the 144x210
								// inspector preview (instant click, zero HD re-decode or UI mipmap halving);
								// clicking opens the 1024px HD lightbox.
								ui.Image(func() ui.ImageSource {
									_ = a.Art.Version.Get()
									return a.Art.Get(cardID)
								}).Fit(a.cardArtFit()).Style(s.Width(artWidth), s.Height(artWidth*86/59), s.Radius(4))
							})
							if lim < 3 {
								ui.Box().Style(s.Position(s.Absolute), s.Left(5), s.Top(5)).Children(func() {
									renderBanBadge(lim, 22)
								})
							}
						})

						details := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5))
						if !fullWidth {
							details = details.Style(s.Grow(0), s.Width(s.Fill))
						}
						details.Children(func() {
							ui.Text(card.Name).Style(
								s.FontSize(17.5),
								s.FontWeight(s.Bold),
								s.TextColor(theme.ColorInk),
								s.MaxLines(2),
								s.LineHeight(1.15),
							)
							if a.shouldShowCNTools() {
								if cnParts := func() string {
									var ps []string
									if card.NameCNNw != "" {
										ps = append(ps, "NW: "+card.NameCNNw)
									}
									if card.NameCNOfficial != "" && card.NameCNOfficial != card.NameCNNw {
										ps = append(ps, "简中: "+card.NameCNOfficial)
									}
									if card.NameCNMD != "" && card.NameCNMD != card.NameCNNw && card.NameCNMD != card.NameCNOfficial {
										ps = append(ps, "MD: "+card.NameCNMD)
									}
									return strings.Join(ps, " · ")
								}(); cnParts != "" {
									ui.Text(cnParts).Style(s.FontSize(11), s.TextColor(theme.InkSecondary), s.MaxLines(1))
								}
							}

							// Attribute + Kind/Race + Scale + Banlist status pills
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
								if card.IsMonster() {
									if attr := card.AttributeName(); attr != "" {
										ac := attributeAccent(card.Attribute)
										renderSmallPill(attr, ac, ac.Alpha(0.14), ac.Alpha(0.55))
									}
									if race := card.RaceName(); race != "" {
										renderSmallPill(race, theme.ColorInk, theme.ColorCanvas, theme.ColorBorder)
									}
									for _, b := range card.TypeBadges() {
										renderSmallPill(b, theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
									}
								} else {
									renderSmallPill(card.PrimaryKind(), frameCol, frameCol.Alpha(0.16), frameCol.Alpha(0.6))
								}
								if card.IsPendulum() {
									renderSmallPill(fmt.Sprintf("%s %d/%d", a.T("card.scale"), card.LScale(), card.RScale()), framePendulum, framePendulum.Alpha(0.16), framePendulum.Alpha(0.7))
								}
								if card.IsLegend() {
									renderSmallPill("LEGEND", theme.MillenniumGoldBright, s.RGBA(229, 188, 97, 0.22), theme.MillenniumGold)
								}
								if card.IsMaximum() {
									maxCol := s.Hex("#FF8A2B")
									renderSmallPill("MAXIMUM", maxCol, maxCol.Alpha(0.18), maxCol.Alpha(0.72))
								}
								if lim < 3 {
									banLabel := a.T("card.ban_semi")
									if lim == 0 {
										banLabel = a.T("card.ban_forbidden")
									} else if lim == 1 {
										banLabel = a.T("card.ban_limited")
									}
									renderSmallPill(banLabel, psctQuickColor, psctQuickColor.Alpha(0.16), psctQuickColor.Alpha(0.6))
								}
								if opt := duel.ExtractCardOPTKind(card); opt != "" {
									renderSmallPill(opt, psctHOPTColor, psctHOPTColor.Alpha(0.16), psctHOPTColor.Alpha(0.6))
								}
							})

							// Stat strip (Level/Rank/Link + ATK/DEF) + optional compact Link arrow diagram
							if card.IsMonster() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
									if card.IsLink() {
										renderLinkMarkerGrid(card.LinkMarkers(), card.Level(), 40)
									}
									ui.Row().Style(
										s.Grow(1), s.Align(s.Center), s.Justify(s.SpaceBetween),
										s.Background(theme.ColorSurfaceRaised), s.Radius(6), s.Padding(5, 9),
									).Children(func() {
										if card.IsLink() {
											ui.Text(fmt.Sprintf("LINK-%d", card.Level())).Style(s.Font(theme.UIFontMono), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(frameLink))
											ui.Text(fmt.Sprintf("ATK %s", formatCardStat(card.ATK))).Style(s.Font(theme.UIFontMono), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
										} else {
											star := "★"
											if card.IsXyz() {
												star = "☆"
											}
											ui.Text(fmt.Sprintf("%s %d", star, card.Level())).Style(s.Font(theme.UIFontMono), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
											ui.Text(fmt.Sprintf("ATK %s / DEF %s", formatCardStat(card.ATK), formatCardStat(card.DEF))).Style(s.Font(theme.UIFontMono), s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
										}
									})
								})
							}

							// Key Card & Favorite/Staple Star Toggles
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
								if !a.SetHidePasscodes.Get() {
									ui.Text(fmt.Sprintf("[%08d] · %s", card.ID, card.ScopeLabel())).Style(s.FontSize(11.5), s.TextColor(theme.InkMuted))
								} else {
									ui.Text(card.ScopeLabel()).Style(s.FontSize(11.5), s.TextColor(theme.InkMuted))
								}
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									cardID := card.ID
									cardName := card.Name
									deckName := a.SelectedDeck.Get()
									if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
										deckName = d.Name
									}
									if deckName != "" {
										org := a.DeckOrganizer.Get()
										isKey := org != nil && org.GetMeta(deckName).KeyCard == cardID
										keyLbl := "◇ " + a.T("deck.key_card")
										keyCol := theme.InkMuted
										if isKey {
											keyLbl = "◆ " + a.T("deck.key_card")
											keyCol = theme.ColorAccent
										}
										ui.Text(keyLbl).Style(
											s.FontSize(12), s.FontWeight(s.Bold),
											s.TextColor(keyCol), s.Cursor(s.CursorPointer),
										).OnClick(func() {
											o := a.DeckOrganizer.Get()
											if o == nil {
												o = data.NewDeckOrganizer()
											}
											if o.ToggleKeyCard(deckName, cardID) {
												a.ShowToast(a.Tf("deck.key_card_set", cardName))
											} else {
												a.ShowToast(a.T("deck.key_card_cleared"))
											}
											a.saveDeckOrganizer(o)
										})
										if card.IsMonster() {
											isBoss := org != nil && org.GetMeta(deckName).BossCardCode == cardID && org.GetMeta(deckName).BossBGMPath != ""
											bossLbl := "♪ Boss BGM"
											bossCol := theme.InkMuted
											if isBoss {
												bossLbl = "♪ Boss ✓"
												bossCol = theme.DuelViolet
											}
											ui.Text(bossLbl).Style(
												s.FontSize(11.5), s.FontWeight(s.Bold),
												s.TextColor(bossCol), s.Cursor(s.CursorPointer),
											).OnClick(func() {
												a.cycleDeckBossBGM(deckName, cardID)
											})
										}
									}

									favs := a.FavoriteCards.Get()
									isFav := favs[cardID]
									starLbl := "☆ " + a.T("deck.staple_add")
									starCol := theme.InkMuted
									if isFav {
										starLbl = "★ " + a.T("deck.staples")
										starCol = theme.ColorAccent
									}
									ui.Text(starLbl).Style(
										s.FontSize(12), s.FontWeight(s.Bold),
										s.TextColor(starCol), s.Cursor(s.CursorPointer),
									).OnClick(func() {
										_, updated, err := data.ToggleFavorite(a.Root, cardID)
										if err == nil {
											a.FavoriteCards.Set(updated)
										}
									})
								})
							})

							// Quick Deck Add/Remove Action Strip (always accessible with a single left-click)
							ui.Dynamic(func() {
								_ = a.DeckVersion.Get()
								cardID := card.ID
								addLbl := "+ Main"
								if card.IsExtra() {
									addLbl = "+ Extra"
								}
								cnt := 0
								if d := a.CurrentDeck.Get(); d != nil {
									cnt = d.CountCopies(a.GetDB(), cardID)
								}
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
									ui.Button(addLbl).Style(s.Grow(1), s.Padding(3, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
										a.addCardToDeck(cardID, false)
									})
									ui.Button("+ Side").Style(s.Grow(1), s.Padding(3, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
										a.addCardToDeck(cardID, true)
									})
									if cnt > 0 {
										ui.Button(fmt.Sprintf("- Remove (×%d)", cnt)).Style(s.Grow(1), s.Padding(3, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.removeOneCopyFromDeck(cardID)
										})
									}
								})
							})
						})
					})

					ui.Divider()

					// Alternate artworks switcher (shown whenever card has 2+ same-name prints)
					a.renderAlternateArtsStrip(card, false)

					// PSCT / Reader / Raw / Rulings Header + Clause Legend
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(4)).Children(func() {
						if rulingsMode {
							ui.Text(a.T("card.rulings")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						} else if psctMode && !readerMode {
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								renderLegendDot(a.T("card.condition"), psctCondColor)
								renderLegendDot(a.T("card.cost"), psctCostColor)
								renderLegendDot(a.T("card.effect"), psctEffColor)
							})
						} else if readerMode {
							ui.Text(a.T("card.reader")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
						} else {
							ui.Text(a.T("card.raw")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
						}

						ui.Row().Style(s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(4), s.Padding(2), s.Gap(2), s.Shrink(0)).Children(func() {
							renderModeChip(a.T("card.psct"), psctMode && !readerMode && !rulingsMode, func() {
								a.InspectorPSCT.Set(true)
								if a.InspectorReader != nil {
									a.InspectorReader.Set(false)
								}
								if a.InspectorRulings != nil {
									a.InspectorRulings.Set(false)
								}
							})
							renderModeChip(a.T("card.reader"), readerMode && !rulingsMode, func() {
								if a.InspectorReader != nil {
									a.InspectorReader.Set(true)
								}
								if a.InspectorRulings != nil {
									a.InspectorRulings.Set(false)
								}
							})
							renderModeChip(a.T("card.raw"), !psctMode && !readerMode && !rulingsMode, func() {
								a.InspectorPSCT.Set(false)
								if a.InspectorReader != nil {
									a.InspectorReader.Set(false)
								}
								if a.InspectorRulings != nil {
									a.InspectorRulings.Set(false)
								}
							})
							renderModeChip(a.T("card.rulings"), rulingsMode, func() {
								if a.InspectorRulings != nil {
									a.InspectorRulings.Set(true)
								}
							})
						})
					})

					// Effect Body (Official Rulings & Q&A, Structured PSCT Analyzer, Reader, or Raw text)
					if rulingsMode {
						a.renderCardRulingsPanel(card, false, nil)
					} else if readerMode {
						pend, mainEff := card.SplitDescription()
						lowTxt := strings.ToLower(card.Desc)
						var kwTags []string
						for _, pair := range [][2]string{
							{"quick effect", "Quick Effect"},
							{";", "Has Cost (;)"},
							{"target", "Targets"},
							{"destroy", "Destroys"},
							{"banish", "Banishes"},
							{"negate", "Negates"},
							{"and if you do", "And If You Do"},
							{"also,", "Also"},
						} {
							if strings.Contains(lowTxt, pair[0]) {
								kwTags = append(kwTags, pair[1])
							}
						}
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.BgCanvas),
							s.BorderWidth(1), s.BorderColor(theme.AccentBorder),
							s.Radius(6), s.Padding(10), s.Gap(8),
						).Children(func() {
							if len(kwTags) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
									for _, kw := range kwTags {
										renderSmallPill(kw, theme.MillenniumGoldBright, s.RGBA(229, 188, 97, 0.16), theme.MillenniumGold)
									}
								})
							}
							if pend != "" {
								ui.Text(a.Tf("card.pendulum_prefix", pend)).Style(s.FontSize(14.5), s.LineHeight(1.45), s.TextColor(framePendulum))
								ui.Divider()
							}
							if mainEff != "" {
								ui.Text(mainEff).Style(s.FontSize(15), s.LineHeight(1.48), s.TextColor(theme.ColorInk))
							}
						})
					} else if psctMode {
						a.renderPSCTAnalysis(analysis, false)
					} else {
						pend, mainEff := card.SplitDescription()
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							if pend != "" {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(framePendulum))
									ui.Text(pend).Style(s.FontSize(14), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
								})
								ui.Divider()
							}
							if mainEff != "" {
								ui.Text(mainEff).Style(s.FontSize(14), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
							}
						})
					}

					// Archetype pills (always visible) + Collapsible Dossier & Related Cards drawer
					var arches []string
					if db != nil {
						arches = db.ArchetypesOf(card)
					}
					if len(arches) > 0 {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5), s.Padding(4, 0, 0, 0)).Children(func() {
							for _, arch := range arches {
								archName := arch
								label := archName
								if db != nil {
									if cnt := db.ArchetypeCardCount(archName); cnt > 0 {
										label = fmt.Sprintf("%s · %d", archName, cnt)
									}
								}
								ui.Box().Style(
									s.Background(theme.AccentSubtle),
									s.Radius(5),
									s.Padding(3, 8),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.ColorAccent.Alpha(0.24))),
								).OnClick(func() {
									a.SearchQuery.Set(archName)
								}).Children(func() {
									ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccentBright))
								})
							}
						})
					}

					// Progressive-Disclosure Dossier & Related Cards Toggle
					ui.Dynamic(func() {
						open := a.InspectorDossierOpen != nil && a.InspectorDossierOpen.Get()
						lbl := "Dossier, Role Tag & Related Cards ▾"
						if open {
							lbl = "Dossier, Role Tag & Related Cards ▴"
						}
						ui.Box().Style(
							s.Width(s.Fill),
							s.Padding(6, 10),
							s.Radius(6),
							s.Background(theme.ColorSurfaceRaised),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).OnClick(func() {
							if a.InspectorDossierOpen != nil {
								a.InspectorDossierOpen.Set(!open)
							}
						}).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Text(lbl).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
								if len(analysis.Roles) > 0 {
									ui.Text(strings.Join(analysis.Roles, " · ")).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted), s.MaxLines(1))
								}
							})
						})

						if !open {
							return
						}

						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas.Alpha(0.55)),
							s.Radius(7),
							s.Padding(8),
							s.Gap(8),
						).Children(func() {
							// 1-Click Deck Role Tagger
							ui.Dynamic(func() {
								_ = a.DeckRolesRev.Get()
								d := a.CurrentDeck.Get()
								if d == nil || d.Name == "" {
									return
								}
								roles := data.LoadDeckRoles(a.Root, d.Name)
								curRole, hasOverride := roles[card.ID]
								if !hasOverride {
									curRole = data.InferDefaultCardRole(card, db)
								}
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Text(a.T("card.role_prefix")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
									for _, rl := range []data.CardRole{data.RoleStarter, data.RoleExtender, data.RoleHandtrap, data.RoleBoardbreaker, data.RoleGarnet} {
										r := rl
										active := curRole == r
										col := s.Hex(data.CardRoleColorHex(r))
										bg, fg := theme.ColorSurfaceRaised, theme.InkMuted
										if active {
											bg, fg = col.Alpha(0.20), col
										}
										ui.Box().Style(s.Padding(2, 7), s.Radius(4), s.Background(bg), s.Cursor(s.CursorPointer)).OnClick(func() {
											updated := data.LoadDeckRoles(a.Root, d.Name)
											if active && hasOverride {
												delete(updated, card.ID)
											} else {
												updated[card.ID] = r
											}
											_ = data.SaveDeckRoles(a.Root, d.Name, updated)
											a.DeckRolesRev.Set(a.DeckRolesRev.Get() + 1)
										}).Children(func() {
											ui.Text(data.CardRoleLabel(r)).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(fg))
										})
									}
								})
							})

							if len(analysis.Roles) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
									for _, role := range analysis.Roles {
										renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.14), s.Transparent)
									}
								})
							}

							if card.IsMonster() && a.SetBossCardCode != nil {
								isBoss := a.SetBossCardCode.Get() == card.ID
								lbl := "♪ Set as Boss Ace (BGM)"
								if isBoss {
									lbl = "★ Boss Ace BGM Active"
								}
								ui.Row().Style(s.Width(s.Fill)).Children(func() {
									ui.Button(lbl).Style(s.Padding(3, 9), s.FontSize(10.5)).OnClick(func() {
										if isBoss {
											a.SetBossCardCode.Set(0)
											a.ShowToast("Cleared Boss Ace BGM")
										} else {
											a.SetBossCardCode.Set(card.ID)
											a.ShowToast("Boss Ace BGM set to " + card.Name)
										}
										a.saveSettings()
									})
								})
							}

							if len(analysis.Conjunctions) > 0 {
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text(a.T("card.conjunctions")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
									for _, cj := range analysis.Conjunctions {
										ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
											renderSmallPill(cj.Phrase, theme.ColorAccentBright, theme.AccentSubtle, s.Transparent)
											ui.Text(a.T("card.conj_"+cj.Key)).Style(s.FontSize(10.5), s.TextColor(theme.InkSecondary))
										})
									}
								})
							}

							if len(analysis.Mentions) > 0 {
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text(a.T("card.mentions")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
									ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
										for _, m := range analysis.Mentions {
											mention := m
											fg := psctCondColor
											if mention.IsArchetype {
												fg = theme.ColorAccentBright
											}
											ui.Box().Style(
												s.Background(fg.Alpha(0.14)),
												s.Radius(4),
												s.Padding(2, 7),
												s.Cursor(s.CursorPointer),
											).OnClick(func() {
												if mention.CardID != 0 && db != nil {
													if target := db.Cards[mention.CardID]; target != nil {
														a.InspectedCard.Set(target)
														return
													}
												}
												a.SearchQuery.Set(mention.Name)
											}).Children(func() {
												ui.Text(mention.Name).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg))
											})
										}
									})
								})
							}

							if related := data.FindRelatedCards(db, a.Root, card, 8); len(related) > 0 {
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									ui.Text(a.T("card.related_coplayed")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
									for _, rel := range related {
										r := rel
										rCard := r.Card
										ui.Row().Style(
											s.Width(s.Fill),
											s.Align(s.Center),
											s.Gap(6),
											s.Padding(4, 6),
											s.Radius(6),
											s.Background(theme.ColorSurfaceRaised),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Background(theme.ColorSurfaceHover)),
										).OnClick(func() {
											a.InspectedCard.Set(rCard)
										}).Children(func() {
											ui.Box().Style(s.Width(24), s.Height(35), s.Radius(2), s.Overflow(s.Clip), s.Shrink(0)).Children(func() {
												relID := rCard.ID
												ui.Image(func() ui.ImageSource {
													_ = a.Art.Version.Get()
													return a.Art.Get(relID)
												}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											})
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
												ui.Text(rCard.Name).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
												ui.Text(r.Reason).Style(s.FontSize(9.5), s.TextColor(theme.ColorAccent), s.SingleLine(true))
											})
											ui.Button("+").Style(s.Padding(2, 7), s.FontSize(11), s.Shrink(0)).OnClick(func() {
												a.addCardToDeck(rCard.ID, false)
											})
										})
									}
								})
							}
						})
					})
				})
			})
		})
	})
}

func renderLegendDot(label string, col s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(col), s.Shrink(0))
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
	})
}

func renderModeChip(label string, active bool, onClick func()) {
	bg := s.Transparent
	fg := theme.InkMuted
	if active {
		bg = theme.ColorBorder
		fg = theme.ColorInk
	}
	ui.Box().Style(
		s.Background(bg),
		s.Radius(3),
		s.Padding(2, 7),
		s.Cursor(s.CursorPointer),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fg))
	})
}

func (a *App) renderPSCTAnalysis(analysis *data.CardAnalysis, compact bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		if len(analysis.PendulumBlocks) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(12), s.Radius(2), s.Background(framePendulum))
					ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(framePendulum))
				})
				for _, blk := range analysis.PendulumBlocks {
					a.renderPSCTBlockCard(blk, compact)
				}
			})
		}
		if len(analysis.MainBlocks) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				if len(analysis.PendulumBlocks) > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(12), s.Radius(2), s.Background(theme.ColorAccent))
						ui.Text(a.T("card.monster_effect")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					})
				}
				for _, blk := range analysis.MainBlocks {
					a.renderPSCTBlockCard(blk, compact)
				}
			})
		}
	})
}

func (a *App) renderPSCTBlockCard(blk data.PSCTBlock, compact bool) {
	fontSz := float32(13)
	pad := float32(8)
	if compact {
		fontSz = 12.5
		pad = 6
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorSurfaceRaised),
		s.Radius(7),
		s.Padding(pad, pad+2),
		s.Gap(5),
	).Children(func() {
		// Header row: OCG circled numeral + badges (Quick / HOPT / SOPT / Materials / Summon Cond. / Restriction)
		if blk.Number != "" || len(blk.Badges) > 0 || blk.Kind == data.BlockFlavor {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
				if blk.Number != "" {
					ui.Text(blk.Number).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				}
				if blk.Kind == data.BlockFlavor {
					renderSmallPill(a.T("card.flavor"), frameNormal, frameNormal.Alpha(0.14), frameNormal.Alpha(0.5))
				}
				for _, badge := range blk.Badges {
					fg := theme.InkSecondary
					label := badge
					switch badge {
					case "Quick":
						fg = psctQuickColor
					case "HOPT":
						fg = psctHOPTColor
					case "SOPT":
						fg = theme.ColorAccent
					case "Restriction":
						fg = psctHOPTColor
					case "Materials":
						fg = psctMatColor
						label = a.T("card.materials")
					case "Summon Cond.":
						fg = psctCondColor
						label = a.T("card.summon_cond")
					}
					renderSmallPill(label, fg, fg.Alpha(0.14), fg.Alpha(0.5))
				}
			})
		}

		// Structured Condition (:) / Cost (;) / Effect clauses
		hasStructured := blk.Condition != "" || blk.Cost != ""
		if hasStructured {
			if blk.Condition != "" {
				renderPSCTClauseRow(a.T("card.condition")+":", blk.Condition, psctCondColor, fontSz)
			}
			if blk.Cost != "" {
				renderPSCTClauseRow(a.T("card.cost")+";", blk.Cost, psctCostColor, fontSz)
			}
			if blk.Resolution != "" {
				renderPSCTClauseRow(a.T("card.effect"), blk.Resolution, psctEffColor, fontSz)
			}
		} else if blk.Resolution != "" {
			txtCol := theme.ColorInk
			if blk.Kind == data.BlockFlavor || blk.Kind == data.BlockRestriction {
				txtCol = theme.InkSecondary
			}
			ui.Text(blk.Resolution).Style(s.FontSize(fontSz), s.LineHeight(1.32), s.TextColor(txtCol))
		}

		// Modal bullet options (●)
		if len(blk.Bullets) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, 0, 0, 8), s.Gap(3)).Children(func() {
				for _, b := range blk.Bullets {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(5)).Children(func() {
						ui.Text("●").Style(s.FontSize(11), s.TextColor(theme.ColorAccent), s.Shrink(0))
						ui.Text(b).Style(s.Grow(1), s.FontSize(fontSz-0.5), s.LineHeight(1.3), s.TextColor(theme.ColorInk))
					})
				}
			})
		}
	})
}

func psctKeywordColor(kind string) s.Color {
	switch kind {
	case "negate":
		return theme.DuelCrimson
	case "banish":
		return theme.DuelViolet
	case "destroy":
		return s.Hex("#E87458")
	case "target":
		return theme.MillenniumGoldBright
	case "lock":
		return s.Hex("#E5A23B")
	case "immune":
		return theme.DuelCyan
	case "search":
		return theme.DuelEmerald
	default:
		return theme.ColorAccent
	}
}

func renderPSCTClauseRow(tag string, body string, accent s.Color, fontSz float32) {
	kws := data.ExtractClauseKeywords(body)
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(accent.Alpha(0.06)),
		s.BorderWidth(0, 0, 0, 2.5),
		s.BorderColor(accent),
		s.Radius(0, 4, 4, 0),
		s.Padding(2, 5, 2, 7),
		s.Gap(2),
	).Children(func() {
		if tag != "" || len(kws) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
				if tag != "" {
					ui.Text(strings.ToUpper(tag)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent), s.Shrink(0))
				}
				for _, kw := range kws {
					kc := psctKeywordColor(kw.Kind)
					ui.Box().Style(
						s.Background(kc.Alpha(0.16)),
						s.Radius(3),
						s.Padding(1, 5),
						s.Shrink(0),
					).Children(func() {
						ui.Text(kw.Label).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(kc))
					})
				}
			})
		}
		ui.Text(body).Style(s.FontSize(fontSz), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
	})
}

// renderDuelCardHero renders a compact side-by-side card hero (art + title/badges/live stats)
// so even the longest cards like Endymion fit completely on screen in the Duel left rail.
func (dc *DuelController) renderDuelCardHero(card *data.Card, scale float32) {
	if scale <= 0 {
		scale = 1.0
	}
	a := dc.App
	fc := dc.SelectedCard.Get()
	frameCol := theme.ColorBorder
	artW := float32(102) * scale
	artH := float32(148) * scale
	portrait := a.duelLayout() != data.LayoutArena && ui.Current().Size().Get().Height >= 680 && dc.Session != nil && dc.Session.Mode != "online"
	if dc.RailTab.Get() == "log" && (compactDuel() || a.duelLayout() != data.LayoutArena) {
		portrait = false
		artH = 102 * scale
		artW = artH * (59.0 / 86.0)
	} else if portrait {
		artH = min32(ui.Current().Size().Get().Height*0.32, 350)
		artW = artH * (59.0 / 86.0)
	}
	bm, fit := a.Art.CardBack(), ui.Contain
	if card != nil {
		frameCol = cardFrameAccent(card.Type)
		if portrait {
			if a.Art.FullVersion != nil {
				_ = a.Art.FullVersion.Get()
			}
			bm = a.Art.GetFullCard(card.ID)
		} else {
			bm, fit = a.Art.Get(card.ID), a.cardArtFit()
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Shrink(0)).Children(func() {
		if card != nil {
			renderCardFrameBar(card)
		}
		container, align := ui.Row, s.Start
		if portrait {
			container, align = ui.Column, s.Center
		}
		container().Style(s.Width(s.Fill), s.Align(align), s.Gap(theme.Sp2)).Children(func() {
			artBox := ui.Box().Style(
				s.Padding(3),
				s.Radius(6),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1.5),
				s.BorderColor(frameCol.Alpha(0.85)),
				s.Shadow(s.BoxShadow{Y: 4, Blur: 10, Color: s.RGBA(0, 0, 0, 0.45)}),
				s.Shrink(0),
			)
			if card != nil {
				artBox = artBox.Style(s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.ColorAccent))).OnClick(func() {
					a.OpenCardArtLightbox(card.ID)
				})
			}
			artBox.Children(func() {
				ui.Image(bm).Fit(fit).Style(s.Width(artW), s.Height(artH), s.Radius(4))
			})

			if card == nil {
				if portrait {
					return
				}
				ui.Box().Style(s.Grow(1), s.Height(artH), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(a.T("card.click_inspect")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextDim))
				})
				return
			}

			info := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5))
			if portrait {
				info = info.Style(s.Grow(0), s.Width(s.Fill), s.Align(s.Center))
			}
			info.Children(func() {
				lang := ""
				if a != nil && a.SetLanguage != nil {
					lang = a.SetLanguage.Get()
				}
				dispName := card.DisplayName(lang)
				if dispName == "" {
					dispName = card.Name
				}
				ui.Text(dispName).Style(s.FontSize(16.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(2), s.LineHeight(1.15))

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Align(s.Center)).Children(func() {
					if card.IsMonster() {
						if attr := card.AttributeName(); attr != "" {
							ac := attributeAccent(card.Attribute)
							renderSmallPill(attr, ac, ac.Alpha(0.14), ac.Alpha(0.55))
						}
						if race := card.RaceName(); race != "" {
							renderSmallPill(race, theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
						}
					} else {
						renderSmallPill(card.PrimaryKind(), frameCol, frameCol.Alpha(0.16), frameCol.Alpha(0.6))
					}
					if card.IsPendulum() {
						renderSmallPill(fmt.Sprintf("Scale %d/%d", card.LScale(), card.RScale()), framePendulum, framePendulum.Alpha(0.16), framePendulum.Alpha(0.6))
					}
					if card.IsLegend() {
						renderSmallPill("LEGEND", theme.MillenniumGoldBright, s.RGBA(229, 188, 97, 0.22), theme.MillenniumGold)
					}
					if card.IsMaximum() {
						maxCol := s.Hex("#FF8A2B")
						renderSmallPill("MAXIMUM", maxCol, maxCol.Alpha(0.18), maxCol.Alpha(0.72))
					}
				})

				if card.IsMonster() {
					statText := card.StatSummary()
					statCol := theme.ColorAccent
					if fc != nil && fc.Code == card.ID && fc.Loc == duel.LocMZone && fc.IsFaceUp() {
						atkStr := fmt.Sprintf("%d", fc.ATK)
						if delta := fc.ATK - card.ATK; delta != 0 && card.ATK >= 0 {
							atkStr = fmt.Sprintf("%d (%+d)", fc.ATK, delta)
							if delta > 0 {
								statCol = theme.StatusEmerald
							} else {
								statCol = theme.DuelCrimson
							}
						}
						if card.IsLink() {
							statText = fmt.Sprintf("LINK-%d · ATK %s", card.Level(), atkStr)
						} else {
							defStr := fmt.Sprintf("%d", fc.DEF)
							if delta := fc.DEF - card.DEF; delta != 0 && card.DEF >= 0 {
								defStr = fmt.Sprintf("%d (%+d)", fc.DEF, delta)
							}
							statText = fmt.Sprintf("Lv %d · ATK %s / DEF %s", maxU32(fc.Level, card.Level()), atkStr, defStr)
						}
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
						s.Radius(4), s.Padding(4, 7),
					).Children(func() {
						ui.Text(statText).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(statCol), s.SingleLine(true))
					})
				} else if !a.SetHidePasscodes.Get() {
					ui.Text(fmt.Sprintf("[%08d] · %s", card.ID, card.ScopeLabel())).Style(s.FontSize(11.5), s.TextColor(theme.TextDim))
				}
				if fc != nil && (fc.Disabled || fc.Counters > 0 || len(fc.Overlays) > 0) {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
						if fc.Disabled {
							renderSmallPill("NEGATED", theme.DuelCrimson, theme.DuelCrimson.Alpha(0.18), theme.DuelCrimson.Alpha(0.75))
						}
						if len(fc.Overlays) > 0 {
							renderSmallPill(fmt.Sprintf("Xyz Mat ×%d", len(fc.Overlays)), theme.DuelViolet, theme.DuelViolet.Alpha(0.16), theme.DuelViolet.Alpha(0.65))
						}
						if fc.Counters > 0 {
							renderSmallPill(fmt.Sprintf("Counters ×%d", fc.Counters), theme.MillenniumGoldBright, theme.AccentSubtle, theme.AccentBorder)
						}
					})
				}
			})
		})
	})
}

// renderDuelCardInfoTab renders the full scrollable Card Info text beneath the duel tab bar.
func (dc *DuelController) renderDuelCardInfoTab(card *data.Card, fc *duel.FieldCard) {
	a := dc.App
	if card == nil {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(theme.Sp3)).Children(func() {
			ui.Text(dc.App.T("card.click_inspect")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextDim))
		})
		return
	}
	analysis := data.AnalyzeCard(card, a.GetDB())
	psctMode := a.InspectorPSCT.Get()
	rulingsMode := a.InspectorRulings != nil && a.InspectorRulings.Get()

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(5)).Children(func() {
		// Compact PSCT | Raw | Rulings bar
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Shrink(0)).Children(func() {
			if rulingsMode {
				ui.Text(a.T("card.rulings")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			} else if psctMode {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					renderLegendDot(a.T("card.condition"), psctCondColor)
					renderLegendDot(a.T("card.cost"), psctCostColor)
					renderLegendDot(a.T("card.effect"), psctEffColor)
				})
			} else {
				ui.Text(a.T("card.raw")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
			}
			ui.Row().Style(s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(4), s.Padding(2), s.Gap(2), s.Shrink(0)).Children(func() {
				renderModeChip("PSCT", psctMode && !rulingsMode, func() {
					a.InspectorPSCT.Set(true)
					if a.InspectorRulings != nil {
						a.InspectorRulings.Set(false)
					}
				})
				renderModeChip("Raw", !psctMode && !rulingsMode, func() {
					a.InspectorPSCT.Set(false)
					if a.InspectorRulings != nil {
						a.InspectorRulings.Set(false)
					}
				})
				renderModeChip(a.T("card.rulings"), rulingsMode, func() {
					if a.InspectorRulings != nil {
						a.InspectorRulings.Set(true)
					}
				})
			})
		})

		// Scrollable effect text (fills all remaining vertical space on the left rail!)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				if rulingsMode {
					var boardCards []*data.Card
					if dc.Session != nil && dc.Session.State != nil && a.GetDB() != nil {
						db := a.GetDB()
						st := dc.Session.State
						for p := 0; p < 2; p++ {
							for _, mz := range st.MZone[p] {
								if mz != nil && mz.Code != 0 && mz.IsFaceUp() {
									if c := db.Cards[mz.Code]; c != nil {
										boardCards = append(boardCards, c)
									}
								}
							}
							for _, sz := range st.SZone[p] {
								if sz != nil && sz.Code != 0 && sz.IsFaceUp() {
									if c := db.Cards[sz.Code]; c != nil {
										boardCards = append(boardCards, c)
									}
								}
							}
						}
						for _, ch := range st.ChainStack {
							if ch.Code != 0 {
								if c := db.Cards[ch.Code]; c != nil {
									boardCards = append(boardCards, c)
								}
							}
						}
					}
					a.renderCardRulingsPanel(card, true, boardCards)
				} else if psctMode {
					a.renderPSCTAnalysis(analysis, false)
				} else {
					pend, mainEff := card.SplitDescription()
					if pend != "" {
						ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(framePendulum))
						ui.Text(pend).Style(s.FontSize(13.5), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
						ui.Divider()
					}
					if mainEff != "" {
						ui.Text(mainEff).Style(s.FontSize(13.5), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
					}
				}

				if card.IsLink() || len(analysis.Roles) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(5), s.Padding(theme.Sp1, 0, 0, 0)).Children(func() {
						if card.IsLink() {
							renderLinkMarkerGrid(card.LinkMarkers(), card.Level(), 44)
						}
						for _, role := range analysis.Roles {
							renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.12), psctEffColor.Alpha(0.45))
						}
					})
				}
			})
		})

		// Xyz Materials button when applicable
		if fc != nil && len(fc.Overlays) > 0 {
			ovCodes := append([]uint32(nil), fc.Overlays...)
			ui.Button(a.Tf("duel.xyz_materials", len(ovCodes))).Style(s.Width(s.Fill), s.Padding(4, 8), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(func() {
				var mats []*duel.FieldCard
				for i, c := range ovCodes {
					mats = append(mats, &duel.FieldCard{Code: c, Con: fc.Con, Loc: duel.LocOverlay, Seq: i, Pos: duel.PosFaceUpAttack})
				}
				dc.openCustomPile(fmt.Sprintf("Xyz Materials · %s", card.Name), mats)
			})
		}
	})
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

// renderDuelCardInspector renders the upgraded compact card inspector inside the compact mobile sheet.
func (dc *DuelController) renderDuelCardInspector(card *data.Card, fc *duel.FieldCard) {
	a := dc.App
	frameCol := cardFrameAccent(card.Type)
	analysis := data.AnalyzeCard(card, a.GetDB())

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(theme.Sp2)).Children(func() {
		// Frame accent top bar
		renderCardFrameBar(card)

		// Art + Title + Stats + optional Link mini-grid
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Align(s.Start)).Children(func() {
			ui.Box().Style(
				s.BorderWidth(1),
				s.BorderColor(frameCol.Alpha(0.75)),
				s.Radius(4),
				s.Padding(2),
				s.Background(theme.ColorCanvas),
				s.Shrink(0),
			).Children(func() {
				ui.Image(a.Art.Get(card.ID)).Fit(a.cardArtFit()).Style(s.Width(72), s.Height(105), s.Radius(3))
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(card.Name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(2), s.LineHeight(1.15))

				ui.Row().Style(s.Wrap(true), s.Gap(4), s.Align(s.Center)).Children(func() {
					if card.IsMonster() {
						if attr := card.AttributeName(); attr != "" {
							ac := attributeAccent(card.Attribute)
							renderSmallPill(attr, ac, ac.Alpha(0.14), ac.Alpha(0.55))
						}
						if race := card.RaceName(); race != "" {
							renderSmallPill(race, theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
						}
					} else {
						renderSmallPill(card.PrimaryKind(), frameCol, frameCol.Alpha(0.16), frameCol.Alpha(0.6))
					}
					if card.IsPendulum() {
						renderSmallPill(fmt.Sprintf("P %d/%d", card.LScale(), card.RScale()), framePendulum, framePendulum.Alpha(0.16), framePendulum.Alpha(0.6))
					}
				})

				if card.IsMonster() {
					statText := card.StatSummary()
					statCol := theme.ColorAccent
					if fc != nil && fc.Code == card.ID && fc.Loc == duel.LocMZone && fc.IsFaceUp() {
						if card.IsLink() {
							statText = fmt.Sprintf("LINK-%d · ATK %d", card.Level(), fc.ATK)
						} else {
							statText = fmt.Sprintf("Lv %d · ATK %d / DEF %d", maxU32(fc.Level, card.Level()), fc.ATK, fc.DEF)
						}
						if fc.ATK > card.ATK && card.ATK >= 0 {
							statCol = theme.StatusEmerald
						} else if fc.ATK < card.ATK && card.ATK >= 0 {
							statCol = theme.DuelCrimson
						}
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(statText).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.Font(theme.UIFontMono), s.TextColor(statCol))
					})
				}

				if card.IsLink() {
					renderLinkMarkerGrid(card.LinkMarkers(), card.Level(), 44)
				}
			})
		})

		// Compact Tactical Roles
		if len(analysis.Roles) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
				for _, role := range analysis.Roles {
					renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.12), psctEffColor.Alpha(0.45))
				}
			})
		}

		// Scrollable PSCT breakdown (now includes Pendulum + Monster effects cleanly!)
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			a.renderPSCTAnalysis(analysis, true)
		})

		// Xyz Materials button when applicable
		if fc != nil && len(fc.Overlays) > 0 {
			ovCodes := append([]uint32(nil), fc.Overlays...)
			ui.Button(a.Tf("duel.xyz_materials", len(ovCodes))).Style(s.Width(s.Fill), s.Padding(4, 8), s.FontSize(11)).OnClick(func() {
				var mats []*duel.FieldCard
				for i, c := range ovCodes {
					mats = append(mats, &duel.FieldCard{Code: c, Con: fc.Con, Loc: duel.LocOverlay, Seq: i, Pos: duel.PosFaceUpAttack})
				}
				dc.openCustomPile(fmt.Sprintf("Xyz Materials · %s", card.Name), mats)
			})
		}
	})
}

func formatCardStat(v int32) string {
	if v < 0 {
		return "?"
	}
	return fmt.Sprintf("%d", v)
}

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
