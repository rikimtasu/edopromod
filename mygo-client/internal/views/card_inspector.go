package views

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"
)

// Semantic flat accents inspired by YGOCardCompiler (Series-10 frames + PSCT clause colors).
var (
	psctCondColor  = s.Hex("#5B9BD5") // Condition (:)
	psctCostColor  = s.Hex("#E5BC61") // Cost / Target (;)
	psctEffColor   = s.Hex("#3FA982") // Effect / Resolution
	psctQuickColor = s.Hex("#E07A5F") // Quick Effect badge
	psctHOPTColor  = s.Hex("#C586C0") // HOPT / Restriction badge
	psctMatColor   = s.Hex("#9AA3B2") // Summoning Materials badge

	frameNormal   = s.Hex("#D5B56E")
	frameEffect   = s.Hex("#C87543")
	frameRitual   = s.Hex("#5B84B8")
	frameFusion   = s.Hex("#7D5296")
	frameSynchro  = s.Hex("#E6E8EB")
	frameXyz      = s.Hex("#8E97A8")
	frameLink     = s.Hex("#2F6BB8")
	framePendulum = s.Hex("#2E8B78")
	frameSpell    = s.Hex("#1D8274")
	frameTrap     = s.Hex("#9E336E")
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
	ui.Box().Style(
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.Radius(4),
		s.Padding(2, 6),
		s.Shrink(0),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg), s.MaxLines(1))
	})
}

