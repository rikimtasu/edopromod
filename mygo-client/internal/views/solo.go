package views

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	soloCoreYGO   = "Fluorohydride (YGOPro)"
	soloUnlimited = "N/A (Unlimited)"
)

func (a *App) soloCoreKind() duel.CoreKind {
	return duel.CoreYGOPro
}

// Keep the list selection independent of Deck Editor and room defaults. Both
// cores can enforce a list using the same card passcodes.
func (a *App) soloBanlists() ([]string, *data.Banlist) {
	_ = a.DBReady.Get()
	names := []string{soloUnlimited}
	seen := map[string]bool{soloUnlimited: true}
	selected := a.SoloBanlist.Get()
	var active *data.Banlist
	primary := a.GetDB()
	profile := a.GetDBForProfile(a.soloCoreKind().DBProfile())
	for _, db := range []*data.CardDB{primary, profile} {
		if db == nil {
			continue
		}
		for _, bl := range db.Banlists {
			if seen[bl.Name] {
				continue
			}
			seen[bl.Name] = true
			names = append(names, bl.Name)
			if bl.Name == selected {
				active = bl
			}
		}
	}
	return names, active
}

func (a *App) renderSolo() {
	compact := a.isCompact()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Centered Segmented Mode Bar: Bot Duel | PvE Tower | Puzzles
		ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(theme.Sp2, theme.Sp3, theme.Sp2, theme.Sp3),
			s.Align(s.Center),
			s.Shrink(0),
		).Children(func() {
			ui.Row().Style(
				s.Background(theme.BgInput),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(4),
				s.Padding(3),
				s.Align(s.Center),
				s.Gap(3),
			).Children(func() {
				for _, mode := range []struct {
					id   string
					icon *ui.SVG
				}{
					{"Bot Duel", theme.IconBot},
					{"Board Sim", theme.IconCards},
					{"PvE Tower", theme.IconTrophy},
					{"Puzzles", theme.IconSparkles},
				} {
					m := mode
					ui.Dynamic(func() {
						active := a.SoloSubMode.Get() == m.id
						label := a.T("solo.bot_duel")
						if m.id == "Board Sim" {
							label = a.T("solo.board_sim")
						} else if m.id == "PvE Tower" {
							cleared := 0
							if prog := a.TowerProgress.Get(); prog != nil {
								cleared = len(prog.ClearedFloors)
							}
							label = a.Tf("solo.tower_count", cleared)
						} else if m.id == "Puzzles" {
							label = a.T("solo.puzzles")
							if n := len(a.Puzzles.Get()); n > 0 {
								label = a.Tf("solo.puzzles_count", n)
							}
						}
						pad := float32(16)
						if compact {
							pad = 7
							if m.id == "Puzzles" {
								label = a.T("solo.puzzles")
							}
							if m.id == "PvE Tower" {
								label = strings.Split(label, " (")[0]
							}
						}
						bg := s.Transparent
						fg := theme.InkSecondary
						iconCol := theme.InkSecondary
						if active {
							bg = theme.AccentSubtle
							fg = theme.ColorInk
							iconCol = theme.ColorAccentBright
						}
						ui.Box().Style(
							s.Padding(6, pad),
							s.Background(bg),
							s.BorderWidth(0, 0, 2, 0),
							s.BorderColor(func() s.Color {
								if active {
									return theme.ColorAccent
								}
								return s.Transparent
							}()),
							s.Radius(3),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(func() s.Color {
								if active {
									return theme.AccentSubtle
								}
								return theme.ColorSurfaceHover
							}())),
						).OnClick(func() { a.SoloSubMode.Set(m.id) }).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
								if ui.Current().Size().Get().Width >= 370 {
									ui.Icon(m.icon).Style(s.Width(14), s.Height(14), s.TextColor(iconCol))
								}
								ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
							})
						})
					})
				}
			})
		})

		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				switch a.SoloSubMode.Get() {
				case "Puzzles":
					a.renderPuzzleBrowser()
				case "PvE Tower":
					a.renderPvETower()
				case "Board Sim":
					a.renderBoardSim()
				default:
					a.renderSoloBotForm()
				}
			})
		})
	})
}

// renderBoardSim exposes the native solitaire core as a focused board-state
// builder. The opposing side is handled by Hand Test's pass-through loop.
func (a *App) renderBoardSim() {
	filter := ui.NewSignal("")
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(theme.Sp5)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill), s.MaxWidth(860), s.Background(theme.ColorSurface),
				s.BorderWidth(1), ui.BorderGradient(&theme.MetallicGoldBorder),
				s.Radius(4), s.Padding(theme.Sp5), s.Gap(theme.Sp3),
				s.Shadow(theme.SoftCardShadow),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintSimPanel(p, r, theme.ColorAccent)
			}).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
						ui.Text(a.T("solo.board_sim_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Text(a.T("solo.board_sim_hint")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary), s.MaxLines(3))
					})
					ui.Icon(theme.IconCards).Style(s.Width(28), s.Height(28), s.TextColor(theme.ColorAccentBright), s.Shrink(0))
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
					formRow(a.T("solo.board_sim_deck"), func() {
						names := a.DeckNames.Get()
						if len(names) == 0 {
							names = []string{a.T("common.no_decks")}
						}
						ui.Select(a.SoloPlayerDeck, names).Style(s.Width(356))
					})
					formRow(a.T("solo.starting_lp"), func() {
						ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Width(150))
					})
					formRow(a.T("solo.hand_label"), func() {
						ui.Select(a.SoloStartHand, []string{"5", "4", "6", "7"}).Style(s.Width(150))
					})
					formRow(a.T("solo.board_sim_no_shuffle"), func() {
						ui.Switch(a.SetNoShuffle, "")
					})
				})

				ui.Dynamic(func() {
					deck, _ := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), a.SoloPlayerDeck.Get()+".ydk"))
					maxHand := 5
					if parsed, err := strconv.Atoi(strings.TrimSpace(a.SoloStartHand.Get())); err == nil && parsed >= 1 && parsed <= 15 {
						maxHand = parsed
					}
					a.renderCustomHandPickerWithFilter(a.T("solo.board_sim_opening"), deck, a.SoloPlayerStartHand, filter, false, maxHand, 220)
				})

				ui.Dynamic(func() {
					if msg := a.SoloStatus.Get(); msg != "" {
						ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccentBright), s.MaxLines(2))
					}
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("common.clear")).OnClick(func() { a.SoloPlayerStartHand.Set([]uint32{}) })
					ui.PrimaryButton(a.T("solo.board_sim_start")).OnClick(a.startBoardSim)
				})
			})
		})
	})
}

