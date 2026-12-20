package views

import (
	"fmt"
	"path/filepath"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderHome() {
	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(26, 30),
			s.Gap(20),
		).Children(func() {
			// Hero Welcome Banner
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderDefault),
				s.Radius(14),
				s.Padding(24, 28),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(20),
			).Children(func() {
				ui.Column().Style(s.Gap(8), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pill("PURE-GO GPU ENGINE", theme.BgCanvas, theme.AccentFrost)
						pill("OCG / TCG", theme.AccentMint, theme.BgElevated)
						pill("ZERO WEBVIEW", theme.TextSecondary, theme.BgElevated)
					})
					ui.Text("Welcome back, "+a.SetNickname.Get()).Style(
						s.FontSize(26),
						s.FontWeight(s.Bold),
						s.TextColor(theme.TextPrimary),
					)
					ui.Text("Ultra-fast native Deck Studio, live MyCard / SrvPro & EDOPro rooms, integrated Deck AI, and GPU Duel Board.").Style(
						s.FontSize(13.5),
						s.TextColor(theme.TextSecondary),
					)
				})

				ui.Row().Style(s.Gap(10), s.Shrink(0)).Children(func() {
					ui.PrimaryButton("Open Deck Studio").Style(
						s.Padding(10, 18),
						s.FontWeight(s.Semibold),
					).OnClick(func() {
						a.ActiveTab.Set(TabDeck)
					})
					ui.Button("Solo Bot Duel").Style(
						s.Padding(10, 16),
					).OnClick(func() {
						a.ActiveTab.Set(TabSolo)
					})
					ui.Button("Online Servers").Style(
						s.Padding(10, 16),
					).OnClick(func() {
						a.ActiveTab.Set(TabServers)
					})
				})
			})

			// 3 Metric / Live Status Cards
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(3, s.Fr(1))),
				s.Gap(14),
			).Children(func() {
				// Card 1: Card Database
				a.dashboardStatCard(
					theme.IconLayers,
					theme.AccentFrost,
					"Card Database",
					func() string {
						if db := a.GetDB(); db != nil {
							return fmt.Sprintf("%d Cards", len(db.Sorted))
						}
						return "Loading..."
					},
					func() string {
						if db := a.GetDB(); db != nil {
							return fmt.Sprintf("%d official archetypes · %d banlists · EN + JP search", len(db.AllSetnames), len(db.Banlists))
						}
						return "Reading expansions/cards.cdb + delta-bagooska"
					},
					"Browse Pool",
					func() { a.ActiveTab.Set(TabDeck) },
				)

				// Card 2: MyCard / SrvPro & EDOPro Servers
				a.dashboardStatCard(
					theme.IconGlobe,
					theme.Green,
					"Online Matchmaking",
					func() string {
						srvs := a.Servers.Get()
						online := 0
						for _, sv := range srvs {
							if sv.Online {
								online++
							}
						}
						if online > 0 {
							return fmt.Sprintf("%d / %d Online", online, len(srvs))
						}
						return fmt.Sprintf("%d Servers", len(srvs))
					},
					func() string {
						srvs := a.Servers.Get()
						if len(srvs) > 0 {
							if srvs[0].Online {
								return fmt.Sprintf("%s · %dms TCP · Quick-Join M#/S#/T#/AI#", srvs[0].Name, srvs[0].PingMs)
							}
							return srvs[0].Name + " · Ready"
						}
						return "No servers configured"
					},
					"Open Lobby",
					func() { a.ActiveTab.Set(TabServers) },
				)

				// Card 3: EdopBot Deck AI
				a.dashboardStatCard(
					theme.IconSparkles,
					theme.Purple,
					"Deck AI & Solo Bot",
					func() string {
						if a.DeckOpt.Available() {
							return "EdopBot Ready"
						}
						return "Sidecar Missing"
					},
					func() string {
						return "Auto-Build any archetype, GA Ratio Polish, Turn-1 hand simulation, and local Solo AI duels"
					},
					"Launch Deck AI",
					func() {
						a.ActiveTab.Set(TabDeck)
						a.DeckAIOpen.Set(true)
					},
				)
			})

			// Your Decks Shelf
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(6, 0, 0, 0),
			).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Your Decks").Style(
						s.FontSize(17),
						s.FontWeight(s.Bold),
						s.TextColor(theme.TextPrimary),
					)
					ui.Text("Click any deck to jump straight into Deck Studio with instant card art & legality checks.").Style(
						s.FontSize(12),
						s.TextColor(theme.TextMuted),
					)
				})
				ui.Button("+ Auto-Build New Deck").OnClick(func() {
					a.ActiveTab.Set(TabDeck)
					a.DeckAIOpen.Set(true)
				})
			})

			ui.Box().Style(s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					_ = a.Art.Version.Get()
					names := a.DeckNames.Get()
					if len(names) == 0 {
						ui.Box().Style(
							s.Width(s.Fill),
							s.Background(theme.BgSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.BorderSubtle),
							s.Radius(12),
							s.Padding(24),
						).Children(func() {
							ui.Text("No .ydk decks found in ./deck/ yet. Open Deck Studio or use Deck AI Auto-Build to create one!").Style(
								s.FontSize(13),
								s.TextColor(theme.TextMuted),
							)
						})
						return
					}

					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(4, s.Fr(1))),
						s.Gap(12),
					).Children(func() {
						limit := len(names)
						if limit > 8 {
							limit = 8
						}
						for _, name := range names[:limit] {
							deckName := name
							d, _ := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), deckName+".ydk"))
							a.renderDeckShowcaseCard(deckName, d)
						}
					})
				})
			})
		})
	})
}

