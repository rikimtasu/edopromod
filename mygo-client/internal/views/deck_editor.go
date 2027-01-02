package views

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/deckopt"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) shouldShowCNTools() bool {
	if a.SetShowCNToolsInEnglish != nil && a.SetShowCNToolsInEnglish.Get() {
		return true
	}
	lang := strings.ToLower(strings.TrimSpace(a.SetUILang.Get()))
	return strings.HasPrefix(lang, "zh")
}

func (a *App) renderDeckEditor() {
	ui.Dynamic(func() {
		a.bindShortcut(data.ActionDeckUndo, func() { a.undoDeck() })
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { a.redoDeck() })
		a.bindShortcut(data.ActionDeckRedo, func() { a.redoDeck() })
		a.bindShortcut(data.ActionDeckSave, func() { a.saveCurrentDeck() })
		a.bindShortcut(data.ActionDeckOdds, func() {
			a.drawConsistencyHand(5)
			a.OddsOpen.Set(true)
		})
		a.bindShortcut(data.ActionDeckNotes, func() { a.openDeckNotes() })
		a.bindShortcut(data.ActionDeckDiff, func() { a.openDeckDiff() })
		a.bindShortcut(data.ActionDeckTestHand, func() { a.launchConfiguredHandTest() })
		a.bindShortcut(data.ActionDeckExportPNG, func() { a.exportCurrentDeckPNG() })
		a.bindShortcut(data.ActionDeckOrganizer, func() { a.openDeckOrganizer() })
		a.bindShortcut(data.ActionDeckSnapshots, func() { a.openDeckSnapshots() })
		a.bindShortcut(data.ActionDeckBanlistDiff, func() { a.openBanlistDiff() })
	})

	ui.Effect(func() {
		_ = a.SearchQuery.Get()
		_ = a.SearchFavOnly.Get()
		_ = a.FavSubTab.Get()
		_ = a.FavoriteCards.Get()
		_ = a.SearchCategory.Get()
		_ = a.SearchSubtype.Get()
		_ = a.SearchAttr.Get()
		_ = a.SearchRace.Get()
		_ = a.SearchLimit.Get()
		_ = a.SearchLevel.Get()
		_ = a.SearchScale.Get()
		_ = a.SearchATKMin.Get()
		_ = a.SearchATKMax.Get()
		_ = a.SearchDEFMin.Get()
		_ = a.SearchDEFMax.Get()
		_ = a.SearchLinkMask.Get()
		_ = a.SearchEffectMask.Get()
		_ = a.SearchSort.Get()
		_ = a.SearchCNStandard.Get()
		_ = a.SelectedBanlist.Get()
		a.RunSearch()
	})
	ui.Watch(a.SelectedDeck.Get, func(name, _ string) { a.requestDeckSwitch(name) })

	ui.Dynamic(func() {
		// Allow for the fixed side panels, gutters and the two-row toolbar.
		compact := workspaceWidth() < 1200
		if compact {
			// Mobile 390px: Full-width segmented workspace (Deck | Search | Inspect)
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Background(theme.ColorSurface),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(theme.Sp2, theme.Sp3),
					s.Gap(theme.Sp2),
				).Children(func() {
					pane := a.DeckMobilePane.Get()
					tabs := []struct{ id, label string }{
						{"deck", a.T("deck.tab_deck")},
						{"search", a.T("deck.tab_pool")},
						{"inspect", a.T("deck.tab_inspect")},
					}
					for _, tb := range tabs {
						item := tb
						active := pane == item.id
						bg := theme.ColorCanvas
						fg := theme.InkSecondary
						bc := theme.ColorBorder
						if active {
							bg = theme.AccentSubtle
							fg = theme.ColorAccent
							bc = theme.ColorAccent
						}
						ui.ButtonBase().Style(
							s.Grow(1), s.MinWidth(0),
							s.Padding(theme.Sp1, theme.Sp2),
							s.Radius(6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.DeckMobilePane.Set(item.id)
						}).Children(func() {
							ui.Text(item.label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})

				ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
					switch a.DeckMobilePane.Get() {
					case "search":
						a.renderCardPool(true)
					case "inspect":
						a.renderCardInspector(true)
					default:
						a.renderDeckCanvas(true)
					}
				})
			})
			return
		}

		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(4, 8, 8), s.Gap(6)).Children(func() {
			a.renderCardInspector(false)
			a.renderDeckCanvas(false)
			a.renderCardPool(false)
		})
	})
}

// Upgraded YGOCardCompiler-inspired Card Inspector (PSCT breakdown, Link grid, Pendulum scales, Dossier).
func (a *App) renderCardInspector(fullWidth bool) {
	a.renderUpgradedCardInspector(fullWidth)
}

