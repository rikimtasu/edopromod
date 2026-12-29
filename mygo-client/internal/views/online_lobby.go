package views

import (
	"fmt"
	"path/filepath"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderOnlineLobbyOverlay displays the flat 5-token Online Waiting Room & Bo3 Side Decking overlay
// (responsive at both 1440px and 390px).
func (dc *DuelController) renderOnlineLobbyOverlay(st *duel.DuelState) {
	sess := dc.Session
	if sess == nil || sess.Mode != "online" {
		return
	}
	lb := sess.Lobby
	if !lb.InLobby && !lb.SideDecking && !lb.WaitingSide && !lb.RematchPending && !lb.WaitingRematch {
		return
	}

	if lb.SideDecking {
		dc.renderSideDeckOverlay()
		return
	}
	if lb.RematchPending || lb.WaitingRematch {
		dc.renderRematchOverlay(lb)
		return
	}
	if dc.QuickDeckOpen != nil && dc.QuickDeckOpen.Get() {
		dc.renderQuickDeckEditOverlay(lb)
		return
	}

	compact := ui.Current().Size().Get().Width < 850
	ui.Box().Style(
		s.Position(s.Absolute),
		s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Background(theme.ScrimOverlay),
		s.Padding(theme.Sp3),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		dir := s.Horizontal
		boxH := s.Height(min32(540, ui.Current().Size().Get().Height-24))
		pad := theme.Sp4
		if compact {
			dir = s.Vertical
			boxH = s.Height(min32(740, ui.Current().Size().Get().Height-24))
			pad = theme.Sp3
		}
		ui.Box().Style(
			s.Direction(dir),
			s.Width(s.Fill),
			s.MaxWidth(940),
			boxH,
			s.Background(theme.ColorSurface),
			s.BorderWidth(1.5),
			ui.BorderGradient(&theme.MetallicGoldBorder),
			s.Radius(4),
			s.Padding(pad),
			s.Gap(theme.Sp4),
			s.Shadow(theme.ModalCardShadow),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			theme.PaintSimPanel(p, r, theme.ColorAccent)
		}).DrawOver(func(p *ui.Painter, r ui.Rect) {
			theme.PaintCornerBrackets(p, r, 12, 1.6, theme.ColorAccentBright)
		}).Children(func() {
			// Left / Top: Room Title, Player Slots, Deck Selector & Controls
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
				slotCount := lb.PlayerCount
				if slotCount <= 0 {
					slotCount = 2
				}
				if slotCount > len(lb.Players) {
					slotCount = len(lb.Players)
				}
				isSelfDuelist := lb.SelfSlot >= 0 && lb.SelfSlot < slotCount
				selfReady := isSelfDuelist && lb.Ready[lb.SelfSlot]
				canSwitchSlot := isSelfDuelist && slotCount > 2 && !selfReady
				hasOpenSlot := false
				for i := 0; i < slotCount; i++ {
					if lb.Players[i] == "" {
						hasOpenSlot = true
						break
					}
				}
				team1Count, _ := lb.TeamCounts()
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
							ui.Column().Style(s.Gap(theme.Sp1)).Children(func() {
								title := st.Title
								if title == "" {
									title = dc.App.T("lobby.title")
								}
								ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								status := lb.StatusText
								if lb.WaitingSide {
									status = dc.App.T("lobby.waiting_side")
								}
								ui.Text(status).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
								if sess.HostedPort != 0 {
									ui.Text(fmt.Sprintf("Direct IP · YGOPro · TCP %d", sess.HostedPort)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								} else if lb.RoomID != 0 {
									ui.Text(dc.App.Tf("lobby.room_id_fmt", lb.RoomID)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								}
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								if st.Disconnected {
									ui.Button(dc.App.T("lobby.rejoin_room")).Style(
										s.Padding(theme.Sp1, theme.Sp3),
										s.Background(theme.DuelCrimson.Alpha(0.18)),
										s.BorderColor(theme.DuelCrimson.Alpha(0.72)),
										s.TextColor(theme.DuelCrimson),
										s.FontSize(theme.TypeXS),
										s.FontWeight(s.Bold),
										s.Hover(s.Background(theme.DuelCrimson.Alpha(0.32))),
									).OnClick(func() {
										dc.rejoinOnlineRoom()
									})
								} else if st.NetRTTMs > 0 {
									rttCol := onlineRTTColor(st.NetRTTMs)
									rttText := fmt.Sprintf("%s · %dms", st.NetTransport, st.NetRTTMs)
									if st.NetTransport == "" {
										rttText = fmt.Sprintf("%dms", st.NetRTTMs)
									}
									ui.Box().Style(
										s.Padding(theme.Sp1, theme.Sp2), s.Radius(6),
										s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(rttCol.Alpha(0.55)),
									).Children(func() {
										ui.Text(rttText).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(rttCol))
									})
								}
								ui.Box().Style(
									s.Padding(theme.Sp1, theme.Sp2), s.Radius(6),
									s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
								).Children(func() {
									ui.Text(dc.App.Tf("lobby.spectators", lb.Observers)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
								})
							})
						})

						if lb.WaitingSide {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(theme.Sp4),
								s.Radius(8),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1),
								s.BorderColor(theme.ColorAccent),
								s.Gap(theme.Sp2),
							).Children(func() {
								heading := dc.App.T("lobby.waiting_side")
								if lb.IsMatch && lb.MatchGame > 1 {
									heading = fmt.Sprintf("Game %d · %s", lb.MatchGame, heading)
								}
								ui.Text(heading).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								if lb.IsMatch {
									p0 := dc.App.DisplayPlayerName(st.PlayerNames[0], false)
									p1 := dc.App.DisplayPlayerName(st.PlayerNames[1], true)
									ui.Text(dc.App.Tf("lobby.match_score_fmt", p0, lb.MatchScore[0], lb.MatchScore[1], p1)).Style(
										s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk),
									)
								}
								waitDesc := "Your side deck is submitted. The next game will begin automatically once your opponent finishes."
								if lb.SelfSlot == 7 {
									waitDesc = "Players are side decking. The next game will begin automatically once both players are ready."
								}
								ui.Text(waitDesc).Style(
									s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted),
								)
							})
						} else {
							ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								for i := 0; i < slotCount; i++ {
									slotIdx := i
									if slotCount > 2 && (slotIdx == 0 || slotIdx == team1Count) {
										teamNum := 1
										if slotIdx >= team1Count {
											teamNum = 2
										}
										padTop := float32(0)
										if teamNum == 2 {
											padTop = theme.Sp1
										}
										ui.Box().Style(s.Padding(padTop, 0, 0, 2)).Children(func() {
											ui.Text(dc.App.Tf("lobby.team_fmt", teamNum)).Style(
												s.FontSize(10.5),
												s.FontWeight(s.Bold),
												s.TextColor(theme.InkMuted),
											)
										})
									}
									name := lb.Players[i]
									occupied := name != ""
									if !occupied {
										name = dc.App.T("lobby.waiting_player")
									}
									ready := lb.Ready[i]
									isSelf := lb.SelfSlot == i
									canTakeSlot := !occupied && (lb.SelfSlot == 7 || canSwitchSlot)
									border := theme.BorderSubtle
									bg := theme.ColorSurfaceRaised
									if ready {
										border = theme.StatusEmerald.Alpha(0.45)
									} else if isSelf {
										border = theme.AccentBorder
									}
									rowStyles := []s.Attr{
										s.Width(s.Fill),
										s.Padding(12, 16),
										s.Radius(10),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(border),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(theme.Sp3),
									}
									if canTakeSlot {
										rowStyles = append(rowStyles,
											s.Cursor(s.CursorPointer),
											s.Hover(s.BorderColor(theme.ColorAccent), s.Background(theme.AccentSubtle.Alpha(0.35))),
										)
									}
									slotRow := ui.Row().Style(rowStyles...)
									if canTakeSlot {
										slotRow.OnClick(func() {
											sess.LobbyMoveToSlot(slotIdx)
										})
									}
									slotRow.Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
											avatarBg := theme.ColorCanvas
											avatarFg := theme.InkMuted
											if isSelf {
												avatarBg = theme.AccentSubtle
												avatarFg = theme.ColorAccentBright
											} else if occupied {
												avatarBg = theme.BlueSubtle
												avatarFg = theme.CatBlue
											}
											ui.Box().Style(
												s.Width(36), s.Height(36), s.Radius(3),
												s.Background(avatarBg), s.BorderWidth(1), s.BorderColor(avatarFg.Alpha(0.6)),
												s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
											).Children(func() {
												ui.Text(fmt.Sprintf("P%d", slotIdx+1)).Style(s.Font(theme.UIFontMono), s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(avatarFg))
											})
											ui.Column().Style(s.Gap(2)).Children(func() {
												ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
													nameCol := theme.ColorInk
													dispName := name
													if !occupied {
														nameCol = theme.InkMuted
													} else {
														dispName = dc.App.DisplayPlayerName(name, !isSelf)
													}
													ui.Text(dispName).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(nameCol))
													if isSelf {
														ui.Box().Style(s.Padding(1, 6), s.Radius(4), s.Background(theme.AccentSubtle)).Children(func() {
															ui.Text(dc.App.T("lobby.you")).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
														})
													}
												})
												subTxt := "Open challenger slot"
												if occupied {
													if isSelf && sess.ActiveDeck != nil && sess.ActiveDeck.Name != "" {
														subTxt = "Deck: " + sess.ActiveDeck.Name
													} else {
														subTxt = "Duelist connected"
													}
												} else if canTakeSlot {
													if lb.SelfSlot == 7 {
														subTxt = dc.App.T("lobby.click_to_join")
													} else {
														subTxt = dc.App.T("lobby.click_to_move")
													}
												} else if isSelfDuelist && slotCount > 2 && selfReady {
													subTxt = dc.App.T("lobby.unready_to_move")
												}
												ui.Text(subTxt).Style(s.FontSize(11.5), s.TextColor(theme.InkMuted))
											})
										})
										ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
											if occupied {
												badge := dc.App.T("lobby.not_ready")
												bCol := theme.InkMuted
												bBg := theme.ColorCanvas
												if ready {
													badge = "● " + dc.App.T("lobby.ready")
													bCol = theme.StatusEmerald
													bBg = theme.StatusEmerald.Alpha(0.14)
												}
												ui.Box().Style(s.Padding(4, 10), s.Radius(6), s.Background(bBg)).Children(func() {
													ui.Text(badge).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(bCol))
												})
												if lb.IsHost && !isSelf {
													ui.Button(dc.App.T("lobby.kick")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
														sess.LobbyKick(uint8(slotIdx))
													})
												}
											} else if canTakeSlot {
												pillLbl := dc.App.T("lobby.move_here")
												if lb.SelfSlot == 7 {
													pillLbl = dc.App.T("lobby.join_slot")
												}
												ui.Box().Style(
													s.Padding(4, 10), s.Radius(6),
													s.Background(theme.AccentSubtle),
													s.BorderWidth(1), s.BorderColor(theme.AccentBorder),
												).Children(func() {
													ui.Text(pillLbl).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
												})
											}
										})
									})
								}
							})
						}

						openQuickEdit := func() {
							if sess.ActiveDeck != nil {
								dc.QuickDeckDraft = sess.ActiveDeck.Clone()
							} else {
								nm := dc.App.SelectedDeck.Get()
								if d, err := data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), nm+".ydk")); err == nil {
									dc.QuickDeckDraft = d
								} else {
									dc.QuickDeckDraft = &data.Deck{Name: nm}
								}
							}
							dc.QuickDeckQuery.Set("")
							dc.QuickDeckOpen.Set(true)
							dc.bump()
						}

						if lb.DeckError != "" && !lb.WaitingSide {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Padding(theme.Sp2, theme.Sp3),
								s.Radius(6),
								s.Background(s.RGBA(90, 20, 30, 0.38)),
								s.BorderWidth(1),
								s.BorderColor(theme.DuelCrimson),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Text(lb.DeckError).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#FFB3B3")))
								ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.PrimaryButton(dc.App.T("lobby.quick_deck_edit")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(openQuickEdit)
									if lb.DeckErrorCard != 0 && sess.ActiveDeck != nil {
										copies := countCardInDeck(sess.ActiveDeck, lb.DeckErrorCard)
										if copies > 0 {
											ui.Button(dc.App.T("lobby.remove_1x")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												d := sess.ActiveDeck.Clone()
												if removeOneFromDeck(d, lb.DeckErrorCard) {
													sess.LobbyUpdateDeck(d)
													dc.App.ShowToast(dc.App.T("lobby.toast_removed_1"))
												}
											})
										}
										if copies > 1 {
											ui.Button(dc.App.Tf("lobby.remove_all_fmt", copies)).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												d := sess.ActiveDeck.Clone()
												removeAllFromDeck(d, lb.DeckErrorCard)
												sess.LobbyUpdateDeck(d)
												dc.App.ShowToast(dc.App.T("lobby.toast_removed_all"))
											})
										}
									}
								})
							})
						}

						if !lb.WaitingSide {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								ui.Text(dc.App.T("deck.tab_deck")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
								ui.Dynamic(func() {
									names := dc.App.DeckNames.Get()
									if len(names) == 0 {
										names = []string{dc.App.T("common.default")}
									}
									if dc.LobbyDeckName.Peek() == "" {
										initName := dc.App.SelectedDeck.Peek()
										if sess.ActiveDeck != nil && sess.ActiveDeck.Name != "" {
											initName = sess.ActiveDeck.Name
										}
										if initName == "" && len(names) > 0 {
											initName = names[0]
										}
										dc.LobbyDeckName.Set(initName)
									}
									ui.Select(dc.LobbyDeckName, names).Style(s.Grow(1), s.MinWidth(0))
								})
								ui.Button(dc.App.T("common.use")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									nm := dc.LobbyDeckName.Get()
									if d, err := data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), nm+".ydk")); err == nil {
										roomFmt := "ocg"
										if st.IsRushDuel() {
											roomFmt = "rush"
										}
										if vErr := data.ValidateDeckFormatMatch("Player", d, dc.App.GetDB(), roomFmt); vErr != nil {
											dc.App.ShowToast(vErr.Error())
											return
										}
										sess.LobbyUpdateDeck(d)
										dc.App.ShowToast(dc.App.Tf("lobby.toast_sent_deck", nm))
									}
								})
								ui.Button(dc.App.T("lobby.quick_edit")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(openQuickEdit)
							})
						}

					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
						if !lb.WaitingSide {
							if lb.SelfSlot == 7 {
								joinBtn := ui.Button(dc.App.T("lobby.join_duelist")).Disabled(!hasOpenSlot).OnClick(func() { sess.LobbyToDuelist() })
								if !hasOpenSlot {
									joinBtn.Tooltip(dc.App.T("lobby.move_full_tip"))
								}
							} else {
								if selfReady {
									ui.Button(dc.App.T("lobby.btn_not_ready")).OnClick(func() { sess.LobbySetReady(false) })
								} else {
									ui.PrimaryButton(dc.App.T("lobby.btn_ready")).OnClick(func() {
										if sess.ActiveDeck != nil {
											roomFmt := "ocg"
											if st.IsRushDuel() {
												roomFmt = "rush"
											}
											if vErr := data.ValidateDeckFormatMatch("Player", sess.ActiveDeck, dc.App.GetDB(), roomFmt); vErr != nil {
												dc.App.ShowToast(vErr.Error())
												return
											}
										}
										sess.LobbySetReady(true)
									})
								}
								if slotCount > 2 {
									moveBtn := ui.Button(dc.App.T("lobby.move_slot")).Disabled(selfReady || !hasOpenSlot).OnClick(func() {
										sess.LobbyToDuelist()
									})
									if selfReady {
										moveBtn.Tooltip(dc.App.T("lobby.move_unready_tip"))
									} else if !hasOpenSlot {
										moveBtn.Tooltip(dc.App.T("lobby.move_full_tip"))
									}
								}
								ui.Button(dc.App.T("lobby.spectate")).OnClick(func() { sess.LobbyToObserver() })
							}
							if lb.IsHost {
								ui.PrimaryButton(dc.App.T("solo.start_duel")).OnClick(func() { sess.LobbyStartDuel() })
							}
						}
					})
					ui.Button(dc.App.T("lobby.leave_room")).OnClick(func() { dc.Leave() })
				})
			})

			// Right / Bottom: Live Lobby Chat
			chatW := s.Width(300)
			chatH := s.Height(s.Fill)
			if compact {
				chatW = s.Width(s.Fill)
				chatH = s.Height(clampFloat(ui.Current().Size().Get().Height*0.30, 140, 242))
			}
			ui.Column().Style(
				chatW,
				chatH,
				s.Shrink(0),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(6),
				s.Padding(theme.Sp3),
				s.Gap(theme.Sp2),
			).Children(func() {
				dc.renderChat(st, dc.App.T("lobby.chat_title"))
			})
		})
	})
}