func (a *App) dashboardStatCard(
	icon *ui.SVG,
	accent s.Color,
	title string,
	valueFn func() string,
	subFn func() string,
	actionLabel string,
	onAction func(),
) {
	ui.Column().Style(
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(12),
		s.Padding(16, 18),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(
					s.Width(28),
					s.Height(28),
					s.Radius(7),
					s.Background(theme.BgElevated),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(accent))
				})
				ui.Text(title).Style(
					s.FontSize(12.5),
					s.FontWeight(s.Semibold),
					s.TextColor(theme.TextSecondary),
				)
			})
			ui.Box().Style(
				s.Padding(3, 8),
				s.Radius(6),
				s.Background(theme.BgElevated),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(theme.BgHover)),
			).OnClick(onAction).Children(func() {
				ui.Text(actionLabel).Style(
					s.FontSize(11),
					s.FontWeight(s.Semibold),
					s.TextColor(accent),
				)
			})
		})

		ui.Dynamic(func() {
			_ = a.DBReady.Get()
			_ = a.Servers.Get()
			ui.Text(valueFn()).Style(
				s.FontSize(22),
				s.FontWeight(s.Bold),
				s.TextColor(theme.TextPrimary),
			)
			ui.Text(subFn()).Style(
				s.FontSize(11.5),
				s.TextColor(theme.TextMuted),
				s.MaxLines(2),
			)
		})
	})
}

func (a *App) renderDeckShowcaseCard(name string, d *data.Deck) {
	ui.Column().Style(
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(12),
		s.Padding(14),
		s.Gap(10),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.BgSurfaceAlt), s.BorderColor(theme.AccentFrost)),
	).OnClick(func() {
		a.SelectedDeck.Set(name)
		a.loadDeckByName(name)
		a.ActiveTab.Set(TabDeck)
	}).Children(func() {
		// Mini 3-card preview strip
		ui.Row().Style(s.Gap(6), s.Height(78), s.Align(s.Center)).Children(func() {
			var ids []uint32
			if d != nil {
				seen := map[uint32]bool{}
				for _, id := range d.Extra {
					if !seen[id] {
						seen[id] = true
						ids = append(ids, id)
					}
					if len(ids) == 2 {
						break
					}
				}
				for _, id := range d.Main {
					if !seen[id] {
						seen[id] = true
						ids = append(ids, id)
					}
					if len(ids) >= 4 {
						break
					}
				}
			}
			for _, id := range ids {
				bm := a.Art.Get(id)
				ui.Box().Style(
					s.Width(52),
					s.Height(76),
					s.Radius(4),
					s.Overflow(s.Clip),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
				).Children(func() {
					ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
			if len(ids) == 0 {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Height(76),
					s.Radius(6),
					s.Background(theme.BgElevated),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Text("Empty Deck").Style(s.FontSize(11), s.TextColor(theme.TextMuted))
				})
			}
		})

		ui.Text(name).Style(
			s.FontSize(13.5),
			s.FontWeight(s.Semibold),
			s.TextColor(theme.TextPrimary),
			s.SingleLine(true),
		)

		mainCnt, extraCnt, sideCnt := 0, 0, 0
		if d != nil {
			mainCnt = len(d.Main)
			extraCnt = len(d.Extra)
			sideCnt = len(d.Side)
		}
		ui.Row().Style(s.Gap(6)).Children(func() {
			pill(fmt.Sprintf("Main %d", mainCnt), theme.AccentFrost, theme.BgElevated)
			pill(fmt.Sprintf("Extra %d", extraCnt), theme.Purple, theme.BgElevated)
			if sideCnt > 0 {
				pill(fmt.Sprintf("Side %d", sideCnt), theme.TextSecondary, theme.BgElevated)
			}
		})
	})
}