func (a *App) renderDeckCanvas(compact bool) {
	cols := 10
	pad := theme.Sp3
	if compact {
		cols = min(10, max(4, int(workspaceWidth()/64)))
		pad = theme.Sp2
	}
	canvasAttrs := []s.Attr{s.Grow(1), s.MinWidth(0), s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Background(theme.ColorSurface)}
	if !compact {
		canvasAttrs = append(canvasAttrs, s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(4), s.Overflow(s.Clip))
	}
	ui.Column().Style(canvasAttrs...).Children(func() {
		// Consolidated 2-Row Deck Studio Header + Progressive-Disclosure Tools Drawer
		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.WorkspaceGlass),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.NeosRim.Alpha(0.65)),
			s.Padding(8, theme.Sp3),
			s.Gap(6),
			s.Shrink(0),
		).Children(func() {
			// Row 1: Pin + Deck Selector + Banlist Selector + Primary Save + Test Hand + Deck AI
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Dynamic(func() {
					org := a.DeckOrganizer.Get()
					deckName := a.SelectedDeck.Get()
					if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
						deckName = d.Name
					}
					pinned := org != nil && deckName != "" && org.GetMeta(deckName).Pinned
					pinCol := theme.InkMuted
					pinBg := theme.ColorSurfaceRaised
					if pinned {
						pinCol = theme.ColorAccentBright
						pinBg = theme.AccentSubtle
					}
					ui.Box().Style(
						s.Width(30), s.Height(30), s.Radius(7),
						s.Background(pinBg), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer), s.Shrink(0),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
					).OnClick(func() {
						if org != nil && deckName != "" {
							org.TogglePin(deckName)
							a.saveDeckOrganizer(org)
						}
					}).Children(func() {
						iconTxt := "☆"
						if pinned {
							iconTxt = "★"
						}
						ui.Text(iconTxt).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(pinCol))
					})
				})
				ui.Dynamic(func() {
					names := a.DeckNames.Get()
					if len(names) == 0 {
						names = []string{"Untitled"}
					}
					ui.Select(a.SelectedDeck, names).Style(s.Grow(1), s.MinWidth(136))
				})
				ui.Dynamic(func() {
					w := s.Width(132)
					ui.Select(a.SelectedBanlist, a.BanlistNames.Get()).Style(w)
				})
				ui.Dynamic(func() {
					saveLbl := a.T("common.save")
					if a.DeckDirty.Get() {
						saveLbl = "● " + saveLbl
					}
					ui.PrimaryButton(saveLbl).Style(s.Padding(5, 14), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold)).OnClick(func() {
						a.saveCurrentDeck()
					}).KeyShortcuts(ui.Cmd, ui.KeyS)
				})
				if !compact {
					ui.Box().Style(
						s.Padding(5, 12),
						s.Radius(7),
						s.Background(theme.AccentSubtle),
						s.BorderWidth(1),
						s.BorderColor(theme.AccentBorder),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorAccent.Alpha(0.24))),
					).OnClick(func() {
						a.launchConfiguredHandTest()
					}).Children(func() {
						ui.Text("▶ "+a.T("deck.test_hand")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccentBright))
					})
					ui.Button("✦ "+a.T("deck.deck_ai")).Style(s.Padding(5, 12), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.DeckAIOpen.Set(true)
					})
				}
			})

			// Row 2: Segmented Core Deck Actions (left) + Compact Role Ratio Bar & Progressive "Tools ▾" Trigger (right)
			ghostAction := func(label string, disabled bool, onClick func()) ui.Element {
				fg := theme.InkSecondary
				cur := s.CursorPointer
				if disabled {
					fg = theme.TextDim
					cur = s.CursorDefault
				}
				el := ui.Box().Style(
					s.Padding(3, 7),
					s.Radius(5),
					s.Cursor(cur),
					s.Hover(s.Background(func() s.Color {
						if disabled {
							return s.Transparent
						}
						return theme.ColorSurfaceHover
					}())),
				)
				if !disabled {
					el = el.OnClick(onClick)
				}
				el.Children(func() {
					ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Medium), s.TextColor(fg))
				})
				return el
			}

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				// Unified quiet segmented action strip
				ui.Row().Style(
					s.Wrap(true),
					s.Align(s.Center),
					s.Background(theme.ColorCanvas.Alpha(0.65)),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(7),
					s.Padding(2, 4),
					s.Gap(2),
				).Children(func() {
					ui.Dynamic(func() {
						canUndo := a.DeckCanUndo.Get()
						canRedo := a.DeckCanRedo.Get()
						ghostAction("↶", !canUndo, func() { a.undoDeck() }).KeyShortcuts(ui.Cmd, ui.KeyZ)
						ghostAction("↷", !canRedo, func() { a.redoDeck() }).KeyShortcuts(ui.Cmd, ui.KeyY)
					})
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(theme.BorderSubtle), s.Margin(0, 2))
					ghostAction(a.T("deck.sort"), false, func() {
						if d := a.CurrentDeck.Get(); d != nil {
							a.pushDeckUndo()
							d.SortDeck(a.GetDB())
							a.DeckDirty.Set(true)
							a.DeckVersion.Set(a.DeckVersion.Get() + 1)
							a.Audio.PlaySFX(audio.SFXShuffle)
						}
					})
					ghostAction(a.T("deck.shuffle"), false, func() {
						if d := a.CurrentDeck.Get(); d != nil {
							a.pushDeckUndo()
							d.Shuffle()
							a.DeckDirty.Set(true)
							a.DeckVersion.Set(a.DeckVersion.Get() + 1)
							a.Audio.PlaySFX(audio.SFXShuffle)
						}
					})
					ghostAction(a.T("deck.clear_deck"), false, func() {
						if a.CurrentDeck.Get() == nil {
							return
						}
						if a.SetConfirmClearDeck.Get() {
							a.DeckClearConfirmOpen.Set(true)
							return
						}
						a.clearCurrentDeckNow()
					})
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(theme.BorderSubtle), s.Margin(0, 2))
					ghostAction(a.T("deck.ydke"), false, func() {
						a.YDKEError.Set("")
						a.YDKEInput.Set("")
						a.YDKESaveName.Set("")
						a.YDKEOpen.Set(true)
					})
					ghostAction("PNG", false, func() {
						a.exportCurrentDeckPNG()
					}).KeyShortcuts(ui.Cmd, ui.KeyE)
					ghostAction(a.T("deck.odds"), false, func() {
						a.drawConsistencyHand(5)
						a.OddsOpen.Set(true)
					}).KeyShortcuts(ui.Cmd, ui.KeyH)
					if compact {
						ghostAction(a.T("deck.test_hand"), false, func() { a.launchConfiguredHandTest() })
						ghostAction(a.T("deck.deck_ai"), false, func() { a.DeckAIOpen.Set(true) })
					}
				})

				// Right side: Live Role Ratio mini-pill + "Tools & File ▾" progressive disclosure button
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Dynamic(func() {
						_ = a.DeckVersion.Get()
						_ = a.DeckRolesRev.Get()
						d := a.CurrentDeck.Get()
						if d == nil || len(d.Main) == 0 || compact {
							return
						}
						roles := data.LoadDeckRoles(a.Root, d.Name)
						sum := data.ComputeDeckRoleSummary(d, a.GetDB(), roles)
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							for _, item := range []struct {
								lbl string
								cnt int
								col s.Color
							}{
								{"S", sum.Starters, s.Hex(data.CardRoleColorHex(data.RoleStarter))},
								{"E", sum.Extenders, s.Hex(data.CardRoleColorHex(data.RoleExtender))},
								{"HT", sum.Handtraps, s.Hex(data.CardRoleColorHex(data.RoleHandtrap))},
								{"B", sum.Boardbreakers, s.Hex(data.CardRoleColorHex(data.RoleBoardbreaker))},
							} {
								if item.cnt == 0 {
									continue
								}
								ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
									ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(item.col))
									ui.Text(fmt.Sprintf("%s%d", item.lbl, item.cnt)).Style(s.Font(theme.UIFontMono), s.FontSize(10), s.TextColor(theme.InkSecondary))
								})
							}
							ui.Row().Style(s.Width(52), s.Height(5), s.Radius(3), s.Background(theme.ColorCanvas), s.Overflow(s.Clip), s.Gap(0)).Children(func() {
								for _, seg := range []struct {
									cnt int
									col s.Color
								}{
									{sum.Starters, s.Hex(data.CardRoleColorHex(data.RoleStarter))},
									{sum.Extenders, s.Hex(data.CardRoleColorHex(data.RoleExtender))},
									{sum.Handtraps, s.Hex(data.CardRoleColorHex(data.RoleHandtrap))},
									{sum.Boardbreakers, s.Hex(data.CardRoleColorHex(data.RoleBoardbreaker))},
									{sum.Garnets, s.Hex(data.CardRoleColorHex(data.RoleGarnet))},
									{sum.Other, theme.BorderStrong},
								} {
									if seg.cnt > 0 {
										ui.Box().Style(s.Grow(float32(seg.cnt)), s.Height(5), s.Background(seg.col))
									}
								}
							})
						})
					})

					ui.Dynamic(func() {
						open := a.DeckToolsOpen != nil && a.DeckToolsOpen.Get()
						bg := theme.ColorSurfaceRaised
						bc := theme.ColorBorder
						fg := theme.InkSecondary
						lbl := "Tools ▾"
						if open {
							bg = theme.AccentSubtle
							bc = theme.AccentBorder
							fg = theme.ColorAccentBright
							lbl = "Tools ▴"
						}
						ui.Box().Style(
							s.Padding(3, 9),
							s.Radius(6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).OnClick(func() {
							if a.DeckToolsOpen != nil {
								a.DeckToolsOpen.Set(!open)
							}
						}).Children(func() {
							ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					})
				})
			})

			// Collapsible Secondary Tools & Deck File Management Tray (Progressive Disclosure)
			ui.Dynamic(func() {
				if a.DeckToolsOpen == nil || !a.DeckToolsOpen.Get() {
					return
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.ColorCanvas.Alpha(0.75)),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(8),
					s.Padding(theme.Sp2, theme.Sp3),
					s.Gap(6),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Text(a.T("deck.sec_file")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(theme.InkMuted), s.Padding(0, 4, 0, 0))
							ui.Button(a.T("deck.save_as")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								if cur := a.CurrentDeck.Get(); cur != nil {
									a.SaveAsName.Set(cur.Name + " Copy")
								}
								a.SaveAsOpen.Set(true)
							})
							ui.Button(a.T("common.rename")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								if cur := a.CurrentDeck.Get(); cur != nil {
									a.RenameName.Set(cur.Name)
									a.RenameOpen.Set(true)
								}
							})
							ui.Button(a.T("common.delete")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								if cur := a.CurrentDeck.Get(); cur != nil && cur.Name != "" {
									a.DeleteDeckOpen.Set(true)
								}
							})
							ui.Button(a.T("deck.organizer")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openDeckOrganizer()
							})
							ui.Button(a.T("deck.snapshots")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openDeckSnapshots()
							})
						})

						ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Text(a.T("deck.sec_analyze")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.TextColor(theme.InkMuted), s.Padding(0, 4, 0, 0))
							ui.Button(a.T("deck.combos")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.ComboGuidesOpen.Set(true)
							})
							ui.Button(a.T("deck.side_plans")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openSidePlansModal()
							})
							ui.Button(a.T("deck.notes")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openDeckNotes()
							})
							ui.Button(a.T("deck.stats")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								deckName := a.SelectedDeck.Get()
								if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
									deckName = d.Name
								}
								a.HistoryDeckFilter.Set(deckName)
								a.ReplaysSubTab.Set("history")
								a.SwitchTab(TabReplays)
							})
							ui.Button(a.T("deck.diff")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openDeckDiff()
							})
							ui.Button(a.T("banlist.diff_btn")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.openBanlistDiff()
							})
							ui.Button(a.T("deck.hand_config")).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.HandTestOpen.Set(true)
							})
							ui.Button("?").Style(s.Padding(3, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.ShortcutsOpen.Set(true)
							})
						})
					})
					a.renderDeckMetaStrip()
				})
			})
		})

		// Flat, high-density Main / Extra / Side grids
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				_ = a.DeckVersion.Get()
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
				val := data.ValidateDeck(d, db, bl)

				ui.Column().Style(s.Width(s.Fill), s.Padding(pad), s.Gap(theme.Sp2)).Children(func() {
					if !val.Legal {
						a.renderLegalityBanner(d, db, bl, val)
					}
					if len(d.Main)+len(d.Extra)+len(d.Side) > 0 {
						ui.Text(a.T("deck.card_controls")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
					}
					a.renderDeckSection(a.T("deck.main_deck"), len(d.Main), fmt.Sprintf("%dM · %dS · %dT", mon, sp, tr), "main", d.Main, cols, db, bl)
					a.renderDeckSection(a.T("deck.extra_deck"), len(d.Extra), fmt.Sprintf("%dF · %dS · %dX · %dL", fu, sy, xy, lk), "extra", d.Extra, cols, db, bl)
					a.renderDeckSection(a.T("deck.side_deck"), len(d.Side), "", "side", d.Side, cols, db, bl)
				})
			})
		})
	})
}

func (a *App) renderDeckSection(
	title string,
	count int,
	breakdown string,
	section string,
	cards []uint32,
	cols int,
	db *data.CardDB,
	bl *data.Banlist,
) {
	accent := theme.ColorAccent
	if section == "extra" {
		accent = theme.NeosSignal
	} else if section == "side" {
		accent = theme.CatMauve
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.BgInput),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(3),
		s.Padding(7, 9),
		s.Gap(6),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.InsetShadow(r, 3, 0, 1, 8, 0, s.RGBA(0, 0, 0, 0.55))
		p.Line(r.X, r.Y+1, r.X+min(r.W*0.35, 110), r.Y+1, 1.5, accent.Alpha(0.75))
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
					theme.PaintDiamondEmblem(p, r, accent)
				})
				ui.Text(title).Style(
					s.FontSize(11.5),
					s.FontWeight(s.Bold),
					s.LetterSpacing(0.9),
					s.TextColor(theme.ColorInk),
				)
				ui.Box().Style(
					s.Padding(1, 7),
					s.Radius(2),
					s.Background(accent.Alpha(0.16)),
					s.BorderWidth(1),
					s.BorderColor(accent.Alpha(0.42)),
				).Children(func() {
					ui.Text(fmt.Sprintf("%d", count)).Style(
						s.Font(theme.UIFontMono),
						s.FontSize(11.5),
						s.FontWeight(s.Bold),
						s.TextColor(accent),
					)
				})
			})
			if breakdown != "" {
				ui.Text(breakdown).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkMuted))
			}
		})

		if len(cards) == 0 {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(40),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				ui.Text(a.T("deck.pool_add_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
			})
			return
		}

		ui.Box().Style(
			s.Width(s.Fill),
			s.Columns(s.Repeat(cols, s.Fr(1))),
			s.Gap(theme.Sp1),
		).Children(func() {
			for i, cid := range cards {
				idx := i
				cardID := cid
				lim := 3
				var cardObj *data.Card
				if db != nil {
					cardObj = db.Cards[cardID]
					if cardObj != nil && bl != nil {
						lim = bl.LimitOf(cardObj)
					}
				}

				remove := func() { a.removeDeckCardAt(section, idx) }
				ui.Box().Group().Style(
					s.Width(s.Fill),
					s.AspectRatio(0.686),
					s.Radius(3),
					s.Overflow(s.Clip),
					s.Direction(s.Stacked),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Y(-3), s.Scale(1.04)),
					ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}),
				).OnClick(func() {
					if cardObj != nil {
						a.InspectedCard.Set(cardObj)
					}
				}).OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind != ui.PointerPress {
						return
					}
					switch {
					case ev.Button == 1:
						remove()
					case ev.Button == 2 || (ev.Button == 0 && ev.Mods&ui.Shift != 0):
						a.moveDeckCard(section, idx)
					case ev.Button == 0 && ev.Mods&ui.Ctrl != 0:
						a.addCardToDeck(cardID, section == "side")
					case ev.Button == 0 && ev.Clicks == 2:
						remove()
					}
				}).Children(func() {
					ui.Image(func() ui.ImageSource {
						_ = a.Art.Version.Get()
						return a.Art.Get(cardID)
					}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					ui.ButtonBase().Label(a.T("deck.remove_one")).Tooltip(a.T("deck.remove_one")).Style(
						s.Position(s.Absolute), s.Top(2), s.Right(2), s.Width(20), s.Height(20),
						s.Radius(4), s.Background(theme.ColorCanvas), s.Opacity(0.72),
						s.GroupHover(s.Opacity(1)), s.Hover(s.Background(theme.DuelCrimson)),
						s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					).OnClick(remove).OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Button == 1 {
							remove()
						}
					}).Children(func() {
						ui.Text("−").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					if lim < 3 {
						ui.Box().Style(s.Position(s.Absolute), s.Left(2), s.Top(2)).Children(func() {
							renderBanBadge(lim, 17)
						})
					}
					if cardObj != nil && cardObj.IsLegend() {
						ui.Box().Style(
							s.Position(s.Absolute), s.Left(2), s.Bottom(2),
							s.Padding(1, 4), s.Radius(3),
							s.Background(s.RGBA(20, 14, 4, 0.92)),
							s.BorderWidth(1), s.BorderColor(theme.MillenniumGold),
						).Children(func() {
							ui.Text("LEGEND").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						})
					} else if cardObj != nil && cardObj.IsMaximum() {
						maxCol := s.Hex("#FF8A2B")
						ui.Box().Style(
							s.Position(s.Absolute), s.Left(2), s.Bottom(2),
							s.Padding(1, 4), s.Radius(3),
							s.Background(s.RGBA(28, 12, 6, 0.92)),
							s.BorderWidth(1), s.BorderColor(maxCol),
						).Children(func() {
							ui.Text("MAX").Style(s.FontSize(7.5), s.FontWeight(s.Bold), s.TextColor(maxCol))
						})
					}
				})
			}
		})
	})
}

