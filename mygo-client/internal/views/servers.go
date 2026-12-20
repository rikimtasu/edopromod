package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderServers() {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Gap(0),
	).Children(func() {
		// Left Server Directory (300px)
		ui.Column().Style(
			s.Width(300),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Background(theme.BgSidebar),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(theme.BorderSubtle),
			s.Padding(18, 14),
			s.Gap(10),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("Servers").Style(
					s.FontSize(17),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
				ui.Button("Refresh").Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
					a.RefreshRooms()
				})
			})

			ui.Text("MyCard / SrvPro OCG pinned first with instant Quick-Join fallback.").Style(
				s.FontSize(11.5),
				s.TextColor(theme.TextMuted),
			)

			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					srvs := a.Servers.Get()
					sel := a.SelectedServer.Get()
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for i, sv := range srvs {
							idx := i
							srv := sv
							active := idx == sel
							bg := theme.BgSurface
							border := theme.BorderSubtle
							if active {
								bg = theme.BgSurfaceAlt
								border = theme.AccentFrost
							}

							ui.Column().Style(
								s.Width(s.Fill),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(border),
								s.Radius(10),
								s.Padding(10, 12),
								s.Gap(6),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.BgHover)),
							).OnClick(func() {
								a.SelectedServer.Set(idx)
								a.RefreshRooms()
							}).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
									proto := "EDOPRO"
									protoColor := theme.AccentBlue
									if srv.IsSrvPro() {
										proto = "SRVPRO"
										protoColor = theme.AccentMint
									}
									pill(proto, protoColor, theme.BgElevated)

									if srv.Online {
										pColor := theme.Green
										if srv.PingMs > 160 {
											pColor = theme.Yellow
										}
										if srv.PingMs > 300 {
											pColor = theme.Orange
										}
										pill(fmt.Sprintf("%dms", srv.PingMs), pColor, theme.BgElevated)
									} else if srv.PingMs < 0 {
										pill("Offline", theme.Red, theme.BgElevated)
									} else {
										pill("Checking", theme.TextMuted, theme.BgElevated)
									}
								})

								ui.Text(srv.Name).Style(
									s.FontSize(13),
									s.FontWeight(s.Semibold),
									s.TextColor(theme.TextPrimary),
									s.SingleLine(true),
								)
								ui.Text(fmt.Sprintf("%s:%d", srv.Address, srv.DuelPort)).Style(
									s.FontSize(11),
									s.TextColor(theme.TextMuted),
									s.SingleLine(true),
								)
							})
						}
					})
				})
			})
		})

		// Right Room Browser Pane
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Padding(20, 24),
			s.Gap(14),
		).Children(func() {
			// Header & Filter Bar
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					srvs := a.Servers.Get()
					idx := a.SelectedServer.Get()
					title := "Online Lobby"
					if idx >= 0 && idx < len(srvs) {
						title = srvs[idx].DisplayName()
					}
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(title).Style(
							s.FontSize(20),
							s.FontWeight(s.Bold),
							s.TextColor(theme.TextPrimary),
						)
						ui.Text(a.RoomStatus.Get()).Style(
							s.FontSize(12),
							s.TextColor(theme.AccentFrost),
						)
					})
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.TextInput(a.RoomFilter).Placeholder("Filter rooms, players, banlist...").Style(
						s.Width(240),
					)
					ui.Checkbox(a.ShowStartedRoom, "Started")
					ui.PrimaryButton("Refresh").OnClick(func() { a.RefreshRooms() })
				})
			})

			// Direct Join / Custom Room Password Bar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderSubtle),
				s.Radius(10),
				s.Padding(10, 14),
				s.Align(s.Center),
				s.Gap(10),
			).Children(func() {
				ui.Text("Nickname").Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				ui.TextInput(a.SetNickname).Placeholder("Player").Style(s.Width(140))
				ui.Text("Room / Password").Style(s.FontSize(12), s.TextColor(theme.TextMuted))
				ui.TextInput(a.CustomRoomPass).Placeholder("M#, S#, T#, AI# or custom").Style(s.Width(190))
				ui.Spacer()
				ui.PrimaryButton("Join Room").OnClick(func() {
					a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom Room")
				})
			})

			// Room Table Header
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(6, 14),
				s.Gap(10),
			).Children(func() {
				ui.Text("MODE & RULE").Style(s.Width(150), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
				ui.Text("BANLIST & POOL").Style(s.Width(175), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
				ui.Text("PLAYERS & NOTES").Style(s.Grow(1), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
				ui.Text("STATUS").Style(s.Width(96), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.TextDim))
				ui.Box().Style(s.Width(84))
			})

			// Scrollable Room Cards
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					if a.RoomsLoading.Get() {
						ui.Box().Style(s.Padding(28), s.Align(s.Center)).Children(func() {
							ui.Text("Querying server room list...").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
						})
						return
					}
					rooms := a.Rooms.Get()
					q := strings.ToLower(strings.TrimSpace(a.RoomFilter.Get()))
					showStarted := a.ShowStartedRoom.Get()

					var filtered []data.RoomInfo
					for _, rm := range rooms {
						if rm.Started && !showStarted {
							continue
						}
						if q != "" {
							hay := strings.ToLower(rm.Name + " " + rm.Players + " " + rm.Banlist + " " + rm.Notes + " " + rm.Mode)
							if !strings.Contains(hay, q) {
								continue
							}
						}
						filtered = append(filtered, rm)
					}

					if len(filtered) == 0 {
						ui.Box().Style(
							s.Width(s.Fill),
							s.Background(theme.BgSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.BorderSubtle),
							s.Radius(12),
							s.Padding(28),
							s.Align(s.Center),
						).Children(func() {
							ui.Text("No rooms match your filter.").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
						})
						return
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for _, rm := range filtered {
							room := rm
							a.renderRoomRow(room)
						}
					})
				})
			})
		})
	})
}

