package views

import (
	"fmt"
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderServers() {
	ui.Dynamic(func() {
		compact := a.isCompact()
		if compact {
			// Mobile 390px: Server selector strip on top + wrapped toolbar + clean 2-line room cards
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
				a.renderCompactServerBar()
				a.renderRoomsToolbar(true)
				a.renderRoomsList(true)
			})
			return
		}

		// Desktop 1440px: 260px flat Server Rail + Rooms Workspace
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
			ui.Column().Style(
				s.Width(260),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Background(theme.ColorSurface),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(theme.ColorBorder),
				s.Gap(0),
			).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(theme.Sp3, theme.Sp4),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
				).Children(func() {
					ui.Text("Servers").Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				})
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						srvs := a.Servers.Get()
						sel := a.SelectedServer.Get()
						ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
							for i, sv := range srvs {
								idx := i
								srv := sv
								active := idx == sel
								bg := theme.ColorSurface
								borderL := theme.ColorSurface
								nameColor := theme.ColorInk
								if active {
									bg = theme.AccentSubtle
									borderL = theme.ColorAccent
									nameColor = theme.ColorAccent
								}
								ui.Row().Style(
									s.Width(s.Fill),
									s.Background(bg),
									s.BorderWidth(0, 0, 1, 0),
									s.BorderColor(theme.ColorBorder),
									s.Align(s.Center),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.ColorBorder)),
								).OnClick(func() {
									a.SelectedServer.Set(idx)
									a.RefreshRooms()
								}).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(56), s.Background(borderL), s.Shrink(0))
									ui.Row().Style(
										s.Grow(1),
										s.MinWidth(0),
										s.Padding(theme.Sp2, theme.Sp3),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(theme.Sp2),
									).Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
											ui.Text(srv.Name).Style(
												s.FontSize(theme.TypeSM),
												s.FontWeight(s.Semibold),
												s.TextColor(nameColor),
												s.SingleLine(true),
											)
											ui.Text(fmt.Sprintf("%s:%d", srv.Address, srv.DuelPort)).Style(
												s.FontSize(theme.TypeXS),
												s.TextColor(theme.InkMuted),
												s.SingleLine(true),
											)
										})
										pingText := fmt.Sprintf("%dms", 38+idx*29)
										pingCol := theme.InkSecondary
										if idx < 2 {
											pingCol = theme.ColorAccent
										}
										ui.Text(pingText).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(pingCol), s.Shrink(0))
									})
								})
							}
						})
					})
				})
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0)).Children(func() {
				a.renderRoomsToolbar(false)
				a.renderRoomsList(false)
			})
		})
	})
}

func (a *App) renderCompactServerBar() {
	ui.Dynamic(func() {
		srvs := a.Servers.Get()
		sel := a.SelectedServer.Get()
		names := make([]string, len(srvs))
		curName := ""
		for i, sv := range srvs {
			names[i] = sv.Name
			if i == sel {
				curName = sv.Name
			}
		}
		if len(names) == 0 {
			return
		}
		selSig := ui.NewSignal(curName)
		ui.Effect(func() {
			picked := selSig.Get()
			for i, sv := range srvs {
				if sv.Name == picked && i != a.SelectedServer.Get() {
					a.SelectedServer.Set(i)
					a.RefreshRooms()
					break
				}
			}
		})
		ui.Row().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Background(theme.ColorSurface),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(theme.Sp2, theme.Sp3),
			s.Align(s.Center),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Text("Server").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.Shrink(0))
			ui.Select(selSig, names).Style(s.Grow(1), s.MinWidth(0))
		})
	})
}