func (a *App) resetSearchFilters() {
	a.ActiveSearchPreset.Set("")
	a.SearchQuery.Set("")
	a.SearchCategory.Set("All")
	a.SearchSubtype.Set("All Type")
	a.SearchAttr.Set("All Attr")
	a.SearchRace.Set("All Race")
	a.SearchLimit.Set("All Limit")
	a.SearchLevel.Set("")
	a.SearchScale.Set("")
	a.SearchATKMin.Set("")
	a.SearchATKMax.Set("")
	a.SearchDEFMin.Set("")
	a.SearchDEFMax.Set("")
	a.SearchLinkMask.Set(0)
	a.SearchEffectMask.Set(0)
	a.SearchFavOnly.Set(false)
}

func (a *App) applySearchPreset(p data.SearchPreset) {
	if a.ActiveSearchPreset.Get() == p.ID {
		a.resetSearchFilters()
		return
	}
	a.resetSearchFilters()
	a.ActiveSearchPreset.Set(p.ID)
	if p.Category != "" {
		a.SearchCategory.Set(p.Category)
	}
	if p.Subtype != "" {
		a.SearchSubtype.Set(p.Subtype)
	}
	a.SearchLevel.Set(p.Level)
	a.SearchQuery.Set(p.Query)
	a.SearchEffectMask.Set(p.EffectMask)
}

const poolColumns = 4

func (a *App) renderCardPool(fullWidth bool) {
	// Leave a gutter for the scrollbar and keep virtual rows in sync with the art.
	tileWidth, nameHeight := float32(78), float32(0)
	if fullWidth {
		tileWidth = min(142, (workspaceWidth()-32)/poolColumns)
		nameHeight = 17
	}
	artHeight := tileWidth * 86 / 59
	colW := s.Width(344)
	borderL := s.BorderWidth(1)
	radius := s.Radius(4)
	if fullWidth {
		colW = s.Width(s.Fill)
		borderL = s.BorderWidth(0)
		radius = s.Radius(0)
	}
	ui.Column().Style(
		colW,
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.ColorSurface),
		borderL, radius, s.Overflow(s.Clip),
		s.BorderColor(theme.ColorBorder),
		s.Gap(0),
	).Children(func() {
		// Compact search + filter header
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(10, 10),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.BorderSubtle),
			s.Gap(6),
			s.Shrink(0),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.TextInput(a.SearchQuery).Placeholder(a.T("deck.search_placeholder")).Style(s.Grow(1))
				ui.Dynamic(func() {
					if a.SearchQuery.Get() != "" {
						ui.Button("×").Style(s.Padding(4, 7), s.FontSize(11.5)).OnClick(func() {
							a.SearchQuery.Set("")
						})
					}
				})
				ui.Select(a.SearchSort, []string{"Name", "ATK", "DEF", "Level", "ID"}).Style(s.Width(76))
				ui.Dynamic(func() {
					open := a.FiltersOpen.Get()
					lbl := a.T("deck.filters")
					if open {
						lbl = a.T("common.close")
					}
					ui.Button(lbl).Style(s.Padding(5, 8), s.FontSize(11.5)).OnClick(func() {
						a.FiltersOpen.Set(!open)
					})
				})
			})
			// Tri-Standard Chinese Card Search (auto-hidden in clean English mode unless enabled) + Result Count
			ui.Dynamic(func() {
				showCN := a.shouldShowCNTools()
				curStd := data.NormalizeCNStandard(a.SearchCNStandard.Get())
				count := len(a.SearchResults.Get())
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
					if showCN {
						ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
							for _, std := range []struct{ id, lbl string }{
								{data.CNStandardAll, "All CN"},
								{data.CNStandardNW, "NW"},
								{data.CNStandardOfficial, "简中"},
								{data.CNStandardMD, "MD"},
							} {
								st := std
								active := curStd == st.id
								bg, fg, bc := theme.ColorCanvas, theme.InkMuted, theme.ColorBorder
								if active {
									bg, fg, bc = theme.AccentSubtle, theme.ColorAccent, theme.ColorAccent
								}
								ui.Box().Style(
									s.Padding(1, 6), s.Radius(4), s.Background(bg),
									s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer),
								).OnClick(func() {
									a.SearchCNStandard.Set(st.id)
									if a.Config != nil {
										a.Config.CNSearchStandard = st.id
										_ = a.Config.Save()
									}
								}).Children(func() {
									ui.Text(st.lbl).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(fg))
								})
							}
						})
					} else {
						ui.Text(a.T("deck.search_syntax_hint")).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
					}
					ui.Text(a.Tf("deck.results_count", count)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(2)).Children(func() {
				cats := []string{"All", "Monster", "Extra", "Spell", "Trap", "Rush"}
				for _, cat := range cats {
					c := cat
					ui.Dynamic(func() {
						active := a.SearchCategory.Get() == c
						fg := theme.InkMuted
						bg := theme.ColorSurface
						borderB := theme.ColorSurface
						if active {
							fg = theme.ColorAccent
							bg = theme.AccentSubtle
							borderB = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(3, 6),
							s.Radius(4),
							s.Background(bg),
							s.BorderWidth(0, 0, 2, 0),
							s.BorderColor(borderB),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).OnClick(func() {
							a.SearchCategory.Set(c)
						}).Children(func() {
							ui.Text(c).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					})
				}
				ui.Dynamic(func() {
					favOnly := a.SearchFavOnly.Get()
					fg := theme.InkMuted
					bg := theme.ColorSurface
					if favOnly {
						fg = theme.ColorAccent
						bg = theme.AccentSubtle
					}
					ui.Box().Style(
						s.Padding(3, 6),
						s.Radius(4),
						s.Background(bg),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
					).OnClick(func() {
						a.SearchFavOnly.Set(!favOnly)
					}).Children(func() {
						ui.Text("★ "+a.T("deck.staples")).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(fg))
					})
				})
			})

			// Bookmark Sub-Tabs when Favorites / Staples filter is active
			ui.Dynamic(func() {
				if !a.SearchFavOnly.Get() {
					return
				}
				curTab := a.FavSubTab.Get()
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
					for _, ft := range []struct{ id, lbl string }{
						{"all", "All Favs"},
						{"handtrap", "Handtraps"},
						{"breaker", "Breakers"},
						{"starter", "Starters"},
						{"extra", "Extra"},
					} {
						item := ft
						bg := theme.ColorCanvas
						fg := theme.InkMuted
						if curTab == item.id {
							bg = theme.AccentSubtle
							fg = theme.ColorAccent
						}
						ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(bg), s.Cursor(s.CursorPointer)).OnClick(func() {
							a.FavSubTab.Set(item.id)
						}).Children(func() {
							ui.Text(item.lbl).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})
			})

			// Active filter status pill (quick-preset cloud tucked cleanly into the Filters drawer)
			ui.Dynamic(func() {
				activePreset := a.ActiveSearchPreset.Get()
				hasAnyFilter := activePreset != "" || a.SearchQuery.Get() != "" || a.SearchCategory.Get() != "All" || a.SearchSubtype.Get() != "All Type" || a.SearchEffectMask.Get() != 0 || a.SearchLevel.Get() != "" || a.SearchFavOnly.Get()
				if !hasAnyFilter && !a.FiltersOpen.Get() {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
					if a.FiltersOpen.Get() {
						for _, pr := range data.BuiltInSearchPresets() {
							item := pr
							active := activePreset == item.ID
							bg := theme.ColorSurfaceRaised
							fg := theme.InkSecondary
							if active {
								bg = theme.AccentSubtle
								fg = theme.ColorAccentBright
							}
							ui.Box().Style(
								s.Padding(3, 7),
								s.Radius(5),
								s.Background(bg),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.ColorSurfaceHover)),
							).OnClick(func() {
								a.applySearchPreset(item)
							}).Children(func() {
								ui.Text(a.T(item.I18nKey)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg))
							})
						}
					} else if activePreset != "" {
						for _, pr := range data.BuiltInSearchPresets() {
							if pr.ID == activePreset {
								ui.Box().Style(s.Padding(2, 7), s.Radius(5), s.Background(theme.AccentSubtle)).Children(func() {
									ui.Text(a.Tf("deck.filter_prefix", a.T(pr.I18nKey))).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccentBright))
								})
								break
							}
						}
					}
					if hasAnyFilter {
						ui.Box().Style(
							s.Padding(2, 7),
							s.Radius(5),
							s.Background(theme.StatusCrimson.Alpha(0.16)),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.resetSearchFilters()
						}).Children(func() {
							ui.Text("× "+a.T("preset.reset")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.StatusCrimson))
						})
					}
				})
			})

			// Collapsible Advanced Filter Drawer (Attribute, Race, Subtype, Limit, Lv/Scale, ATK/DEF)
			ui.Dynamic(func() {
				if !a.FiltersOpen.Get() {
					return
				}
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(6),
					s.Padding(8),
					s.Gap(6),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						attrs := append([]string{"All Attr"}, data.AllAttributes()[1:]...)
						races := append([]string{"All Race"}, data.AllRaces()[1:]...)
						ui.Select(a.SearchAttr, attrs).Style(s.Grow(1), s.MinWidth(0))
						ui.Select(a.SearchRace, races).Style(s.Grow(1), s.MinWidth(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Select(a.SearchSubtype, []string{"All Type", "Normal", "Effect", "Fusion", "Ritual", "Synchro", "Xyz", "Pendulum", "Link", "Tuner"}).Style(s.Grow(1), s.MinWidth(0))
						ui.Select(a.SearchLimit, []string{"All Limit", "Forbidden", "Limited", "Semi-Limited", "Unlimited"}).Style(s.Grow(1), s.MinWidth(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.TextInput(a.SearchLevel).Placeholder("Lv/Rk/Lk").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.SearchScale).Placeholder(a.T("card.scale")).Style(s.Grow(1), s.MinWidth(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.TextInput(a.SearchATKMin).Placeholder("ATK >=").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.SearchATKMax).Placeholder("ATK <=").Style(s.Grow(1), s.MinWidth(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.TextInput(a.SearchDEFMin).Placeholder("DEF >=").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.SearchDEFMax).Placeholder("DEF <=").Style(s.Grow(1), s.MinWidth(0))
						ui.Button(a.T("common.reset")).Style(s.Padding(4, 8), s.FontSize(11)).OnClick(func() {
							a.resetSearchFilters()
						})
					})

					// Link Marker 3x3 Grid & Effect Category Selector
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(2, 0, 0, 0)).Children(func() {
						ui.Dynamic(func() {
							lm := a.SearchLinkMask.Get()
							type lmBtn struct {
								lbl  string
								mask uint32
							}
							rows := [][]lmBtn{
								{{"↖", 0x040}, {"↑", 0x080}, {"↗", 0x100}},
								{{"←", 0x008}, {"·", 0}, {"→", 0x020}},
								{{"↙", 0x001}, {"↓", 0x002}, {"↘", 0x004}},
							}
							ui.Column().Style(s.Gap(2)).Children(func() {
								for _, row := range rows {
									r := row
									ui.Row().Style(s.Gap(2)).Children(func() {
										for _, btn := range r {
											b := btn
											active := b.mask != 0 && (lm&b.mask) != 0
											bg := theme.ColorSurface
											fg := theme.InkMuted
											bc := theme.ColorBorder
											if active {
												bg = theme.AccentSubtle
												fg = theme.ColorAccent
												bc = theme.ColorAccent
											}
											ui.Box().Style(
												s.Width(22), s.Height(18), s.Radius(3),
												s.Background(bg), s.BorderWidth(1), s.BorderColor(bc), s.Align(s.Center), s.Justify(s.Center),
												s.Cursor(s.CursorPointer),
											).OnClick(func() {
												if b.mask == 0 {
													a.SearchLinkMask.Set(0)
												} else {
													a.SearchLinkMask.Set(lm ^ b.mask)
												}
											}).Children(func() {
												ui.Text(b.lbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg))
											})
										}
									})
								}
							})
						})

						ui.Column().Style(s.Grow(1), s.Gap(5), s.Align(s.End)).Children(func() {
							ui.Dynamic(func() {
								em := a.SearchEffectMask.Get()
								lbl := "Effect Filters..."
								if em != 0 {
									lbl = "Effects (Active)"
								}
								ui.Button(lbl).Style(s.Width(s.Fill), s.Padding(5, 8), s.FontSize(11)).OnClick(func() {
									a.EffectFilterOpen.Set(true)
								})
							})
							ui.Button(a.T("deck.download_art")).Style(s.Width(s.Fill), s.Padding(5, 8), s.FontSize(11)).OnClick(func() {
								if d := a.CurrentDeck.Get(); d != nil {
									ids := make([]uint32, 0, len(d.Main)+len(d.Extra)+len(d.Side))
									ids = append(ids, d.Main...)
									ids = append(ids, d.Extra...)
									ids = append(ids, d.Side...)
									for _, id := range ids {
										_ = a.Art.Get(id)
									}
									a.ShowToast(fmt.Sprintf("Queued art sync for %d deck cards", len(ids)))
								}
							})
						})
					})
				})
			})
		})

		// Virtualized card image grid for fast visual browsing and deck building.
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
			ui.List(a.SearchGridRows, func(row []*data.Card) uint32 {
				if len(row) == 0 || row[0] == nil {
					return 0
				}
				return row[0].ID
			}, func(row []*data.Card, _ ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(4), s.Padding(4, 6)).Children(func() {
					for _, result := range row {
						if result == nil {
							continue
						}
						card := result
						frameC := theme.CardFrameColor(card.Type)
						ui.Column().Style(
							s.Width(tileWidth), s.Shrink(0), s.Gap(2),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).Children(func() {
							ui.Box().Label(card.Name).Tooltip(card.Name+"\n"+card.CompactRowStats()).Style(
								s.Width(s.Fill), s.Height(artHeight), s.Radius(3), s.Overflow(s.Clip),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1), s.BorderColor(frameC),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								a.InspectedCard.Set(card)
							}).OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
									a.InspectedCard.Set(card)
									a.addCardToDeck(card.ID, false)
								} else if ev.Kind == ui.PointerPress && (ev.Button == 1 || ev.Button == 2) {
									a.InspectedCard.Set(card)
									a.addCardToDeck(card.ID, true)
								}
							}).Children(func() {
								ui.Image(func() ui.ImageSource {
									_ = a.Art.Version.Get()
									return a.Art.Get(card.ID)
								}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
								if card.IsLegend() {
									ui.Box().Style(
										s.Position(s.Absolute), s.Left(3), s.Bottom(3),
										s.Padding(1, 4), s.Radius(3),
										s.Background(s.RGBA(20, 14, 4, 0.92)),
										s.BorderWidth(1), s.BorderColor(theme.MillenniumGold),
									).Children(func() {
										ui.Text("LEGEND").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
									})
								} else if card.IsMaximum() {
									maxCol := s.Hex("#FF8A2B")
									ui.Box().Style(
										s.Position(s.Absolute), s.Left(3), s.Bottom(3),
										s.Padding(1, 4), s.Radius(3),
										s.Background(s.RGBA(28, 12, 6, 0.92)),
										s.BorderWidth(1), s.BorderColor(maxCol),
									).Children(func() {
										ui.Text("MAX").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(maxCol))
									})
								}
								ui.Dynamic(func() {
									_ = a.DeckVersion.Get()
									if d := a.CurrentDeck.Get(); d != nil {
										if count := d.CountCopies(a.GetDB(), card.ID); count > 0 {
											ui.ButtonBase().Label(a.T("deck.remove_one")).Tooltip(a.T("deck.remove_one")).Style(
												s.Position(s.Absolute), s.Top(3), s.Right(3),
												s.Padding(4, 6), s.Radius(4),
												s.Background(theme.ColorCanvas.Alpha(0.9)),
												s.Hover(s.Background(theme.DuelCrimson)),
												s.Cursor(s.CursorPointer),
											).OnClick(func() {
												a.InspectedCard.Set(card)
												a.removeOneCopyFromDeck(card.ID)
											}).Children(func() {
												ui.Text(fmt.Sprintf("×%d  −", count)).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
											})
										}
									}
								})
							})
							if fullWidth {
								ui.Text(card.Name).Style(s.Width(s.Fill), s.Height(nameHeight-2), s.FontSize(11), s.SingleLine(true), s.TextColor(theme.TextPrimary)).TooltipTruncated()
							}
							ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Box().Style(
									s.Grow(1), s.Height(23), s.Radius(4), s.Background(theme.ColorSurfaceRaised),
									s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.AccentSubtle)),
								).OnClick(func() {
									a.InspectedCard.Set(card)
									a.addCardToDeck(card.ID, false)
								}).Children(func() {
									addLbl := "+ Main"
									if card.IsExtra() {
										addLbl = "+ Extra"
									}
									ui.Text(addLbl).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
								})
								ui.Box().Style(
									s.Width(26), s.Height(23), s.Radius(4), s.Background(theme.ColorSurfaceRaised),
									s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.BlueSubtle)),
								).OnClick(func() {
									a.InspectedCard.Set(card)
									a.addCardToDeck(card.ID, true)
								}).Children(func() {
									ui.Text("S").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.CatBlue))
								})
							})
						})
					}
				})
			}).RowHeight(artHeight+35+nameHeight).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
}

