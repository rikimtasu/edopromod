package views

import (
	"fmt"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderHome() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			pad := float32(theme.Sp5)
			if compact {
				pad = float32(theme.Sp3)
			}

			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(pad),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.MaxWidth(1160),
					s.Gap(theme.Sp4),
				).Children(func() {
					// Hero Header + Live Database Status Pill
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Gap(theme.Sp3),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
							ui.Box().Style(
								s.Width(44),
								s.Height(44),
								s.Radius(11),
								s.Background(theme.AccentSubtle),
								s.BorderWidth(1),
								s.BorderColor(theme.AccentBorder),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Shrink(0),
								s.Shadow(theme.SoftCardShadow),
							).Children(func() {
								ui.Box().Style(s.Width(24), s.Height(24)).Draw(func(p *ui.Painter, r ui.Rect) {
									theme.PaintMillenniumEmblem(p, r)
								})
							})
							ui.Column().Style(s.Gap(2)).Children(func() {
								ui.Text(a.T("home.title")).Style(
									s.FontSize(theme.TypeXL),
									s.FontWeight(s.Bold),
									s.TextColor(theme.ColorInk),
								)
								ui.Text("EDOProMod GPU Client · Dual OCGCore & EDOPBot Studio").Style(
									s.FontSize(theme.TypeXS),
									s.TextColor(theme.InkMuted),
								)
							})
						})

						// Status Pill
						ui.Dynamic(func() {
							ready := a.DBReady.Get()
							banner := a.SyncBanner.Get()
							status := a.T("home.loading")
							dotCol := theme.InkMuted
							textCol := theme.InkSecondary
							bgCol := theme.ColorSurface
							borderCol := theme.ColorBorder
							if banner != "" {
								status = banner
								dotCol = theme.ColorAccent
								textCol = theme.ColorAccentBright
								bgCol = theme.AccentSubtle
								borderCol = theme.AccentBorder
							} else if ready {
								cardCount := 0
								if db := a.GetDB(); db != nil {
									cardCount = len(db.Cards)
								}
								status = a.Tf("home.ready", cardCount)
								dotCol = theme.StatusEmerald
								textCol = theme.InkSecondary
							}
							ui.Row().Style(
								s.Padding(6, 14),
								s.Radius(20),
								s.Background(bgCol),
								s.BorderWidth(1),
								s.BorderColor(borderCol),
								s.Align(s.Center),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol), s.Shrink(0))
								ui.Text(status).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(textCol))
							})
						})
					})

					// Current Deck & Signature Boss Card Hero Showcase
					a.renderHomeDeckCard()

					// Primary 2x2 Game Mode Grid (rich elevated tiles with ambient glow & clear descriptions)
					cols := 2
					if compact {
						cols = 1
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(cols, s.Fr(1))),
						s.Gap(theme.Sp4),
					).Children(func() {
						a.homeAction(
							theme.IconSwords,
							a.T("home.duel"),
							"Challenge EDOPBot AI, climb the 10-floor PvE Tower, or solve 450+ tactical puzzles",
							theme.ColorAccent,
							TabSolo,
						)
						a.homeAction(
							theme.IconCards,
							a.T("home.decks"),
							"Build decks with PSCT clause breakdown, probability odds, AI optimizer & Test Hand",
							theme.CatGreen,
							TabDeck,
						)
						a.homeAction(
							theme.IconGlobe,
							a.T("home.online"),
							"Crossplay live across MyCard, SrvPro, Project Ignis, KoishiPro & custom LAN rooms",
							theme.CatBlue,
							TabServers,
						)
						a.homeAction(
							theme.IconPlay,
							a.T("home.replays"),
							"Watch highlighted replays, inspect combo roadmaps, track winrates & export MP4/AV1",
							theme.CatMauve,
							TabReplays,
						)
					})

					// Unified Session & Overall Stats Strip (borderless dark-glass metrics bar)
					a.renderHomeStatsStrip(compact)

					// 2-Column Activity Dashboard (Recent Matches + Quick Decks & Replays)
					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(cols, s.Fr(1))),
						s.Gap(theme.Sp4),
					).Children(func() {
						a.renderHomeRecentMatches()
						a.renderHomeQuickDecksAndReplays()
					})
				})
			})
		})
	})
}

