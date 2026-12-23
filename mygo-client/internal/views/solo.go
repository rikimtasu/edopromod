package views

import (
	"path/filepath"
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSolo() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Flat 2-mode bar: Bot Duel | Puzzles
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(theme.Sp2, theme.Sp4),
			s.Align(s.Center),
			s.Gap(theme.Sp2),
			s.Shrink(0),
		).Children(func() {
			for _, mode := range []struct {
				id   string
				icon *ui.SVG
			}{
				{"Bot Duel", theme.IconBot},
				{"Puzzles", theme.IconSparkles},
			} {
				m := mode
				ui.Dynamic(func() {
					active := a.SoloSubMode.Get() == m.id
					label := a.T("solo.bot_duel")
					if m.id == "Puzzles" {
						label = a.T("solo.puzzles")
						if n := len(a.Puzzles.Get()); n > 0 {
							label = a.Tf("solo.puzzles_count", n)
						}
					}
					bg := theme.ColorCanvas
					border := theme.ColorBorder
					fg := theme.InkSecondary
					if active {
						bg = theme.AccentSubtle
						border = theme.ColorAccent
						fg = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(theme.Sp1, theme.Sp3),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(border),
						s.Radius(6),
						s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(theme.ColorAccent)),
					).OnClick(func() { a.SoloSubMode.Set(m.id) }).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Icon(m.icon).Style(s.Width(14), s.Height(14), s.TextColor(fg))
							ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					})
				})
			}
		})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				if a.SoloSubMode.Get() == "Puzzles" {
					a.renderPuzzleBrowser()
					return
				}
				a.renderSoloBotForm()
			})
		})
	})
}