// Shift-click or middle-click moves one copy. A full destination swaps back the last card
// that belongs in the source section, keeping the total number of cards fixed.
func (a *App) moveDeckCard(section string, idx int) {
	d := a.CurrentDeck.Get()
	if d == nil || idx < 0 {
		return
	}
	db := a.GetDB()
	isExtra := func(id uint32) bool {
		return db != nil && db.Cards[id] != nil && db.Cards[id].IsExtra()
	}
	from, to, limit := &d.Main, &d.Side, 15
	switch section {
	case "main":
	case "extra":
		from = &d.Extra
	case "side":
		if idx >= len(d.Side) {
			return
		}
		from, to, limit = &d.Side, &d.Main, 60
		if isExtra(d.Side[idx]) {
			to, limit = &d.Extra, 15
		}
	default:
		return
	}
	if idx >= len(*from) {
		return
	}
	if len(*to) >= limit && !a.SetIgnoreDeckLimits.Get() {
		j := len(*to) - 1
		for j >= 0 && section != "side" && isExtra((*to)[j]) != (section == "extra") {
			j--
		}
		if j < 0 {
			a.ShowToast(a.T("deck.no_swap"))
			return
		}
		a.pushDeckUndo()
		(*from)[idx], (*to)[j] = (*to)[j], (*from)[idx]
	} else {
		a.pushDeckUndo()
		*to = append(*to, (*from)[idx])
		d.RemoveAt(section, idx)
	}
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	a.Audio.PlaySFX(audio.SFXSet)
}

func (a *App) renderDeckSwitchModal() {
	ui.Dialog(a.deckSwitchOpen, func(panel ui.Element) {
		panel.Style(s.Width(340), s.Background(theme.BgSurface), s.Radius(8), s.Padding(16), s.Gap(12))
		ui.Text(a.Tf("deck.switch_confirm", a.pendingDeckName)).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.TextPrimary))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.T("common.cancel")).OnClick(func() { a.deckSwitchOpen.Set(false) })
			ui.PrimaryButton(a.T("common.discard")).OnClick(func() {
				a.deckSwitchOpen.Set(false)
				a.loadDeckByName(a.pendingDeckName)
			})
		})
	})
}

func (a *App) clearCurrentDeckNow() {
	if d := a.CurrentDeck.Get(); d != nil {
		a.pushDeckUndo()
		d.Main = nil
		d.Extra = nil
		d.Side = nil
		a.DeckDirty.Set(true)
		a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	}
}

func (a *App) renderClearDeckConfirmModal() {
	ui.Dynamic(func() {
		if !a.DeckClearConfirmOpen.Get() {
			return
		}
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(theme.ScrimOverlay), s.Align(s.Center), s.Justify(s.Center), s.Padding(theme.Sp3),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(360), s.Background(theme.ColorSurface),
				s.BorderWidth(1), s.BorderColor(theme.AccentBorder), s.Radius(10),
				s.Padding(theme.Sp5), s.Gap(theme.Sp3),
			).Children(func() {
				ui.Text(a.T("deck.clear_confirm_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.Text(a.T("deck.clear_confirm_body")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() { a.DeckClearConfirmOpen.Set(false) })
					ui.PrimaryButton(a.T("deck.clear_deck")).OnClick(func() {
						a.DeckClearConfirmOpen.Set(false)
						a.clearCurrentDeckNow()
					})
				})
			})
		})
	})
}

func (a *App) addCardToDeck(id uint32, toSide bool) {
	d := a.CurrentDeck.Get()
	if d == nil {
		d = &data.Deck{Name: "Untitled"}
		a.CurrentDeck.Set(d)
	}
	before := snapshotDeck(d)
	if a.SetIgnoreDeckLimits.Get() {
		if toSide {
			d.Side = append(d.Side, id)
		} else if db := a.GetDB(); db != nil && db.Cards[id] != nil && db.Cards[id].IsExtra() {
			d.Extra = append(d.Extra, id)
		} else {
			d.Main = append(d.Main, id)
		}
	} else {
		msg, ok := d.AddCard(a.GetDB(), id, toSide)
		if !ok {
			a.ShowToast(msg)
			return
		}
	}
	a.finishDeckCardEdit(before)
}

