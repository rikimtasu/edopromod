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
				ui.TextInput(a.CustomRoomPass).Placeholder("Room / Pass").Style(s.Width(170))
				ui.PrimaryButton("Join").OnClick(func() {
					a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom")
				})
				ui.Spacer()
				ui.TextInput(a.RoomFilter).Placeholder("Filter...").Style(s.Width(190))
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
