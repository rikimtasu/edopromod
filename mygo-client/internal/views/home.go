package views

import (
	"fmt"
	"time"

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
				pad := float32(theme.Sp6)
				if compact {
					pad = float32(theme.Sp4)
				}

				ui.Box().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Padding(pad),
				).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.MaxWidth(860),
						s.Gap(theme.Sp5),
						s.Padding(theme.Sp4, 0),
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

			ui.Text("→").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Shrink(0))
		})
	})
}

func (a *App) homeAction(icon *ui.SVG, title string, accent s.Color, tab NavTab) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.MinHeight(128),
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
			s.Padding(theme.Sp5),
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