func (a *App) finishDeckCardEdit(before deckSnapshot) {
	a.recordDeckUndo(before)
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	a.Audio.PlaySFX(audio.SFXSet)
}

func (a *App) removeDeckCardAt(section string, idx int) {
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	before := snapshotDeck(d)
	if d.RemoveAt(section, idx) {
		a.finishDeckCardEdit(before)
	}
}

func (a *App) removeOneCopyFromDeck(id uint32) {
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	before := snapshotDeck(d)
	if d.RemoveOne(a.GetDB(), id) {
		a.finishDeckCardEdit(before)
	}
}

func (a *App) saveCurrentDeck() {
	d := a.CurrentDeck.Get()
	if d == nil {
		return
	}
	if d.Path == "" {
		cp := d.Clone()
		if cp.Name == "" {
			cp.Name = "New Deck"
		}
		var err error
		d, err = data.SaveDeckCopy(a.Root, cp, a.GetDB(), a.SetAddCardNames.Get())
		if err != nil {
			a.ShowToast(a.Tf("common.save_failed", err.Error()))
			return
		}
	} else if err := data.SaveDeckWithOptions(d, a.GetDB(), a.SetAddCardNames.Get()); err != nil {
		a.ShowToast(a.Tf("common.save_failed", err.Error()))
		return
	}
	_, _, _ = data.CreateDeckSnapshot(a.Root, d, "", false)
	a.DeckDirty.Set(false)
	a.DeckNames.Set(data.ListDecks(a.Root))
	a.setCurrentDeck(d)
	a.Audio.PlaySFX(audio.SFXActivate)
	a.ShowToast("Saved " + d.Name)
}

func (a *App) renderYDKEModal() {
	ui.Dialog(a.YDKEOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(620),
			s.MaxHeight(680),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(8),
			s.Padding(18),
			s.Gap(12),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("export.title")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			ui.Button(a.T("common.close")).OnClick(func() { a.YDKEOpen.Set(false) })
		})

		// Enhanced Deck Export Suite: Format Tabs + Live Preview + 1-Click Copy / Save File
		ui.Dynamic(func() {
			_ = a.DeckVersion.Get()
			cur := a.CurrentDeck.Get()
			fmtKey := a.DeckExportFormat.Get()
			if fmtKey == "" {
				fmtKey = data.DeckExportDiscord
			}
			formatted := data.FormatDeckExport(cur, a.GetDB(), fmtKey)

			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				// Format selector tabs
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
					tabs := []struct {
						id, label string
					}{
						{data.DeckExportDiscord, a.T("export.discord")},
						{data.DeckExportMarkdown, a.T("export.markdown")},
						{data.DeckExportText, a.T("export.text")},
						{data.DeckExportYDKE, "YDKE"},
						{data.DeckExportYDK, ".ydk"},
					}
					for _, tb := range tabs {
						item := tb
						active := fmtKey == item.id
						bg := theme.ColorCanvas
						fg := theme.InkSecondary
						bc := theme.ColorBorder
						if active {
							bg = theme.AccentSubtle
							fg = theme.ColorAccent
							bc = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(4, 10),
							s.Radius(6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.DeckExportFormat.Set(item.id)
						}).Children(func() {
							ui.Text(item.label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})

				// Scrollable live export preview
				ui.ScrollView().Style(
					s.Width(s.Fill),
					s.Height(180),
					s.Background(theme.BgInput),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(6),
					s.Padding(8, 10),
				).Children(func() {
					if formatted == "" {
						ui.Text(a.T("export.empty")).Style(s.FontSize(11.5), s.TextColor(theme.InkMuted))
						return
					}
					ui.Text(formatted).Style(s.FontSize(11.5), s.TextColor(theme.TextSecondary))
				})

				// Action buttons: Copy active format, Save to file, plus quick YDKE copy
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
						ui.PrimaryButton(a.T("export.copy_active")).OnClick(func() {
							if formatted == "" {
								return
							}
							if err := data.WriteClipboard(formatted); err != nil {
								a.ShowToast("Clipboard error: " + err.Error())
								return
							}
							a.Audio.PlaySFX(audio.SFXActivate)
							a.ShowToast(a.Tf("export.copied_toast", strings.ToUpper(fmtKey)))
						})
						ui.Button(a.T("export.save_file")).OnClick(func() {
							outPath, err := data.SaveDeckExportFile(a.Root, cur, a.GetDB(), fmtKey)
							if err != nil {
								a.ShowToast(err.Error())
								return
							}
							a.Audio.PlaySFX(audio.SFXActivate)
							a.ShowToast(a.Tf("export.saved_toast", filepath.Base(outPath)))
						})
					})
					if fmtKey != data.DeckExportYDKE {
						ui.Button(a.T("export.copy_ydke")).OnClick(func() {
							ydkeStr := data.FormatDeckExport(cur, a.GetDB(), data.DeckExportYDKE)
							if err := data.WriteClipboard(ydkeStr); err != nil {
								a.ShowToast("Clipboard error: " + err.Error())
								return
							}
							a.Audio.PlaySFX(audio.SFXActivate)
							a.ShowToast(a.Tf("export.copied_toast", "YDKE"))
						})
					}
				})
			})
		})

		ui.Divider()

		// Import section: ydke://, Omega Base64, .ydk text/path, or card names
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.TextInput(a.YDKEInput).Placeholder(a.T("deck.ydke_input_hint")).Style(s.Grow(1))
				ui.Button(a.T("common.paste")).OnClick(func() {
					txt, err := data.ReadClipboard()
					if err != nil {
						a.YDKEError.Set(a.Tf("common.clipboard_err", err.Error()))
						return
					}
					a.YDKEInput.Set(strings.TrimSpace(txt))
					a.YDKEError.Set("")
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.TextInput(a.YDKESaveName).Placeholder(a.T("deck.ydke_save_hint")).Style(s.Grow(1))
				ui.Button(a.T("common.import")).OnClick(func() {
					a.applyYDKEImport(false)
				})
				ui.PrimaryButton(a.T("deck.import_save")).OnClick(func() {
					a.applyYDKEImport(true)
				})
			})

			ui.Dynamic(func() {
				errMsg := a.YDKEError.Get()
				if errMsg == "" {
					return
				}
				ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(theme.DuelCrimson))
			})
		})
	})
}

func (a *App) applyYDKEImport(saveToDisk bool) {
	raw := strings.TrimSpace(a.YDKEInput.Get())
	if raw == "" {
		// Convenience: if input is empty, try reading directly from clipboard!
		if clip, err := data.ReadClipboard(); err == nil && strings.TrimSpace(clip) != "" {
			raw = strings.TrimSpace(clip)
			a.YDKEInput.Set(raw)
		}
	}
	deck, kind, err := data.ImportDeckText(raw, a.GetDB())
	if err != nil {
		a.YDKEError.Set(err.Error())
		return
	}
	deck.SortDeck(a.GetDB())

	if saveToDisk {
		if customName := data.SanitizeDeckName(a.YDKESaveName.Get()); customName != "" {
			deck.Name = customName
		}
		saved, err := data.SaveDeckCopy(a.Root, deck, a.GetDB(), a.SetAddCardNames.Get())
		if err != nil {
			a.YDKEError.Set("Save failed: " + err.Error())
			return
		}
		a.RefreshDeckList(saved.Name)
		a.YDKEOpen.Set(false)
		a.Audio.PlaySFX(audio.SFXActivate)
		a.ShowToast(a.Tf("common.saved_fmt", saved.Name))
		return
	}

	a.applyDeckContents(deck)
	if db := a.GetDB(); db != nil && len(deck.Main) > 0 {
		if c := db.Cards[deck.Main[0]]; c != nil {
			a.InspectedCard.Set(c)
		}
	}
	a.YDKEOpen.Set(false)
	a.Audio.PlaySFX(audio.SFXActivate)
	a.ShowToast(fmt.Sprintf("Imported %s (%d Main · %d Extra · %d Side)", kind, len(deck.Main), len(deck.Extra), len(deck.Side)))
}

// Applying an import or an AI build edits the open deck. Never retain a
// source file's path or a temporary sidecar path as the next Save target.
func (a *App) applyDeckContents(deck *data.Deck) {
	a.pushDeckUndo()
	deck.Name, deck.Path = "", ""
	if cur := a.CurrentDeck.Get(); cur != nil {
		deck.Name, deck.Path = cur.Name, cur.Path
	}
	a.CurrentDeck.Set(deck)
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
}

func (a *App) renderSaveAsModal() {
	ui.Dialog(a.SaveAsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(360),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderDefault),
			s.Radius(8),
			s.Padding(16),
			s.Gap(12),
		)
		ui.Text(a.T("deck.save_as_title")).Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
		ui.TextInput(a.SaveAsName).Placeholder(a.T("deck.deck_name_hint")).Style(s.Width(s.Fill))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.T("common.cancel")).OnClick(func() { a.SaveAsOpen.Set(false) })
			ui.PrimaryButton(a.T("common.save")).OnClick(func() {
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
				saved, err := data.SaveDeckCopy(a.Root, cp, a.GetDB(), a.SetAddCardNames.Get())
				if err != nil {
					a.ShowToast(a.Tf("common.save_failed", err.Error()))
					return
				}
				a.DeckDirty.Set(false)
				a.SaveAsOpen.Set(false)
				a.RefreshDeckList(saved.Name)
				a.ShowToast(a.Tf("common.saved_fmt", saved.Name))
			})
		})
	})
}

func (a *App) renderRenameDeckModal() {
	ui.Dialog(a.RenameOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(360),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(8),
			s.Padding(16),
			s.Gap(12),
		)
		ui.Text(a.T("deck.rename_title")).Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
		ui.TextInput(a.RenameName).Placeholder(a.T("deck.new_deck_name_hint")).Style(s.Width(s.Fill))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.T("common.cancel")).OnClick(func() { a.RenameOpen.Set(false) })
			ui.PrimaryButton(a.T("common.rename")).OnClick(func() {
				cur := a.CurrentDeck.Get()
				if cur == nil {
					return
				}
				oldName := cur.Name
				newPath, err := data.RenameDeck(a.Root, oldName, a.RenameName.Get())
				if err != nil {
					a.ShowToast(err.Error())
					return
				}
				newName := data.SanitizeDeckName(a.RenameName.Get())
				a.DeckOrganizer.Set(data.LoadDeckOrganizer(a.Root))
				renamed := cur.Clone()
				renamed.Name, renamed.Path = newName, newPath
				if a.SoloBotDeck.Get() == oldName {
					a.SoloBotDeck.Set(newName)
				}
				a.RenameOpen.Set(false)
				a.DeckNames.Set(data.ListDecks(a.Root))
				a.setCurrentDeck(renamed)
				a.ShowToast(a.Tf("common.renamed_fmt", newName))
			})
		})
	})
}