// renderUpgradedCardInspector renders the full YGOCardCompiler-inspired Deck Studio card inspector.
func (a *App) renderUpgradedCardInspector(fullWidth bool) {
	colW := s.Width(316)
	borderR := s.BorderWidth(0, 1, 0, 0)
	if fullWidth {
		colW = s.Width(s.Fill)
		borderR = s.BorderWidth(0)
	}
	ui.Column().Style(
		colW,
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.ColorSurface),
		borderR,
		s.BorderColor(theme.ColorBorder),
		s.Padding(0),
		s.Gap(0),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.Art.Version.Get()
			_ = a.SetUILang.Get()
			psctMode := a.InspectorPSCT.Get()
			card := a.InspectedCard.Get()
			if card == nil {
				return
			}

			frameCol := cardFrameAccent(card.Type)
			bm := a.Art.Get(card.ID)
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

			// 2. Scrollable inspector body so art, dossier, and PSCT analyzer all breathe cleanly
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp3), s.Gap(theme.Sp3)).Children(func() {
					// Art Hero + Side Anatomy (Link grid / Pendulum scales / Ban badge)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Sp3)).Children(func() {
						ui.Box().Style(
							s.Direction(s.Stacked),
							s.Shrink(0),
						).Children(func() {
							ui.Box().Style(
								s.BorderWidth(1),
								s.BorderColor(frameCol.Alpha(0.75)),
								s.Radius(6),
								s.Padding(theme.Sp1),
								s.Background(theme.ColorCanvas),
							).Children(func() {
								ui.Image(bm).Fit(ui.Contain).Style(s.Width(148), s.Height(216), s.Radius(4))
							})
							if lim < 3 {
								ui.Box().Style(s.Position(s.Absolute), s.Left(6), s.Top(6)).Children(func() {
									renderBanBadge(lim, 22)
								})
							}
						})

						// Side telemetry column for Link arrows or Pendulum scales
						if card.IsLink() || card.IsPendulum() {
							ui.Column().Style(s.Gap(theme.Sp2), s.Align(s.Center), s.Shrink(0)).Children(func() {
								if card.IsLink() {
									renderLinkMarkerGrid(card.LinkMarkers(), card.Level(), 64)
									renderSmallPill(fmt.Sprintf("LINK-%d", card.Level()), theme.ColorInk, frameLink.Alpha(0.24), frameLink.Alpha(0.8))
								}
								if card.IsPendulum() {
									renderSmallPill(fmt.Sprintf("%s %d/%d", a.T("card.scale"), card.LScale(), card.RScale()), framePendulum, framePendulum.Alpha(0.16), framePendulum.Alpha(0.7))
								}
							})
						}
					})

					// Card Title + Anatomy Badges
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(card.Name).Style(
							s.FontSize(theme.TypeLG),
							s.FontWeight(s.Bold),
							s.TextColor(theme.ColorInk),
							s.MaxLines(2),
							s.LineHeight(1.2),
						)

						// Attribute + Kind/Race + Banlist status pills
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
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
							if lim < 3 {
								banLabel := a.T("card.ban_semi")
								if lim == 0 {
									banLabel = a.T("card.ban_forbidden")
								} else if lim == 1 {
									banLabel = a.T("card.ban_limited")
								}
								renderSmallPill(banLabel, psctQuickColor, psctQuickColor.Alpha(0.16), psctQuickColor.Alpha(0.6))
							}
						})

						// Stat strip (Level/Rank/Link + ATK/DEF)
						if card.IsMonster() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(5), s.Padding(5, 8)).Children(func() {
								if card.IsLink() {
									ui.Text(fmt.Sprintf("LINK-%d", card.Level())).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(frameLink))
									ui.Text(fmt.Sprintf("ATK %s", formatCardStat(card.ATK))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								} else {
									star := "★"
									if card.IsXyz() {
										star = "☆"
									}
									ui.Text(fmt.Sprintf("%s %d", star, card.Level())).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
									ui.Text(fmt.Sprintf("ATK %s  /  DEF %s", formatCardStat(card.ATK), formatCardStat(card.DEF))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								}
							})
						}

						// Passcode, Scope & Favorite/Staple Star Toggle
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							if !a.SetHidePasscodes.Get() {
								ui.Text(fmt.Sprintf("[%08d] · %s", card.ID, card.ScopeLabel())).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							} else {
								ui.Text(card.ScopeLabel()).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							}
							favs := a.FavoriteCards.Get()
							isFav := favs[card.ID]
							starLbl := "☆ " + a.T("deck.staple_add")
							starCol := theme.InkMuted
							if isFav {
								starLbl = "★ " + a.T("deck.staples")
								starCol = theme.ColorAccent
							}
							cardID := card.ID
							ui.Text(starLbl).Style(
								s.FontSize(theme.TypeXS), s.FontWeight(s.Bold),
								s.TextColor(starCol), s.Cursor(s.CursorPointer),
							).OnClick(func() {
								_, updated, err := data.ToggleFavorite(a.Root, cardID)
								if err == nil {
									a.FavoriteCards.Set(updated)
								}
							})
						})
					})

					// Tactical Dossier: Roles + Archetypes with corpus count
					var arches []string
					if db != nil {
						arches = db.ArchetypesOf(card)
					}
					if len(analysis.Roles) > 0 || len(arches) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							if len(analysis.Roles) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
									for _, role := range analysis.Roles {
										renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.12), psctEffColor.Alpha(0.45))
									}
								})
							}
							if len(arches) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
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
											s.BorderWidth(1),
											s.BorderColor(theme.AccentBorder),
											s.Radius(4),
											s.Padding(2, 7),
											s.Cursor(s.CursorPointer),
										).OnClick(func() {
											a.SearchQuery.Set(archName)
										}).Children(func() {
											ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
										})
									}
								})
							}
						})
					}

					ui.Divider()

					// PSCT / Raw Header + Clause Legend
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						// Clause Legend chips when in PSCT mode
						if psctMode {
							ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
								renderLegendDot(a.T("card.condition"), psctCondColor)
								renderLegendDot(a.T("card.cost"), psctCostColor)
								renderLegendDot(a.T("card.effect"), psctEffColor)
							})
						} else {
							ui.Text(a.T("card.raw")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
						}

						// Compact PSCT | Raw toggle
						ui.Row().Style(s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(4), s.Padding(2), s.Gap(2), s.Shrink(0)).Children(func() {
							renderModeChip(a.T("card.psct"), psctMode, func() { a.InspectorPSCT.Set(true) })
							renderModeChip(a.T("card.raw"), !psctMode, func() { a.InspectorPSCT.Set(false) })
						})
					})

					// Effect Body (Structured PSCT Analyzer or Raw text)
					if psctMode {
						a.renderPSCTAnalysis(analysis, false)
					} else {
						pend, mainEff := card.SplitDescription()
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							if pend != "" {
								ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
									ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(framePendulum))
									ui.Text(pend).Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(theme.ColorInk))
								})
								ui.Divider()
							}
							if mainEff != "" {
								ui.Text(mainEff).Style(s.FontSize(12), s.LineHeight(1.45), s.TextColor(theme.ColorInk))
							}
						})
					}

					// PSCT Conjunctions Reference Card (only shown when card uses timing conjunctions)
					if len(analysis.Conjunctions) > 0 {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(8),
							s.Gap(5),
						).Children(func() {
							ui.Text(a.T("card.conjunctions")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
							for _, cj := range analysis.Conjunctions {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
									renderSmallPill(cj.Phrase, theme.ColorAccent, theme.AccentSubtle, theme.AccentBorder)
									ui.Text(a.T("card.conj_"+cj.Key)).Style(s.FontSize(10.5), s.TextColor(theme.InkSecondary))
								})
							}
						})
					}

					// Clickable Card & Archetype Mentions
					if len(analysis.Mentions) > 0 {
						ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
							ui.Text(a.T("card.mentions")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
								for _, m := range analysis.Mentions {
									mention := m
									fg := psctCondColor
									if mention.IsArchetype {
										fg = theme.ColorAccent
									}
									ui.Box().Style(
										s.Background(fg.Alpha(0.12)),
										s.BorderWidth(1),
										s.BorderColor(fg.Alpha(0.45)),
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
										ui.Text(mention.Name).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg))
									})
								}
							})
						})
					}
				})
			})
		})
	})
}