func (a *App) renderSoloBotForm() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			outerPad := theme.Sp6
			cardPad := theme.Sp5
			ctrlW := s.Width(300)
			if compact {
				outerPad = theme.Sp3
				cardPad = theme.Sp4
				ctrlW = s.Width(s.Fill)
			}

			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(outerPad),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.MaxWidth(560),
					s.Background(theme.ColorSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(8),
					s.Padding(cardPad),
					s.Gap(theme.Sp3),
				).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(theme.ColorBorder),
						s.Padding(0, 0, theme.Sp3, 0),
						s.Gap(theme.Sp2),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
							ui.Text(a.T("solo.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						})
						ui.Dynamic(func() {
							ver := a.BotVersion.Get()
							ok := a.BotInstalledOK.Get()
							updating := a.BotUpdating.Get()
							badge := "EDOPBot"
							dotCol := theme.StatusEmerald
							if ver != "" && ver != "bundled" {
								badge = "EDOPBot " + ver
							} else if !ok {
								badge = "EDOPBot · " + a.T("settings.bot_missing")
								dotCol = theme.InkMuted
							}
							btnLbl := a.T("settings.bot_update")
							if updating {
								btnLbl = a.T("settings.bot_updating")
							}
							ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								ui.Row().Style(
									s.Padding(3, 8),
									s.Radius(12),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.ColorBorder),
									s.Align(s.Center),
									s.Gap(6),
								).Children(func() {
									ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dotCol))
									ui.Text(badge).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
								})
								ui.Button(btnLbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
									if !updating {
										a.UpdateBotNow()
									}
								})
							})
						})
					})

					formRow(a.T("solo.your_deck"), func() {
						ui.Dynamic(func() {
							names := a.DeckNames.Get()
							if len(names) == 0 {
								names = []string{a.T("common.no_decks")}
							}
							ui.Select(a.SoloPlayerDeck, names).Style(ctrlW)
						})
					})
					formRow("Sim Core", func() {
						ui.Column().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
							ui.Select(a.SoloCore, []string{"EDOPro (ocgcore64)", "Fluorohydride (YGOPro)"}).Style(s.Width(s.Fill))
							ui.Dynamic(func() {
								if strings.HasPrefix(a.SoloCore.Get(), "Fluorohydride") {
									if duel.FindYGOProCoreDLL(a.Root) == "" {
										ui.Text("Place ocgcore_ygopro64.dll in profiles/ygopro/ + scripts in profiles/ygopro/script/").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
									} else {
										ui.Text("Fluorohydride DLL detected · EDOPBot & Built-in AI ready").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.StatusEmerald))
									}
								}
							})
						})
					})
					formRow(a.T("solo.ai_engine"), func() {
						ui.Dynamic(func() {
							if a.SoloBotEngine.Get() == "EDOPBot" {
								ui.Row().Style(ctrlW, s.Gap(theme.Sp2)).Children(func() {
									ui.Select(a.SoloBotEngine, []string{"EDOPBot", "Built-in AI"}).Style(s.Grow(1), s.MinWidth(0))
									ui.Select(a.SoloBotDifficulty, []string{"Fast (100ms)", "Standard (400ms)", "Strong (1200ms)"}).Style(s.Grow(1), s.MinWidth(0))
								})
							} else {
								ui.Select(a.SoloBotEngine, []string{"EDOPBot", "Built-in AI"}).Style(ctrlW)
							}
						})
					})
					formRow(a.T("solo.bot_source"), func() {
						ui.Select(a.SoloBotMode, []string{"Deck File", "AI Auto-Build"}).Style(ctrlW)
					})
					ui.Dynamic(func() {
						if a.SoloBotMode.Get() == "AI Auto-Build" {
							formRow(a.T("solo.bot_archetype"), func() {
								ui.Combobox(a.SoloBotArchetype, a.DeckAIArchetype.Get()).Placeholder("Archetype...").Style(ctrlW)
							})
						} else {
							formRow(a.T("solo.bot_deck"), func() {
								names := a.DeckNames.Get()
								if len(names) == 0 {
									names = []string{a.T("common.no_decks")}
								}
								ui.Select(a.SoloBotDeck, names).Style(ctrlW)
							})
						}
					})
					formRow(a.T("solo.format_order"), func() {
						ui.Column().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md", "goat", "edison"}).Style(s.Grow(1), s.MinWidth(0))
								ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random"}).Style(s.Grow(1), s.MinWidth(0))
							})
							ui.Dynamic(func() {
								switch a.SoloFormat.Get() {
								case "goat":
									ui.Text("GOAT (2005): Master Rule 1 · 1st-turn draw · 1 Field Spell · Ignition Priority").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								case "edison":
									ui.Text("Edison (2010): Master Rule 1 · 1st-turn draw · 1 Field Spell · TCG SEGOC").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								}
							})
						})
					})
					formRow(a.T("solo.starting_lp"), func() {
						ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(ctrlW)
					})

					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(theme.Sp2, 0, 0, 0)).Children(func() {
						btnStyle := s.Padding(theme.Sp2, theme.Sp5)
						if compact {
							btnStyle = s.Width(s.Fill)
						}
						ui.PrimaryButton(a.T("solo.start_duel")).Style(btnStyle, s.FontWeight(s.Semibold)).OnClick(func() {
							a.startSoloDuel()
						})
					})

					ui.Dynamic(func() {
						if msg := a.SoloStatus.Get(); msg != "" {
							ui.Text(msg).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccent))
						}
						if bmsg := a.BotUpdateStatus.Get(); bmsg != "" {
							ui.Text(bmsg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
						}
					})
				})
			})
		})
	})
}

