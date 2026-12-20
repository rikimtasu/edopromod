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

// renderOnlineLobbyOverlay displays vanilla EDOPro's Online Waiting Room (player slots, Ready/Not Ready,
// Deck Picker, Duelist/Spectator switch, Host Start/Kick, and Lobby Chat) and Match Side Decking.
func (dc *DuelController) renderOnlineLobbyOverlay(st *duel.DuelState) {
	sess := dc.Session
	if sess == nil || sess.Mode != "online" {
		return
	}
	lb := sess.Lobby
	if !lb.InLobby && !lb.SideDecking && !lb.WaitingSide {
		return
	}

	if lb.SideDecking {
		dc.renderSideDeckOverlay()
		return
	}

	ui.Box().Style(
		s.Position(s.Absolute),
		s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Background(s.RGBA(6, 9, 17, 0.86)),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Row().Style(
			s.Width(860),
			s.Height(520),
			s.Background(theme.BgGlassDeep),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(12),
			s.Padding(22),
			s.Gap(20),
		).Children(func() {
			// Left column: Room Title, Player Slots, Deck Selector & Controls
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(14)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						title := st.Title
						if title == "" {
							title = "Online Waiting Room"
						}
						ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						status := lb.StatusText
						if lb.WaitingSide {
							status = "Waiting for opponent to finish Side Decking..."
						}
						ui.Text(status).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
					})
					ui.Box().Style(s.Padding(4, 10), s.Radius(6), s.Background(s.RGBA(88, 199, 234, 0.14))).Children(func() {
						ui.Text(fmt.Sprintf("Spectators: %d", lb.Observers)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.DuelCyan))
					})
				})

				// Player Slots (2 for 1v1, 4 for Tag)
				slotCount := 2
				if lb.IsTag {
					slotCount = 4
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					for i := 0; i < slotCount; i++ {
						slotIdx := i
						name := lb.Players[i]
						if name == "" {
							name = "Waiting for player..."
						}
						ready := lb.Ready[i]
						isSelf := lb.SelfSlot == i
						border := theme.BorderSubtle
						if ready {
							border = theme.DuelEmerald
						} else if isSelf {
							border = theme.MillenniumGold
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(10, 14),
							s.Radius(8),
							s.Background(s.RGBA(14, 19, 32, 0.85)),
							s.BorderWidth(1),
							s.BorderColor(border),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Gap(10),
						).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
								ui.Text(fmt.Sprintf("P%d", slotIdx+1)).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGold))
								nameCol := theme.TextPrimary
								if lb.Players[slotIdx] == "" {
									nameCol = theme.TextDim
								}
								ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(nameCol))
								if isSelf {
									ui.Text("(You)").Style(s.FontSize(11), s.TextColor(theme.DuelCyan))
								}
							})
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								if lb.Players[slotIdx] != "" {
									badge := "NOT READY"
									bCol := theme.TextMuted
									if ready {
										badge = "READY"
										bCol = theme.DuelEmerald
									}
									ui.Text(badge).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(bCol))
									if lb.IsHost && !isSelf {
										ui.Button("Kick").Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() {
											sess.LobbyKick(uint8(slotIdx))
										})
									}
								}
							})
						})
					}
				})

				// Deck Selector in Lobby
				if !lb.WaitingSide {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text("Deck").Style(s.Width(54), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextSecondary))
						ui.Dynamic(func() {
							names := dc.App.DeckNames.Get()
							if len(names) == 0 {
								names = []string{"Default"}
							}
							ui.Select(dc.App.SelectedDeck, names).Style(s.Grow(1), s.MinWidth(0))
						})
						ui.Button("Use Deck").Style(s.Padding(6, 12), s.FontSize(12)).OnClick(func() {
							nm := dc.App.SelectedDeck.Get()
							if d, err := data.LoadDeck(filepath.Join(data.DeckDir(dc.App.Root), nm+".ydk")); err == nil {
								sess.LobbyUpdateDeck(d)
								dc.App.ShowToast("Sent deck: " + nm)
							}
						})
					})
				}

				ui.Spacer()

				// Bottom Action Buttons
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						if !lb.WaitingSide {
							if lb.SelfSlot == 7 {
								ui.Button("Join as Duelist").OnClick(func() { sess.LobbyToDuelist() })
							} else {
								isReady := lb.SelfSlot >= 0 && lb.SelfSlot < 4 && lb.Ready[lb.SelfSlot]
								if isReady {
									ui.Button("Not Ready").OnClick(func() { sess.LobbySetReady(false) })
								} else {
									ui.PrimaryButton("Ready").OnClick(func() { sess.LobbySetReady(true) })
								}
								ui.Button("Spectate").OnClick(func() { sess.LobbyToObserver() })
							}
							if lb.IsHost {
								ui.PrimaryButton("Start Duel").OnClick(func() { sess.LobbyStartDuel() })
							}
						}
					})
					ui.Button("Leave Room").OnClick(func() { dc.Leave() })
				})
			})

			// Right column: Live Lobby Chat
			ui.Column().Style(
				s.Width(280),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Background(s.RGBA(10, 14, 24, 0.85)),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(8),
				s.Padding(12),
				s.Gap(8),
			).Children(func() {
				ui.Text("LOBBY CHAT").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						if len(st.Chat) == 0 {
							ui.Text("Say hi to your opponent...").Style(s.FontSize(11.5), s.TextColor(theme.TextDim))
							return
						}
						for _, m := range st.Chat {
							ui.Text(fmt.Sprintf("%s: %s", m.Sender, m.Text)).Style(s.FontSize(11.5), s.TextColor(theme.TextSecondary))
						}
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.TextInput(dc.ChatInput).Placeholder("Chat...").Style(s.Grow(1), s.MinWidth(0))
					ui.PrimaryButton("Send").Style(s.Padding(5, 10), s.FontSize(11.5)).OnClick(func() {
						msg := strings.TrimSpace(dc.ChatInput.Get())
						if msg != "" && dc.Session != nil {
							dc.ChatInput.Set("")
							dc.Session.SendChat(msg)
						}
					})
				})
			})
		})
	})
}