func renderLegendDot(label string, col s.Color) {
	ui.Row().Style(s.Align(s.Center), s.Gap(3), s.Shrink(0)).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(col), s.Shrink(0))
		ui.Text(label).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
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
		s.Padding(2, 6),
		s.Cursor(s.CursorPointer),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg))
	})
}

func (a *App) renderPSCTAnalysis(analysis *data.CardAnalysis, compact bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		if len(analysis.PendulumBlocks) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(11), s.Radius(2), s.Background(framePendulum))
					ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(framePendulum))
				})
				for _, blk := range analysis.PendulumBlocks {
					a.renderPSCTBlockCard(blk, compact)
				}
			})
		}
		if len(analysis.MainBlocks) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				if len(analysis.PendulumBlocks) > 0 {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(11), s.Radius(2), s.Background(theme.ColorAccent))
						ui.Text(a.T("card.monster_effect")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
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
	fontSz := float32(11.5)
	pad := float32(7)
	if compact {
		fontSz = 11
		pad = 5
	}

	cardBg := theme.ColorCanvas
	cardBorder := theme.ColorBorder
	if blk.Kind == data.BlockMaterials {
		cardBorder = psctMatColor.Alpha(0.55)
	} else if blk.Kind == data.BlockRestriction {
		cardBorder = psctHOPTColor.Alpha(0.45)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(cardBg),
		s.BorderWidth(1),
		s.BorderColor(cardBorder),
		s.Radius(5),
		s.Padding(pad),
		s.Gap(5),
	).Children(func() {
		// Header row: OCG circled numeral + badges (Quick / HOPT / SOPT / Materials / Summon Cond. / Restriction)
		if blk.Number != "" || len(blk.Badges) > 0 || blk.Kind == data.BlockFlavor {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
				if blk.Number != "" {
					ui.Text(blk.Number).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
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
			ui.Text(blk.Resolution).Style(s.FontSize(fontSz), s.LineHeight(1.4), s.TextColor(txtCol))
		}

		// Modal bullet options (●)
		if len(blk.Bullets) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, 0, 0, 8), s.Gap(3)).Children(func() {
				for _, b := range blk.Bullets {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(5)).Children(func() {
						ui.Text("●").Style(s.FontSize(9), s.TextColor(theme.ColorAccent), s.Shrink(0))
						ui.Text(b).Style(s.Grow(1), s.FontSize(fontSz-0.5), s.LineHeight(1.35), s.TextColor(theme.ColorInk))
					})
				}
			})
		}
	})
}

func renderPSCTClauseRow(tag string, body string, accent s.Color, fontSz float32) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.BorderWidth(0, 0, 0, 2),
		s.BorderColor(accent),
		s.Padding(1, 0, 1, 7),
		s.Gap(1),
	).Children(func() {
		ui.Text(tag).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(accent))
		ui.Text(body).Style(s.FontSize(fontSz), s.LineHeight(1.38), s.TextColor(theme.ColorInk))
	})
}

// renderDuelCardHero renders the large top-left card artwork preview matching classic EDOPro layout.
func (dc *DuelController) renderDuelCardHero(card *data.Card, scale float32) {
	if scale <= 0 {
		scale = 1.0
	}
	a := dc.App
	frameCol := theme.ColorBorder
	bm := a.Art.CardBack()
	if card != nil {
		frameCol = cardFrameAccent(card.Type)
		bm = a.Art.Get(card.ID)
	}
	artW := float32(210) * scale
	artH := float32(304) * scale

	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(func() {
		if card != nil {
			renderCardFrameBar(card)
		}
		ui.Box().Style(
			s.Padding(4),
			s.Radius(6),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1.5),
			s.BorderColor(frameCol.Alpha(0.85)),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 14, Color: s.RGBA(0, 0, 0, 0.55)}),
		).Children(func() {
			ui.Image(bm).Fit(ui.Contain).Style(s.Width(artW), s.Height(artH), s.Radius(4))
		})
	})
}