func (a *App) startBoardSim() {
	pDeckName := strings.TrimSpace(a.SoloPlayerDeck.Get())
	pDeck, err := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
	if err != nil || pDeck == nil || len(pDeck.Main) == 0 {
		a.SoloStatus.Set("Select a saved player deck with cards in its Main Deck.")
		return
	}
	lp, _ := strconv.Atoi(strings.TrimSpace(a.SoloStartLP.Get()))
	if lp <= 0 {
		lp = 8000
	}
	startHand, _ := strconv.Atoi(strings.TrimSpace(a.SoloStartHand.Get()))
	if startHand < 1 || startHand > 15 {
		startHand = 5
	}
	a.SoloStatus.Set("")
	a.LaunchDuel(DuelLaunchConfig{
		Mode:               "handtest",
		Title:              "Board Sim · " + pDeckName,
		PlayerName:         a.SetNickname.Get(),
		PlayerDeck:         pDeck,
		StartLP:            lp,
		StartHand:          startHand,
		MasterRule:         "MR5",
		NoShuffle:          a.SetNoShuffle.Get(),
		PaceOverride:       duel.DuelPaceFast,
		PlayerStartingHand: filterHandForDeck(pDeck, a.SoloPlayerStartHand.Get()),
		BoardSim:           true,
	})
}

func (a *App) renderSoloBotForm() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.renderSoloBotOptions()
		ui.Dynamic(func() {
			if a.isCompact() {
				ui.Column().Style(s.Width(s.Fill), s.Shrink(0), s.Padding(theme.Sp2, theme.Sp3),
					s.Background(theme.ColorSurface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorder)).Children(func() {
					a.renderSoloLaunchControls(true)
				})
			}
		})
	})
}