// pickDeckShowcaseCard selects the user's pinned KeyCard or automatically discovers the deck's
// signature high-ATK boss monster so the Home showcase always features vivid card artwork.
func pickDeckShowcaseCard(d *data.Deck, db *data.CardDB, pinnedKey uint32) uint32 {
	if pinnedKey != 0 {
		return pinnedKey
	}
	if d == nil {
		return 0
	}
	if db != nil {
		var bestID uint32
		bestScore := -1
		scoreList := func(ids []uint32, bonus int) {
			for _, id := range ids {
				c := db.Cards[id]
				if c == nil || !c.IsMonster() {
					continue
				}
				atk := int(c.ATK)
				if atk < 0 {
					atk = 0
				}
				sc := atk + bonus
				if sc > bestScore {
					bestScore = sc
					bestID = id
				}
			}
		}
		scoreList(d.Extra, 400)
		scoreList(d.Main, 0)
		if bestID != 0 {
			return bestID
		}
	}
	if len(d.Extra) > 0 {
		return d.Extra[0]
	}
	if len(d.Main) > 0 {
		return d.Main[0]
	}
	return 0
}

func (a *App) renderHomeDeckCard() {
	ui.Dynamic(func() {
		_ = a.DeckVersion.Get()
		_ = a.Art.Version.Get()
		_ = a.DBReady.Get()
		d := a.CurrentDeck.Get()
		if d == nil || d.Name == "" {
			return
		}

		var pinnedKey uint32
		var pinned bool
		var folder string
		if org := a.DeckOrganizer.Get(); org != nil {
			meta := org.GetMeta(d.Name)
			pinnedKey = meta.KeyCard
			pinned = meta.Pinned
			folder = meta.Folder
		}

		db := a.GetDB()
		keyID := pickDeckShowcaseCard(d, db, pinnedKey)
		var keyName string
		frameCol := theme.ColorAccent
		if keyID != 0 {
			if db != nil {
				if c := db.Cards[keyID]; c != nil {
					keyName = c.Name
					frameCol = cardFrameAccent(c.Type)
				}
			}
		}

		mon, sp, tr := d.MainBreakdown(db)

		ui.Box().Style(
			s.Width(s.Fill),
			s.Direction(s.Stacked),
			ui.GradientFill(&theme.HeroCardGradient),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(12),
			s.Overflow(s.Clip),
			s.Shadow(theme.SoftCardShadow),
			s.Cursor(s.CursorPointer),
			s.Hover(s.BorderColor(theme.AccentBorder), s.Y(-1)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond}, Colors: true, Pose: true}),
		).OnClick(func() {
			if keyID != 0 && db != nil {
				if c := db.Cards[keyID]; c != nil {
					a.InspectedCard.Set(c)
				}
			}
			a.SwitchTab(TabDeck)
		}).Children(func() {
			// Ambient radial card-frame aura on the left side behind the boss card art
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: 0.08, Y: 0.5},
					Radius: 280,
					Stops: []ui.GradientStop{
						{Color: frameCol.Alpha(0.18), At: 0.0},
						{Color: frameCol.Alpha(0.0), At: 1.0},
					},
				}, 12)
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(theme.Sp4, theme.Sp5),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true),
				s.Gap(theme.Sp4),
			).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(240), s.Align(s.Center), s.Gap(theme.Sp4)).Children(func() {
					if keyID != 0 {
						bm := a.Art.Get(keyID)
						ui.Box().Style(
							s.Radius(7),
							s.Padding(2),
							s.Background(frameCol.Alpha(0.32)),
							s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: s.RGBA(0, 0, 0, 0.55)}),
							s.Shrink(0),
						).Children(func() {
							ui.Image(bm).Fit(ui.Cover).Style(s.Width(72), s.Height(104), s.Radius(5))
						})
					} else {
						ui.Box().Style(
							s.Width(58),
							s.Height(58),
							s.Radius(10),
							s.Background(theme.ColorSurfaceRaised),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Shrink(0),
						).Children(func() {
							ui.Icon(theme.IconCards).Style(s.Width(26), s.Height(26), s.TextColor(theme.ColorAccent))
						})
					}

					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
							ui.Text(strings.ToUpper(a.T("home.current_deck"))).Style(
								s.FontSize(11),
								s.FontWeight(s.Bold),
								s.LetterSpacing(0.8),
								s.TextColor(theme.ColorAccent),
							)
							if pinned {
								ui.Text("★").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
							}
							if folder != "" {
								renderSoftBadge(folder, theme.InkSecondary, theme.ColorSurfaceRaised)
							}
						})

						ui.Text(d.Name).Style(
							s.FontSize(22),
							s.FontWeight(s.Bold),
							s.TextColor(theme.ColorInk),
							s.SingleLine(true),
						)

						ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
							counts := fmt.Sprintf("%d Main · %d Extra · %d Side", len(d.Main), len(d.Extra), len(d.Side))
							ui.Box().Style(
								s.Background(theme.ColorSurfaceRaised),
								s.Radius(5),
								s.Padding(3, 9),
							).Children(func() {
								ui.Text(counts).Style(
									s.Font(theme.UIFontMono),
									s.FontSize(11.5),
									s.FontWeight(s.Medium),
									s.TextColor(theme.InkSecondary),
								)
							})
							if len(d.Main) > 0 && db != nil {
								renderSoftBadge(fmt.Sprintf("%dM / %dS / %dT", mon, sp, tr), theme.InkMuted, theme.ColorCanvas.Alpha(0.65))
							}
							if keyName != "" {
								renderSoftBadge("◆ "+keyName, frameCol, frameCol.Alpha(0.14))
							}
						})
					})
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Shrink(0)).Children(func() {
					ui.Button("Edit Deck").Style(s.Padding(theme.Sp2, theme.Sp4), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.SwitchTab(TabDeck)
					})
					ui.PrimaryButton("▶ Test Hand").Style(s.Padding(theme.Sp2, theme.Sp4), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold)).OnClick(func() {
						a.launchConfiguredHandTest()
					})
				})
			})
		})
	})
}