func (a *App) renderDeleteDeckModal() {
	ui.Dialog(a.DeleteDeckOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(360),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.DuelCrimson),
			s.Radius(8),
			s.Padding(16),
			s.Gap(12),
		)
		name := ""
		if cur := a.CurrentDeck.Get(); cur != nil {
			name = cur.Name
		}
		ui.Text(a.T("deck.delete_confirm_title")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.DuelCrimson))
		ui.Text(name).Style(s.FontSize(13), s.TextColor(theme.TextPrimary))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(a.T("common.cancel")).OnClick(func() { a.DeleteDeckOpen.Set(false) })
			ui.PrimaryButton(a.T("common.delete")).OnClick(func() {
				if err := data.DeleteDeck(a.Root, name); err != nil {
					a.ShowToast(a.Tf("common.delete_failed", err.Error()))
					return
				}
				if org := a.DeckOrganizer.Get(); org != nil {
					org.DeleteDeck(name)
					a.saveDeckOrganizer(org)
				}
				a.DeleteDeckOpen.Set(false)
				names := data.ListDecks(a.Root)
				a.DeckNames.Set(names)
				if len(names) > 0 {
					a.loadDeckByName(names[0])
					if a.SoloBotDeck.Get() == name {
						a.SoloBotDeck.Set(names[0])
					}
				} else {
					a.clearDeckHistory()
					a.DeckDirty.Set(false)
					a.SoloBotDeck.Set("")
					a.setCurrentDeck(&data.Deck{})
				}
				a.ShowToast(a.Tf("common.deleted_fmt", name))
			})
		})
	})
}

func (a *App) renderDeckAIModal() {
	ui.Dialog(a.DeckAIOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(660),
			s.MaxHeight(680),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(8),
			s.Padding(18),
			s.Gap(10),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("deck.ai_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			ui.Row().Style(s.Gap(6)).Children(func() {
				ui.Button(a.T("deck.ai_update_meta")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.runDeckOpt(deckopt.ActionUpdateMeta)
				})
				ui.Button(a.T("common.close")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() { a.DeckAIOpen.Set(false) })
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Dynamic(func() {
				ui.Combobox(a.DeckAIQuery, a.DeckAIArchetype.Get()).
					Placeholder(a.T("deck.ai_query_hint")).
					Style(s.Grow(1))
			})
			ui.Button("+ Add").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.addQueryTermsToCombo()
			})
			ui.Select(a.DeckAIFormat, []string{"ocg", "tcg", "md", "none"}).Style(s.Width(80))
			ui.Select(a.DeckAIMainSize, []string{"40", "42", "45", "50", "60"}).Style(s.Width(64))
		})

		// Unlimited Multi-Archetype Combination Chips (up to any amount)
		ui.Dynamic(func() {
			combo := a.DeckAICombo.Get()
			if len(combo) == 0 {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text(fmt.Sprintf("Combo (%d):", len(combo))).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				for idx, term := range combo {
					i := idx
					label := term
					ui.Box().Style(
						s.Padding(2, 7), s.Radius(4), s.Background(theme.BgElevated),
						s.BorderWidth(1), s.BorderColor(theme.ColorAccent), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(theme.DuelCrimson)),
					).OnClick(func() {
						a.removeComboArchetypeAt(i)
					}).Children(func() {
						ui.Text(label+" ×").Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
					})
				}
				ui.Box().Style(
					s.Padding(2, 7), s.Radius(4), s.Background(theme.ColorCanvas),
					s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.DuelCrimson)),
				).OnClick(func() {
					a.DeckAICombo.Set([]string{})
				}).Children(func() {
					ui.Text(a.T("common.clear")).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
				})
			})
		})

		// Quick Combine Splash Engines (appends to unlimited combination list)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Text(a.T("deck.ai_quick_splash")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
			splashes := []string{"Fiendsmith", "Primite", "Horus", "Kashtira", "Bystial", "Adventure", "Toy Box", "Azamina", "Millennium"}
			for _, eng := range splashes {
				engine := eng
				ui.Box().Style(
					s.Padding(2, 7), s.Radius(4), s.Background(theme.ColorCanvas),
					s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(theme.ColorAccent)),
				).OnClick(func() {
					a.addQueryTermsToCombo()
					a.addArchetypeToCombo(engine)
				}).Children(func() {
					ui.Text("+ "+engine).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
				})
			}
		})

		// Simulation & Stress-Test Controls (Sim Hands, Opp Hand-Trap Rate, Side Size, Pure Archetype, GA Polish)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(a.T("deck.ai_sim_hands")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
				ui.Select(a.DeckAISimHands, []string{"32", "64", "128"}).Style(s.Width(68))
				ui.Text(a.T("deck.ai_opp_ht")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
				ui.Select(a.DeckAIOppHTRate, []string{"0%", "35%", "50%", "75%"}).Style(s.Width(72))
				ui.Text(a.T("deck.side")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
				ui.Select(a.DeckAISideSize, []string{"15", "0"}).Style(s.Width(58))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Switch(a.DeckAICasual, "Pure Archetype")
				ui.Switch(a.DeckAIGA, "GA Polish")
			})
		})

		// 1-Click Banlist-Aware Staple Packages & Native Deck Completion
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(a.T("deck.ai_quick_fill")).Style(s.FontSize(11), s.TextColor(theme.InkMuted))
			ui.Button("+ Handtraps").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.applyNativePackage(data.PackageHandtraps)
			})
			ui.Button("+ Breakers").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.applyNativePackage(data.PackageBreakers)
			})
			ui.Button("+ Anti-HT").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.applyNativePackage(data.PackageAntiHT)
			})
			ui.Button("+ Side 15").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.applyNativePackage(data.PackageSideStaples)
			})
			ui.Button(a.T("deck.ai_complete")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.runNativeCompleteDeck(a.DeckAICasual != nil && a.DeckAICasual.Get())
			})
		})

		// Out-of-the-Box Deck Lab: Mechanical DNA Wild Hybrids, Small World Solver, Secret Tech Radar, Counter-Meta Assassin & Constraints
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text(a.T("deck.ai_lab")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
			ui.Select(a.DeckAIConstraint, data.ConstraintModes).Style(s.Width(132))
			ui.Button(a.T("deck.ai_wild_hybrid")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.runWildHybridDNA()
			})
			ui.Button(a.T("deck.ai_small_world")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.runSmallWorldSolver()
			})
			ui.Button(a.T("deck.ai_secret_tech")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.runSecretTechRadar()
			})
			ui.Button(a.T("deck.ai_counter_meta")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
				a.runCounterMetaAssassin()
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.End), s.Gap(6)).Children(func() {
			ui.PrimaryButton(a.T("deck.ai_auto_build")).OnClick(func() {
				q := a.effectiveDeckAIQuery()
				terms := data.ParseArchetypeComboTerms(q)
				pure := a.DeckAICasual != nil && a.DeckAICasual.Get()
				if q != "" && (pure || a.DeckAIFormat.Get() == "tcg" || a.DeckAIFormat.Get() == "ocg" || a.DeckAIFormat.Get() == "md" || len(terms) >= 3) {
					a.runOfflineNativeAutoBuildWithPure(pure)
					return
				}
				act := deckopt.ActionAutoBuild
				if q == "" {
					act = deckopt.ActionAutoBuildFromDeck
				}
				a.runDeckOpt(act)
			})
			ui.Button(a.T("deck.ai_pure_build")).OnClick(func() {
				a.runOfflineNativeAutoBuildWithPure(true)
			})
			ui.Button(a.T("deck.ai_quick_build")).OnClick(func() {
				a.runOfflineNativeAutoBuild()
			})
			ui.Button(a.T("deck.ai_randomize")).OnClick(func() {
				arches := a.DeckAIArchetype.Get()
				if len(arches) > 0 {
					pick := arches[rand.Intn(len(arches))]
					a.DeckAICombo.Set([]string{})
					a.DeckAIQuery.Set(pick)
					if a.DeckAICasual != nil && a.DeckAICasual.Get() {
						a.runOfflineNativeAutoBuildWithPure(true)
					} else {
						a.runDeckOpt(deckopt.ActionAutoBuild)
					}
				}
			})
			ui.Button(a.T("deck.ai_optimize")).OnClick(func() { a.runDeckOpt(deckopt.ActionOptimize) })
			ui.Button(a.T("deck.ai_analyze")).OnClick(func() { a.runDeckOpt(deckopt.ActionAnalyze) })
			ui.Button(a.T("deck.ai_brew")).OnClick(func() { a.runDeckOpt(deckopt.ActionBrew) })
		})

		// Before vs. After Stress-Test & Diff Preview Card
		ui.Dynamic(func() {
			pending := a.DeckAIPending.Get()
			diff := a.DeckAIDiff.Get()
			if pending == nil || diff == nil {
				return
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(theme.BgElevated),
				s.BorderWidth(1),
				s.BorderColor(theme.AccentFrost),
				s.Radius(6),
				s.Padding(10),
				s.Gap(6),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(fmt.Sprintf("Preview: %d Main · %d Extra · %d Side", len(pending.Main), len(pending.Extra), len(pending.Side))).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text("1,000-Hand Stress-Test Delta").Style(s.FontSize(10.5), s.TextColor(theme.AccentFrost))
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12)).Children(func() {
					ui.Text(fmt.Sprintf("Role estimate: %.1f%% -> %.1f%% (%+.1f%%)", diff.BeforePlayable*100, diff.AfterPlayable*100, (diff.AfterPlayable-diff.BeforePlayable)*100)).Style(s.FontSize(11), s.TextColor(theme.TextPrimary))
					ui.Text(fmt.Sprintf("1-HT: %.1f%% -> %.1f%% (%+.1f%%)", diff.BeforeHT1*100, diff.AfterHT1*100, (diff.AfterHT1-diff.BeforeHT1)*100)).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
					ui.Text(fmt.Sprintf("2-HT: %.1f%% -> %.1f%% (%+.1f%%)", diff.BeforeHT2*100, diff.AfterHT2*100, (diff.AfterHT2-diff.BeforeHT2)*100)).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
				})
				if len(diff.AddedCards) > 0 || len(diff.RemovedCards) > 0 {
					addShow := diff.AddedCards
					addSuffix := ""
					if len(addShow) > 6 {
						addSuffix = fmt.Sprintf(" (+%d more)", len(addShow)-6)
						addShow = addShow[:6]
					}
					remShow := diff.RemovedCards
					remSuffix := ""
					if len(remShow) > 6 {
						remSuffix = fmt.Sprintf(" (+%d more)", len(remShow)-6)
						remShow = remShow[:6]
					}
					if len(addShow) > 0 {
						ui.Text(a.Tf("deck.ai_added_fmt", strings.Join(addShow, ", ")+addSuffix)).Style(s.FontSize(10.5), s.TextColor(theme.StatusEmerald))
					}
					if len(remShow) > 0 {
						ui.Text(a.Tf("deck.ai_removed_fmt", strings.Join(remShow, ", ")+remSuffix)).Style(s.FontSize(10.5), s.TextColor(theme.StatusCrimson))
					}
				}
				check := a.deckCheck.Get()
				if check.progress != "" {
					ui.Text(check.progress).Style(s.FontSize(11), s.TextColor(theme.AccentFrost))
				} else if check.available && a.isDeckValidated(pending) {
					ui.Text("Validated in 8 live duels.").Style(s.FontSize(11), s.TextColor(theme.StatusEmerald))
				} else if check.available {
					ui.Text("Ready to apply. Optional: Validate runs 8 live duels to test and tune slots.").Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
				}
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.End), s.Gap(6)).Children(func() {
					if check.progress != "" {
						ui.Button(a.T("common.cancel")).OnClick(a.cancelPendingValidation)
					} else {
						ui.PrimaryButton(a.T("deck.ai_apply")).OnClick(func() { a.applyPendingDeckAI(false) })
						ui.Button(a.T("deck.ai_save_new")).OnClick(func() { a.applyPendingDeckAI(true) })
						if check.available && !a.isDeckValidated(pending) {
							ui.Button("Validate · 8 live duels").OnClick(a.validatePendingDeck)
						}
					}
					ui.Button(a.T("common.discard")).OnClick(func() {
						a.resetDeckCheck()
						a.DeckAIPending.Set(nil)
						a.DeckAIPendingName.Set("")
						a.DeckAIDiff.Set(nil)
					})
				})
			})
		})

		ui.Dynamic(func() {
			running := a.DeckAIRunning.Get()
			rep := a.DeckAIReport.Get()
			if !running && rep == "" {
				return
			}
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Height(180),
				s.Background(theme.BgCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(6),
				s.Padding(10),
			).Children(func() {
				if running {
					ui.Text(a.T("common.running")).Style(s.FontSize(12), s.TextColor(theme.AccentFrost))
					return
				}
				ui.Text(rep).Style(s.FontSize(11.5), s.LineHeight(1.4), s.TextColor(theme.TextSecondary))
			})
		})
	})
}