func (dc *DuelController) renderRematchOverlay(lb duel.LobbyState) {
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
			s.MaxWidth(420),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorAccent),
			s.Radius(8),
			s.Padding(theme.Sp5),
			s.Gap(theme.Sp3),
			s.Align(s.Center),
		).Children(func() {
			ui.Text(dc.App.T("lobby.rematch_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			if lb.RematchPending {
				ui.Text(dc.App.T("lobby.rematch_desc")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
				ui.Row().Style(s.Gap(theme.Sp2)).Children(func() {
					ui.PrimaryButton(dc.App.T("common.yes")).OnClick(func() {
						dc.Session.LobbyRespondRematch(true)
					})
					ui.Button(dc.App.T("common.no")).OnClick(func() {
						dc.Session.LobbyRespondRematch(false)
					})
				})
			} else {
				ui.Text(lb.StatusText).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
				ui.Button(dc.App.T("lobby.leave_room")).OnClick(func() { dc.Leave() })
			}
		})
	})
}

func (dc *DuelController) renderSideDeckOverlay() {
	sess := dc.Session
	if sess == nil || sess.ActiveDeck == nil {
		return
	}
	deck := sess.ActiveDeck
	db := dc.App.GetDB()
	lb := sess.Lobby

	// Snapshot Game 1 deck once so the user can Reset Side back cleanly and we can validate Bo-3 side counts.
	if sess.BaseDeck == nil {
		sess.BaseDeck = deck.Clone()
	}
	countMismatch := sess.BaseDeck != nil && (len(deck.Main) != len(sess.BaseDeck.Main) || len(deck.Extra) != len(sess.BaseDeck.Extra) || len(deck.Side) != len(sess.BaseDeck.Side))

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
			s.MaxWidth(1080),
			s.MaxHeight(720),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(8),
			s.Padding(theme.Sp3),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Column().Style(s.Gap(theme.Sp1)).Children(func() {
					title := dc.App.T("lobby.side_decking")
					if lb.MatchGame > 1 {
						title = fmt.Sprintf("Game %d · %s (%d – %d)", lb.MatchGame, title, lb.MatchScore[0], lb.MatchScore[1])
					}
					ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					countText := fmt.Sprintf("%s: %d · %s: %d · %s: %d", dc.App.T("deck.main"), len(deck.Main), dc.App.T("deck.extra"), len(deck.Extra), dc.App.T("deck.side"), len(deck.Side))
					countColor := theme.InkMuted
					if sess.BaseDeck != nil {
						countText = fmt.Sprintf("%s: %d/%d · %s: %d/%d · %s: %d/%d",
							dc.App.T("deck.main"), len(deck.Main), len(sess.BaseDeck.Main),
							dc.App.T("deck.extra"), len(deck.Extra), len(sess.BaseDeck.Extra),
							dc.App.T("deck.side"), len(deck.Side), len(sess.BaseDeck.Side))
						if countMismatch {
							countColor = s.Hex("#FFB3B3")
						}
					}
					ui.Text(countText).Style(s.FontSize(theme.TypeSM), s.TextColor(countColor))
				})
				ui.PrimaryButton(dc.App.T("lobby.confirm_side")).Style(s.Padding(theme.Sp2, theme.Sp4)).OnClick(func() {
					if countMismatch {
						dc.App.ShowToast(dc.App.T("lobby.toast_side_mismatch"))
						return
					}
					sess.LobbyUpdateDeck(deck)
					dc.bump()
				})
			})

			if lb.DeckError != "" {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(theme.Sp2, theme.Sp3),
					s.Radius(6),
					s.Background(s.RGBA(90, 20, 30, 0.38)),
					s.BorderWidth(1),
					s.BorderColor(theme.DuelCrimson),
				).Children(func() {
					ui.Text(lb.DeckError).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#FFB3B3")))
				})
			}

			// Quick 1-Click Matchup Side Plans from Deck Notes (auto-highlighting detected opponent archetype)
			notes := data.GetDeckNotes(dc.App.Root, deck.Name)
			detectedArch := ""
			if dc.App != nil && dc.App.LiveOpponentArchetype != nil {
				detectedArch = strings.TrimSpace(dc.App.LiveOpponentArchetype.Get())
				if strings.EqualFold(detectedArch, "Unknown") {
					detectedArch = ""
				}
			}
			if len(notes.Matchups) > 0 || sess.BaseDeck != nil {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(theme.Sp1),
					s.Padding(theme.Sp2, theme.Sp3),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(6),
				).Children(func() {
					ui.Text(dc.App.T("lobby.quick_side_plans")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					for _, mu := range notes.Matchups {
						plan := mu
						isDetected := detectedArch != "" && (strings.Contains(strings.ToLower(detectedArch), strings.ToLower(plan.Opponent)) ||
							strings.Contains(strings.ToLower(plan.Opponent), strings.ToLower(detectedArch)))
						lbl := "vs " + plan.Opponent
						if isDetected {
							lbl += " · Detected"
						}
						applyPlan := func() {
							// Always apply relative to Game 1 base deck so switching plans doesn't double-swap!
							if sess.BaseDeck != nil {
								base := sess.BaseDeck.Clone()
								deck.Main = base.Main
								deck.Extra = base.Extra
								deck.Side = base.Side
							}
							res := data.ApplyMatchupSidePlan(deck, plan, db)
							dc.bump()
							msg := fmt.Sprintf("Applied vs %s (+%d in / -%d out)", plan.Opponent, res.SwappedIn, res.SwappedOut)
							if len(res.Warnings) > 0 {
								msg += " · " + res.Warnings[0]
							}
							dc.App.ShowToast(msg)
						}
						if isDetected {
							ui.PrimaryButton(lbl).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(applyPlan)
						} else {
							ui.Button(lbl).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(applyPlan)
						}
					}
					if sess.BaseDeck != nil {
						ui.Button(dc.App.T("lobby.reset_side_g1")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
							base := sess.BaseDeck.Clone()
							deck.Main = base.Main
							deck.Extra = base.Extra
							deck.Side = base.Side
							dc.bump()
							dc.App.ShowToast(dc.App.T("lobby.toast_restored_g1"))
						})
					}
				})
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.MaxHeight(520)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
					dc.renderSideSection(dc.App.T("deck.main_deck"), deck.Main, func(idx int, code uint32) {
						deck.RemoveAt("main", idx)
						deck.Side = append(deck.Side, code)
						dc.bump()
					})
					dc.renderSideSection(dc.App.T("deck.extra_deck"), deck.Extra, func(idx int, code uint32) {
						deck.RemoveAt("extra", idx)
						deck.Side = append(deck.Side, code)
						dc.bump()
					})
					dc.renderSideSection(dc.App.T("deck.side_deck"), deck.Side, func(idx int, code uint32) {
						deck.RemoveAt("side", idx)
						if db != nil {
							if c := db.Cards[code]; c != nil && (c.IsExtra() || (lb.DuelFlags&data.DuelFlagExtraDeckRitual() != 0 && c.Type&data.TypeRitual != 0)) {
								deck.Extra = append(deck.Extra, code)
								dc.bump()
								return
							}
						}
						deck.Main = append(deck.Main, code)
						dc.bump()
					})
				})
			})
		})
	})
}