// renderSideDeckOverlay renders vanilla EDOPro's between-games Bo3 Side Decking screen.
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
		s.Background(s.RGBA(6, 9, 17, 0.90)),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Column().Style(
			s.Width(960),
			s.MaxHeight(680),
			s.Background(theme.BgGlassDeep),
			s.BorderWidth(1.5),
			s.BorderColor(theme.BorderGold),
			s.Radius(12),
			s.Padding(20),
			s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Side Decking — Next Match Game").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					ui.Text(fmt.Sprintf("Click any card to swap between Main/Extra and Side  ·  Main: %d  Extra: %d  Side: %d", len(deck.Main), len(deck.Extra), len(deck.Side))).Style(
						s.FontSize(12), s.TextColor(theme.TextMuted),
					)
				})
				ui.PrimaryButton("Confirm Side Deck").Style(s.Padding(8, 20)).OnClick(func() {
					sess.LobbyUpdateDeck(deck)
					dc.bump()
				})
			})

			ui.ScrollView().Style(s.Width(s.Fill), s.Height(520)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					dc.renderSideSection("MAIN DECK", deck.Main, func(idx int, code uint32) {
						deck.RemoveAt("main", idx)
						deck.Side = append(deck.Side, code)
						dc.bump()
					})
					dc.renderSideSection("EXTRA DECK", deck.Extra, func(idx int, code uint32) {
						deck.RemoveAt("extra", idx)
						deck.Side = append(deck.Side, code)
						dc.bump()
					})
					dc.renderSideSection("SIDE DECK", deck.Side, func(idx int, code uint32) {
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
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(fmt.Sprintf("%s (%d)", title, len(ids))).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGold))
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
			for i, id := range ids {
				idx := i
				code := id
				ui.Box().Style(
					s.Width(54), s.Height(78), s.Radius(4), s.Overflow(s.Clip),
					s.BorderWidth(1), s.BorderColor(theme.BorderSubtle),
					s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(theme.MillenniumGoldBright)),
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
