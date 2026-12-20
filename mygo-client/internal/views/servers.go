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
					ui.Text(a.T("servers.title")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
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
			ui.Text(a.T("servers.server")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.Shrink(0))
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
			ui.TextInput(a.SetNickname).Placeholder(a.T("servers.nickname")).Style(s.Width(116))
			ui.TextInput(a.CustomRoomPass).Placeholder(a.T("servers.room")).Style(s.Grow(1), s.MinWidth(72))
			ui.PrimaryButton(a.T("servers.join")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom")
			})
			ui.Button(a.T("servers.host")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.HostOpen.Set(true)
			})
			ui.Button(a.T("servers.direct_ip")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.DirectOpen.Set(true)
			})
			ui.Button(a.T("common.refresh")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
				a.RefreshRooms()
			})
			return
		}

		ui.TextInput(a.SetNickname).Placeholder(a.T("servers.nickname")).Style(s.Width(136))
		ui.TextInput(a.CustomRoomPass).Placeholder(a.T("servers.room_pass")).Style(s.Width(148))
		ui.PrimaryButton(a.T("servers.join")).OnClick(func() {
			a.joinSelectedServerRoom(a.CustomRoomPass.Get(), "Custom")
		})
		ui.Button(a.T("servers.host")).OnClick(func() {
			a.HostOpen.Set(true)
		})
		ui.Button(a.T("servers.direct_ip")).OnClick(func() {
			a.DirectOpen.Set(true)
		})
		ui.Spacer()
		ui.TextInput(a.RoomFilter).Placeholder(a.T("servers.filter")).Style(s.Width(168))
		ui.Checkbox(a.ShowStartedRoom, a.T("servers.started"))
		ui.Button(a.T("common.refresh")).OnClick(func() { a.RefreshRooms() })
	})
}

