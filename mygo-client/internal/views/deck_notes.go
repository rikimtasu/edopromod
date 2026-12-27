package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openDeckNotes() {
	deckName := a.SelectedDeck.Get()
	if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
		deckName = d.Name
	}
	if strings.TrimSpace(deckName) == "" {
		deckName = "Unnamed Deck"
	}
	n := data.GetDeckNotes(a.Root, deckName)
	a.NotesDeckName.Set(deckName)
	a.NotesGeneral.Set(n.GeneralNotes)
	a.NotesMatchups.Set(n.Matchups)
	a.NoteNewOpp.Set("")
	a.NoteNewFirst.Set("")
	a.NoteNewSecond.Set("")
	a.NoteNewSideIn.Set("")
	a.NoteNewSideOut.Set("")
	a.NoteNewSideInCards.Set(nil)
	a.NoteNewSideOutCards.Set(nil)
	a.NotesOpen.Set(true)
}

func uniqueDeckPool(ids []uint32) ([]uint32, map[uint32]int) {
	counts := make(map[uint32]int, len(ids))
	var order []uint32
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if counts[id] == 0 {
			order = append(order, id)
		}
		counts[id]++
	}
	return order, counts
}

func countCardInSlice(ids []uint32, target uint32) int {
	n := 0
	for _, id := range ids {
		if id == target {
			n++
		}
	}
	return n
}

