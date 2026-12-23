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
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Direction(s.Stacked),
		s.Overflow(s.Clip),
		s.Background(theme.ColorCanvas),
	).Children(func() {
		if bg := a.Art.Texture("bg.png"); bg != nil {
			ui.Image(bg).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(0.16))
		}
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				compact := a.isCompact()
				pad := float32(theme.Sp4)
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
						s.MaxWidth(1140),
						s.Gap(theme.Sp4),
					).Children(func() {
						// Clean Title Header + Compact Status Pills
						ui.Row().Style(
							s.Width(s.Fill),
							s.Wrap(true),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
								ui.Box().Style(
									s.Width(40),
									s.Height(40),
									s.Radius(8),
									s.Background(theme.AccentSubtle),
									s.BorderWidth(1),
									s.BorderColor(theme.AccentBorder),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Shrink(0),
								).Children(func() {
									ui.Box().Style(s.Width(22), s.Height(22)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintMillenniumEmblem(p, r)
									})
								})
								ui.Text(a.T("home.title")).Style(
									s.FontSize(theme.TypeXL),
									s.FontWeight(s.Bold),
									s.TextColor(theme.ColorInk),
								)
							})

							// Status Pill
							ui.Dynamic(func() {
								ready := a.DBReady.Get()
								banner := a.SyncBanner.Get()
								status := a.T("home.loading")
								dotCol := theme.InkMuted
								textCol := theme.InkSecondary
								borderCol := theme.ColorBorder
								if banner != "" {
									status = banner
									dotCol = theme.ColorAccent
									textCol = theme.ColorAccent
									borderCol = theme.AccentBorder
								} else if ready {
									cardCount := 0
									if db := a.GetDB(); db != nil {
										cardCount = len(db.Cards)
									}
									status = a.Tf("home.ready", cardCount)
									dotCol = theme.StatusEmerald
									textCol = theme.ColorInk
								}
								ui.Row().Style(
									s.Padding(theme.Sp1, theme.Sp3),
									s.Radius(16),
									s.Background(theme.ColorSurface),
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

						// Current Deck & Key Card Showcase
						a.renderHomeDeckCard()

						// Primary 2x2 Mode Grid (clean tactile tiles, no text bloat)
						cols := 2
						if compact {
							cols = 1
						}
						ui.Box().Style(
							s.Width(s.Fill),
							s.Columns(s.Repeat(cols, s.Fr(1))),
							s.Gap(theme.Sp4),
						).Children(func() {
							a.homeAction(theme.IconSwords, a.T("home.duel"), theme.CatPeach, TabSolo)
							a.homeAction(theme.IconCards, a.T("home.decks"), theme.CatGreen, TabDeck)
							a.homeAction(theme.IconGlobe, a.T("home.online"), theme.CatBlue, TabServers)
							a.homeAction(theme.IconPlay, a.T("home.replays"), theme.CatMauve, TabReplays)
						})

						// Session & Overall Stats Strip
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

						// Minimal Bottom Controls
						ui.Row().Style(
							s.Width(s.Fill),
							s.Justify(s.End),
							s.Align(s.Center),
							s.Gap(theme.Sp2),
							s.Padding(theme.Sp1, 0, 0, 0),
						).Children(func() {
							ui.Button(a.T("home.settings")).Style(s.Padding(theme.Sp2, theme.Sp4), s.FontSize(theme.TypeSM)).OnClick(func() {
								a.SwitchTab(TabSettings)
							})
							if a.Exit != nil {
								ui.Button(a.T("home.exit")).Style(s.Padding(theme.Sp2, theme.Sp4), s.FontSize(theme.TypeSM)).OnClick(func() {
									a.Exit()
								})
							}
						})
					})
				})
			})
		})
	})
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

		var keyID uint32
		var pinned bool
		var folder string
		if org := a.DeckOrganizer.Get(); org != nil {
			meta := org.GetMeta(d.Name)
			keyID = meta.KeyCard
			pinned = meta.Pinned
			folder = meta.Folder
		}

		var keyName string
		frameCol := theme.ColorAccent
		db := a.GetDB()
		if keyID != 0 {
			keyName = fmt.Sprintf("#%d", keyID)
			if db != nil {
				if c := db.Cards[keyID]; c != nil {
					if c.Name != "" {
						keyName = c.Name
					}
					frameCol = cardFrameAccent(c.Type)
				}
			}
		}

		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(10),
			s.Padding(theme.Sp3, theme.Sp4),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(theme.Sp4),
			s.Cursor(s.CursorPointer),
			s.Hover(s.BorderColor(theme.ColorAccent), s.Background(theme.ColorSurfaceHover), s.Y(-1)),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true, Pose: true}),
		).OnClick(func() {
			if keyID != 0 && db != nil {
				if c := db.Cards[keyID]; c != nil {
					a.InspectedCard.Set(c)
				}
			}
			a.SwitchTab(TabDeck)
		}).Children(func() {
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp4)).Children(func() {
				if keyID != 0 {
					bm := a.Art.Get(keyID)
					ui.Box().Style(
						s.BorderWidth(1),
						s.BorderColor(frameCol.Alpha(0.8)),
						s.Radius(6),
						s.Padding(2),
						s.Background(theme.ColorCanvas),
						s.Shrink(0),
					).Children(func() {
						ui.Image(bm).Fit(ui.Contain).Style(s.Width(68), s.Height(98), s.Radius(4))
					})
				} else {
					ui.Box().Style(
						s.Width(52),
						s.Height(52),
						s.Radius(8),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shrink(0),
					).Children(func() {
						ui.Icon(theme.IconCards).Style(s.Width(24), s.Height(24), s.TextColor(theme.StatusEmerald))
					})
				}

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
						ui.Text(a.T("home.current_deck")).Style(
							s.FontSize(theme.TypeXS),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.InkMuted),
						)
						if pinned {
							ui.Text("★").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						}
						if folder != "" {
							renderSmallPill(folder, theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
						}
					})

					ui.Text(d.Name).Style(
						s.FontSize(theme.TypeLG),
						s.FontWeight(s.Bold),
						s.TextColor(theme.ColorInk),
						s.SingleLine(true),
					)

					ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
						counts := fmt.Sprintf("%d / %d / %d", len(d.Main), len(d.Extra), len(d.Side))
						renderSmallPill(counts, theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
						if keyID != 0 {
							renderSmallPill("◆ "+keyName, frameCol, frameCol.Alpha(0.14), frameCol.Alpha(0.55))
						}
					})
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Shrink(0)).Children(func() {
				ui.Button("Test Hand").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.launchConfiguredHandTest()
				})
				ui.Text("→").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Shrink(0))
			})
		})
	})
}