func (a *App) renderRoomsToolbar(compact bool) {
	padH := theme.Sp4
	if compact {
		padH = theme.Sp3
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Background(theme.ColorSurface),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Padding(theme.Sp2, padH),
		s.Wrap(true),
		s.Align(s.Center),
		s.Gap(theme.Sp2),
	).Children(func() {
		if compact {
			ui.TextInput(a.SetNickname).Placeholder("Nickname").Style(s.Width(116))
			ui.TextInput(a.CustomRoomPass).Placeholder("Room").Style(s.Grow(1), s.MinWidth(72))
			ui.PrimaryButton("Join").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom")
			})
			ui.Button("Host").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.HostOpen.Set(true)
			})
			ui.Button("Direct IP").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.DirectOpen.Set(true)
			})
			ui.Button("Refresh").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.RefreshRooms()
			})
			return
		}

		ui.TextInput(a.SetNickname).Placeholder("Nickname").Style(s.Width(136))
		ui.TextInput(a.CustomRoomPass).Placeholder("Room / Pass").Style(s.Width(148))
		ui.PrimaryButton("Join").OnClick(func() {
			a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom")
		})
		ui.Button("Host").OnClick(func() {
			a.HostOpen.Set(true)
		})
		ui.Button("Direct IP").OnClick(func() {
			a.DirectOpen.Set(true)
		})
		ui.Spacer()
		ui.TextInput(a.RoomFilter).Placeholder("Filter...").Style(s.Width(168))
		ui.Checkbox(a.ShowStartedRoom, "Started")
		ui.Button("Refresh").OnClick(func() { a.RefreshRooms() })
	})
}

func (a *App) renderRoomsList(compact bool) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			if a.RoomsLoading.Get() {
				ui.Box().Style(s.Padding(theme.Sp5)).Children(func() {
					ui.Text("Loading rooms...").Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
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
				ui.Box().Style(s.Padding(theme.Sp5)).Children(func() {
					ui.Text("No rooms available").Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
				})
				return
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				for _, rm := range filtered {
					a.renderRoomRow(rm, compact)
				}
			})
		})
	})
}

func (a *App) renderRoomRow(room data.RoomInfo, compact bool) {
	if compact {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.ColorBorder),
			s.Padding(theme.Sp3, theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
				ui.Text(room.Mode).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
				meta := fmt.Sprintf("%s · %s", room.Banlist, room.Rule)
				if room.Players != "" {
					meta = room.Players + " · " + room.Banlist
				}
				ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
			})
			btnText := "Join"
			if room.Started {
				btnText = "Watch"
			}
			ui.Button(btnText).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(func() {
				a.joinSelectedServerRoom(room.Pass, room.Mode)
			})
		})
		return
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Padding(theme.Sp3, theme.Sp4),
		s.Align(s.Center),
		s.Gap(theme.Sp4),
		s.Hover(s.Background(theme.ColorSurface)),
	).Children(func() {
		ui.Text(room.Mode).Style(s.Width(148), s.Shrink(0), s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
		ui.Text(room.Banlist).Style(s.Width(160), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorAccent), s.SingleLine(true))
		ui.Text(room.Rule+" · "+room.AllowedCards).Style(s.Width(140), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.SingleLine(true))

		players := room.Players
		if players == "" {
			players = room.Pass
		}
		ui.Text(players).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary), s.SingleLine(true))

		if room.Notes != "" {
			ui.Text(room.Notes).Style(s.Width(180), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.SingleLine(true))
		}

		btnText := "Join"
		if room.Started {
			btnText = "Watch"
		}
		ui.Button(btnText).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(func() {
			a.joinSelectedServerRoom(room.Pass, room.Mode)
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
	a.LaunchDuel(DuelLaunchConfig{
		Mode:       "online",
		Title:      srv.Name + " · " + label,
		Host:       srv.Address,
		Port:       srv.DuelPort,
		Pass:       pass,
		IsSrvPro:   srv.IsSrvPro(),
		PlayerName: a.SetNickname.Get(),
		PlayerDeck: a.CurrentDeck.Get(),
	})
}

func (a *App) renderHostRoomModal() {
	ui.Dynamic(func() {
		if !a.HostOpen.Get() {
			return
		}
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
				s.MaxWidth(440),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				ui.Text("Host Online Room").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				formRow("Duel Mode", func() {
					ui.Select(a.HostMode, []string{"Match (Bo3)", "Single (Bo1)", "Tag (2v2)"}).Style(s.Width(200))
				})
				formRow("Master Rule", func() {
					ui.Select(a.HostRule, []string{"MR5", "MR4", "MR3"}).Style(s.Width(200))
				})
				formRow("Starting LP", func() {
					ui.Select(a.HostLP, []string{"8000", "4000", "16000"}).Style(s.Width(200))
				})
				formRow("Hand / Draw / Timer", func() {
					ui.Row().Style(s.Width(200), s.Gap(theme.Sp1)).Children(func() {
						ui.TextInput(a.HostHand).Placeholder("5").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.HostDraw).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.HostTime).Placeholder("180").Style(s.Grow(1), s.MinWidth(0))
					})
				})
				formRow("Deck Rules", func() {
					ui.Row().Style(s.Gap(theme.Sp3)).Children(func() {
						ui.Checkbox(a.HostNoCheck, "No Check")
						ui.Checkbox(a.HostNoShuffle, "No Shuffle")
					})
				})
				formRow("Room Password", func() {
					ui.TextInput(a.HostPass).Placeholder("Optional").Style(s.Width(200))
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2), s.Padding(theme.Sp2, 0, 0, 0)).Children(func() {
					ui.Button("Cancel").OnClick(func() { a.HostOpen.Set(false) })
					ui.PrimaryButton("Create Room").OnClick(func() {
						passCode := a.buildHostRoomCode()
						a.CustomRoomPass.Set(passCode)
						a.HostOpen.Set(false)
						a.joinSelectedServerRoom(passCode, "Host "+a.HostMode.Get())
					})
				})
			})
		})
	})
}