func (a *App) renderDeckNotesModal() {
	ui.Dynamic(func() {
		if !a.NotesOpen.Get() {
			return
		}
		deckName := a.NotesDeckName.Get()
		matchups := a.NotesMatchups.Get()
		curDeck := a.CurrentDeck.Get()
		db := a.GetDB()

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(theme.ScrimOverlay),
			s.Padding(theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(720),
				s.MaxHeight(720),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(a.T("notes.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
							ui.Text(deckName).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
							if curDeck != nil {
								if fp := curDeck.Fingerprint(); fp != "" {
									shortFP := fp
									if len(shortFP) > 12 {
										shortFP = shortFP[:12]
									}
									ui.Box().Style(
										s.Background(theme.ColorCanvas),
										s.BorderWidth(1),
										s.BorderColor(theme.ColorBorder),
										s.Radius(4),
										s.Padding(1, 6),
										s.Cursor(s.CursorPointer),
									).OnClick(func() {
										if err := data.WriteClipboard(fp); err == nil {
											a.ShowToast("Copied deck fingerprint: " + fp)
										}
									}).Children(func() {
										ui.Text("ID " + shortFP).Style(s.Font(theme.UIFontMono), s.FontSize(10.5), s.TextColor(theme.InkMuted))
									})
								}
							}
						})
					})
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.NotesOpen.Set(false)
					})
				})

				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						// 1. General Strategy / Combo Notes
						ui.Text(a.T("notes.general")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.NotesGeneral).Placeholder(a.T("notes.general_hint")).Style(s.Grow(1))
							ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
								err := data.SaveDeckNotes(a.Root, data.DeckNotes{
									DeckName:     deckName,
									GeneralNotes: a.NotesGeneral.Get(),
									Matchups:     a.NotesMatchups.Get(),
								})
								if err != nil {
									a.ShowToast("Save failed: " + err.Error())
									return
								}
								a.ShowToast(a.T("notes.saved"))
							})
						})

						// 2. Matchup & Side-Deck Guide List
						ui.Text(fmt.Sprintf("%s (%d)", a.T("notes.matchups"), len(matchups))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						if len(matchups) == 0 {
							ui.Text(a.T("notes.no_matchups")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
						} else {
							for _, item := range matchups {
								mu := item
								sideInDisp := strings.TrimSpace(mu.SideIn)
								if sideInDisp == "" && len(mu.SideInCards) > 0 {
									sideInDisp = data.FormatSideCardSummary(mu.SideInCards, db)
								}
								sideOutDisp := strings.TrimSpace(mu.SideOut)
								if sideOutDisp == "" && len(mu.SideOutCards) > 0 {
									sideOutDisp = data.FormatSideCardSummary(mu.SideOutCards, db)
								}
								hasSwaps := len(mu.SideInCards) > 0 || len(mu.SideOutCards) > 0 || sideInDisp != "" || sideOutDisp != ""

								ui.Column().Style(
									s.Width(s.Fill),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.ColorBorder),
									s.Radius(6),
									s.Padding(theme.Sp3),
									s.Gap(4),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
										ui.Text("vs "+mu.Opponent).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
										ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
											if hasSwaps && curDeck != nil {
												planCopy := mu
												ui.PrimaryButton("Apply to Deck").Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
													d := a.CurrentDeck.Get()
													if d == nil {
														return
													}
													a.pushDeckUndo()
													res := data.ApplyMatchupSidePlan(d, planCopy, a.GetDB())
													a.DeckDirty.Set(true)
													a.DeckVersion.Set(a.DeckVersion.Get() + 1)
													msg := fmt.Sprintf("Sided vs %s (+%d in / -%d out)", planCopy.Opponent, res.SwappedIn, res.SwappedOut)
													if len(res.Warnings) > 0 {
														msg += " · " + res.Warnings[0]
													}
													a.ShowToast(msg)
												})
											}
											muID := mu.ID
											ui.Button(a.T("common.delete")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
												updated, err := data.DeleteMatchupNote(a.Root, deckName, muID)
												if err == nil {
													a.NotesMatchups.Set(updated.Matchups)
												}
											})
										})
									})
									if strings.TrimSpace(mu.Going1st) != "" {
										ui.Text(a.T("notes.going_first")+": "+mu.Going1st).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk))
									}
									if strings.TrimSpace(mu.Going2nd) != "" {
										ui.Text(a.T("notes.going_second")+": "+mu.Going2nd).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk))
									}
									if sideInDisp != "" {
										ui.Text("+ "+a.T("notes.side_in")+": "+sideInDisp).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
									}
									if sideOutDisp != "" {
										ui.Text("- "+a.T("notes.side_out")+": "+sideOutDisp).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#E06666")))
									}
								})
							}
						}

						// 3. Add New Matchup Entry Form (with Quick Card-Swap Builder)
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(theme.Sp3),
							s.Gap(theme.Sp2),
						).Children(func() {
							ui.Text(a.T("notes.add_matchup")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.TextInput(a.NoteNewOpp).Placeholder(a.T("notes.opp_hint")).Style(s.Width(s.Fill))
							ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								ui.TextInput(a.NoteNewFirst).Placeholder(a.T("notes.first_hint")).Style(s.Grow(1))
								ui.TextInput(a.NoteNewSecond).Placeholder(a.T("notes.second_hint")).Style(s.Grow(1))
							})
							ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								ui.TextInput(a.NoteNewSideIn).Placeholder(a.T("notes.side_in_hint")).Style(s.Grow(1))
								ui.TextInput(a.NoteNewSideOut).Placeholder(a.T("notes.side_out_hint")).Style(s.Grow(1))
							})

							// Quick Card-Swap Picker from active deck
							if curDeck != nil && (len(curDeck.Side) > 0 || len(curDeck.Main) > 0) {
								ui.Dynamic(func() {
									inCards := a.NoteNewSideInCards.Get()
									outCards := a.NoteNewSideOutCards.Get()
									colIn := s.Hex("#3FA982")
									colOut := s.Hex("#E06666")
									balCol := colIn
									if len(inCards) != len(outCards) {
										balCol = s.Hex("#E5BC61")
									}

									ui.Column().Style(
										s.Width(s.Fill),
										s.Background(theme.ColorSurface),
										s.BorderWidth(1),
										s.BorderColor(theme.ColorBorder),
										s.Radius(5),
										s.Padding(8),
										s.Gap(6),
									).Children(func() {
										ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
											ui.Text(fmt.Sprintf("Quick Swap Builder (+%d in / -%d out)", len(inCards), len(outCards))).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(balCol))
											if len(inCards) > 0 || len(outCards) > 0 {
												ui.Button("Clear Swaps").Style(s.Padding(2, 7), s.FontSize(9.5)).OnClick(func() {
													a.NoteNewSideInCards.Set(nil)
													a.NoteNewSideOutCards.Set(nil)
													a.NoteNewSideIn.Set("")
													a.NoteNewSideOut.Set("")
												})
											}
										})

										// Side Deck cards -> click to add to + Side In
										if len(curDeck.Side) > 0 {
											sideOrder, sideMax := uniqueDeckPool(curDeck.Side)
											ui.Text("Click Side Deck card to + Side In:").Style(s.FontSize(9.5), s.TextColor(colIn))
											ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
												for _, cid := range sideOrder {
													id := cid
													maxC := sideMax[id]
													picked := countCardInSlice(inCards, id)
													name := fmt.Sprintf("#%d", id)
													if db != nil {
														if c := db.Cards[id]; c != nil && c.Name != "" {
															name = c.Name
														}
													}
													border := theme.ColorBorder
													if picked > 0 {
														border = colIn
													}
													ui.Box().Style(
														s.Padding(2, 6),
														s.Background(theme.ColorCanvas),
														s.BorderWidth(1),
														s.BorderColor(border),
														s.Radius(4),
														s.Cursor(s.CursorPointer),
													).OnClick(func() {
														cur := append([]uint32(nil), a.NoteNewSideInCards.Get()...)
														if countCardInSlice(cur, id) < maxC {
															cur = append(cur, id)
														} else {
															// cycle back to 0 copies
															filtered := cur[:0]
															for _, x := range cur {
																if x != id {
																	filtered = append(filtered, x)
																}
															}
															cur = filtered
														}
														a.NoteNewSideInCards.Set(cur)
														a.NoteNewSideIn.Set(data.FormatSideCardSummary(cur, db))
													}).Children(func() {
														ui.Text(fmt.Sprintf("+%d/%d %s", picked, maxC, name)).Style(s.FontSize(9.5), s.TextColor(theme.ColorInk), s.MaxWidth(145), s.SingleLine(true))
													})
												}
											})
										}

										// Main Deck cards -> click to add to - Side Out
										if len(curDeck.Main) > 0 {
											mainOrder, mainMax := uniqueDeckPool(curDeck.Main)
											ui.Text("Click Main Deck card to - Side Out:").Style(s.FontSize(9.5), s.TextColor(colOut))
											ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
												for _, cid := range mainOrder {
													id := cid
													maxC := mainMax[id]
													picked := countCardInSlice(outCards, id)
													name := fmt.Sprintf("#%d", id)
													if db != nil {
														if c := db.Cards[id]; c != nil && c.Name != "" {
															name = c.Name
														}
													}
													border := theme.ColorBorder
													if picked > 0 {
														border = colOut
													}
													ui.Box().Style(
														s.Padding(2, 6),
														s.Background(theme.ColorCanvas),
														s.BorderWidth(1),
														s.BorderColor(border),
														s.Radius(4),
														s.Cursor(s.CursorPointer),
													).OnClick(func() {
														cur := append([]uint32(nil), a.NoteNewSideOutCards.Get()...)
														if countCardInSlice(cur, id) < maxC {
															cur = append(cur, id)
														} else {
															filtered := cur[:0]
															for _, x := range cur {
																if x != id {
																	filtered = append(filtered, x)
																}
															}
															cur = filtered
														}
														a.NoteNewSideOutCards.Set(cur)
														a.NoteNewSideOut.Set(data.FormatSideCardSummary(cur, db))
													}).Children(func() {
														ui.Text(fmt.Sprintf("-%d/%d %s", picked, maxC, name)).Style(s.FontSize(9.5), s.TextColor(theme.ColorInk), s.MaxWidth(145), s.SingleLine(true))
													})
												}
											})
										}
									})
								})
							}

							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
								ui.PrimaryButton(a.T("notes.add_btn")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									opp := strings.TrimSpace(a.NoteNewOpp.Get())
									if opp == "" {
										a.ShowToast(a.T("notes.opp_required"))
										return
									}
									// Persist general notes first so nothing is lost
									_ = data.SaveDeckNotes(a.Root, data.DeckNotes{
										DeckName:     deckName,
										GeneralNotes: a.NotesGeneral.Get(),
										Matchups:     a.NotesMatchups.Get(),
									})
									updated, err := data.AddMatchupNote(a.Root, deckName, data.MatchupNote{
										Opponent:     opp,
										Going1st:     strings.TrimSpace(a.NoteNewFirst.Get()),
										Going2nd:     strings.TrimSpace(a.NoteNewSecond.Get()),
										SideIn:       strings.TrimSpace(a.NoteNewSideIn.Get()),
										SideOut:      strings.TrimSpace(a.NoteNewSideOut.Get()),
										SideInCards:  append([]uint32(nil), a.NoteNewSideInCards.Get()...),
										SideOutCards: append([]uint32(nil), a.NoteNewSideOutCards.Get()...),
									})
									if err != nil {
										a.ShowToast("Add failed: " + err.Error())
										return
									}
									a.NotesMatchups.Set(updated.Matchups)
									a.NoteNewOpp.Set("")
									a.NoteNewFirst.Set("")
									a.NoteNewSecond.Set("")
									a.NoteNewSideIn.Set("")
									a.NoteNewSideOut.Set("")
									a.NoteNewSideInCards.Set(nil)
									a.NoteNewSideOutCards.Set(nil)
									a.ShowToast(a.T("notes.saved"))
								})
							})
						})
					})
				})
			})
		})
	})
}
