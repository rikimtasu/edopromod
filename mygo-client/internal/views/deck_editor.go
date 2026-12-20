package views

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderDeckEditor() {
	// Keep search reactive when user types or switches category/sort
	ui.Effect(func() {
		_ = a.SearchQuery.Get()
		_ = a.SearchCategory.Get()
		_ = a.SearchSort.Get()
		_ = a.SelectedBanlist.Get()
		a.RunSearch()
	})
	// Keep deck synced when user picks another deck from the dropdown
	ui.Effect(func() {
		name := a.SelectedDeck.Get()
		cur := a.CurrentDeck.Get()
		if name != "" && (cur == nil || cur.Name != name) {
			a.loadDeckByName(name)
		}
	})

	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Gap(0),
	).Children(func() {
		// 1. Left Pane: High-Density Modern Card Inspector (316px)
		a.renderCardInspector()

		// 2. Center Pane: Deck Canvas (Toolbar + Main / Extra / Side Grids)
		a.renderDeckCanvas()

		// 3. Right Pane: Instant Search + Virtualized Card Pool (332px)
		a.renderCardPool()
	})
}

func (a *App) renderCardInspector() {
	ui.Column().Style(
		s.Width(316),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(12, 14),
		s.Gap(10),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.Art.Version.Get()
			card := a.InspectedCard.Get()
			if card == nil {
				ui.Column().Style(
					s.Grow(1),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Gap(8),
				).Children(func() {
					ui.Image(a.Art.CardBack()).Fit(ui.Contain).Style(s.Width(170), s.Height(248))
					ui.Text("Click any card to inspect").Style(s.FontSize(12.5), s.TextColor(theme.TextMuted))
				})
				return
			}

			frameColor := theme.CardFrameColor(card.Type)
			bm := a.Art.Get(card.ID)
			db := a.GetDB()
			bl := (*data.Banlist)(nil)
			if db != nil {
				bl = db.BanlistByName(a.SelectedBanlist.Get())
			}
			lim := 3
			if bl != nil {
				lim = bl.LimitOf(card)
			}

			// Framed Card Art Stage
			ui.Box().Style(
				s.Width(s.Fill),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(10),
				s.Overflow(s.Clip),
				s.Direction(s.Vertical),
				s.Shrink(0),
			).Children(func() {
				// 3px card-frame color top accent strip
				ui.Box().Style(s.Width(s.Fill), s.Height(3), s.Background(frameColor))
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(10, 10),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Direction(s.Stacked),
				).Children(func() {
					ui.Image(bm).Fit(ui.Contain).Style(
						s.Width(186),
						s.Height(270),
						s.Radius(5),
					)
					if lim < 3 {
						ui.Box().Style(
							s.Position(s.Absolute),
							s.Left(14),
							s.Top(14),
						).Children(func() {
							renderBanBadge(lim, 24)
						})
					}
				})
			})

			// Card Title + Compact Meta Header (Zero wasted space!)
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Shrink(0)).Children(func() {
				ui.Text(card.Name).Style(
					s.FontSize(15),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
					s.MaxLines(2),
					s.LineHeight(1.22),
				)

				// Compact Badges Row: Attribute, Race, Kind, Scope, Passcode
				ui.Row().Style(s.Wrap(true), s.Gap(5), s.Align(s.Center)).Children(func() {
					if card.IsMonster() {
						if attr := card.AttributeName(); attr != "" {
							pill(attr, attrColor(attr), theme.BgElevated)
						}
						if race := card.RaceName(); race != "" {
							pill(race, theme.TextPrimary, theme.BgElevated)
						}
						for _, b := range card.TypeBadges() {
							pill(b, frameColor, theme.BgSurface)
						}
					} else {
						pill(card.PrimaryKind(), frameColor, theme.BgElevated)
					}
					pill(card.ScopeLabel(), theme.TextMuted, theme.BgSurface)
					pill(fmt.Sprintf("#%08d", card.ID), theme.TextDim, theme.BgSurface)
				})

				// Stat Strip for Monsters
				if card.IsMonster() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Background(theme.BgSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.BorderSubtle),
						s.Radius(7),
						s.Padding(6, 10),
						s.Align(s.Center),
					).Children(func() {
						ui.Text(card.StatSummary()).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.AccentFrost),
							s.SingleLine(true),
						)
					})
				}

				// Archetype Chips
				if db != nil {
					if arches := db.ArchetypesOf(card); len(arches) > 0 {
						ui.Row().Style(s.Wrap(true), s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Text("Archetype:").Style(s.FontSize(10.5), s.TextColor(theme.TextDim))
							for _, arch := range arches {
								archName := arch
								ui.Box().Style(
									s.Background(theme.BgElevated),
									s.BorderWidth(1),
									s.BorderColor(theme.BorderDefault),
									s.Radius(5),
									s.Padding(2, 7),
									s.Cursor(s.CursorPointer),
									s.Hover(s.BorderColor(theme.AccentFrost)),
								).OnClick(func() {
									a.SearchQuery.Set(archName)
								}).Children(func() {
									ui.Text(archName).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.AccentMint))
								})
							}
						})
					}
				}
			})

			// Scrollable Clean Effect Text Cards
			ui.ScrollView().Style(
				s.Grow(1),
				s.Width(s.Fill),
			).Children(func() {
				pend, mainEff := card.SplitDescription()
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					if pend != "" {
						renderEffectBlock("PENDULUM EFFECT", pend, theme.CardPendulum)
					}
					heading := "CARD EFFECT"
					if card.IsMonster() {
						if card.Type&data.TypeNormal != 0 && card.Type&data.TypeEffect == 0 {
							heading = "FLAVOR TEXT"
						} else {
							heading = "MONSTER EFFECT"
						}
					}
					if mainEff != "" {
						renderEffectBlock(heading, mainEff, frameColor)
					}
				})
			})

			// Quick Action Footer: Add to Main/Extra or Side
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Shrink(0)).Children(func() {
				ui.PrimaryButton("+ Add to Deck").Style(s.Grow(1), s.FontSize(12)).OnClick(func() {
					a.addCardToDeck(card.ID, false)
				})
				ui.Button("+ Side").Style(s.Width(84), s.FontSize(12)).OnClick(func() {
					a.addCardToDeck(card.ID, true)
				})
			})
		})
	})
}