func (a *App) renderRoomRow(room data.RoomInfo) {
	statusColor := theme.Green
	if room.Started {
		statusColor = theme.Yellow
	} else if room.IsPreset {
		statusColor = theme.AccentFrost
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(10),
		s.Padding(12, 14),
		s.Align(s.Center),
		s.Gap(10),
		s.Hover(s.Background(theme.BgSurfaceAlt), s.BorderColor(theme.BorderDefault)),
	).Children(func() {
		ui.Column().Style(s.Width(150), s.Gap(3)).Children(func() {
			ui.Text(room.Mode).Style(
				s.FontSize(13),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.TextPrimary),
				s.SingleLine(true),
			)
			ui.Text(room.Rule+" · "+room.AllowedCards).Style(
				s.FontSize(11),
				s.TextColor(theme.TextMuted),
				s.SingleLine(true),
			)
		})

		ui.Column().Style(s.Width(175), s.Gap(3)).Children(func() {
			ui.Text(room.Banlist).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Medium),
				s.TextColor(theme.AccentFrost),
				s.SingleLine(true),
			)
			if room.Locked {
				ui.Text("Password Protected").Style(s.FontSize(10.5), s.TextColor(theme.Orange))
			} else {
				ui.Text("Open Entry").Style(s.FontSize(10.5), s.TextColor(theme.TextDim))
			}
		})

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			players := room.Players
			if players == "" {
				players = room.Name
			}
			ui.Text(players).Style(
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.TextColor(theme.TextPrimary),
				s.SingleLine(true),
			)
			notes := room.Notes
			if notes == "" {
				notes = "Room ID: " + room.ID
			}
			ui.Text(notes).Style(
				s.FontSize(11),
				s.TextColor(theme.TextMuted),
				s.SingleLine(true),
			)
		})

		ui.Box().Style(s.Width(96), s.Align(s.Start)).Children(func() {
			pill(room.Status, statusColor, theme.BgElevated)
		})

		actionText := "Join"
		if room.Started {
			actionText = "Watch"
		}
		ui.PrimaryButton(actionText).Style(s.Width(84)).OnClick(func() {
			a.joinSelectedServerRoom(room.Pass, room.Mode+" · "+room.Players)
		})
	})
}

func (a *App) joinSelectedServerRoom(pass, label string) {
	srvs := a.Servers.Get()
	idx := a.SelectedServer.Get()
	if idx < 0 || idx >= len(srvs) {
		return
	}
	srv := srvs[idx]
	a.ShowToast(fmt.Sprintf("Connecting to %s (%s)...", srv.Name, pass))
	a.LaunchDuel(DuelLaunchConfig{
		Mode:       "online",
		Title:      srv.Name + " — " + label,
		Host:       srv.Address,
		Port:       srv.DuelPort,
		Pass:       pass,
		IsSrvPro:   srv.IsSrvPro(),
		PlayerName: a.SetNickname.Get(),
		PlayerDeck: a.CurrentDeck.Get(),
	})
}