func renderSoftBadge(text string, fg, bg s.Color) {
	ui.Box().Style(
		s.Background(bg),
		s.Radius(5),
		s.Padding(3, 8),
		s.Shrink(0),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
	})
}

func (a *App) homeAction(icon *ui.SVG, title, subtitle string, accent s.Color, tab NavTab) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.MinHeight(114),
		s.Direction(s.Stacked),
		ui.GradientFill(&theme.ElevatedCardGradient),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Shadow(theme.SoftCardShadow),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(accent.Alpha(0.55)), s.Y(-2)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond}, Colors: true, Pose: true}),
	).OnClick(func() { a.SwitchTab(tab) }).Children(func() {
		// Subtle top-left corner radial illumination instead of a harsh 3px solid stripe
		ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.06, Y: 0.15},
				Radius: 220,
				Stops: []ui.GradientStop{
					{Color: accent.Alpha(0.16), At: 0.0},
					{Color: accent.Alpha(0.0), At: 1.0},
				},
			}, 12)
		})

		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(theme.Sp4, theme.Sp5),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(theme.Sp3),
		).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp4)).Children(func() {
				ui.Box().Style(
					s.Width(48),
					s.Height(48),
					s.Radius(11),
					s.Background(accent.Alpha(0.14)),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(accent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(title).Style(
						s.FontSize(theme.TypeLG),
						s.FontWeight(s.Bold),
						s.TextColor(theme.ColorInk),
					)
					ui.Text(subtitle).Style(
						s.FontSize(12.5),
						s.LineHeight(1.32),
						s.TextColor(theme.InkMuted),
						s.MaxLines(2),
					)
				})
			})
			ui.Text("›").Style(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Shrink(0))
		})
	})
}