func renderEffectBlock(label, body string, accent s.Color) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(8),
		s.Overflow(s.Clip),
		s.Gap(0),
	).Children(func() {
		ui.Box().Style(s.Width(3), s.Shrink(0), s.Background(accent))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(8, 10), s.Gap(4)).Children(func() {
			ui.Text(label).Style(
				s.FontSize(10),
				s.FontWeight(s.Bold),
				s.TextColor(accent),
			)
			ui.Text(body).Style(
				s.FontSize(12),
				s.LineHeight(1.42),
				s.TextColor(theme.TextPrimary),
			)
		})
	})
}

func (a *App) renderDeckCanvas() {
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Padding(12, 14),
		s.Gap(10),
	).Children(func() {
		// Modern Slim Top Toolbar (Row 1: Deck & Banlist Selectors + Primary Actions)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderSubtle),
			s.Radius(10),
			s.Padding(10, 12),
			s.Gap(8),
			s.Shrink(0),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("Deck").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextMuted))
				ui.Dynamic(func() {
					names := a.DeckNames.Get()
					if len(names) == 0 {
						names = []string{"Untitled"}
					}
					ui.Select(a.SelectedDeck, names).Style(s.Grow(1), s.MinWidth(140))
				})
				ui.Text("Banlist").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextMuted))
				ui.Dynamic(func() {
					ui.Select(a.SelectedBanlist, a.BanlistNames.Get()).Style(s.Width(175))
				})
				ui.PrimaryButton("Deck AI").Style(s.Padding(6, 14), s.FontWeight(s.Bold)).OnClick(func() {
					a.DeckAIOpen.Set(true)
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button("Save").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
					a.saveCurrentDeck()
				})
				ui.Button("Save As").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
					cur := a.CurrentDeck.Get()
					if cur != nil {
						a.SaveAsName.Set(cur.Name + " Copy")
					}
					a.SaveAsOpen.Set(true)
				})
				ui.Button("Sort").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
					if d := a.CurrentDeck.Get(); d != nil {
						d.SortDeck(a.GetDB())
						a.DeckDirty.Set(true)
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
					}
				})
				ui.Button("Shuffle").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
					if d := a.CurrentDeck.Get(); d != nil {
						d.Shuffle()
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
					}
				})
				ui.Button("Clear").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
					if d := a.CurrentDeck.Get(); d != nil {
						d.Main = nil
						d.Extra = nil
						d.Side = nil
						a.DeckDirty.Set(true)
						a.DeckVersion.Set(a.DeckVersion.Get() + 1)
					}
				})
				ui.Spacer()
				ui.Dynamic(func() {
					if a.DeckDirty.Get() {
						pill("Unsaved", theme.Yellow, theme.BgElevated)
					} else {
						pill("Saved", theme.Green, theme.BgElevated)
					}
				})
			})
		})

		// Scrollable Deck Grids (Main / Extra / Side)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				_ = a.DeckVersion.Get()
				_ = a.Art.Version.Get()
				db := a.GetDB()
				d := a.CurrentDeck.Get()
				if d == nil {
					d = &data.Deck{}
				}
				bl := (*data.Banlist)(nil)
				if db != nil {
					bl = db.BanlistByName(a.SelectedBanlist.Get())
				}

				mon, sp, tr := d.MainBreakdown(db)
				fu, sy, xy, lk := d.ExtraBreakdown(db)

				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					// Main Deck Section
					a.renderDeckSection(
						"MAIN DECK",
						len(d.Main),
						"40–60",
						fmt.Sprintf("Monster %d  ·  Spell %d  ·  Trap %d", mon, sp, tr),
						theme.AccentFrost,
						"main",
						d.Main,
						10,
						db,
						bl,
					)

					// Extra Deck Section
					a.renderDeckSection(
						"EXTRA DECK",
						len(d.Extra),
						"0–15",
						fmt.Sprintf("Fusion %d  ·  Synchro %d  ·  Xyz %d  ·  Link %d", fu, sy, xy, lk),
						theme.Purple,
						"extra",
						d.Extra,
						10,
						db,
						bl,
					)

					// Side Deck Section
					a.renderDeckSection(
						"SIDE DECK",
						len(d.Side),
						"0–15",
						"Right-click any card in deck to remove · Click to inspect",
						theme.AccentMint,
						"side",
						d.Side,
						10,
						db,
						bl,
					)
				})
			})
		})
	})
}

