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

	compact := dc.App.isCompact()
	ui.Box().Style(
		s.Position(s.Absolute),
		s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Background(theme.ScrimOverlay),
		s.Padding(theme.Sp3),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		dir := s.Horizontal
		boxH := s.Height(540)
		pad := theme.Sp4
		if compact {
			dir = s.Vertical
			boxH = s.MaxHeight(720)
			pad = theme.Sp3
		}
		ui.Box().Style(
			s.Direction(dir),
			s.Width(s.Fill),
			s.MaxWidth(960),
			boxH,
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(10),
			s.Padding(pad),
			s.Gap(theme.Sp3),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)}),
		).Children(func() {
			// Left / Top: Room Title, Player Slots, Deck Selector & Controls
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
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
						ui.Text(status).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
						if lb.RoomID != 0 {
							ui.Text(fmt.Sprintf("Room ID: %d", lb.RoomID)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
						}
					})
					ui.Box().Style(
						s.Padding(theme.Sp1, theme.Sp2), s.Radius(6),
						s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					).Children(func() {
						ui.Text(dc.App.Tf("lobby.spectators", lb.Observers)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
					})
				})

				slotCount := lb.PlayerCount
				if slotCount <= 0 {
					slotCount = 2
				}
				if slotCount > len(lb.Players) {
					slotCount = len(lb.Players)
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
					for i := 0; i < slotCount; i++ {
						slotIdx := i
						name := lb.Players[i]
						if name == "" {
							name = dc.App.T("lobby.waiting_player")
						}
						ready := lb.Ready[i]
						isSelf := lb.SelfSlot == i
						border := theme.ColorBorder
						if ready || isSelf {
							border = theme.ColorAccent
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(theme.Sp2, theme.Sp3),
							s.Radius(6),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(border),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(theme.Sp2),
						).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								ui.Text(fmt.Sprintf("P%d", slotIdx+1)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								nameCol := theme.ColorInk
								if lb.Players[slotIdx] == "" {
									nameCol = theme.InkMuted
								}
								ui.Text(name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(nameCol))
								if isSelf {
									ui.Text(dc.App.T("lobby.you")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								}
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								if lb.Players[slotIdx] != "" {
									badge := dc.App.T("lobby.not_ready")
									bCol := theme.InkMuted
									if ready {
										badge = dc.App.T("lobby.ready")
										bCol = theme.ColorAccent
									}
									ui.Text(badge).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(bCol))
									if lb.IsHost && !isSelf {
										ui.Button(dc.App.T("lobby.kick")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											sess.LobbyKick(uint8(slotIdx))
										})
									}
								}
							})
						})
					}
				})

				if !lb.WaitingSide {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Text(dc.App.T("deck.tab_deck")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
						ui.Dynamic(func() {
							names := dc.App.DeckNames.Get()
							if len(names) == 0 {
								names = []string{dc.App.T("common.default")}
							}
							ui.Select(dc.App.SelectedDeck, names).Style(s.Grow(1), s.MinWidth(0))
						})
						ui.Button(dc.App.T("common.use")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
							nm := dc.App.SelectedDeck.Get()
							if d, err := data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), nm+".ydk")); err == nil {
								sess.LobbyUpdateDeck(d)
								dc.App.ShowToast("Sent deck: " + nm)
							}
						})
					})
				}

				if !compact {
					ui.Spacer()
				}

				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
						if !lb.WaitingSide {
							if lb.SelfSlot == 7 {
								ui.Button(dc.App.T("lobby.join_duelist")).OnClick(func() { sess.LobbyToDuelist() })
							} else {
								isReady := lb.SelfSlot >= 0 && lb.SelfSlot < len(lb.Ready) && lb.Ready[lb.SelfSlot]
								if isReady {
									ui.Button(dc.App.T("lobby.btn_not_ready")).OnClick(func() { sess.LobbySetReady(false) })
								} else {
									ui.PrimaryButton(dc.App.T("lobby.btn_ready")).OnClick(func() { sess.LobbySetReady(true) })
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
				chatH = s.Height(180)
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
				ui.Text(dc.App.T("lobby.chat_title")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
						if len(st.Chat) == 0 {
							ui.Text(dc.App.T("lobby.no_messages")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							return
						}
						for _, m := range st.Chat {
							ui.Text(fmt.Sprintf("%s: %s", m.Sender, m.Text)).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
					sendLobbyChat := func() {
						msg := strings.TrimSpace(dc.ChatInput.Get())
						if msg != "" && dc.Session != nil {
							dc.ChatInput.Set("")
							dc.Session.SendChat(msg)
						}
					}
					ui.TextInput(dc.ChatInput).Placeholder(dc.App.T("lobby.chat_hint")).OnSubmit(sendLobbyChat).Style(s.Grow(1), s.MinWidth(0))
					ui.PrimaryButton(dc.App.T("common.send")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(sendLobbyChat)
				})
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
			ui.Text("Match rematch").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			if lb.RematchPending {
				ui.Text("Your opponent is asking to continue the match.").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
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
					ui.Text(dc.App.T("lobby.side_decking")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text(fmt.Sprintf("%s: %d · %s: %d · %s: %d", dc.App.T("deck.main"), len(deck.Main), dc.App.T("deck.extra"), len(deck.Extra), dc.App.T("deck.side"), len(deck.Side))).Style(
						s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted),
					)
				})
				ui.PrimaryButton(dc.App.T("lobby.confirm_side")).Style(s.Padding(theme.Sp2, theme.Sp4)).OnClick(func() {
					sess.LobbyUpdateDeck(deck)
					dc.bump()
				})
			})

			// Snapshot Game 1 deck once so the user can Reset Side back cleanly in 1 click.
			if sess.BaseDeck == nil {
				sess.BaseDeck = deck.Clone()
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
					ui.Text("Quick Side Plans:").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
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
						ui.Button("Reset Side (G1)").Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
							base := sess.BaseDeck.Clone()
							deck.Main = base.Main
							deck.Extra = base.Extra
							deck.Side = base.Side
							dc.bump()
							dc.App.ShowToast("Restored Game 1 deck")
						})
					}
				})
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.Height(500)).Children(func() {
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
							if c := db.Cards[code]; c != nil && c.IsExtra() {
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
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
		ui.Text(fmt.Sprintf("%s (%d)", title, len(ids))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
			for i, id := range ids {
				idx := i
				code := id
				ui.Box().Style(
					s.Width(54), s.Height(78), s.Radius(4), s.Overflow(s.Clip),
					s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.ColorAccent)),
				).OnClick(func() {
					dc.SelectedCard.Set(&duel.FieldCard{Code: code})
					onSwap(idx, code)
				}).Children(func() {
					ui.Image(dc.App.Art.Get(code)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			}
		})
	})
}