func (a *App) renderSoloBotOptions() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			outerPad := theme.Sp5
			cardPad := theme.Sp5
			ctrlW := s.Width(356)
			if compact {
				outerPad = theme.Sp3
				cardPad = theme.Sp3
				ctrlW = s.Width(s.Fill)
			}

			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(outerPad),
			).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.MaxWidth(1120),
					s.Background(theme.ColorSurface),
					s.BorderWidth(1),
					ui.BorderGradient(&theme.MetallicGoldBorder),
					s.Radius(4),
					s.Padding(cardPad),
					s.Gap(theme.Sp3),
					s.Shadow(theme.SoftCardShadow),
				).Draw(func(p *ui.Painter, r ui.Rect) {
					theme.PaintSimPanel(p, r, theme.ColorAccent)
				}).Children(func() {
					// VS Matchup Stage Preview (Desktop & Tablet): Your Ace Card vs Bot Deck Ace Card
					if !compact {
						ui.Dynamic(func() {
							db := a.GetDB()
							pDeckName := a.SoloPlayerDeck.Get()
							pDeck, _ := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
							var pinnedKey uint32
							if org := a.DeckOrganizer.Get(); org != nil && pDeckName != "" {
								pinnedKey = org.GetMeta(pDeckName).KeyCard
							}
							pAce := pickDeckShowcaseCard(pDeck, db, pinnedKey)
							pCounts := "—"
							if pDeck != nil {
								pCounts = fmt.Sprintf("%dM · %dE · %dS", len(pDeck.Main), len(pDeck.Extra), len(pDeck.Side))
							}

							botMode := a.SoloBotMode.Get()
							botTitle := a.SoloBotDeck.Get()
							var bAce uint32
							bSub := a.SoloBotEngine.Get()
							if botMode == "AI Auto-Build" {
								botTitle = strings.TrimSpace(a.SoloBotArchetype.Get())
								if botTitle == "" {
									botTitle = "AI Auto-Build"
								}
							} else if botMode == "Meta Rival" {
								botTitle = strings.TrimSpace(a.SoloMetaRival.Get())
								if botTitle == "" {
									botTitle = "Meta Rival"
								}
								if rivalPath, isLocal := a.resolveMetaRival(botTitle); isLocal && rivalPath != "" {
									if bDeck, err := data.LoadDeck(rivalPath); err == nil && bDeck != nil {
										bAce = pickDeckShowcaseCard(bDeck, db, 0)
										if (bSub == "EDOPBot" || bSub == "CPU vs CPU (EDOPBot)") && !strings.EqualFold(a.SoloFormat.Get(), "rush") {
											coreDB := a.GetDBForProfile(a.soloCoreKind().DBProfile())
											if coreDB == nil {
												coreDB = db
											}
											duel.PrewarmDeckCombosAsync(a.Root, a.soloCoreKind(), coreDB, bDeck)
										}
									}
								}
							} else if botMode == "Random" {
								botTitle = "Random Opponent"
							} else if botPath, _ := a.soloOpponent(); botPath != "" {
								if bDeck, err := data.LoadDeck(botPath); err == nil && bDeck != nil {
									bAce = pickDeckShowcaseCard(bDeck, db, 0)
									bSub = fmt.Sprintf("%dM · %dE", len(bDeck.Main), len(bDeck.Extra))
									eng := a.SoloBotEngine.Get()
									if (eng == "EDOPBot" || eng == "CPU vs CPU (EDOPBot)") && !strings.EqualFold(a.SoloFormat.Get(), "rush") {
										coreDB := a.GetDBForProfile(a.soloCoreKind().DBProfile())
										if coreDB == nil {
											coreDB = db
										}
										duel.PrewarmDeckCombosAsync(a.Root, a.soloCoreKind(), coreDB, bDeck)
										if eng == "CPU vs CPU (EDOPBot)" && pDeck != nil {
											duel.PrewarmDeckCombosAsync(a.Root, a.soloCoreKind(), coreDB, pDeck)
										}
									}
								}
							}
							fmtTag := strings.ToUpper(strings.TrimSpace(a.SoloFormat.Get()))
							if fmtTag == "" {
								fmtTag = "OCG"
							}

							ui.Row().Style(
								s.Width(s.Fill), s.Padding(10, 14), s.Radius(4),
								s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
								s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp3),
							).Draw(func(p *ui.Painter, r ui.Rect) {
								theme.PaintArenaBackdrop(p, r, theme.ColorSecondary)
							}).Children(func() {
								// Left: Player Deck + Ace Card
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(12)).Children(func() {
									ui.Box().Style(
										s.Width(48), s.Height(70), s.Shrink(0), s.Radius(2), s.Overflow(s.Clip),
										s.Background(theme.ColorCanvas), s.BorderWidth(1.5), s.BorderColor(theme.ColorSecondary),
									).Children(func() {
										ui.Dynamic(func() {
											_ = a.Art.Version.Get()
											if pAce != 0 {
												ui.Image(a.Art.Get(pAce)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											} else {
												ui.Image(a.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											}
										})
									})
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text("PLAYER").Style(s.Font(theme.UIFontMono), s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(1.2), s.TextColor(theme.ColorSecondary))
										ui.Text(pDeckName).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
										ui.Text(pCounts).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkSecondary), s.SingleLine(true))
									})
								})
								// Center: VS Emblem + Format Tag
								ui.Column().Style(s.Shrink(0), s.Align(s.Center), s.Gap(3)).Children(func() {
									ui.Text("VS").Style(
										s.FontSize(22), s.FontWeight(s.Bold), s.LetterSpacing(2), s.TextColor(theme.ColorAccentBright),
										ui.TextStroke(1.5, theme.ColorCanvas), ui.TextShadow(0, 2, 6, s.RGBA(0, 0, 0, 0.8)),
									)
									ui.Box().Style(s.Padding(2, 8), s.Radius(2), s.Background(theme.AccentSubtle), s.BorderWidth(1), s.BorderColor(theme.ColorAccent.Alpha(0.5))).Children(func() {
										ui.Text(fmtTag).Style(s.Font(theme.UIFontMono), s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
									})
								})
								// Right: Opponent Deck + Ace Card
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(12)).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Align(s.End), s.Gap(2)).Children(func() {
										ui.Text("OPPONENT").Style(s.Font(theme.UIFontMono), s.FontSize(10), s.FontWeight(s.Bold), s.LetterSpacing(1.2), s.TextColor(theme.DuelCrimson))
										ui.Text(botTitle).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
										ui.Text(bSub).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkSecondary), s.SingleLine(true))
									})
									ui.Box().Style(
										s.Width(48), s.Height(70), s.Shrink(0), s.Radius(2), s.Overflow(s.Clip),
										s.Background(theme.ColorCanvas), s.BorderWidth(1.5), s.BorderColor(theme.DuelCrimson),
									).Children(func() {
										ui.Dynamic(func() {
											_ = a.Art.Version.Get()
											if bAce != 0 {
												ui.Image(a.Art.Get(bAce)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											} else {
												ui.Image(a.Art.CardBack()).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											}
										})
									})
								})
							})
						})
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Wrap(true),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.BorderWidth(0, 0, 1, 0),
						s.BorderColor(theme.BorderSubtle),
						s.Padding(0, 0, theme.Sp2, 0),
						s.Gap(theme.Sp2),
					).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
								theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
							})
							ui.Text(strings.ToUpper(a.T("solo.title"))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.LetterSpacing(1.0), s.TextColor(theme.ColorAccentBright))
						})
						ui.Dynamic(func() {
							ver := a.BotVersion.Get()
							ok := a.BotInstalledOK.Get()
							updating := a.BotUpdating.Get()
							badge := "EDOPBot"
							dotCol := theme.StatusEmerald
							if !ok {
								badge = "EDOPBot · " + a.T("settings.bot_missing")
								dotCol = theme.InkMuted
							} else if ver != "" && ver != "bundled" {
								badge = "EDOPBot " + ver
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

					cols := 2
					if workspaceWidth() < 1110 {
						cols = 1
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(cols, s.Fr(1))),
						s.Gap(theme.Sp5),
					).Children(func() {
						// Left column: Decks & Matchup
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
							soloSectionHeading(theme.IconCards, a.T("solo.matchup"))
							formRow(a.T("solo.your_deck"), func() {
								ui.Dynamic(func() {
									names := a.DeckNames.Get()
									if len(names) == 0 {
										names = []string{a.T("common.no_decks")}
									}
									ui.Select(a.SoloPlayerDeck, names).Style(ctrlW)
								})
							})
							formRow(a.T("solo.bot_source"), func() {
								ui.Select(a.SoloBotMode, []string{"Meta Rival", "Deck File", "AI Auto-Build", "Random"}).Style(ctrlW)
							})
							ui.Dynamic(func() {
								switch a.SoloBotMode.Get() {
								case "Meta Rival":
									formRow(a.T("solo.meta_rival_preset"), func() {
										rivals := a.metaRivalOptions()
										ui.Column().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
											ui.Select(a.SoloMetaRival, rivals).Style(s.Width(s.Fill))
											if _, isLocal := a.resolveMetaRival(a.SoloMetaRival.Get()); isLocal {
												ui.Text(a.T("solo.local_deck_file")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
											} else {
												ui.Text(a.T("solo.bot_first_use")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
											}
										})
									})
								case "AI Auto-Build":
									formRow(a.T("solo.bot_archetype"), func() {
										ui.Combobox(a.SoloBotArchetype, a.DeckAIArchetype.Get()).Placeholder(a.T("solo.archetype_hint")).Style(ctrlW)
									})
								case "Random":
									formRow(a.T("solo.opponent_pool"), func() {
										ui.Text(a.T("solo.random_pool_hint")).Style(ctrlW, s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
									})
								default:
									formRow(a.T("solo.bot_deck"), func() {
										names := a.DeckNames.Get()
										if len(names) == 0 {
											names = []string{a.T("common.no_decks")}
										}
										ui.Select(a.SoloBotDeck, names).Style(ctrlW)
									})
								}
							})
							formRow(a.T("solo.starting_lp"), func() {
								ui.Row().Style(ctrlW, s.Gap(theme.Sp2), s.Align(s.Center)).Children(func() {
									ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Grow(1), s.MinWidth(0))
									ui.Text(a.T("solo.hand_label")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.Shrink(0))
									ui.Select(a.SoloStartHand, []string{"5", "4", "6", "7"}).Style(s.Width(64), s.Shrink(0))
								})
							})
							formRow(a.T("host.banlist"), func() {
								ui.Dynamic(func() {
									names, _ := a.soloBanlists()
									ui.Select(a.SoloBanlist, names).Style(ctrlW)
								})
							})
						})

						// Right column: Engine & Format Rules
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
							soloSectionHeading(theme.IconSliders, a.T("solo.rules"))
							ui.Dynamic(func() {
								if !duel.HasYGOProCore(a.Root) {
									ui.Text(a.T("solo.ygopro_core_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								}
							})
							formRow(a.T("solo.ai_engine"), func() {
								engineOpts := []string{"EDOPBot", "CPU vs CPU (EDOPBot)", "Built-in AI", "Dual-Control", "Pass-Only Wall"}
								ui.Select(a.SoloBotEngine, engineOpts).Style(ctrlW)
							})
							ui.Dynamic(func() {
								eng := a.SoloBotEngine.Get()
								if eng == "EDOPBot" || eng == "CPU vs CPU (EDOPBot)" {
									formRow(a.T("solo.think"), func() {
										levels := make([]string, len(data.CPULevels))
										for i, level := range data.CPULevels {
											levels[i] = fmt.Sprintf("%s (%dms)", level, duel.CPULevelValue(level))
										}
										ui.Select(a.SoloBotDifficulty, levels).Style(ctrlW)
									})
								}
								if eng != "Dual-Control" && eng != "Pass-Only Wall" {
									formRow(a.T("solo.cpu_style"), func() {
										ui.Select(a.SoloBotStyle, data.CPUStyles).Style(ctrlW)
									})
									formRow(a.T("solo.cpu_notes"), func() {
										ui.Switch(a.SoloBotExplain, a.T("solo.cpu_notes_hint"))
									})
								}
							})
							formRow(a.T("solo.casual_ai"), func() {
								ui.Row().Style(ctrlW, s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Switch(a.SoloCasualAI, "")
									ui.Text(a.T("solo.casual_ai_hint")).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
								})
							})
							formRow(a.T("solo.format_order"), func() {
								ui.Column().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
										ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md", "goat", "edison"}).Style(s.Grow(1), s.MinWidth(0))
										ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random"}).Style(s.Grow(1), s.MinWidth(0))
									})
									ui.Dynamic(func() {
										if org := a.DeckOrganizer.Get(); org != nil {
											if pref := data.NormalizeGoFirstPref(org.GetMeta(a.SoloPlayerDeck.Get()).GoFirstPref); pref != "" {
												lbl := "Go First"
												if pref == "second" {
													lbl = "Go Second"
												}
												ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
													ui.Text(a.Tf("solo.deck_default_fmt", data.GoFirstPrefLabel(pref))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
													if a.SoloTurnOrder.Get() != lbl {
														ui.Button(a.T("common.apply")).Style(s.Padding(1, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
															a.SoloTurnOrder.Set(lbl)
														})
													}
												})
											}
										}
									})
									ui.Dynamic(func() {
										switch a.SoloFormat.Get() {
										case "goat":
											ui.Text(a.T("solo.goat_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										case "edison":
											ui.Text(a.T("solo.edison_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										case "rush":
											ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
												ui.Text(a.T("solo.rush_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
												ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
													ui.Button(a.T("solo.install_rush_starters")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
														n, err := data.EnsureRushStarterDecks(a.Root)
														if err != nil {
															a.ShowToast(err.Error())
															return
														}
														a.RefreshDeckList("[Rush Starter] Sevens Road Spellcasters")
														a.SoloPlayerDeck.Set("[Rush Starter] Sevens Road Spellcasters")
														a.SoloBotMode.Set("Deck File")
														a.SoloBotDeck.Set("[Rush Starter] Dragias Dragons")
														if n > 0 {
															a.ShowToast(a.Tf("solo.rush_starters_installed", n))
														} else {
															a.ShowToast(a.T("solo.rush_starters_ready"))
														}
													})
												})
											})
										}
									})
								})
							})
						})
					})

					// Collapsible Practice Options: Custom Starting Hands (both players) + Peek / Take Over Opponent
					a.renderSoloPracticeSection(compact)

					if !compact {
						a.renderSoloLaunchControls(false)
					}
				})
			})
		})
	})
}