func (a *App) renderDeckSection(
	title string,
	count int,
	capHint string,
	breakdown string,
	accent s.Color,
	section string,
	cards []uint32,
	cols int,
	db *data.CardDB,
	bl *data.Banlist,
) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(10),
		s.Overflow(s.Clip),
		s.Gap(0),
	).Children(func() {
		// Section Header Bar
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.BgSurfaceAlt),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.BorderSubtle),
			s.Padding(7, 12),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(3), s.Height(14), s.Radius(2), s.Background(accent))
				ui.Text(title).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				pill(fmt.Sprintf("%d", count), theme.BgCanvas, accent)
				ui.Text(capHint).Style(s.FontSize(10.5), s.TextColor(theme.TextDim))
			})
			ui.Text(breakdown).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.SingleLine(true))
		})

		// Card Grid
		if len(cards) == 0 {
			ui.Box().Style(s.Width(s.Fill), s.Padding(16), s.Align(s.Center)).Children(func() {
				ui.Text("Empty — right-click or click + on any search result to add cards.").Style(
					s.FontSize(11.5),
					s.TextColor(theme.TextDim),
				)
			})
			return
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(8),
			s.Columns(s.Repeat(cols, s.Fr(1))),
			s.Gap(5),
		).Children(func() {
			for i, cid := range cards {
				idx := i
				cardID := cid
				bm := a.Art.Get(cardID)
				lim := 3
				var cardObj *data.Card
				if db != nil {
					cardObj = db.Cards[cardID]
					if cardObj != nil && bl != nil {
						lim = bl.LimitOf(cardObj)
					}
				}

				tile := ui.Box().Style(
					s.Width(s.Fill),
					s.AspectRatio(0.686),
					s.Radius(4),
					s.Overflow(s.Clip),
					s.Direction(s.Stacked),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.AccentFrost)),
				).OnClick(func() {
					if cardObj != nil {
						a.InspectedCard.Set(cardObj)
					}
				}).OnMenuPress(func(_ ui.Point) {
					if d := a.CurrentDeck.Get(); d != nil {
						if d.RemoveAt(section, idx) {
							a.DeckDirty.Set(true)
							a.DeckVersion.Set(a.DeckVersion.Get() + 1)
						}
					}
				})

				tile.Children(func() {
					ui.Image(bm).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					if lim < 3 {
						ui.Box().Style(s.Position(s.Absolute), s.Left(2), s.Top(2)).Children(func() {
							renderBanBadge(lim, 17)
						})
					}
				})
			}
		})
	})
}