func (a *App) homeAction(icon *ui.SVG, title string, accent s.Color, tab NavTab) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.MinHeight(112),
		s.Background(theme.ColorSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(10),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(theme.ColorAccent), s.Background(theme.ColorSurfaceHover), s.Y(-2)),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond}, Colors: true, Pose: true}),
	).OnClick(func() { a.SwitchTab(tab) }).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(accent), s.Shrink(0))

		ui.Row().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Padding(theme.Sp4),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(theme.Sp3),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
				ui.Box().Style(
					s.Width(48),
					s.Height(48),
					s.Radius(8),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(24), s.Height(24), s.TextColor(accent))
				})
				ui.Text(title).Style(
					s.FontSize(theme.TypeLG),
					s.FontWeight(s.Bold),
					s.TextColor(theme.ColorInk),
				)
			})
			ui.Text("→").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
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

		statCell := func(label, value, sub string, valCol s.Color) {
			ui.Column().Style(
				s.Grow(1),
				s.MinWidth(118),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(theme.Sp2, theme.Sp3),
				s.Gap(2),
			).Children(func() {
				ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
				ui.Text(value).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(valCol))
				ui.Text(sub).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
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
			s.Radius(10),
			s.Padding(theme.Sp3, theme.Sp4),
			s.Gap(theme.Sp3),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(theme.ColorAccent))
					ui.Text("Session & Match Stats").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					if strings.HasPrefix(obsStatus, "Running") {
						renderSmallPill("OBS Live", theme.StatusEmerald, theme.StatusEmerald.Alpha(0.14), theme.StatusEmerald.Alpha(0.55))
					}
					if a.SetStreamingMode != nil && a.SetStreamingMode.Get() {
						renderSmallPill("Streaming · Playmaker", theme.CatMauve, theme.CatMauve.Alpha(0.14), theme.CatMauve.Alpha(0.55))
					}
				})
				ui.Button("Reset Session").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.ResetSessionStats()
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
				statCell("Session", fmt.Sprintf("%dW - %dL", sessSt.Wins, sessSt.Losses), fmt.Sprintf("%.1f%% WR", sessSt.WinRate), theme.ColorAccent)
				statCell("Overall", fmt.Sprintf("%dW - %dL", allSt.Wins, allSt.Losses), fmt.Sprintf("%.1f%% WR · %dG", allSt.WinRate, allSt.Total), theme.ColorInk)
				statCell("1st / 2nd", fmt.Sprintf("%.0f%% / %.0f%%", allSt.FirstWinRate, allSt.SecondWinRate), fmt.Sprintf("%dG / %dG", allSt.FirstTotal, allSt.SecondTotal), theme.CatBlue)
				statCell("Coin Flip", coinVal, coinSub, theme.MillenniumGoldBright)
				statCell("Streak", streakVal, fmt.Sprintf("Best W%d", allSt.BestStreak), streakCol)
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
			s.Radius(10),
			s.Padding(theme.Sp3, theme.Sp4),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(theme.CatPeach))
					ui.Text("Recent Matches").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				})
				renderSmallPill(fmt.Sprintf("%d total", len(recs)), theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
			})

			if len(recs) == 0 {
				ui.Text("No matches recorded yet. Finish a Solo or Online duel to track winrates, coin flips, and detected opponent archetypes.").Style(
					s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Padding(theme.Sp2, 0),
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
					s.Padding(theme.Sp1, theme.Sp2),
					s.Radius(6),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
				).Children(func() {
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						renderSmallPill(badge, badgeCol, badgeCol.Alpha(0.16), badgeCol.Alpha(0.6))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(fmt.Sprintf("%s vs %s", m.DeckName, oppLabel)).Style(
								s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true),
							)
							ui.Text(fmt.Sprintf("%s · T%d · %s", ord, m.Turns, m.Timestamp.Format("Jan 02 15:04"))).Style(
								s.FontSize(10), s.TextColor(theme.InkMuted),
							)
						})
					})
					if m.ReplayPath != "" {
						rpPath := m.ReplayPath
						rpTitle := fmt.Sprintf("%s vs %s", m.DeckName, oppLabel)
						ui.Button("Watch").Style(s.Padding(2, 8), s.FontSize(10)).OnClick(func() {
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
			s.Radius(10),
			s.Padding(theme.Sp3, theme.Sp4),
			s.Gap(theme.Sp3),
		).Children(func() {
			// Quick Deck Switcher
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(theme.CatGreen))
						ui.Text("Quick Switch Deck").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					renderSmallPill(fmt.Sprintf("%d decks", len(decks)), theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
				})

				if len(decks) == 0 {
					ui.Text("No saved decks yet. Open Deck Editor to build or import one.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				} else {
					dLimit := len(decks)
					if dLimit > 8 {
						dLimit = 8
					}
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
						for i := 0; i < dLimit; i++ {
							dn := decks[i]
							active := dn == curDeck
							bg := theme.ColorCanvas
							bc := theme.ColorBorder
							fg := theme.InkSecondary
							if active {
								bg = theme.AccentSubtle
								bc = theme.ColorAccent
								fg = theme.ColorAccent
							}
							ui.Box().Style(
								s.Padding(4, 10),
								s.Radius(6),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Cursor(s.CursorPointer),
								s.Hover(s.BorderColor(theme.ColorAccent)),
							).OnClick(func() {
								a.loadDeckByName(dn)
							}).Children(func() {
								ui.Text(dn).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
							})
						}
					})
				}
			})

			ui.Divider()

			// Recent Replays
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(16), s.Radius(2), s.Background(theme.CatMauve))
						ui.Text("Recent Replays").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					renderSmallPill(fmt.Sprintf("%d saved", len(replays)), theme.InkSecondary, theme.ColorCanvas, theme.ColorBorder)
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
							s.Padding(theme.Sp1, theme.Sp2),
							s.Radius(6),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Cursor(s.CursorPointer),
							s.Hover(s.BorderColor(theme.CatMauve)),
						).OnClick(func() {
							a.LaunchDuel(DuelLaunchConfig{
								Mode:       "replay",
								Title:      rp.Name,
								ReplayPath: rp.Path,
							})
						}).Children(func() {
							ui.Text(rp.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
							ui.Text("▶").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.CatMauve), s.Shrink(0))
						})
					}
				}
			})
		})
	})
}
