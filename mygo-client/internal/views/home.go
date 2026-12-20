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
			s.Padding(24, 28),
			s.Gap(20),
		).Children(func() {
			// Compact Top Action Bar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(16),
			).Children(func() {
				ui.Text(a.SetNickname.Get()).Style(
					s.FontSize(24),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)

				ui.Row().Style(s.Gap(8), s.Shrink(0)).Children(func() {
					ui.PrimaryButton("Deck Studio").Style(
						s.Padding(9, 16),
						s.FontWeight(s.Semibold),
					).OnClick(func() {
						a.ActiveTab.Set(TabDeck)
					})
					ui.Button("Solo Duel").Style(s.Padding(9, 14)).OnClick(func() {
						a.ActiveTab.Set(TabSolo)
					})
					ui.Button("Servers").Style(s.Padding(9, 14)).OnClick(func() {
						a.ActiveTab.Set(TabServers)
					})
				})
			})

			// 3 Clean Status Tiles (clickable directly)
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(3, s.Fr(1))),
				s.Gap(12),
			).Children(func() {
				a.dashboardStatCard(
					theme.IconLayers,
					theme.AccentFrost,
					"Cards",
					func() string {
						if db := a.GetDB(); db != nil {
							return fmt.Sprintf("%d", len(db.Sorted))
						}
						return "—"
					},
					func() { a.ActiveTab.Set(TabDeck) },
				)

				a.dashboardStatCard(
					theme.IconGlobe,
					theme.Green,
					"Servers",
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
						return fmt.Sprintf("%d", len(srvs))
					},
					func() { a.ActiveTab.Set(TabServers) },
				)

				a.dashboardStatCard(
					theme.IconSparkles,
					theme.Purple,
					"Deck AI",
					func() string {
						if a.DeckOpt.Available() {
							return "Ready"
						}
						return "Unavailable"
					},
					func() {
						a.ActiveTab.Set(TabDeck)
						a.DeckAIOpen.Set(true)
					},
				)
			})

			// Decks Header
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(4, 0, 0, 0),
			).Children(func() {
				ui.Text("Decks").Style(
					s.FontSize(17),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
				ui.Button("+ Auto-Build").OnClick(func() {
					a.ActiveTab.Set(TabDeck)
					a.DeckAIOpen.Set(true)
				})
			})

			// Decks Grid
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
							ui.Text("No decks yet").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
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
	onClick func(),
) {
	ui.Row().Style(
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(12),
		s.Padding(16, 18),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.BgSurfaceAlt), s.BorderColor(accent)),
	).OnClick(onClick).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(12),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.TextMuted),
			)
			ui.Dynamic(func() {
				_ = a.DBReady.Get()
				_ = a.Servers.Get()
				ui.Text(valueFn()).Style(
					s.FontSize(22),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
			})
		})
		ui.Box().Style(
			s.Width(36),
			s.Height(36),
			s.Radius(9),
			s.Background(theme.BgElevated),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(accent))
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
			pill(fmt.Sprintf("%d", mainCnt), theme.AccentFrost, theme.BgElevated)
			pill(fmt.Sprintf("E %d", extraCnt), theme.Purple, theme.BgElevated)
			if sideCnt > 0 {
				pill(fmt.Sprintf("S %d", sideCnt), theme.TextSecondary, theme.BgElevated)
			}
		})
	})
}