func (a *App) renderHomeStatsStrip(compact bool) {
	ui.Dynamic(func() {
		recs := a.MatchHistory.Get()
		sessStart := a.SessionStartedAt.Get()
		sessRecs := data.FilterMatchRecordsSince(recs, sessStart)
		sessSt, _ := data.ComputeMatchStats(sessRecs)
		allSt, _ := data.ComputeMatchStats(recs)
		obsStatus := ""
		if a.OBSOverlayStatus != nil {
			obsStatus = a.OBSOverlayStatus.Get()
		}

		statCell := func(label, value, sub string, valCol s.Color, showDivider bool) {
			if showDivider && !compact {
				ui.Box().Style(s.Width(1), s.Height(38), s.Background(theme.BorderSubtle), s.Shrink(0))
			}
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(116),
				s.Padding(theme.Sp1, theme.Sp2),
				s.Gap(3),
			).Children(func() {
				ui.Text(strings.ToUpper(label)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(theme.InkMuted))
				ui.Text(value).Style(s.Font(theme.UIFontMono), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(valCol))
				ui.Text(sub).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkSecondary))
			})
		}

		coinVal := "—"
		coinSub := "0 / 0"
		if allSt.CoinTotal > 0 {
			coinVal = fmt.Sprintf("%.0f%%", allSt.CoinWinRate)
			coinSub = fmt.Sprintf("%d / %d", allSt.CoinWins, allSt.CoinTotal)
		}
		streakVal := "—"
		streakCol := theme.ColorInk
		if allSt.Streak > 0 {
			streakVal = fmt.Sprintf("W%d", allSt.Streak)
			streakCol = theme.StatusEmerald
		} else if allSt.Streak < 0 {
			streakVal = fmt.Sprintf("L%d", -allSt.Streak)
			streakCol = theme.DuelCrimson
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(12),
			s.Padding(theme.Sp3, theme.Sp4),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(14), s.Radius(2), s.Background(theme.ColorAccent))
					ui.Text("Performance & Session Overview").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
					if strings.HasPrefix(obsStatus, "Running") {
						renderSoftBadge("OBS Live", theme.StatusEmerald, theme.StatusEmerald.Alpha(0.14))
					}
					if a.SetStreamingMode != nil && a.SetStreamingMode.Get() {
						renderSoftBadge("Streaming · Playmaker", theme.CatMauve, theme.CatMauve.Alpha(0.14))
					}
				})
				ui.Button("Reset Session").Style(s.Padding(3, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.ResetSessionStats()
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				statCell("Session", fmt.Sprintf("%dW - %dL", sessSt.Wins, sessSt.Losses), fmt.Sprintf("%.1f%% WR", sessSt.WinRate), theme.ColorAccentBright, false)
				statCell("Overall", fmt.Sprintf("%dW - %dL", allSt.Wins, allSt.Losses), fmt.Sprintf("%.1f%% WR · %dG", allSt.WinRate, allSt.Total), theme.ColorInk, true)
				statCell("1st / 2nd", fmt.Sprintf("%.0f%% / %.0f%%", allSt.FirstWinRate, allSt.SecondWinRate), fmt.Sprintf("%dG / %dG", allSt.FirstTotal, allSt.SecondTotal), theme.CatBlue, true)
				statCell("Coin Flip", coinVal, coinSub, theme.ColorAccent, true)
				statCell("Streak", streakVal, fmt.Sprintf("Best W%d", allSt.BestStreak), streakCol, true)
			})
		})
	})
}