func (dc *DuelController) renderSideSection(title string, ids []uint32, onSwap func(idx int, code uint32)) {
	db := dc.App.GetDB()
	lang := dc.App.SetLanguage.Get()
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
		ui.Text(fmt.Sprintf("%s (%d)", title, len(ids))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
			for i, id := range ids {
				idx := i
				code := id
				tip := fmt.Sprintf("Card #%d — click to swap", code)
				if db != nil {
					if c := db.Cards[code]; c != nil {
						if dn := c.DisplayName(lang); dn != "" {
							tip = dn + " — click to swap"
						}
					}
				}
				ui.Box().Tooltip(tip).Style(
					s.Width(54), s.Height(78), s.Radius(4), s.Overflow(s.Clip),
					s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.ColorAccent)),
				).OnHover(func(in bool) {
					if in {
						dc.SelectedCard.Set(&duel.FieldCard{Code: code})
					}
				}).OnClick(func() {
					dc.SelectedCard.Set(&duel.FieldCard{Code: code})
					onSwap(idx, code)
				}).Children(func() {
					ui.Image(func() ui.ImageSource {
						_ = dc.App.Art.Version.Get()
						return dc.App.Art.Get(code)
					}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		})
	})
}

func countCardInDeck(d *data.Deck, code uint32) int {
	if d == nil || code == 0 {
		return 0
	}
	n := 0
	for _, id := range d.Main {
		if id == code {
			n++
		}
	}
	for _, id := range d.Extra {
		if id == code {
			n++
		}
	}
	for _, id := range d.Side {
		if id == code {
			n++
		}
	}
	return n
}