func (a *App) renderSoloLaunchControls(compact bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1), s.Align(s.End)).Children(func() {
		ui.Dynamic(func() {
			if msg := a.SoloStatus.Get(); msg != "" {
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccentBright), s.MaxLines(2))
			}
			if msg := a.BotUpdateStatus.Get(); msg != "" {
				ui.Text(msg).Style(s.Width(s.Fill), s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.MaxLines(2))
			}
		})
		width := s.MinWidth(128)
		if compact {
			width = s.Width(s.Fill)
		}
		ui.Dynamic(func() {
			if job := a.soloBuild.Get(); job != nil {
				ui.Button("Cancel validation").Style(width, s.MinHeight(36)).OnClick(func() { job.cancel() })
				return
			}
			ui.PrimaryButton(a.T("solo.start_duel")).Style(width, s.MinHeight(36), s.FontWeight(s.Semibold)).OnClick(a.startSoloDuel)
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

		// Desktop 1440px: 440px list + full-width briefing detail
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 12, 12), s.Gap(10)).Children(func() {
			a.renderPuzzleListColumn(false)
			ui.Box().Style(
				s.Grow(1),
				s.Height(s.Fill),
				s.Align(s.Start),
				s.Justify(s.Start),
			).Children(func() {
				ui.Dynamic(func() {
					pz := a.SelectedPuzzle.Get()
					if pz == nil {
						ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Sp2),
							s.Background(theme.WorkspaceGlass), s.BorderWidth(1), s.BorderColor(theme.NeosRim), s.Radius(12)).Children(func() {
							ui.Icon(theme.IconSparkles).Style(s.Width(28), s.Height(28), s.TextColor(theme.InkMuted))
							ui.Text(a.T("solo.select_puzzle")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
						})
						return
					}
					chosen := *pz
					ui.Column().Style(
						s.Width(s.Fill),
						s.MaxWidth(860),
						s.Background(theme.WorkspaceGlass),
						s.BorderWidth(1),
						s.BorderColor(theme.NeosRim),
						s.Radius(12),
						s.Padding(theme.Sp4),
						s.Gap(theme.Sp3),
						s.Shadow(theme.SoftCardShadow),
					).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Line(r.X+14, r.Y+1, r.X+r.W-14, r.Y+1, 1, theme.NeosRimTop.Alpha(0.45))
					}).Children(func() {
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
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(460)).Children(func() {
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
		s.Width(440),
		s.Shrink(0),
		s.Height(s.Fill),
		s.Background(theme.WorkspaceGlass),
		s.BorderWidth(1),
		s.BorderColor(theme.NeosRim),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Gap(0),
	}
	if fullWidth {
		colAttrs = []s.Attr{
			s.Grow(1),
			s.Width(s.Fill),
			s.MinHeight(0),
			s.Background(theme.WorkspaceGlass),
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
				ui.TextInput(a.PuzzleQuery).Placeholder(a.T("solo.search_puzzles")).Style(s.Grow(1), s.MinWidth(0))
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
						ui.Text(a.T("solo.no_puzzles")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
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
							ui.Box().Style(s.Width(3), s.Height(40), s.Background(borderL), s.Shrink(0))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp1, theme.Sp3), s.Gap(2)).Children(func() {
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

// formRow automatically switches between horizontal (desktop) and stacked (390px) layout,
// using whisper-quiet subtle dividers instead of harsh wireframe borders.
func formRow(label string, control func()) {
	compact := ui.Current().Size().Get().Width < 720
	if compact {
		ui.Column().Style(
			s.Width(s.Fill),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.BorderSubtle),
			s.Padding(2, 0, 8, 0),
			s.Gap(theme.Sp1),
		).Children(func() {
			ui.Text(label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Medium), s.TextColor(theme.InkSecondary))
			control()
		})
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(2, 0, 9, 0),
		s.Gap(theme.Sp3),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(theme.InkSecondary))
		control()
	})
}

func soloSectionHeading(icon *ui.SVG, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(theme.ColorAccentBright))
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
	})
}

type randomSoloCandidate struct {
	path      string
	archetype string
	label     string
	deck      *data.Deck
}

// pickRandomSoloOpponent rolls a random opponent compatible with the active Solo format.
func (a *App) pickRandomSoloOpponent() (path, archetype, label string, inlineDeck *data.Deck) {
	return a.pickRandomSoloOpponentForFormat(a.SoloFormat.Get())
}

// pickRandomSoloOpponentForFormat rolls a random opponent compatible with format:
// Rush Duel only picks Rush decks (saved Rush decks or built-in Rush starters),
// while OCG/TCG formats only pick standard OCG/TCG decks and Meta Rivals.
func (a *App) pickRandomSoloOpponentForFormat(format string) (path, archetype, label string, inlineDeck *data.Deck) {
	isRush := strings.EqualFold(strings.TrimSpace(format), "rush")
	db := a.GetDB()
	var pool []randomSoloCandidate
	seen := map[string]bool{}
	for _, name := range data.ListDecks(a.Root) {
		p := filepath.Join(data.DeckDir(a.Root), name+".ydk")
		d, err := data.LoadDeck(p)
		if err != nil || d == nil || len(d.Main) == 0 {
			continue
		}
		if isRush {
			if !data.IsRushDeck(d, db) {
				continue
			}
		} else {
			if data.HasRushCards(d, db) {
				continue
			}
		}
		key := "deck:" + strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			pool = append(pool, randomSoloCandidate{path: p, label: name})
		}
	}
	if isRush {
		for _, sd := range data.RushStarterDecks() {
			key := "deck:" + strings.ToLower(sd.Name)
			if !seen[key] {
				seen[key] = true
				pool = append(pool, randomSoloCandidate{
					label: sd.Name,
					deck:  &data.Deck{Name: sd.Name, Main: append([]uint32(nil), sd.Main...)},
				})
			}
		}
		if len(pool) == 0 {
			d := data.DefaultRushBotDeck(a.SoloPlayerDeck.Get())
			return "", "", d.Name, d
		}
		pick := pool[rand.Intn(len(pool))]
		return pick.path, "", pick.label, pick.deck
	}
	for _, r := range a.metaRivalOptions() {
		val, isLocal := a.resolveMetaRival(r)
		if isLocal {
			if d, err := data.LoadDeck(val); err == nil && data.HasRushCards(d, db) {
				continue
			}
			key := "path:" + strings.ToLower(val)
			if !seen[key] {
				seen[key] = true
				pool = append(pool, randomSoloCandidate{path: val, label: r})
			}
		} else if val != "" {
			key := "arch:" + strings.ToLower(val)
			if !seen[key] {
				seen[key] = true
				pool = append(pool, randomSoloCandidate{archetype: val, label: r})
			}
		}
	}
	if len(pool) == 0 {
		return "", "Blue-Eyes", "Blue-Eyes", nil
	}
	pick := pool[rand.Intn(len(pool))]
	return pick.path, pick.archetype, pick.label, pick.deck
}