func (a *App) renderHomeRecentMatches() {
	ui.Dynamic(func() {
		recs := a.MatchHistory.Get()
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(12),
			s.Padding(theme.Sp4),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(15), s.Radius(2), s.Background(theme.CatPeach))
					ui.Text("Recent Matches").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				})
				renderSoftBadge(fmt.Sprintf("%d total", len(recs)), theme.InkMuted, theme.ColorSurfaceRaised)
			})

			if len(recs) == 0 {
				ui.Text("No matches recorded yet. Finish a Solo or Online duel to track winrates, coin flips, and opponent archetypes.").Style(
					s.FontSize(theme.TypeXS), s.LineHeight(1.4), s.TextColor(theme.InkMuted), s.Padding(theme.Sp2, 0),
				)
				return
			}

			limit := len(recs)
			if limit > 5 {
				limit = 5
			}
			for i := 0; i < limit; i++ {
				m := recs[i]
				badge := "L"
				badgeCol := theme.DuelCrimson
				if m.Won {
					badge = "W"
					badgeCol = theme.StatusEmerald
				}
				oppLabel := m.OpponentArchetype
				if oppLabel == "" || oppLabel == "Unknown" {
					oppLabel = a.DisplayPlayerName(m.Opponent, true)
				}
				if oppLabel == "" {
					oppLabel = "Opponent"
				}
				ord := "2nd"
				if m.WentFirst {
					ord = "1st"
				}

				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(theme.Sp2),
					s.Padding(6, 10),
					s.Radius(7),
					s.Background(theme.ColorSurfaceRaised),
				).Children(func() {
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						renderSoftBadge(badge, badgeCol, badgeCol.Alpha(0.16))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(fmt.Sprintf("%s vs %s", m.DeckName, oppLabel)).Style(
								s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true),
							)
							ui.Text(fmt.Sprintf("%s · T%d · %s", ord, m.Turns, m.Timestamp.Format("Jan 02 15:04"))).Style(
								s.Font(theme.UIFontMono), s.FontSize(10.5), s.TextColor(theme.InkMuted),
							)
						})
					})
					if m.ReplayPath != "" {
						rpPath := m.ReplayPath
						rpTitle := fmt.Sprintf("%s vs %s", m.DeckName, oppLabel)
						ui.Button("Watch").Style(s.Padding(3, 10), s.FontSize(11)).OnClick(func() {
							a.LaunchDuel(DuelLaunchConfig{
								Mode:       "replay",
								Title:      rpTitle,
								ReplayPath: rpPath,
							})
						})
					}
				})
			}
		})
	})
}

func (a *App) renderHomeQuickDecksAndReplays() {
	ui.Dynamic(func() {
		decks := a.DeckNames.Get()
		curDeck := a.SelectedDeck.Get()
		replays := a.Replays.Get()

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(12),
			s.Padding(theme.Sp4),
			s.Gap(theme.Sp3),
		).Children(func() {
			// Quick Deck Switcher
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(15), s.Radius(2), s.Background(theme.CatGreen))
						ui.Text("Quick Switch Deck").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					renderSoftBadge(fmt.Sprintf("%d decks", len(decks)), theme.InkMuted, theme.ColorSurfaceRaised)
				})

				if len(decks) == 0 {
					ui.Text("No saved decks yet. Open Deck Editor to build or import one.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				} else {
					dLimit := len(decks)
					if dLimit > 8 {
						dLimit = 8
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
						for i := 0; i < dLimit; i++ {
							dn := decks[i]
							active := dn == curDeck
							bg := theme.ColorSurfaceRaised
							bc := s.Transparent
							fg := theme.InkSecondary
							if active {
								bg = theme.AccentSubtle
								bc = theme.AccentBorder
								fg = theme.ColorAccentBright
							}
							ui.Box().Style(
								s.Padding(5, 11),
								s.Radius(7),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.ColorSurfaceHover)),
							).OnClick(func() {
								a.loadDeckByName(dn)
							}).Children(func() {
								ui.Text(dn).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
							})
						}
					})
				}
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.BorderSubtle))

			// Recent Replays
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(15), s.Radius(2), s.Background(theme.CatMauve))
						ui.Text("Recent Replays").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					renderSoftBadge(fmt.Sprintf("%d saved", len(replays)), theme.InkMuted, theme.ColorSurfaceRaised)
				})

				if len(replays) == 0 {
					ui.Text("No replays saved yet.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				} else {
					rLimit := len(replays)
					if rLimit > 3 {
						rLimit = 3
					}
					for i := 0; i < rLimit; i++ {
						rp := replays[i]
						ui.Row().Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(theme.Sp2),
							s.Padding(6, 10),
							s.Radius(7),
							s.Background(theme.ColorSurfaceRaised),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).OnClick(func() {
							a.LaunchDuel(DuelLaunchConfig{
								Mode:       "replay",
								Title:      rp.Name,
								ReplayPath: rp.Path,
							})
						}).Children(func() {
							ui.Text(rp.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.FontWeight(s.Medium), s.TextColor(theme.ColorInk), s.SingleLine(true))
							ui.Text("▶").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent), s.Shrink(0))
						})
					}
				}
			})
		})
	})
}