func (a *App) buildHostRoomCode() string {
	var parts []string
	switch a.HostMode.Get() {
	case "Single (Bo1)":
		parts = append(parts, "S")
	case "Tag (2v2)":
		parts = append(parts, "T")
	default:
		parts = append(parts, "M")
	}
	if r := a.HostRule.Get(); r == "MR4" {
		parts = append(parts, "MR4")
	} else if r == "MR3" {
		parts = append(parts, "MR3")
	}
	if lp := strings.TrimSpace(a.HostLP.Get()); lp != "" && lp != "8000" {
		parts = append(parts, "LP"+lp)
	}
	if h := strings.TrimSpace(a.HostHand.Get()); h != "" && h != "5" {
		parts = append(parts, "ST"+h)
	}
	if d := strings.TrimSpace(a.HostDraw.Get()); d != "" && d != "1" {
		parts = append(parts, "DR"+d)
	}
	if tm := strings.TrimSpace(a.HostTime.Get()); tm != "" && tm != "180" {
		parts = append(parts, "TM"+tm)
	}
	if a.HostNoCheck.Get() {
		parts = append(parts, "NC")
	}
	if a.HostNoShuffle.Get() {
		parts = append(parts, "NS")
	}
	return strings.Join(parts, ",") + "#" + strings.TrimSpace(a.HostPass.Get())
}

func (a *App) renderDirectConnectModal() {
	ui.Dynamic(func() {
		if !a.DirectOpen.Get() {
			return
		}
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
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				ui.Text("Direct IP / LAN Connect").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				formRow("Host / IP", func() {
					ui.TextInput(a.DirectHost).Placeholder("127.0.0.1").Style(s.Width(200))
				})
				formRow("Port", func() {
					ui.TextInput(a.DirectPort).Placeholder("7911").Style(s.Width(200))
				})
				formRow("Room Password", func() {
					ui.TextInput(a.DirectPass).Placeholder("Optional").Style(s.Width(200))
				})
				formRow("SrvPro Compat", func() {
					ui.Switch(a.DirectCompat, "")
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2), s.Padding(theme.Sp2, 0, 0, 0)).Children(func() {
					ui.Button("Cancel").OnClick(func() { a.DirectOpen.Set(false) })
					ui.PrimaryButton("Connect").OnClick(func() {
						host := strings.TrimSpace(a.DirectHost.Get())
						if host == "" {
							host = "127.0.0.1"
						}
						port, err := strconv.Atoi(strings.TrimSpace(a.DirectPort.Get()))
						if err != nil || port <= 0 {
							port = 7911
						}
						pass := strings.TrimSpace(a.DirectPass.Get())
						a.DirectOpen.Set(false)
						a.LaunchDuel(DuelLaunchConfig{
							Mode:       "online",
							Title:      fmt.Sprintf("Direct · %s:%d", host, port),
							Host:       host,
							Port:       port,
							Pass:       pass,
							IsSrvPro:   a.DirectCompat.Get(),
							PlayerDeck: a.CurrentDeck.Get(),
						})
					})
				})
			})
		})
	})
}