// The practice hand picker and the engine must use the same opponent.
func (a *App) soloOpponent() (path, archetype string) {
	switch a.SoloBotMode.Get() {
	case "Meta Rival":
		value, local := a.resolveMetaRival(a.SoloMetaRival.Get())
		if local {
			return value, ""
		}
		return "", value
	case "AI Auto-Build":
		return "", strings.TrimSpace(a.SoloBotArchetype.Get())
	case "Random":
		p, arch, _, _ := a.pickRandomSoloOpponent()
		return p, arch
	default:
		return filepath.Join(data.DeckDir(a.Root), a.SoloBotDeck.Get()+".ydk"), ""
	}
}

func (a *App) startSoloDuel() {
	if a.soloBuild.Get() != nil {
		return
	}
	if a.cancelDeckCheck != nil {
		a.SoloStatus.Set("Finish or discard the deck validation before starting a duel.")
		return
	}
	a.SoloStatus.Set("")
	pDeckName := a.SoloPlayerDeck.Get()
	pDeck, err := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
	if err != nil || pDeck == nil || len(pDeck.Main) == 0 {
		a.SoloStatus.Set("Select a saved player deck with cards in its Main Deck.")
		return
	}
	coreKind := a.soloCoreKind()
	format := strings.TrimSpace(a.SoloFormat.Get())
	isRushFormat := strings.EqualFold(format, "rush")
	db := a.GetDBForProfile(coreKind.DBProfile())
	if db == nil {
		db = a.GetDB()
	}
	if err := data.ValidateDeckFormatMatch("Player", pDeck, db, format); err != nil {
		a.SoloStatus.Set(err.Error())
		a.ShowToast(err.Error())
		return
	}
	lp, _ := strconv.Atoi(a.SoloStartLP.Get())
	if lp <= 0 {
		lp = 8000
	}
	startHand := 5
	if a.SoloStartHand != nil {
		if parsed, err := strconv.Atoi(a.SoloStartHand.Get()); err == nil && parsed >= 1 && parsed <= 7 {
			startHand = parsed
		}
	}
	randomOpp := a.SoloBotMode.Get() == "Random"
	var botPath, botArch, randomLabel string
	var botDeck *data.Deck
	if randomOpp {
		botPath, botArch, randomLabel, botDeck = a.pickRandomSoloOpponent()
	} else {
		botPath, botArch = a.soloOpponent()
	}
	botMode := "autobuild"
	if botDeck != nil {
		botMode = "deck"
	} else if botPath != "" {
		botMode = "deck"
		botDeck, err = data.LoadDeck(botPath)
		if err != nil || botDeck == nil || len(botDeck.Main) == 0 {
			a.SoloStatus.Set("Select an opponent deck with cards in its Main Deck.")
			return
		}
	} else if botArch == "" {
		a.SoloStatus.Set("Choose an opponent archetype or rival preset.")
		return
	}
	if isRushFormat && botDeck == nil {
		msg := "Rush Duel opponents must use a Rush Duel deck (pick a Rush deck under Deck File, or use Random)."
		a.SoloStatus.Set(msg)
		a.ShowToast(msg)
		return
	}
	if botDeck != nil {
		if err := data.ValidateMatchupDecks(pDeck, botDeck, db, format); err != nil {
			a.SoloStatus.Set(err.Error())
			a.ShowToast(err.Error())
			return
		}
	}
	goMode := "first"
	switch a.SoloTurnOrder.Get() {
	case "Go Second":
		goMode = "second"
	case "Random":
		goMode = "rps"
	}
	_, list := a.soloBanlists()
	if a.SoloBanlist.Get() != soloUnlimited && list == nil {
		a.SoloStatus.Set("Select an available forbidden list.")
		return
	}
	if list != nil {
		if err := duel.CheckSoloBanlist("Player", pDeck, db, list); err != nil {
			a.SoloStatus.Set(err.Error())
			return
		}
		if !a.SoloCasualAI.Get() && (!a.SoloInjectOppHand.Get() || len(a.SoloBotStartHand.Get()) == 0) {
			if err := duel.CheckSoloBanlist("Opponent", botDeck, db, list); err != nil {
				a.SoloStatus.Set(err.Error())
				return
			}
		}
	}
	botEngine := "edopbot"
	botLabel := "EDOPBot"
	dualControl := false
	passOnlyWall := false
	cpuVsCPU := false
	switch a.SoloBotEngine.Get() {
	case "CPU vs CPU (EDOPBot)":
		botEngine = "edopbot"
		botLabel = "CPU vs CPU"
		cpuVsCPU = true
	case "Built-in AI":
		botEngine = "builtin"
		botLabel = "Built-in AI"
	case "Dual-Control":
		botEngine = "builtin"
		botLabel = "Dual-Control"
		dualControl = true
	case "Pass-Only Wall":
		botEngine = "builtin"
		botLabel = "Pass-Only Wall"
		passOnlyWall = true
	}
	level, _, _ := strings.Cut(a.SoloBotDifficulty.Get(), " (")
	thinkMs := duel.CPULevelValue(level)
	injectOpp := a.SoloInjectOppHand != nil && a.SoloInjectOppHand.Get()
	var botStartHand []uint32
	if rawOpp := a.SoloBotStartHand.Get(); len(rawOpp) > 0 {
		if injectOpp {
			botStartHand = append([]uint32(nil), rawOpp...)
		} else {
			botStartHand = filterHandForDeck(botDeck, rawOpp)
		}
	}
	title := pDeckName + " vs " + botLabel
	if randomOpp && randomLabel != "" {
		title = pDeckName + " vs " + randomLabel
	}
	cfg := DuelLaunchConfig{
		Mode:                 "solo",
		Title:                title,
		PlayerName:           a.SetNickname.Get(),
		PlayerDeck:           pDeck,
		BotMode:              botMode,
		BotDeck:              botDeck,
		BotDeckPath:          botPath,
		BotArchetype:         botArch,
		RandomOpponent:       randomOpp,
		BotEngine:            botEngine,
		BotThinkMs:           thinkMs,
		BotStyle:             a.SoloBotStyle.Get(),
		BotExplain:           a.SoloBotExplain.Get(),
		Format:               a.SoloFormat.Get(),
		Banlist:              list,
		StartLP:              lp,
		StartHand:            startHand,
		GoFirstMode:          goMode,
		NoShuffle:            a.SetNoShuffle.Get(),
		Core:                 coreKind,
		PlayerStartingHand:   filterHandForDeck(pDeck, a.SoloPlayerStartHand.Get()),
		OpponentStartingHand: botStartHand,
		InjectOpponentHand:   injectOpp,
		PeekOpponentHand:     a.SoloPeekOppHand.Get() || dualControl,
		TakeOverOpponent:     a.SoloTakeOverOpp.Get() || dualControl,
		DualControl:          dualControl,
		PassOnlyWall:         passOnlyWall,
		CPUvsCPU:             cpuVsCPU,
		CasualAI:             a.SoloCasualAI != nil && a.SoloCasualAI.Get(),
	}
	if a.SoloBotMode.Get() == "AI Auto-Build" && cfg.BotDeck == nil && cfg.BotArchetype != "" && (format == "ocg" || format == "tcg" || format == "md") {
		key := soloBuildKey{db: db, bl: list, archetype: cfg.BotArchetype, format: format, casual: cfg.CasualAI}
		if a.soloApproved == nil || a.soloApproved.key != key {
			a.prepareSoloBuild(key)
			return
		}
		cfg.BotDeck = a.soloApproved.deck.Clone()
		cfg.BotMode, cfg.BotArchetype, cfg.BotDeckPath = "deck", "", ""
		cfg.CasualAI = false // trimming was applied before validation
		if !injectOpp {
			cfg.OpponentStartingHand = filterHandForDeck(cfg.BotDeck, a.SoloBotStartHand.Get())
		}
	}
	a.LaunchDuel(cfg)
}