func (a *App) renderCardPool() {
	ui.Column().Style(
		s.Width(332),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.BgSidebar),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(12, 12),
		s.Gap(8),
	).Children(func() {
		// Search Header
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("Card Pool").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
			ui.Dynamic(func() {
				n := len(a.SearchResults.Get())
				label := fmt.Sprintf("%d shown", n)
				if n >= 400 {
					label = "400+ matches"
				}
				pill(label, theme.AccentFrost, theme.BgElevated)
			})
		})

		// Search Box (EN + Japanese + Archetype + Effect text)
		ui.TextInput(a.SearchQuery).Placeholder("Search EN / 日本語 / archetype / effect...").Style(s.Width(s.Fill))

		// Category Filter Pills
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
			cats := []string{"All", "Monster", "Extra", "Spell", "Trap", "Pendulum"}
			for _, cat := range cats {
				c := cat
				ui.Dynamic(func() {
					active := a.SearchCategory.Get() == c
					bg := theme.BgSurface
					fg := theme.TextMuted
					if active {
						bg = theme.AccentFrost
						fg = theme.BgCanvas
					}
					ui.Box().Style(
						s.Background(bg),
						s.Radius(6),
						s.Padding(3, 8),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.BgHover)),
					).OnClick(func() {
						a.SearchCategory.Set(c)
					}).Children(func() {
						ui.Text(c).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				})
			}
		})

		// Sort Row
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text("Sort by").Style(s.FontSize(11), s.TextColor(theme.TextDim))
			ui.Select(a.SearchSort, []string{"Name", "ATK", "Level", "ID"}).Style(s.Width(116))
			ui.Button("Clear").Style(s.Padding(4, 9), s.FontSize(11)).OnClick(func() {
				a.SearchQuery.Set("")
				a.SearchCategory.Set("All")
			})
		})

		// Virtualized Card List
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.List(a.SearchResults, func(c *data.Card) uint32 { return c.ID }, func(c *data.Card, _ ui.ListRow) {
				card := c
				frameC := theme.CardFrameColor(card.Type)

				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(60),
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(7),
					s.Overflow(s.Clip),
					s.Align(s.Center),
					s.Gap(8),
					s.Padding(0, 8, 0, 0),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.BgSurfaceAlt), s.BorderColor(theme.BorderDefault)),
				).OnClick(func() {
					a.InspectedCard.Set(card)
				}).OnMenuPress(func(_ ui.Point) {
					a.addCardToDeck(card.ID, false)
				}).Children(func() {
					// 3px card-frame color left stripe
					ui.Box().Style(s.Width(3), s.Height(s.Fill), s.Background(frameC), s.Shrink(0))

					// Mini card thumbnail
					ui.Dynamic(func() {
						_ = a.Art.Version.Get()
						bm := a.Art.Get(card.ID)
						ui.Image(bm).Fit(ui.Cover).Style(
							s.Width(34),
							s.Height(50),
							s.Radius(3),
							s.Shrink(0),
						)
					})

					// Title + compact stat line
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(card.Name).Style(
							s.FontSize(12.5),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.TextPrimary),
							s.SingleLine(true),
						)
						ui.Text(card.CompactRowStats()).Style(
							s.FontSize(10.5),
							s.TextColor(theme.TextMuted),
							s.SingleLine(true),
						)
					})

					// Quick + Add button
					ui.Box().Style(
						s.Width(24),
						s.Height(24),
						s.Radius(6),
						s.Background(theme.BgElevated),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shrink(0),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.AccentFrost)),
					).OnClick(func() {
						a.InspectedCard.Set(card)
						a.addCardToDeck(card.ID, false)
					}).Children(func() {
						ui.Text("+").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
					})
				})
			}).RowHeight(66).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

func (a *App) addCardToDeck(id uint32, toSide bool) {
	d := a.CurrentDeck.Get()
	if d == nil {
		d = &data.Deck{Name: "Untitled", Path: filepath.Join(data.DeckDir(a.Root), "Untitled.ydk")}
		a.CurrentDeck.Set(d)
	}
	msg, ok := d.AddCard(a.GetDB(), id, toSide)
	if !ok {
		a.ShowToast(msg)
		return
	}
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
}

