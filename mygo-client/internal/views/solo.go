package views

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSolo() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Clean 2-mode bar: Bot Duel | Puzzles (Single Mode)
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.BgGlass),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.RGBA(229, 188, 97, 0.20)),
			s.Padding(8, 16),
			s.Align(s.Center),
			s.Gap(8),
			s.Shrink(0),
		).Children(func() {
			for _, mode := range []string{"Bot Duel", "Puzzles"} {
				m := mode
				ui.Dynamic(func() {
					active := a.SoloSubMode.Get() == m
					label := m
					if m == "Puzzles" {
						if n := len(a.Puzzles.Get()); n > 0 {
							label = fmt.Sprintf("Puzzles (%d)", n)
						}
					}
					if active {
						ui.PrimaryButton(label).Style(s.Padding(6, 14)).OnClick(func() { a.SoloSubMode.Set(m) })
					} else {
						ui.Button(label).Style(s.Padding(6, 14)).OnClick(func() { a.SoloSubMode.Set(m) })
					}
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
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(24),
	).Children(func() {
		ui.Column().Style(
			s.Width(540),
			s.Background(theme.BgGlassDeep),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(24),
			s.Gap(14),
		).Children(func() {
			formRow("Your Deck", func() {
				ui.Dynamic(func() {
					names := a.DeckNames.Get()
					if len(names) == 0 {
						names = []string{"(No decks)"}
					}
					ui.Select(a.SoloPlayerDeck, names).Style(s.Width(320))
				})
			})
			formRow("Bot Source", func() {
				ui.Select(a.SoloBotMode, []string{"Deck File", "AI Auto-Build"}).Style(s.Width(320))
			})
			ui.Dynamic(func() {
				if a.SoloBotMode.Get() == "AI Auto-Build" {
					formRow("Bot Archetype", func() {
						ui.Combobox(a.SoloBotArchetype, a.DeckAIArchetype.Get()).Placeholder("Archetype...").Style(s.Width(320))
					})
				} else {
					formRow("Bot Deck", func() {
						names := a.DeckNames.Get()
						if len(names) == 0 {
							names = []string{"(No decks)"}
						}
						ui.Select(a.SoloBotDeck, names).Style(s.Width(320))
					})
				}
			})
			formRow("Format & Order", func() {
				ui.Row().Style(s.Width(320), s.Gap(8)).Children(func() {
					ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md"}).Style(s.Grow(1), s.MinWidth(0))
					ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random"}).Style(s.Grow(1), s.MinWidth(0))
				})
			})
			formRow("Starting LP", func() {
				ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Width(320))
			})

			ui.Box().Style(s.Height(4))

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("Start Duel").Style(s.Padding(9, 24), s.FontWeight(s.Semibold)).OnClick(func() {
					a.startSoloDuel()
				})
			})

			ui.Dynamic(func() {
				if msg := a.SoloStatus.Get(); msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(theme.Red))
				}
			})
		})
	})
}

func (a *App) renderPuzzleBrowser() {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Left: Searchable categorized Puzzle list
		ui.Column().Style(
			s.Width(440),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Background(theme.BgGlass),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.RGBA(229, 188, 97, 0.20)),
			s.Gap(0),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.BorderSubtle),
				s.Gap(6),
			).Children(func() {
				ui.TextInput(a.PuzzleQuery).Placeholder("Search puzzles...").Style(s.Grow(1))
				ui.Dynamic(func() {
					ui.Select(a.PuzzleCategory, a.PuzzleCategories.Get()).Style(s.Width(160))
				})
			})

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					all := a.Puzzles.Get()
					q := strings.ToLower(strings.TrimSpace(a.PuzzleQuery.Get()))
					cat := a.PuzzleCategory.Get()
					sel := a.SelectedPuzzle.Get()

					var filtered []data.PuzzleEntry
					for _, pz := range all {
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
						ui.Box().Style(s.Padding(20)).Children(func() {
							ui.Text("No puzzles found").Style(s.FontSize(12.5), s.TextColor(theme.TextMuted))
						})
						return
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
						for _, item := range filtered {
							pz := item
							active := sel != nil && sel.Path == pz.Path
							bg := s.RGBA(0, 0, 0, 0)
							borderL := s.RGBA(0, 0, 0, 0)
							nameC := theme.TextPrimary
							if active {
								bg = s.RGBA(229, 188, 97, 0.14)
								borderL = theme.MillenniumGold
								nameC = theme.MillenniumGoldBright
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Background(bg),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(s.RGBA(37, 47, 69, 0.55)),
								s.Align(s.Center),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(s.RGBA(229, 188, 97, 0.08))),
							).OnClick(func() {
								cp := pz
								a.SelectedPuzzle.Set(&cp)
							}).Children(func() {
								ui.Box().Style(s.Width(3), s.Height(46), s.Background(borderL), s.Shrink(0))
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(8, 12), s.Gap(2)).Children(func() {
									ui.Text(pz.Name).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
									ui.Text(pz.Category).Style(s.FontSize(11), s.TextColor(theme.TextDim), s.SingleLine(true))
								})
							})
						}
					})
				})
			})
		})

		// Right: Selected Puzzle briefing & Start Puzzle button
		ui.Box().Style(
			s.Grow(1),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(28),
		).Children(func() {
			ui.Dynamic(func() {
				pz := a.SelectedPuzzle.Get()
				if pz == nil {
					ui.Text("Select a puzzle").Style(s.FontSize(14), s.TextColor(theme.TextMuted))
					return
				}
				ui.Column().Style(
					s.Width(520),
					s.Background(theme.BgGlassDeep),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderGold),
					s.Radius(10),
					s.Padding(24),
					s.Gap(14),
				).Children(func() {
					ui.Column().Style(s.Gap(4)).Children(func() {
						ui.Text(pz.Category).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGold))
						ui.Text(pz.Name).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
					})
					ui.Divider()
					desc := pz.Description
					if desc == "" {
						desc = "Solve the duel puzzle using the cards on the field and in your hand."
					}
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260)).Children(func() {
						ui.Text(desc).Style(s.FontSize(13), s.LineHeight(1.5), s.TextColor(theme.TextSecondary))
					})
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
						chosen := *pz
						ui.PrimaryButton("Start Puzzle").Style(s.Padding(9, 24), s.FontWeight(s.Semibold)).OnClick(func() {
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
}

func formRow(label string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(0, 0, 12, 0),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(theme.TextSecondary))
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
	a.LaunchDuel(DuelLaunchConfig{
		Mode:         "solo",
		Title:        pDeckName + " vs EDOPBot",
		PlayerName:   a.SetNickname.Get(),
		PlayerDeck:   pDeck,
		BotMode:      botMode,
		BotDeckPath:  botPath,
		BotArchetype: botArch,
		Format:       a.SoloFormat.Get(),
		StartLP:      lp,
		GoFirstMode:  goMode,
		NoShuffle:    a.SetNoShuffle.Get(),
	})
}