func filterHandForDeck(deck *data.Deck, wanted []uint32) []uint32 {
	if deck == nil || len(wanted) == 0 {
		return nil
	}
	avail := make(map[uint32]int, len(deck.Main))
	for _, code := range deck.Main {
		avail[code]++
	}
	var out []uint32
	for _, code := range wanted {
		if avail[code] > 0 {
			avail[code]--
			out = append(out, code)
		}
	}
	return out
}

func (a *App) renderSoloPracticeSection(compact bool) {
	playerFilter := ui.NewSignal("")
	oppFilter := ui.NewSignal("")
	ui.Dynamic(func() {
		open := a.SoloCustomHandsOpen.Get()
		pDeckName := a.SoloPlayerDeck.Get()
		botMode := a.SoloBotMode.Get()
		var botPath string
		if botMode != "Random" {
			botPath, _ = a.soloOpponent()
		}
		pDeck, _ := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
		var bDeck *data.Deck
		if botPath != "" {
			bDeck, _ = data.LoadDeck(botPath)
		}
		maxHand := 5
		if parsed, err := strconv.Atoi(strings.TrimSpace(a.SoloStartHand.Get())); err == nil && parsed >= 1 && parsed <= 15 {
			maxHand = parsed
		}
		injectOpp := a.SoloInjectOppHand.Get()
		pSel := filterHandForDeck(pDeck, a.SoloPlayerStartHand.Get())
		var bSel []uint32
		if injectOpp {
			bSel = append([]uint32(nil), a.SoloBotStartHand.Get()...)
			if len(bSel) > maxHand {
				bSel = bSel[:maxHand]
			}
		} else {
			bSel = filterHandForDeck(bDeck, a.SoloBotStartHand.Get())
		}
		peekOn := a.SoloPeekOppHand.Get()
		takeOverOn := a.SoloTakeOverOpp.Get()

		var summaryParts []string
		if len(pSel) > 0 {
			summaryParts = append(summaryParts, fmt.Sprintf("You %d/%d", len(pSel), maxHand))
		}
		if len(bSel) > 0 {
			summaryParts = append(summaryParts, fmt.Sprintf("Opp %d/%d", len(bSel), maxHand))
		}
		if peekOn {
			summaryParts = append(summaryParts, "Peek")
		}
		if takeOverOn {
			summaryParts = append(summaryParts, "Take Over")
		}

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(6),
			s.Padding(theme.Sp2, theme.Sp3),
			s.Gap(theme.Sp2),
		).Children(func() {
			arrow := "▸"
			if open {
				arrow = "▾"
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Wrap(true), s.Gap(theme.Sp2),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				a.SoloCustomHandsOpen.Set(!open)
			}).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					title := a.T("solo.practice")
					ui.Text(arrow+" "+title).Style(
						s.FontSize(theme.TypeSM),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.ColorInk),
					)
				})
				if len(summaryParts) > 0 {
					ui.Box().Style(
						s.Padding(2, 8),
						s.Radius(10),
						s.Background(theme.AccentSubtle),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorAccent),
					).Children(func() {
						ui.Text(strings.Join(summaryParts, " · ")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
					})
				}
			})

			if !open {
				return
			}

			// Practice live-control defaults (also toggleable mid-duel from HUD)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp4), s.Padding(theme.Sp1, 0)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Switch(a.SoloPeekOppHand, "Peek Opponent Hand")
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Switch(a.SoloTakeOverOpp, "Take Over Opponent")
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Switch(a.SoloInjectOppHand, "Inject missing handtraps")
				})
			})

			// One-Click Handtrap Interruption Presets (gives opponent guaranteed disruption to test through)
			a.renderHandtrapPresetStrip(a.SoloBotStartHand, func() {
				a.SoloInjectOppHand.Set(true)
			})

			pickerCols := 2
			if compact {
				pickerCols = 1
			}
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(pickerCols, s.Fr(1))),
				s.Gap(theme.Sp3),
			).Children(func() {
				a.renderCustomHandPickerWithFilter("Your Starting Hand", pDeck, a.SoloPlayerStartHand, playerFilter, false, maxHand, 132)
				if botPath == "" && !injectOpp {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(theme.Sp3),
						s.Gap(theme.Sp1),
					).Children(func() {
						ui.Text(a.T("solo.opp_start_hand")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
						ui.Text(a.T("solo.opp_hand_deck_file_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
					})
				} else {
					a.renderCustomHandPickerWithFilter(a.T("solo.opp_start_hand"), bDeck, a.SoloBotStartHand, oppFilter, injectOpp, maxHand, 132)
				}
			})
		})
	})
}