func (a *App) renderRoomsList(compact bool) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			if a.RoomsLoading.Get() {
				ui.Box().Style(s.Padding(theme.Sp5)).Children(func() {
					ui.Text(a.T("servers.loading")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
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
					ui.Text(a.T("servers.no_rooms")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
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

func (a *App) applyHostPreset(p data.RoomPreset) {
	if p.Mode != "" {
		a.HostMode.Set(p.Mode)
	}
	if p.Rule != "" {
		a.HostRule.Set(p.Rule)
	}
	if p.LP != "" {
		a.HostLP.Set(p.LP)
	}
	if p.Hand != "" {
		a.HostHand.Set(p.Hand)
	}
	if p.Draw != "" {
		a.HostDraw.Set(p.Draw)
	}
	if p.Time != "" {
		a.HostTime.Set(p.Time)
	}
	a.HostNoCheck.Set(p.NoCheck)
	a.HostNoShuffle.Set(p.NoShuffle)
	a.HostPass.Set(p.Password)
}

func (a *App) currentHostPreset(name string) data.RoomPreset {
	return data.RoomPreset{
		Name:      strings.TrimSpace(name),
		Mode:      a.HostMode.Get(),
		Rule:      a.HostRule.Get(),
		LP:        a.HostLP.Get(),
		Hand:      a.HostHand.Get(),
		Draw:      a.HostDraw.Get(),
		Time:      a.HostTime.Get(),
		NoCheck:   a.HostNoCheck.Get(),
		NoShuffle: a.HostNoShuffle.Get(),
		Password:  a.HostPass.Get(),
	}
}

func (a *App) renderHostRoomModal() {
	ui.Dynamic(func() {
		if !a.HostOpen.Get() {
			return
		}
		presets := a.HostPresets.Get()
		liveCode := a.buildHostRoomCode()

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
				s.MaxWidth(520),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(8),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("host.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Box().Style(
						s.Padding(2, 8),
						s.Radius(4),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
					).Children(func() {
						ui.Text(liveCode).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#3FA982")))
					})
				})

				// Quick-Host Presets strip (Built-in + User-saved custom profiles)
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(6),
					s.Padding(theme.Sp2),
					s.Gap(theme.Sp1),
				).Children(func() {
					ui.Text(a.T("host.presets")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
						for _, pr := range presets {
							item := pr
							active := data.BuildRoomCode(item) == liveCode
							bg := theme.ColorSurface
							fg := theme.InkSecondary
							bc := theme.ColorBorder
							if active {
								bg = theme.AccentSubtle
								fg = theme.ColorAccent
								bc = theme.ColorAccent
							}
							ui.Row().Style(
								s.Padding(3, 8),
								s.Radius(5),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Align(s.Center),
								s.Gap(4),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								a.applyHostPreset(item)
							}).Children(func() {
								ui.Text(item.Name).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
								if !item.BuiltIn {
									ui.Box().Style(s.Padding(0, 2), s.Cursor(s.CursorPointer)).OnClick(func() {
										if updated, err := data.DeleteCustomRoomPreset(a.Root, item.Name); err == nil {
											a.HostPresets.Set(updated)
											a.ShowToast(a.Tf("host.preset_deleted", item.Name))
										}
									}).Children(func() {
										ui.Text("×").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E06666")))
									})
								}
							})
						}
					})
				})

				formRow(a.T("host.duel_mode"), func() {
					ui.Select(a.HostMode, []string{"Match (Bo3)", "Single (Bo1)", "Tag (2v2)"}).Style(s.Width(210))
				})
				formRow(a.T("host.master_rule"), func() {
					ui.Select(a.HostRule, []string{"MR5", "MR4", "MR3"}).Style(s.Width(210))
				})
				formRow(a.T("host.starting_lp"), func() {
					ui.Select(a.HostLP, []string{"8000", "4000", "16000"}).Style(s.Width(210))
				})
				formRow(a.T("host.hand_draw_time"), func() {
					ui.Row().Style(s.Width(210), s.Gap(theme.Sp1)).Children(func() {
						ui.TextInput(a.HostHand).Placeholder("5").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.HostDraw).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
						ui.TextInput(a.HostTime).Placeholder("180").Style(s.Grow(1), s.MinWidth(0))
					})
				})
				formRow(a.T("host.deck_rules"), func() {
					ui.Row().Style(s.Gap(theme.Sp3)).Children(func() {
						ui.Checkbox(a.HostNoCheck, a.T("host.no_check"))
						ui.Checkbox(a.HostNoShuffle, a.T("host.no_shuffle"))
					})
				})
				formRow(a.T("host.password"), func() {
					ui.TextInput(a.HostPass).Placeholder(a.T("host.optional")).Style(s.Width(210))
				})

				// Save current configuration as a reusable preset
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2), s.Padding(theme.Sp1, 0, 0, 0)).Children(func() {
					ui.TextInput(a.HostPresetName).Placeholder(a.T("host.save_preset_hint")).Style(s.Grow(1))
					ui.Button(a.T("host.save_preset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						name := strings.TrimSpace(a.HostPresetName.Get())
						if name == "" {
							return
						}
						if updated, err := data.SaveCustomRoomPreset(a.Root, a.currentHostPreset(name)); err == nil {
							a.HostPresets.Set(updated)
							a.HostPresetName.Set("")
							a.ShowToast(a.Tf("host.preset_saved", name))
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2), s.Padding(theme.Sp1, 0, 0, 0)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() { a.HostOpen.Set(false) })
					ui.PrimaryButton(a.T("host.create_room")).OnClick(func() {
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
	return data.BuildRoomCode(a.currentHostPreset(""))
}

func (a *App) applyDirectEntry(e data.DirectServerEntry) {
	a.DirectHost.Set(e.Host)
	a.DirectPort.Set(strconv.Itoa(e.Port))
	a.DirectPass.Set(e.Pass)
	a.DirectCompat.Set(e.IsSrvPro)
}

func (a *App) currentDirectEntry(name string) data.DirectServerEntry {
	host := strings.TrimSpace(a.DirectHost.Get())
	if host == "" {
		host = "127.0.0.1"
	}
	port, err := strconv.Atoi(strings.TrimSpace(a.DirectPort.Get()))
	if err != nil || port <= 0 {
		port = 7911
	}
	return data.DirectServerEntry{
		Name:     strings.TrimSpace(name),
		Host:     host,
		Port:     port,
		Pass:     strings.TrimSpace(a.DirectPass.Get()),
		IsSrvPro: a.DirectCompat.Get(),
	}
}

func (a *App) connectDirectEntry(e data.DirectServerEntry) {
	if updated, err := data.RecordRecentDirectServer(a.Root, e); err == nil {
		a.DirectStore.Set(updated)
	}
	a.DirectOpen.Set(false)
	title := fmt.Sprintf("Direct · %s:%d", e.Host, e.Port)
	if e.Name != "" && e.Name != data.FormatDirectAddr(e.Host, e.Port) {
		title = e.Name
	}
	a.LaunchDuel(DuelLaunchConfig{
		Mode:       "online",
		Title:      title,
		Host:       e.Host,
		Port:       e.Port,
		Pass:       e.Pass,
		IsSrvPro:   e.IsSrvPro,
		PlayerDeck: a.CurrentDeck.Get(),
	})
}

func (a *App) renderDirectConnectModal() {
	ui.Dynamic(func() {
		if !a.DirectOpen.Get() {
			return
		}
		store := a.DirectStore.Get()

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
				s.MaxWidth(520),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(8),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("direct.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.DirectOpen.Set(false)
					})
				})

				// Saved Bookmarks & Recent Connections
				if len(store.Bookmarks) > 0 || len(store.Recents) > 0 {
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(190)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
							if len(store.Bookmarks) > 0 {
								ui.Column().Style(
									s.Width(s.Fill),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.ColorBorder),
									s.Radius(6),
									s.Padding(theme.Sp2),
									s.Gap(4),
								).Children(func() {
									ui.Text("★ " + a.T("direct.bookmarks")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
									for _, bm := range store.Bookmarks {
										item := bm
										ui.Row().Style(
											s.Width(s.Fill),
											s.Padding(4, 8),
											s.Radius(5),
											s.Background(theme.ColorSurface),
											s.BorderWidth(1),
											s.BorderColor(theme.ColorBorder),
											s.Align(s.Center),
											s.Justify(s.SpaceBetween),
											s.Gap(6),
											s.Cursor(s.CursorPointer),
										).OnClick(func() {
											a.applyDirectEntry(item)
										}).Children(func() {
											ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
												ui.Text(item.Name).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
												addr := data.FormatDirectAddr(item.Host, item.Port)
												if item.IsSrvPro {
													addr += " · SrvPro"
												}
												ui.Text(addr).Style(s.FontSize(10), s.TextColor(theme.InkMuted), s.SingleLine(true))
											})
											ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
												ui.Button(a.T("direct.join")).Style(s.Padding(2, 7), s.FontSize(theme.TypeXS)).OnClick(func() {
													a.applyDirectEntry(item)
													a.connectDirectEntry(item)
												})
												ui.Box().Style(s.Padding(2, 5), s.Cursor(s.CursorPointer)).OnClick(func() {
													if updated, err := data.DeleteDirectBookmark(a.Root, item.Name); err == nil {
														a.DirectStore.Set(updated)
														a.ShowToast(a.Tf("direct.bookmark_deleted", item.Name))
													}
												}).Children(func() {
													ui.Text("×").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E06666")))
												})
											})
										})
									}
								})
							}

							if len(store.Recents) > 0 {
								ui.Column().Style(
									s.Width(s.Fill),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.ColorBorder),
									s.Radius(6),
									s.Padding(theme.Sp2),
									s.Gap(4),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										ui.Text(a.T("direct.recents")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
										ui.Box().Style(s.Cursor(s.CursorPointer)).OnClick(func() {
											if updated, err := data.ClearRecentDirectServers(a.Root); err == nil {
												a.DirectStore.Set(updated)
											}
										}).Children(func() {
											ui.Text(a.T("direct.clear_recents")).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#E06666")))
										})
									})
									ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
										for _, rc := range store.Recents {
											item := rc
											ui.Box().Style(
												s.Padding(3, 8),
												s.Radius(5),
												s.Background(theme.ColorSurface),
												s.BorderWidth(1),
												s.BorderColor(theme.ColorBorder),
												s.Cursor(s.CursorPointer),
											).OnClick(func() {
												a.applyDirectEntry(item)
											}).Children(func() {
												ui.Text(data.FormatDirectAddr(item.Host, item.Port)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
											})
										}
									})
								})
							}
						})
					})
				}

				formRow(a.T("direct.host"), func() {
					ui.TextInput(a.DirectHost).Placeholder("127.0.0.1").Style(s.Width(210))
				})
				formRow(a.T("direct.port"), func() {
					ui.TextInput(a.DirectPort).Placeholder("7911").Style(s.Width(210))
				})
				formRow(a.T("host.password"), func() {
					ui.TextInput(a.DirectPass).Placeholder(a.T("host.optional")).Style(s.Width(210))
				})
				formRow(a.T("direct.srvpro"), func() {
					ui.Switch(a.DirectCompat, "")
				})

				// Save Bookmark row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.TextInput(a.DirectBookmarkName).Placeholder(a.T("direct.bookmark_hint")).Style(s.Grow(1))
					ui.Button("★ " + a.T("direct.save_bookmark")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						bmName := strings.TrimSpace(a.DirectBookmarkName.Get())
						entry := a.currentDirectEntry(bmName)
						if updated, err := data.SaveDirectBookmark(a.Root, entry); err == nil {
							a.DirectStore.Set(updated)
							a.DirectBookmarkName.Set("")
							a.ShowToast(a.Tf("direct.bookmark_saved", entry.Name))
						}
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2), s.Padding(theme.Sp1, 0, 0, 0)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() { a.DirectOpen.Set(false) })
					ui.PrimaryButton(a.T("direct.connect")).OnClick(func() {
						a.connectDirectEntry(a.currentDirectEntry(""))
					})
				})
			})
		})
	})
}