func removeOneFromDeck(d *data.Deck, code uint32) bool {
	if d == nil || code == 0 {
		return false
	}
	for i, id := range d.Main {
		if id == code {
			d.RemoveAt("main", i)
			return true
		}
	}
	for i, id := range d.Extra {
		if id == code {
			d.RemoveAt("extra", i)
			return true
		}
	}
	for i, id := range d.Side {
		if id == code {
			d.RemoveAt("side", i)
			return true
		}
	}
	return false
}

func removeAllFromDeck(d *data.Deck, code uint32) int {
	removed := 0
	for removeOneFromDeck(d, code) {
		removed++
	}
	return removed
}

// renderQuickDeckEditOverlay lets a player fix a rejected deck (banlist, OCG/TCG-only, count mismatch)
// directly inside the Online Waiting Room without leaving the room.
func (dc *DuelController) renderQuickDeckEditOverlay(lb duel.LobbyState) {
	sess := dc.Session
	if sess == nil {
		return
	}
	if dc.QuickDeckDraft == nil {
		if sess.ActiveDeck != nil {
			dc.QuickDeckDraft = sess.ActiveDeck.Clone()
		} else {
			dc.QuickDeckDraft = &data.Deck{Name: dc.App.SelectedDeck.Get()}
		}
	}
	deck := dc.QuickDeckDraft
	db := dc.App.GetDB()
	compact := dc.App.isCompact()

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
			s.MaxWidth(1120),
			s.MaxHeight(720),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(10),
			s.Padding(theme.Sp3),
			s.Gap(theme.Sp2),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)}),
		).Children(func() {
			// Header: Title, live counts, Apply/Save/Cancel
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					title := dc.App.T("lobby.quick_deck_edit")
					if deck.Name != "" {
						title += " · " + deck.Name
					}
					ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					mainCol := theme.InkMuted
					if len(deck.Main) < 40 || len(deck.Main) > 60 {
						mainCol = theme.DuelCrimson
					}
					ui.Text(dc.App.Tf("lobby.deck_counts_hint", len(deck.Main), len(deck.Extra), len(deck.Side))).Style(
						s.FontSize(theme.TypeXS), s.TextColor(mainCol),
					)
				})
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.PrimaryButton(dc.App.T("lobby.apply_send")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						sess.LobbyUpdateDeck(deck)
						dc.QuickDeckOpen.Set(false)
						dc.App.ShowToast(dc.App.T("lobby.toast_sent_updated"))
						dc.bump()
					})
					if deck.Path != "" {
						ui.Button(dc.App.T("lobby.save_ydk_send")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
							if err := data.SaveDeck(deck); err != nil {
								dc.App.ShowToast(dc.App.Tf("common.save_failed", err.Error()))
								return
							}
							if cur := dc.App.CurrentDeck.Peek(); cur != nil && strings.EqualFold(filepath.Clean(cur.Path), filepath.Clean(deck.Path)) {
								dc.App.CurrentDeck.Set(deck.Clone())
								dc.App.DeckVersion.Set(dc.App.DeckVersion.Peek() + 1)
								dc.App.DeckDirty.Set(false)
							}
							sess.LobbyUpdateDeck(deck)
							dc.QuickDeckOpen.Set(false)
							dc.App.ShowToast(dc.App.T("lobby.toast_saved_sent"))
							dc.bump()
						})
					}
					ui.Button(dc.App.T("common.cancel")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						dc.QuickDeckOpen.Set(false)
						dc.bump()
					})
				})
			})

			// Active room rejection banner inside quick editor
			if lb.DeckError != "" {
				ui.Row().Style(
					s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween),
					s.Padding(theme.Sp1, theme.Sp3), s.Radius(6),
					s.Background(s.RGBA(90, 20, 30, 0.38)), s.BorderWidth(1), s.BorderColor(theme.DuelCrimson),
					s.Gap(theme.Sp2),
				).Children(func() {
					ui.Text(lb.DeckError).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#FFB3B3")))
					if lb.DeckErrorCard != 0 {
						if copies := countCardInDeck(deck, lb.DeckErrorCard); copies > 0 {
							ui.Button(dc.App.Tf("lobby.remove_all_fmt", copies)).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
								removeAllFromDeck(deck, lb.DeckErrorCard)
								dc.bump()
							})
						}
					}
				})
			}

			// Main body: Left = Deck Grid (click to remove), Right = Quick Card Search (add replacement)
			bodyDir := s.Horizontal
			if compact {
				bodyDir = s.Vertical
			}
			ui.Box().Style(s.Direction(bodyDir), s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(theme.Sp3)).Children(func() {
				// Left: Current Deck Main / Extra / Side
				ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						dc.renderQuickDeckSection(dc.App.T("deck.main_deck"), deck.Main, lb.DeckErrorCard, func(idx int) {
							deck.RemoveAt("main", idx)
							dc.bump()
						})
						dc.renderQuickDeckSection(dc.App.T("deck.extra_deck"), deck.Extra, lb.DeckErrorCard, func(idx int) {
							deck.RemoveAt("extra", idx)
							dc.bump()
						})
						dc.renderQuickDeckSection(dc.App.T("deck.side_deck"), deck.Side, lb.DeckErrorCard, func(idx int) {
							deck.RemoveAt("side", idx)
							dc.bump()
						})
					})
				})

				// Right: Live Card Search to add legal replacements
				searchW := s.Width(320)
				searchH := s.MaxHeight(520)
				if compact {
					searchW = s.Width(s.Fill)
					searchH = s.Height(220)
				}
				ui.Column().Style(
					searchW, searchH, s.Grow(1), s.MinHeight(0), s.Shrink(0),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Radius(6), s.Padding(theme.Sp2), s.Gap(theme.Sp2),
				).Children(func() {
					ui.Text(dc.App.T("lobby.add_card")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.TextInput(dc.QuickDeckQuery).Placeholder(dc.App.T("lobby.search_card_hint")).Style(s.Width(s.Fill))
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
						ui.Dynamic(func() {
							q := strings.ToLower(strings.TrimSpace(dc.QuickDeckQuery.Get()))
							ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
								if db == nil {
									ui.Text(dc.App.T("lobby.db_loading")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
									return
								}
								if q == "" {
									ui.Text(dc.App.T("lobby.type_card_replace")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
									return
								}
								shown := 0
								lang := dc.App.SetLanguage.Get()
								for _, c := range db.Sorted {
									if c == nil {
										continue
									}
									dispName := c.DisplayName(lang)
									if dispName == "" {
										dispName = c.Name
									}
									if !strings.Contains(strings.ToLower(dispName), q) && !strings.Contains(strings.ToLower(c.Name), q) {
										continue
									}
									card := c
									shown++
									ui.Row().Style(
										s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
										s.Padding(3, 5), s.Radius(4),
										s.Background(theme.ColorSurface), s.Gap(theme.Sp1),
									).Children(func() {
										ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
											ui.Box().Style(s.Width(26), s.Height(38), s.Radius(2), s.Overflow(s.Clip), s.Shrink(0)).Children(func() {
												ui.Image(func() ui.ImageSource {
													_ = dc.App.Art.Version.Get()
													return dc.App.Art.Get(card.ID)
												}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
											})
											ui.Text(dispName).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorInk), s.Grow(1), s.MinWidth(0))
										})
										ui.Row().Style(s.Shrink(0), s.Gap(3)).Children(func() {
											addLbl := "+M"
											if card.IsExtra() {
												addLbl = "+E"
											}
											ui.Button(addLbl).Style(s.Padding(2, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
												if msg, ok := deck.AddCard(db, card.ID, false); !ok {
													dc.App.ShowToast(msg)
													return
												}
												dc.bump()
											})
											ui.Button("+S").Style(s.Padding(2, 6), s.FontSize(theme.TypeXS)).OnClick(func() {
												if msg, ok := deck.AddCard(db, card.ID, true); !ok {
													dc.App.ShowToast(msg)
													return
												}
												dc.bump()
											})
										})
									})
									if shown >= 24 {
										break
									}
								}
								if shown == 0 {
									ui.Text(dc.App.T("deck.no_results")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								}
							})
						})
					})
				})
			})
		})
	})
}

func (dc *DuelController) renderQuickDeckSection(title string, ids []uint32, errCard uint32, onRemove func(idx int)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
		ui.Text(fmt.Sprintf("%s (%d)", title, len(ids))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
			for i, id := range ids {
				idx := i
				code := id
				borderCol := theme.ColorBorder
				borderW := float32(1)
				if errCard != 0 && code == errCard {
					borderCol = theme.DuelCrimson
					borderW = 2
				}
				ui.Box().Style(
					s.Width(50), s.Height(72), s.Radius(4), s.Overflow(s.Clip),
					s.BorderWidth(borderW), s.BorderColor(borderCol),
					s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.DuelCrimson)),
				).OnClick(func() {
					dc.SelectedCard.Set(&duel.FieldCard{Code: code})
					onRemove(idx)
				}).Children(func() {
					ui.Image(func() ui.ImageSource {
						_ = dc.App.Art.Version.Get()
						return dc.App.Art.Get(code)
					}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		})
	})
}