func (a *App) renderCustomHandPicker(title string, deck *data.Deck, sig *ui.Signal[[]uint32], maxCards int, gridMaxH float32) {
	a.renderCustomHandPickerWithFilter(title, deck, sig, a.HandTestStartFilter, false, maxCards, gridMaxH)
}

func (a *App) renderCustomHandPickerWithFilter(title string, deck *data.Deck, sig *ui.Signal[[]uint32], filterSig *ui.Signal[string], allowInject bool, maxCards int, gridMaxH float32) {
	if maxCards <= 0 {
		maxCards = 5
	}
	var sel []uint32
	if allowInject {
		sel = append([]uint32(nil), sig.Get()...)
		if len(sel) > maxCards {
			sel = sel[:maxCards]
		}
	} else {
		sel = filterHandForDeck(deck, sig.Get())
	}
	pickedCounts := make(map[uint32]int, len(sel))
	for _, code := range sel {
		pickedCounts[code]++
	}

	type deckCardGroup struct {
		code  uint32
		count int
	}
	var groups []deckCardGroup
	groupIdx := make(map[uint32]int)
	if deck != nil {
		for _, code := range deck.Main {
			if idx, ok := groupIdx[code]; ok {
				groups[idx].count++
			} else {
				groupIdx[code] = len(groups)
				groups = append(groups, deckCardGroup{code: code, count: 1})
			}
		}
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(theme.Sp2),
		s.Gap(theme.Sp2),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(title).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
				ui.Text(fmt.Sprintf("%d/%d", len(sel), maxCards)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if len(sel) < maxCards && deck != nil && len(deck.Main) > 0 {
					ui.Text(a.T("solo.fill_random")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent), s.Cursor(s.CursorPointer)).OnClick(func() {
						remaining := make([]uint32, 0, len(deck.Main))
						used := make(map[uint32]int, len(pickedCounts))
						for k, v := range pickedCounts {
							used[k] = v
						}
						for _, c := range deck.Main {
							if used[c] > 0 {
								used[c]--
								continue
							}
							remaining = append(remaining, c)
						}
						next := append([]uint32(nil), sel...)
						for i := len(remaining) - 1; i > 0; i-- {
							j := int((uint64(i+1) * uint64(time.Now().UnixNano()+int64(i)*31)) % uint64(i+1))
							remaining[i], remaining[j] = remaining[j], remaining[i]
						}
						for _, c := range remaining {
							if len(next) >= maxCards {
								break
							}
							next = append(next, c)
						}
						sig.Set(next)
					})
				}
				if len(sel) > 0 {
					ui.Text(a.T("common.clear")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(theme.ColorAccent))).OnClick(func() {
						sig.Set([]uint32{})
					})
				}
			})
		})
		if filterSig != nil {
			ui.TextInput(filterSig).Placeholder(a.T("solo.filter_deck_cards")).Style(s.Width(s.Fill), s.FontSize(theme.TypeXS))
		}

		// Selected guaranteed cards strip (click any thumbnail to remove)
		if len(sel) > 0 {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Align(s.Center),
				s.Gap(5),
				s.Padding(4, 6),
				s.Radius(5),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
			).Children(func() {
				for i, code := range sel {
					idx := i
					c := code
					ui.Box().Style(
						s.Width(32), s.Height(46), s.Radius(3), s.Overflow(s.Clip),
						s.BorderWidth(1), s.BorderColor(theme.ColorAccent),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						cur := append([]uint32(nil), sel...)
						if idx < len(cur) {
							cur = append(cur[:idx], cur[idx+1:]...)
							sig.Set(cur)
						}
					}).Children(func() {
						ui.Image(a.Art.Get(c)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
				if len(sel) < maxCards {
					ui.Text(fmt.Sprintf("+%d random", maxCards-len(sel))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				}
			})
		} else {
			ui.Text(a.T("solo.lock_hand_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
		}

		if len(groups) == 0 {
			ui.Text(a.T("solo.no_main_cards")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
			return
		}

		filterQ := ""
		if filterSig != nil {
			filterQ = strings.ToLower(strings.TrimSpace(filterSig.Get()))
		}
		db := a.GetDB()
		lang := a.SetLanguage.Get()
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(gridMaxH)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
				for _, g := range groups {
					item := g
					cardTip := fmt.Sprintf("Card #%d", item.code)
					if db != nil {
						if c := db.Cards[item.code]; c != nil {
							dn := c.DisplayName(lang)
							if dn == "" {
								dn = c.Name
							}
							cardTip = dn
							if filterQ != "" && !strings.Contains(strings.ToLower(c.Name), filterQ) && !strings.Contains(strings.ToLower(dn), filterQ) {
								continue
							}
						} else if filterQ != "" {
							continue
						}
					}
					picked := pickedCounts[item.code]
					canAdd := len(sel) < maxCards && picked < item.count
					borderCol := theme.ColorBorder
					if picked > 0 {
						borderCol = theme.ColorAccent
					}
					ui.Box().Tooltip(cardTip).Style(
						s.Width(36), s.Height(52), s.Radius(3), s.Overflow(s.Clip),
						s.BorderWidth(1.2), s.BorderColor(borderCol),
						s.Direction(s.Stacked),
						s.Cursor(s.CursorPointer),
						s.Hover(s.BorderColor(theme.ColorAccent)),
					).OnClick(func() {
						if !canAdd {
							return
						}
						next := append([]uint32(nil), sel...)
						next = append(next, item.code)
						sig.Set(next)
					}).Children(func() {
						ui.Image(a.Art.Get(item.code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
						badge := fmt.Sprintf("×%d", item.count)
						badgeBg := s.RGBA(10, 14, 22, 0.85)
						badgeFg := theme.ColorInk
						if picked > 0 {
							badge = fmt.Sprintf("%d/%d", picked, item.count)
							badgeBg = theme.ColorAccent
							badgeFg = s.Hex("#0B0E17")
						}
						ui.Box().Style(
							s.Position(s.Absolute), s.Right(1), s.Bottom(1),
							s.Padding(0, 3), s.Radius(2),
							s.Background(badgeBg),
						).Children(func() {
							ui.Text(badge).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(badgeFg))
						})
					})
				}
			})
		})
	})
}