// renderDuelCardInfoTab renders the full scrollable Card Info text & stats beneath the left card preview.
func (dc *DuelController) renderDuelCardInfoTab(card *data.Card, fc *duel.FieldCard) {
	a := dc.App
	if card == nil {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(theme.Sp3)).Children(func() {
			ui.Text("Click any card to inspect").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextDim))
		})
		return
	}
	frameCol := cardFrameAccent(card.Type)
	analysis := data.AnalyzeCard(card, a.GetDB())
	psctMode := a.InspectorPSCT.Get()

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(6)).Children(func() {
		// Card Title + Quick Badges + Live Stats
		ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Shrink(0)).Children(func() {
			ui.Text(card.Name).Style(s.FontSize(15.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(2), s.LineHeight(1.2))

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
			})

			if card.IsMonster() {
				statText := card.StatSummary()
				if fc != nil && fc.Code == card.ID && fc.Loc == duel.LocMZone && fc.IsFaceUp() {
					if card.IsLink() {
						statText = fmt.Sprintf("LINK-%d · ATK %d", card.Level(), fc.ATK)
					} else {
						statText = fmt.Sprintf("Lv %d · ATK %d / DEF %d", maxU32(fc.Level, card.Level()), fc.ATK, fc.DEF)
					}
				}
				ui.Row().Style(
					s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
					s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Radius(4), s.Padding(3, 7),
				).Children(func() {
					ui.Text(statText).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Row().Style(s.Gap(2)).Children(func() {
						renderModeChip("PSCT", psctMode, func() { a.InspectorPSCT.Set(true) })
						renderModeChip("Raw", !psctMode, func() { a.InspectorPSCT.Set(false) })
					})
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					if !a.SetHidePasscodes.Get() {
						ui.Text(fmt.Sprintf("[%08d] · %s", card.ID, card.ScopeLabel())).Style(s.FontSize(9.5), s.TextColor(theme.TextDim))
					} else {
						ui.Text(card.ScopeLabel()).Style(s.FontSize(9.5), s.TextColor(theme.TextDim))
					}
					ui.Row().Style(s.Gap(2)).Children(func() {
						renderModeChip("PSCT", psctMode, func() { a.InspectorPSCT.Set(true) })
						renderModeChip("Raw", !psctMode, func() { a.InspectorPSCT.Set(false) })
					})
				})
			}
		})

		// Scrollable effect text (fills all remaining vertical space on the left rail!)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				if card.IsLink() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						renderLinkMarkerGrid(card.LinkMarkers(), card.Level(), 46)
						if len(analysis.Roles) > 0 {
							ui.Row().Style(s.Grow(1), s.Wrap(true), s.Gap(4)).Children(func() {
								for _, role := range analysis.Roles {
									renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.12), psctEffColor.Alpha(0.45))
								}
							})
						}
					})
				} else if len(analysis.Roles) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
						for _, role := range analysis.Roles {
							renderSmallPill(role, psctEffColor, psctEffColor.Alpha(0.12), psctEffColor.Alpha(0.45))
						}
					})
				}

				if psctMode {
					a.renderPSCTAnalysis(analysis, false)
				} else {
					pend, mainEff := card.SplitDescription()
					if pend != "" {
						ui.Text(a.T("deck.pendulum_effect")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(framePendulum))
						ui.Text(pend).Style(s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(theme.ColorInk))
						ui.Divider()
					}
					if mainEff != "" {
						ui.Text(mainEff).Style(s.FontSize(12.5), s.LineHeight(1.45), s.TextColor(theme.ColorInk))
					}
				}
			})
		})

		// Xyz Materials button when applicable
		if fc != nil && len(fc.Overlays) > 0 {
			ovCodes := append([]uint32(nil), fc.Overlays...)
			ui.Button(a.Tf("duel.xyz_materials", len(ovCodes))).Style(s.Width(s.Fill), s.Padding(4, 8), s.FontSize(11), s.Shrink(0)).OnClick(func() {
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

	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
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
				ui.Image(a.Art.Get(card.ID)).Fit(ui.Contain).Style(s.Width(72), s.Height(105), s.Radius(3))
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
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(card.StatSummary()).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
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
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(168)).Children(func() {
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