func (a *App) renderPuzzleBrowser() {
	ui.Dynamic(func() {
		compact := a.isCompact()
		if compact {
			// Mobile 390px: Compact Selected Puzzle launch strip pinned above full-width list
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
				ui.Dynamic(func() {
					pz := a.SelectedPuzzle.Get()
					if pz == nil {
						return
					}
					chosen := *pz
					ui.Column().Style(
						s.Width(s.Fill),
						s.Shrink(0),
						s.Background(theme.ColorSurface),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(theme.ColorBorder),
						s.Padding(theme.Sp3),
						s.Gap(theme.Sp2),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
								ui.Text(chosen.Category).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								ui.Text(chosen.Name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
							})
							ui.PrimaryButton(a.T("common.start")).Style(s.Padding(theme.Sp2, theme.Sp4), s.Shrink(0)).OnClick(func() {
								a.LaunchDuel(DuelLaunchConfig{
									Mode:       "puzzle",
									Title:      "Puzzle · " + chosen.Name,
									PlayerName: a.SetNickname.Get(),
									Puzzle:     chosen,
								})
							})
						})
						if chosen.Description != "" {
							ui.Text(chosen.Description).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary), s.MaxLines(3))
						}
					})
				})
				a.renderPuzzleListColumn(true)
			})
			return
		}

		// Desktop 1440px: 380px list + centered briefing detail
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
			a.renderPuzzleListColumn(false)
			ui.Box().Style(
				s.Grow(1),
				s.Height(s.Fill),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(theme.Sp5),
			).Children(func() {
				ui.Dynamic(func() {
					pz := a.SelectedPuzzle.Get()
					if pz == nil {
						ui.Column().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							ui.Icon(theme.IconSparkles).Style(s.Width(28), s.Height(28), s.TextColor(theme.InkMuted))
							ui.Text(a.T("solo.select_puzzle")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
						})
						return
					}
					chosen := *pz
					ui.Column().Style(
						s.Width(s.Fill),
						s.MaxWidth(520),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(10),
						s.Padding(theme.Sp5),
						s.Gap(theme.Sp4),
					).Children(func() {
						ui.Column().Style(s.Gap(theme.Sp1)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								ui.Box().Style(s.Padding(2, 8), s.Radius(4), s.Background(theme.AccentSubtle)).Children(func() {
									ui.Text(chosen.Category).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								})
								if data.IsPuzzleSolved(a.SolvedPuzzles.Get(), chosen.Path) {
									ui.Box().Style(s.Padding(2, 8), s.Radius(4), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.StatusEmerald)).Children(func() {
										ui.Text("✓ "+a.T("solo.solved")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.StatusEmerald))
									})
								}
							})
							ui.Text(chosen.Name).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						})
						ui.Divider()
						desc := chosen.Description
						if desc == "" {
							desc = a.T("solo.puzzle_fallback")
						}
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260)).Children(func() {
							ui.Text(desc).Style(s.FontSize(theme.TypeMD), s.LineHeight(1.5), s.TextColor(theme.InkSecondary))
						})
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
							ui.PrimaryButton(a.T("solo.start_puzzle")).Style(s.Padding(theme.Sp2, theme.Sp5), s.FontWeight(s.Semibold)).OnClick(func() {
								a.LaunchDuel(DuelLaunchConfig{
									Mode:       "puzzle",
									Title:      "Puzzle · " + chosen.Name,
									PlayerName: a.SetNickname.Get(),
									Puzzle:     chosen,
								})
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) renderPuzzleListColumn(fullWidth bool) {
	colAttrs := []s.Attr{
		s.Width(380),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(theme.ColorBorder),
		s.Gap(0),
	}
	if fullWidth {
		colAttrs = []s.Attr{
			s.Grow(1),
			s.Width(s.Fill),
			s.MinHeight(0),
			s.Background(theme.ColorCanvas),
			s.Gap(0),
		}
	}
	ui.Column().Style(colAttrs...).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(theme.Sp2, theme.Sp3),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				ui.TextInput(a.PuzzleQuery).Placeholder("Search puzzles...").Style(s.Grow(1), s.MinWidth(0))
				ui.Dynamic(func() {
					ui.Select(a.PuzzleCategory, a.PuzzleCategories.Get()).Style(s.Width(132))
				})
			})
			ui.Dynamic(func() {
				all := a.Puzzles.Get()
				solved := a.SolvedPuzzles.Get()
				hide := a.HideSolvedPuzzles.Get()
				solvedCnt := data.CountSolvedPuzzles(all, solved)
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.Tf("solo.solved_count", solvedCnt, len(all))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#3FA982")))
					hideCol := theme.InkMuted
					if hide {
						hideCol = theme.ColorAccent
					}
					ui.Text(a.T("solo.hide_solved")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(hideCol), s.Cursor(s.CursorPointer)).OnClick(func() {
						a.HideSolvedPuzzles.Set(!hide)
					})
				})
			})
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				all := a.Puzzles.Get()
				solved := a.SolvedPuzzles.Get()
				hideSolved := a.HideSolvedPuzzles.Get()
				q := strings.ToLower(strings.TrimSpace(a.PuzzleQuery.Get()))
				cat := a.PuzzleCategory.Get()
				sel := a.SelectedPuzzle.Get()

				var filtered []data.PuzzleEntry
				for _, pz := range all {
					if hideSolved && data.IsPuzzleSolved(solved, pz.Path) {
						continue
					}
					if cat != "" && cat != "All" && pz.Category != cat {
						continue
					}
					if q != "" && !strings.Contains(strings.ToLower(pz.Name+" "+pz.Category), q) {
						continue
					}
					filtered = append(filtered, pz)
					if len(filtered) >= 200 {
						break
					}
				}

				if len(filtered) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp5), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Icon(theme.IconSearch).Style(s.Width(20), s.Height(20), s.TextColor(theme.InkMuted))
						ui.Text("No puzzles found").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
					})
					return
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
					for _, item := range filtered {
						pz := item
						active := sel != nil && sel.Path == pz.Path
						bg := theme.ColorCanvas
						borderL := theme.ColorCanvas
						nameC := theme.ColorInk
						if active {
							bg = theme.AccentSubtle
							borderL = theme.ColorAccent
							nameC = theme.ColorAccent
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Background(bg),
							s.BorderWidth(0, 0, 1, 0),
							s.BorderColor(theme.ColorBorder),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.ColorSurfaceHover)),
						).OnClick(func() {
							cp := pz
							a.SelectedPuzzle.Set(&cp)
						}).Children(func() {
							ui.Box().Style(s.Width(3), s.Height(48), s.Background(borderL), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp2, theme.Sp3), s.Gap(theme.Sp1)).Children(func() {
								ui.Text(pz.Name).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
								ui.Text(pz.Category).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
							})
							if data.IsPuzzleSolved(solved, pz.Path) {
								ui.Text("✓").Style(s.Padding(0, theme.Sp3), s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.StatusEmerald), s.Shrink(0))
							}
						})
					}
				})
			})
		})
	})
}

