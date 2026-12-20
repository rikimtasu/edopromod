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
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Left server list (270px translucent obsidian over Yu-Gi-Oh! hex backdrop)
		ui.Column().Style(
			s.Width(270),
			s.Shrink(0),
			s.Height(s.Fill),
			s.Background(theme.BgGlass),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(s.RGBA(229, 188, 97, 0.20)),
			s.Gap(0),
		).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					srvs := a.Servers.Get()
					sel := a.SelectedServer.Get()
					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
						for i, sv := range srvs {
							idx := i
							srv := sv
							active := idx == sel
							bg := s.RGBA(0, 0, 0, 0)
							borderL := s.RGBA(0, 0, 0, 0)
							if active {
								bg = s.RGBA(229, 188, 97, 0.14)
								borderL = theme.MillenniumGold
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Background(bg),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(s.RGBA(37, 47, 69, 0.65)),
								s.Padding(0),
								s.Align(s.Center),
								s.Gap(0),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(s.RGBA(229, 188, 97, 0.08))),
							).OnClick(func() {
								a.SelectedServer.Set(idx)
								a.RefreshRooms()
							}).Children(func() {
								ui.Box().Style(s.Width(3), s.Height(46), s.Background(borderL), s.Shrink(0))
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(10, 12), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										titleC := theme.TextSecondary
										if active {
											titleC = theme.MillenniumGoldBright
										}
										ui.Text(srv.Name).Style(
											s.FontSize(12.5),
											s.FontWeight(s.Medium),
											s.TextColor(titleC),
											s.SingleLine(true),
										)
										ui.Text(fmt.Sprintf("%s:%d", srv.Address, srv.DuelPort)).Style(
											s.FontSize(11),
											s.TextColor(theme.TextDim),
											s.SingleLine(true),
										)
									})
									if srv.Online {
										pColor := theme.Green
										if srv.PingMs > 160 {
											pColor = theme.Yellow
										}
										ui.Text(fmt.Sprintf("%dms", srv.PingMs)).Style(
											s.FontSize(11),
											s.FontWeight(s.Semibold),
											s.TextColor(pColor),
											s.Shrink(0),
										)
									} else if srv.PingMs < 0 {
										ui.Text("Off").Style(s.FontSize(11), s.TextColor(theme.Red), s.Shrink(0))
									}
								})
							})
						}
					})
				})
			})
		})

		// Right room list
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0)).Children(func() {
			// Single compact toolbar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(theme.BgGlass),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(s.RGBA(229, 188, 97, 0.20)),
				s.Padding(8, 16),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				ui.TextInput(a.SetNickname).Placeholder("Nickname").Style(s.Width(140))
				ui.TextInput(a.CustomRoomPass).Placeholder("Room / Pass").Style(s.Width(160))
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
				ui.TextInput(a.RoomFilter).Placeholder("Filter...").Style(s.Width(180))
				ui.Checkbox(a.ShowStartedRoom, "Started")
				ui.Button("Refresh").OnClick(func() { a.RefreshRooms() })
			})

			// Flat room table rows
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					if a.RoomsLoading.Get() {
						ui.Box().Style(s.Padding(24)).Children(func() {
							ui.Text("Loading...").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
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
						ui.Box().Style(s.Padding(24)).Children(func() {
							ui.Text("No rooms").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
						})
						return
					}

					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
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
	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(s.RGBA(12, 16, 28, 0.72)),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.RGBA(37, 47, 69, 0.65)),
		s.Padding(10, 16),
		s.Align(s.Center),
		s.Gap(16),
		s.Hover(s.Background(s.RGBA(229, 188, 97, 0.10))),
	).Children(func() {
		ui.Text(room.Mode).Style(
			s.Width(140),
			s.FontSize(13),
			s.FontWeight(s.Semibold),
			s.TextColor(theme.TextPrimary),
			s.SingleLine(true),
		)
		ui.Text(room.Banlist).Style(
			s.Width(150),
			s.FontSize(12.5),
			s.TextColor(theme.MillenniumGold),
			s.SingleLine(true),
		)
		ui.Text(room.Rule+" · "+room.AllowedCards).Style(
			s.Width(130),
			s.FontSize(12),
			s.TextColor(theme.TextMuted),
			s.SingleLine(true),
		)
		players := room.Players
		if players == "" {
			players = room.Name
		}
		if room.Notes != "" {
			players += " — " + room.Notes
		}
		ui.Text(players).Style(
			s.Grow(1),
			s.MinWidth(0),
			s.FontSize(13),
			s.TextColor(theme.TextSecondary),
			s.SingleLine(true),
		)
		if room.Locked {
			ui.Text("Locked").Style(s.FontSize(11.5), s.TextColor(theme.Orange))
		}
		actionText := "Join"
		if room.Started {
			actionText = "Watch"
		}
		ui.Button(actionText).Style(s.Width(72)).OnClick(func() {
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

func (a *App) renderHostRoomModal() {
	ui.Dialog(a.HostOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(480),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(20),
			s.Gap(12),
		)

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("Host Room").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
			ui.Button("Close").OnClick(func() { a.HostOpen.Set(false) })
		})

		formRow("Duel Mode", func() {
			ui.Select(a.HostMode, []string{"Match (Bo3)", "Single (Bo1)", "Tag (2v2)"}).Style(s.Width(250))
		})
		formRow("Master Rule", func() {
			ui.Select(a.HostRule, []string{"MR5", "MR4", "MR3"}).Style(s.Width(250))
		})
		formRow("LP / Hand / Draw", func() {
			ui.Row().Style(s.Width(250), s.Gap(6)).Children(func() {
				ui.TextInput(a.HostLP).Placeholder("8000").Style(s.Grow(1), s.MinWidth(0))
				ui.TextInput(a.HostHand).Placeholder("5").Style(s.Width(54))
				ui.TextInput(a.HostDraw).Placeholder("1").Style(s.Width(54))
			})
		})
		formRow("Time Limit (s)", func() {
			ui.TextInput(a.HostTime).Placeholder("180").Style(s.Width(250))
		})
		formRow("Room Password", func() {
			ui.TextInput(a.HostPass).Placeholder("Optional password").Style(s.Width(250))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
			ui.Checkbox(a.HostNoCheck, "No Check Deck")
			ui.Checkbox(a.HostNoShuffle, "No Shuffle Deck")
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.HostOpen.Set(false) })
			ui.PrimaryButton("Create & Join").OnClick(func() {
				code := a.buildHostRoomCode()
				a.HostOpen.Set(false)
				a.CustomRoomPass.Set(code)
				a.joinSelectedServerRoom(code, "Host")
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
			s.Background(s.RGBA(5, 7, 12, 0.72)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(420),
				s.Background(theme.BgGlassDeep),
				s.BorderWidth(1.5),
				s.BorderColor(theme.BorderGold),
				s.Radius(10),
				s.Padding(20),
				s.Gap(12),
			).Children(func() {
				ui.Text("Direct IP / LAN Connect").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
				formRow("Host / IP", func() {
					ui.TextInput(a.DirectHost).Placeholder("127.0.0.1").Style(s.Width(220))
				})
				formRow("Port", func() {
					ui.TextInput(a.DirectPort).Placeholder("7911").Style(s.Width(220))
				})
				formRow("Room Password", func() {
					ui.TextInput(a.DirectPass).Placeholder("Optional").Style(s.Width(220))
				})
				formRow("SrvPro / Legacy Compat", func() {
					ui.Switch(a.DirectCompat, "")
				})
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Padding(6, 0, 0, 0)).Children(func() {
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