func (a *App) saveCurrentDeck() {
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	if d.Path == "" {
		name := data.SanitizeDeckName(d.Name)
		if name == "" {
			name = "New Deck"
		}
		d.Name = name
		d.Path = filepath.Join(data.DeckDir(a.Root), name+".ydk")
	}
	if err := data.SaveDeck(d); err != nil {
		a.ShowToast("Failed to save deck: " + err.Error())
		return
	}
	a.DeckDirty.Set(false)
	a.Config.LastDeck = d.Name
	_ = a.Config.Save()
	a.RefreshDeckList(d.Name)
	a.ShowToast("Saved deck \"" + d.Name + "\"")
}

func (a *App) renderSaveAsModal() {
	ui.Dialog(a.SaveAsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(400),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderDefault),
			s.Radius(12),
			s.Padding(20),
			s.Gap(12),
		)
		ui.Text("Save Deck As").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
		ui.TextInput(a.SaveAsName).Placeholder("Enter deck name...").Style(s.Width(s.Fill))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.SaveAsOpen.Set(false) })
			ui.PrimaryButton("Save Copy").OnClick(func() {
				name := data.SanitizeDeckName(a.SaveAsName.Get())
				if name == "" {
					return
				}
				d := a.CurrentDeck.Get()
				if d == nil {
					return
				}
				cp := d.Clone()
				cp.Name = name
				cp.Path = filepath.Join(data.DeckDir(a.Root), name+".ydk")
				if err := data.SaveDeck(cp); err != nil {
					a.ShowToast("Save failed: " + err.Error())
					return
				}
				a.CurrentDeck.Set(cp)
				a.DeckDirty.Set(false)
				a.SaveAsOpen.Set(false)
				a.RefreshDeckList(name)
				a.ShowToast("Saved as \"" + name + "\"")
			})
		})
	})
}

func (a *App) renderDeckAIModal() {
	ui.Dialog(a.DeckAIOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(680),
			s.MaxHeight(640),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderDefault),
			s.Radius(14),
			s.Padding(22),
			s.Gap(14),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Icon(theme.IconSparkles).Style(s.Width(20), s.Height(20), s.TextColor(theme.AccentFrost))
				ui.Column().Style(s.Gap(1)).Children(func() {
					ui.Text("Deck AI Assistant (EdopBot)").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
					ui.Text("Search all official archetypes & meta decks — newly auto-built decks save & appear in your Deck list automatically.").Style(
						s.FontSize(11.5),
						s.TextColor(theme.TextMuted),
					)
				})
			})
			ui.Button("Close").OnClick(func() { a.DeckAIOpen.Set(false) })
		})

		ui.Divider()

		// Searchable Combobox of ALL official archetypes + meta presets
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				fieldLabel("Archetype / Meta Deck (Searchable — All Official Archetypes)")
				ui.Dynamic(func() {
					ui.Combobox(a.DeckAIQuery, a.DeckAIArchetype.Get()).
						Placeholder("Type any archetype e.g. Blue-Eyes, Elfnote, Endymion, Sky Striker...").
						Style(s.Width(s.Fill))
				})
			})
			ui.Column().Style(s.Width(100), s.Gap(4)).Children(func() {
				fieldLabel("Format")
				ui.Select(a.DeckAIFormat, []string{"ocg", "tcg", "md"}).Style(s.Width(s.Fill))
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				fieldLabel("Main Size")
				ui.Select(a.DeckAIMainSize, []string{"40", "42", "45", "50", "60"}).Style(s.Width(76))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				fieldLabel("Sim Hands")
				ui.Select(a.DeckAISimHands, []string{"16", "32", "64", "128"}).Style(s.Width(78))
			})
			ui.Switch(a.DeckAIGA, "GA Ratio Polish")
		})

		// Action Buttons
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.PrimaryButton("Auto-Build Deck").Style(s.Grow(1)).OnClick(func() {
				q := strings.TrimSpace(a.DeckAIQuery.Get())
				act := deckopt.ActionAutoBuild
				if q == "" {
					act = deckopt.ActionAutoBuildFromDeck
				}
				a.runDeckOpt(act)
			})
			ui.Button("Optimize Ratios").Style(s.Grow(1)).OnClick(func() {
				a.runDeckOpt(deckopt.ActionOptimize)
			})
			ui.Button("Analyze Deck").Style(s.Grow(1)).OnClick(func() {
				a.runDeckOpt(deckopt.ActionAnalyze)
			})
			ui.Button("Brew Hybrid").Style(s.Grow(1)).OnClick(func() {
				a.runDeckOpt(deckopt.ActionBrew)
			})
		})

		// Report Box
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(250),
			s.Background(theme.BgCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderSubtle),
			s.Radius(8),
			s.Padding(12),
		).Children(func() {
			ui.Dynamic(func() {
				if a.DeckAIRunning.Get() {
					ui.Text("Running EdopBot optimizer & simulating hands...").Style(
						s.FontSize(12.5),
						s.TextColor(theme.AccentFrost),
					)
					return
				}
				ui.Text(a.DeckAIReport.Get()).Style(
					s.FontSize(11.5),
					s.LineHeight(1.42),
					s.TextColor(theme.TextSecondary),
				)
			})
		})
	})
}