func (a *App) renderHandtrapPresetStrip(sig *ui.Signal[[]uint32], onSelect func()) {
	if sig == nil {
		return
	}
	cur := sig.Get()
	presets := duel.DefaultHandtrapPresets()
	matchesPreset := func(cards []uint32) bool {
		if len(cur) != len(cards) {
			return false
		}
		for i := range cards {
			if cur[i] != cards[i] {
				return false
			}
		}
		return true
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(a.T("solo.ht_presets_title")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
			if len(cur) > 0 {
				ui.Button(a.T("common.clear")).Style(s.Padding(1, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
					sig.Set([]uint32{})
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
			for _, pr := range presets {
				preset := pr
				active := matchesPreset(preset.Cards)
				bg := theme.ColorSurface
				fg := theme.InkSecondary
				bc := theme.ColorBorder
				if active {
					bg = theme.AccentSubtle
					fg = theme.ColorAccent
					bc = theme.ColorAccent
				}
				ui.Box().Style(
					s.Padding(3, 8),
					s.Radius(5),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(bc),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.ColorAccent)),
				).OnClick(func() {
					if active {
						sig.Set([]uint32{})
						return
					}
					sig.Set(append([]uint32(nil), preset.Cards...))
					if onSelect != nil {
						onSelect()
					}
				}).Children(func() {
					ui.Text(preset.ShortLabel).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}
		})
	})
}

func defaultSoloBotEngine(root string) string {
	if data.FindSidecarBinary(root, "edopbot") != "" {
		return "EDOPBot"
	}
	return "Built-in AI"
}

type metaRivalArchetype struct {
	Label     string
	Archetype string
}

var builtInMetaRivalArchetypes = []metaRivalArchetype{
	{Label: "Elfnote (Auto-Build)", Archetype: "Elfnote"},
	{Label: "Dark Magician Chaos Ritual (Auto-Build)", Archetype: "Dark Magician Chaos Ritual"},
	{Label: "Harpie/Amazoness (Auto-Build)", Archetype: "Harpie/Amazoness"},
	{Label: "Sacred Beast (Auto-Build)", Archetype: "Sacred Beast"},
	{Label: "Witchcrafter (Auto-Build)", Archetype: "Witchcrafter"},
	{Label: "Artmage (Auto-Build)", Archetype: "Artmage"},
	{Label: "Yummy (Auto-Build)", Archetype: "Yummy"},
	{Label: "Unchained (Auto-Build)", Archetype: "Unchained"},
	{Label: "Maliss (Auto-Build)", Archetype: "Maliss"},
	{Label: "Dracotail (Auto-Build)", Archetype: "Dracotail"},
	{Label: "Sky Striker (Auto-Build)", Archetype: "Sky Striker"},
	{Label: "Angelechy (Auto-Build)", Archetype: "Angelechy"},
	{Label: "Kewl Tune (Auto-Build)", Archetype: "Kewl Tune"},
	{Label: "Mitsurugi (Auto-Build)", Archetype: "Mitsurugi"},
	{Label: "Ryzeal (Auto-Build)", Archetype: "Ryzeal"},
	{Label: "Branded Despia (Auto-Build)", Archetype: "Branded"},
	{Label: "Blue-Eyes (Auto-Build)", Archetype: "Blue-Eyes"},
	{Label: "Tenpai Dragon (Auto-Build)", Archetype: "Tenpai Dragon"},
	{Label: "Labrynth (Auto-Build)", Archetype: "Labrynth"},
	{Label: "Kashtira (Auto-Build)", Archetype: "Kashtira"},
}

func (a *App) localRivalDecks() map[string]string {
	out := make(map[string]string)
	rivalDir := filepath.Join(data.DeckDir(a.Root), "rivals")
	entries, err := os.ReadDir(rivalDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".ydk") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		out[name] = filepath.Join(rivalDir, e.Name())
	}
	return out
}

func (a *App) metaRivalOptions() []string {
	local := a.localRivalDecks()
	var localNames []string
	for name := range local {
		localNames = append(localNames, name)
	}
	sort.Strings(localNames)
	out := make([]string, 0, len(localNames)+len(builtInMetaRivalArchetypes))
	out = append(out, localNames...)
	for _, preset := range builtInMetaRivalArchetypes {
		out = append(out, preset.Label)
	}
	return out
}

// resolveMetaRival returns either (localYDKPath, true) for offline bundled rivals
// or (archetypeQuery, false) for EDOPBot Auto-Build rivals.
func (a *App) resolveMetaRival(selection string) (string, bool) {
	local := a.localRivalDecks()
	if p, ok := local[selection]; ok {
		return p, true
	}
	for _, preset := range builtInMetaRivalArchetypes {
		if preset.Label == selection {
			return preset.Archetype, false
		}
	}
	return "", false
}