func (a *App) activeDeckBanlist() *data.Banlist {
	db := a.GetDB()
	if db == nil {
		return nil
	}
	return db.BanlistByName(a.SelectedBanlist.Get())
}

func (a *App) stageDeckAIResult(out *data.Deck, suggestedName, report string) {
	db := a.GetDB()
	if out == nil {
		a.DeckAIReport.Set(report)
		return
	}
	a.resetDeckCheck()
	if a.DeckAICasual != nil && a.DeckAICasual.Get() {
		trimmed, removed := duel.TrimCompetitiveStaples(out, db)
		if removed > 0 {
			out = trimmed
			report += fmt.Sprintf("\nCasual / Pure mode: trimmed %d competitive staple(s).", removed)
		}
	}
	out.SortDeck(db)
	before := a.CurrentDeck.Get()
	var roles map[uint32]data.CardRole
	if before != nil && before.Name != "" {
		roles = data.LoadDeckRoles(a.Root, before.Name)
	}
	diff := data.CompareDeckBuilds(before, out, db, roles)
	a.DeckAIPending.Set(out)
	a.DeckAIPendingName.Set(suggestedName)
	a.DeckAIDiff.Set(&diff)
	a.DeckAIReport.Set(report)
}

func (a *App) applyPendingDeckAI(saveAsNew bool) {
	out := a.DeckAIPending.Get()
	if out == nil {
		return
	}
	if !a.canAcceptDeck(out) {
		a.ShowToast("Wait for or cancel the running validation first.")
		return
	}
	db := a.GetDB()
	out = out.Clone()
	out.SortDeck(db)
	suggested := strings.TrimSpace(a.DeckAIPendingName.Get())
	if saveAsNew {
		name := suggested
		if name == "" {
			if q := strings.TrimSpace(a.DeckAIQuery.Get()); q != "" {
				name = data.SanitizeDeckName(q)
			} else if cur := a.CurrentDeck.Get(); cur != nil && cur.Name != "" {
				name = cur.Name + "_AI"
			} else {
				name = "AI_Deck"
			}
		}
		out.Name = name
		saved, err := data.SaveDeckCopy(a.Root, out, db, a.SetAddCardNames.Get())
		if err != nil {
			a.ShowToast("Save failed: " + err.Error())
			return
		}
		out = saved
		a.RefreshDeckList(out.Name)
		a.ShowToast(a.Tf("common.saved_fmt", out.Name))
	} else {
		a.applyDeckContents(out)
		a.ShowToast("Applied AI build to current deck")
	}

	// Auto-generate Going 1st / Going 2nd Side Matchup Plans when a Side Deck is present.
	if len(out.Side) > 0 && out.Name != "" {
		roles := data.LoadDeckRoles(a.Root, out.Name)
		autoPlans := data.AutoGenerateSidePlans(out, db, roles)
		if len(autoPlans) > 0 {
			st := data.LoadSidePlans(a.Root)
			for _, pl := range autoPlans {
				st.UpsertPlan(out.Name, pl)
			}
			_ = data.SaveSidePlans(a.Root, st)
			a.SidePlansRev.Set(a.SidePlansRev.Get() + 1)
		}
	}

	a.resetDeckCheck()
	a.DeckAIPending.Set(nil)
	a.DeckAIPendingName.Set("")
	a.DeckAIDiff.Set(nil)
}

func (a *App) applyNativePackage(pkg string) {
	cur := a.CurrentDeck.Get()
	if cur == nil {
		a.ShowToast("No active deck")
		return
	}
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	if mainSz < 40 {
		mainSz = 40
	}
	cloned := cur.Clone()
	added, msg := data.ApplyStaplePackage(cloned, a.GetDB(), a.activeDeckBanlist(), pkg, mainSz)
	if added == 0 {
		a.ShowToast(msg)
		return
	}
	a.stageDeckAIResult(cloned, "", msg)
}

func (a *App) activeConstraintMode() data.ConstraintMode {
	if a.DeckAIConstraint == nil {
		return data.ConstraintNone
	}
	return data.ConstraintMode(a.DeckAIConstraint.Get())
}

func (a *App) runNativeCompleteDeck(casual bool) {
	cur := a.CurrentDeck.Get()
	if cur == nil {
		a.ShowToast("No active deck")
		return
	}
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	if mainSz < 40 {
		mainSz = 40
	}
	cloned := cur.Clone()
	_, msg := data.CompleteDeckNative(cloned, a.GetDB(), a.activeDeckBanlist(), mainSz, casual)
	a.stageAutoBuildResult(cloned, "", msg, casual)
}

func (a *App) addArchetypeToCombo(term string) {
	term = strings.TrimSpace(term)
	if term == "" || a.DeckAICombo == nil {
		return
	}
	cur := append([]string(nil), a.DeckAICombo.Get()...)
	for _, existing := range cur {
		if strings.EqualFold(strings.TrimSpace(existing), term) {
			return
		}
	}
	cur = append(cur, term)
	a.DeckAICombo.Set(cur)
}

func (a *App) addQueryTermsToCombo() {
	if a.DeckAIQuery == nil {
		return
	}
	terms := data.ParseArchetypeComboTerms(a.DeckAIQuery.Get())
	if len(terms) == 0 {
		return
	}
	for _, t := range terms {
		a.addArchetypeToCombo(t)
	}
	a.DeckAIQuery.Set("")
}

func (a *App) removeComboArchetypeAt(idx int) {
	if a.DeckAICombo == nil {
		return
	}
	cur := a.DeckAICombo.Get()
	if idx < 0 || idx >= len(cur) {
		return
	}
	next := make([]string, 0, len(cur)-1)
	next = append(next, cur[:idx]...)
	next = append(next, cur[idx+1:]...)
	a.DeckAICombo.Set(next)
}

func (a *App) effectiveDeckAIQuery() string {
	var parts []string
	if a.DeckAICombo != nil {
		parts = append(parts, a.DeckAICombo.Get()...)
	}
	if a.DeckAIQuery != nil {
		if q := strings.TrimSpace(a.DeckAIQuery.Get()); q != "" {
			parts = append(parts, data.ParseArchetypeComboTerms(q)...)
		}
	}
	terms := data.ParseArchetypeComboTerms(strings.Join(parts, " + "))
	return strings.Join(terms, " + ")
}

func (a *App) runOfflineNativeAutoBuild() {
	pure := a.DeckAICasual != nil && a.DeckAICasual.Get()
	a.runOfflineNativeAutoBuildWithPure(pure)
}

func (a *App) runOfflineNativeAutoBuildWithPure(pure bool) {
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	if mainSz < 40 {
		mainSz = 40
	}
	sideSz, _ := strconv.Atoi(a.DeckAISideSize.Get())
	q := a.effectiveDeckAIQuery()
	if q == "" {
		a.runNativeCompleteDeck(pure)
		return
	}
	var out *data.Deck
	var rep string
	if !pure && a.DeckAIFormat.Get() == "tcg" {
		out, rep = data.AutoBuildArchetypeNativeWithTCGMeta(q, a.GetDB(), a.activeDeckBanlist(), mainSz, sideSz, false)
	} else if !pure && a.DeckAIFormat.Get() == "ocg" {
		out, rep = data.AutoBuildArchetypeNativeWithOCGMeta(q, a.GetDB(), a.activeDeckBanlist(), mainSz, sideSz, false)
	} else if !pure && a.DeckAIFormat.Get() == "md" {
		out, rep = data.AutoBuildArchetypeNativeWithMDMeta(q, a.GetDB(), a.activeDeckBanlist(), mainSz, sideSz, false)
	} else {
		out, rep = data.AutoBuildArchetypeNative(q, a.GetDB(), a.activeDeckBanlist(), mainSz, sideSz, pure)
	}
	if out == nil {
		a.DeckAIReport.Set(rep)
		a.ShowToast(rep)
		return
	}
	a.stageAutoBuildResult(out, out.Name, rep, pure)
}

// Both deckopt and native builds can have open slots after constraints are applied.
func (a *App) stageAutoBuildResult(out *data.Deck, name, report string, pure bool) {
	db, mode := a.GetDB(), a.activeConstraintMode()
	if trimmed := data.EnforceDeckConstraint(out, db, mode); trimmed > 0 {
		report += fmt.Sprintf("\nConstraint (%s): trimmed %d non-conforming card(s).", mode, trimmed)
	}
	if !pure && len(out.Extra) < 15 {
		if added := data.FillExtraDeck(out, db, a.activeDeckBanlist(), mode); added > 0 {
			report += fmt.Sprintf("\nExtra Deck: added %d (%d/15).", added, len(out.Extra))
		}
	}
	a.stageGeneratedDeck(out, name, report, pure)
}