func (a *App) runDeckOpt(act deckopt.Action) {
	if a.DeckAIRunning.Get() {
		return
	}
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	simH, _ := strconv.Atoi(a.DeckAISimHands.Get())
	req := deckopt.Request{
		Action:     act,
		Query:      strings.TrimSpace(a.DeckAIQuery.Get()),
		Format:     a.DeckAIFormat.Get(),
		MainSize:   mainSz,
		SideSize:   15,
		SimHands:   simH,
		OptimizeGA: a.DeckAIGA.Get(),
		InputDeck:  a.CurrentDeck.Get().Clone(),
	}
	a.DeckAIRunning.Set(true)
	a.DeckAIReport.Set("Running deckopt...")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res := a.DeckOpt.Run(ctx, req)
		a.uiDo(func() {
			a.DeckAIRunning.Set(false)
			report := res.Report
			if res.Success && res.OutputDeck != nil {
				out := res.OutputDeck
				out.SortDeck(a.GetDB())
				if res.SuggestedDeckName != "" {
					out.Name = res.SuggestedDeckName
					out.Path = filepath.Join(data.DeckDir(a.Root), out.Name+".ydk")
					if err := data.SaveDeck(out); err == nil {
						report = fmt.Sprintf("[Saved & selected \"%s\" in Deck list!]\n\n%s", out.Name, report)
						a.CurrentDeck.Set(out)
						a.DeckDirty.Set(false)
						a.RefreshDeckList(out.Name)
						a.ShowToast("Auto-Built & saved \"" + out.Name + "\"")
					}
				} else {
					cur := a.CurrentDeck.Get()
					if cur != nil {
						out.Name = cur.Name
						out.Path = cur.Path
					}
					a.CurrentDeck.Set(out)
					a.DeckDirty.Set(true)
					a.DeckVersion.Set(a.DeckVersion.Get() + 1)
					a.ShowToast("Optimized deck loaded")
				}
			}
			a.DeckAIReport.Set(report)
		})
	}()
}

func renderBanBadge(limit int, size float32) {
	bg := theme.Red
	fg := theme.TextPrimary
	txt := "0"
	if limit == 1 {
		bg = theme.Orange
		fg = theme.BgCanvas
		txt = "1"
	} else if limit == 2 {
		bg = theme.Yellow
		fg = theme.BgCanvas
		txt = "2"
	}
	ui.Box().Style(
		s.Width(size),
		s.Height(size),
		s.Radius(size/2),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(theme.BgCanvas),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(txt).Style(
			s.FontSize(size*0.62),
			s.FontWeight(s.Bold),
			s.TextColor(fg),
		)
	})
}

func attrColor(attr string) s.Color {
	switch attr {
	case "DARK":
		return s.Hex("#C594C5")
	case "LIGHT":
		return s.Hex("#F2D27A")
	case "FIRE":
		return s.Hex("#E06C75")
	case "WATER":
		return s.Hex("#61AFEF")
	case "WIND":
		return s.Hex("#7EC699")
	case "EARTH":
		return s.Hex("#D19A66")
	case "DIVINE":
		return s.Hex("#FFD166")
	default:
		return theme.TextPrimary
	}
}