// formRow automatically switches between horizontal (desktop) and stacked (390px) layout.
func formRow(label string, control func()) {
	compact := ui.Current().Size().Get().Width < 720
	if compact {
		ui.Column().Style(
			s.Width(s.Fill),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(0, 0, theme.Sp3, 0),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
			control()
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Padding(0, 0, theme.Sp3, 0),
		s.Gap(theme.Sp3),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkSecondary))
		control()
	})
}

func (a *App) startSoloDuel() {
	pDeckName := a.SoloPlayerDeck.Get()
	pDeck, err := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
	if err != nil {
		pDeck = a.CurrentDeck.Get()
	}
	lp, _ := strconv.Atoi(a.SoloStartLP.Get())
	if lp <= 0 {
		lp = 8000
	}
	botMode := "deck"
	botPath := filepath.Join(data.DeckDir(a.Root), a.SoloBotDeck.Get()+".ydk")
	botArch := ""
	if a.SoloBotMode.Get() == "AI Auto-Build" {
		botMode = "autobuild"
		botArch = a.SoloBotArchetype.Get()
	}
	goMode := "first"
	switch a.SoloTurnOrder.Get() {
	case "Go Second":
		goMode = "second"
	case "Random":
		goMode = "rps"
	}
	coreKind := duel.CoreEDOPro
	if strings.HasPrefix(a.SoloCore.Get(), "Fluorohydride") {
		coreKind = duel.CoreYGOPro
	}
	botEngine := "edopbot"
	botLabel := "EDOPBot"
	if a.SoloBotEngine.Get() == "Built-in AI" {
		botEngine = "builtin"
		botLabel = "Built-in AI"
	}
	thinkMs := 400
	switch a.SoloBotDifficulty.Get() {
	case "Fast (100ms)":
		thinkMs = 100
	case "Strong (1200ms)":
		thinkMs = 1200
	}
	a.LaunchDuel(DuelLaunchConfig{
		Mode:         "solo",
		Title:        pDeckName + " vs " + botLabel,
		PlayerName:   a.SetNickname.Get(),
		PlayerDeck:   pDeck,
		BotMode:      botMode,
		BotDeckPath:  botPath,
		BotArchetype: botArch,
		BotEngine:    botEngine,
		BotThinkMs:   thinkMs,
		Format:       a.SoloFormat.Get(),
		StartLP:      lp,
		GoFirstMode:  goMode,
		NoShuffle:    a.SetNoShuffle.Get(),
		Core:         coreKind,
	})
}

func defaultSoloBotEngine(root string) string {
	if data.FindSidecarBinary(root, "edopbot") != "" {
		return "EDOPBot"
	}
	return "Built-in AI"
}