func (a *App) runWildHybridDNA() {
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	if mainSz < 40 {
		mainSz = 40
	}
	sideSz, _ := strconv.Atoi(a.DeckAISideSize.Get())
	casual := a.DeckAICasual != nil && a.DeckAICasual.Get()
	rank := 0
	if a.DeckAIHybridRank != nil {
		rank = a.DeckAIHybridRank.Get()
		a.DeckAIHybridRank.Set(rank + 1)
	}
	out, rep := data.AutoBuildWildHybridNative(
		a.effectiveDeckAIQuery(),
		a.CurrentDeck.Get(),
		a.GetDB(),
		a.activeDeckBanlist(),
		mainSz,
		sideSz,
		casual,
		a.activeConstraintMode(),
		rank,
	)
	if out == nil {
		a.DeckAIReport.Set(rep)
		a.ShowToast(rep)
		return
	}
	a.stageGeneratedDeck(out, out.Name, rep, casual)
}

func (a *App) runSmallWorldSolver() {
	cur := a.CurrentDeck.Get()
	if cur == nil || len(cur.Main) == 0 {
		a.ShowToast("Add monsters to your deck first")
		return
	}
	cloned := cur.Clone()
	var roles map[uint32]data.CardRole
	if cur.Name != "" {
		roles = data.LoadDeckRoles(a.Root, cur.Name)
	}
	added, rep := data.AutoInjectSmallWorldPackage(cloned, a.GetDB(), a.activeDeckBanlist(), roles)
	if added == 0 {
		a.DeckAIReport.Set(rep)
		a.ShowToast("No new Small World cards added — see Bridge Map")
		return
	}
	a.stageDeckAIResult(cloned, "", rep)
}

func (a *App) runSecretTechRadar() {
	cur := a.CurrentDeck.Get()
	if cur == nil || len(cur.Main) == 0 {
		a.ShowToast("Add cards to your deck first")
		return
	}
	cloned := cur.Clone()
	added, rep := data.InjectSecretTechsNative(cloned, a.GetDB(), a.activeDeckBanlist(), a.activeConstraintMode())
	if added == 0 {
		a.DeckAIReport.Set(rep)
		a.ShowToast(rep)
		return
	}
	a.stageDeckAIResult(cloned, "", rep)
}

func (a *App) runCounterMetaAssassin() {
	cur := a.CurrentDeck.Get()
	if cur == nil {
		a.ShowToast("No active deck")
		return
	}
	cloned := cur.Clone()
	added, rep := data.AutoBuildCounterTechNative(cloned, strings.TrimSpace(a.DeckAIQuery.Get()), a.GetDB(), a.activeDeckBanlist())
	if added == 0 {
		a.DeckAIReport.Set(rep)
		a.ShowToast(rep)
		return
	}
	a.stageDeckAIResult(cloned, "", rep)
}

func (a *App) runDeckOpt(act deckopt.Action) {
	if a.DeckAIRunning.Get() {
		return
	}
	if a.DeckOpt == nil || !a.DeckOpt.Available() {
		a.runOfflineNativeAutoBuild()
		return
	}
	mainSz, _ := strconv.Atoi(a.DeckAIMainSize.Get())
	sideSz, _ := strconv.Atoi(a.DeckAISideSize.Get())
	simH, _ := strconv.Atoi(a.DeckAISimHands.Get())
	htStr := strings.TrimSuffix(strings.TrimSpace(a.DeckAIOppHTRate.Get()), "%")
	htPct, _ := strconv.ParseFloat(htStr, 64)
	req := deckopt.Request{
		Action:     act,
		Query:      a.effectiveDeckAIQuery(),
		Format:     a.DeckAIFormat.Get(),
		MainSize:   mainSz,
		SideSize:   sideSz,
		SimHands:   simH,
		OppHTRate:  htPct / 100.0,
		OptimizeGA: a.DeckAIGA.Get(),
		InputDeck:  a.CurrentDeck.Get().Clone(),
	}
	a.DeckAIRunning.Set(true)
	a.DeckAIReport.Set("")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res := a.DeckOpt.Run(ctx, req)
		a.uiDo(func() {
			a.DeckAIRunning.Set(false)
			report := res.Report
			if res.Success && res.OutputDeck != nil {
				if act == deckopt.ActionAutoBuild || act == deckopt.ActionAutoBuildFromDeck {
					pure := a.DeckAICasual != nil && a.DeckAICasual.Get()
					a.stageAutoBuildResult(res.OutputDeck, res.SuggestedDeckName, report, pure)
				} else {
					a.stageGeneratedDeck(res.OutputDeck, res.SuggestedDeckName, report, a.DeckAICasual != nil && a.DeckAICasual.Get())
				}
				return
			}
			a.DeckAIReport.Set(report)
		})
	}()
}

func (a *App) launchConfiguredHandTest() {
	a.launchHandTest(false)
}

func (a *App) launchHandTest(solve bool) {
	d := a.CurrentDeck.Get()
	if d == nil || len(d.Main) == 0 {
		a.ShowToast("Add cards to your deck first")
		return
	}
	lp, err := strconv.Atoi(strings.TrimSpace(a.HandTestLP.Get()))
	if err != nil || lp <= 0 {
		lp = 8000
	}
	hand, err := strconv.Atoi(strings.TrimSpace(a.HandTestHand.Get()))
	if err != nil || hand <= 0 {
		hand = 5
	}
	oppHand := append([]uint32(nil), a.HandTestOppHand.Get()...)
	autoOpp := !solve && len(oppHand) > 0 && a.HandTestAutoOpp.Get()
	mode := "handtest"
	title := "Test Hand · " + d.Name
	goFirst := ""
	botEngine := ""
	botThinkMs := 0
	if autoOpp {
		mode = "solo"
		title = "Hand-Trap Sparring · " + d.Name
		goFirst = "first"
		botEngine = "edopbot"
		botThinkMs = 200
	}
	paceOverride := ""
	if a.HandTestTurbo != nil && a.HandTestTurbo.Get() {
		paceOverride = duel.DuelPaceTurbo
	}
	a.LaunchDuel(DuelLaunchConfig{
		OpenComboSolver:      solve,
		Mode:                 mode,
		Title:                title,
		PlayerName:           a.SetNickname.Get(),
		PlayerDeck:           d.Clone(),
		StartLP:              lp,
		StartHand:            hand,
		MasterRule:           a.HandTestRule.Get(),
		GoFirstMode:          goFirst,
		BotEngine:            botEngine,
		BotThinkMs:           botThinkMs,
		NoShuffle:            a.HandTestNoShuffle.Get(),
		PaceOverride:         paceOverride,
		PlayerStartingHand:   filterHandForDeck(d, a.HandTestStartHand.Get()),
		OpponentStartingHand: oppHand,
		InjectOpponentHand:   len(oppHand) > 0,
		PeekOpponentHand:     len(oppHand) > 0,
		TakeOverOpponent:     len(oppHand) > 0 && !autoOpp,
	})
}

func (a *App) renderHandTestSettingsModal() {
	ui.Dynamic(func() {
		if !a.HandTestOpen.Get() {
			return
		}
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(5, 7, 12, 0.72)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			maxHand, _ := strconv.Atoi(strings.TrimSpace(a.HandTestHand.Get()))
			if maxHand <= 0 || maxHand > 15 {
				maxHand = 5
			}
			maxH := float32(680)
			if vh := ui.Current().Size().Get().Height; vh > 120 && vh-32 < maxH {
				maxH = vh - 32
			}
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(460),
				s.MaxHeight(maxH),
				s.Background(theme.BgGlassDeep),
				s.BorderWidth(1.5),
				s.BorderColor(theme.BorderGold),
				s.Radius(10),
				s.Padding(20),
				s.Gap(12),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.Text(a.T("deck.handtest_title")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright), s.Shrink(0))
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
						formRow(a.T("deck.handtest_start_hand"), func() {
							ui.TextInput(a.HandTestHand).Placeholder("5").Style(s.Width(180))
						})
						formRow(a.T("deck.handtest_start_lp"), func() {
							ui.TextInput(a.HandTestLP).Placeholder("8000").Style(s.Width(180))
						})
						formRow(a.T("deck.handtest_mr"), func() {
							ui.Select(a.HandTestRule, []string{"MR5", "MR4", "MR3"}).Style(s.Width(180))
						})
						formRow(a.T("deck.handtest_no_shuffle"), func() {
							ui.Switch(a.HandTestNoShuffle, "")
						})
						formRow(a.T("deck.handtest_turbo"), func() {
							ui.Switch(a.HandTestTurbo, "")
						})
						a.renderCustomHandPicker("Exact Opening Hand (optional)", a.CurrentDeck.Get(), a.HandTestStartHand, maxHand, 148)
						a.renderHandtrapPresetStrip(a.HandTestOppHand, nil)
						formRow(a.T("deck.handtest_ai_ht"), func() {
							ui.Switch(a.HandTestAutoOpp, "")
						})
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
					ui.Button(a.T("common.close")).OnClick(func() { a.HandTestOpen.Set(false) })
					ui.Button(a.T("solver.title")).OnClick(func() {
						a.HandTestOpen.Set(false)
						a.launchHandTest(true)
					})
					ui.PrimaryButton(a.T("deck.handtest_start")).OnClick(func() {
						a.HandTestOpen.Set(false)
						a.launchConfiguredHandTest()
					})
				})
			})
		})
	})
}

func (a *App) renderEffectFilterModal() {
	ui.Dynamic(func() {
		if !a.EffectFilterOpen.Get() {
			return
		}
		mask := a.SearchEffectMask.Get()
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(5, 7, 12, 0.72)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(544),
				s.MaxHeight(max32(360, ui.Current().Size().Get().Height-32)),
				s.Background(theme.BgGlassDeep),
				s.BorderWidth(1.5),
				s.BorderColor(theme.BorderGold),
				s.Radius(10),
				s.Padding(20),
				s.Gap(12),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("deck.effect_filter_title")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					ui.Button(a.T("common.clear_all")).Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
						a.SearchEffectMask.Set(0)
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
					for _, cat := range data.AllEffectCategories() {
						item := cat
						active := (mask & item.Mask) != 0
						bg := theme.BgSurface
						fg := theme.TextSecondary
						bc := theme.BorderSubtle
						if active {
							bg = s.RGBA(229, 188, 97, 0.18)
							fg = theme.MillenniumGoldBright
							bc = theme.MillenniumGold
						}
						ui.Box().Style(
							s.Width(121), s.Padding(6, 8), s.Radius(6),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(bc),
							s.Align(s.Center), s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.SearchEffectMask.Set(mask ^ item.Mask)
						}).Children(func() {
							ui.Text(item.Label).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
						})
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(6, 0, 0, 0)).Children(func() {
					ui.PrimaryButton(a.T("common.done")).Style(s.Padding(6, 20)).OnClick(func() {
						a.EffectFilterOpen.Set(false)
					})
				})
			})
		})
	})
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
		ui.Text(txt).Style(s.FontSize(size*0.62), s.FontWeight(s.Bold), s.TextColor(fg))
	})
}
