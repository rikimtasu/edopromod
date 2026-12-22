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
									s.Hover(s.Background(theme.ColorSurfaceHover)),
								).OnClick(func() {
									a.SelectedServer.Set(idx)
									a.RefreshRooms()
								}).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(56), s.Background(borderL), s.Shrink(0))
									pingText := "..."
									pingCol := theme.InkMuted
									dotCol := theme.InkMuted
									if srv.Online && srv.PingMs >= 0 {
										pingText = fmt.Sprintf("%dms", srv.PingMs)
										dotCol = theme.StatusEmerald
										if srv.PingMs < 100 {
											pingCol = theme.StatusEmerald
										} else if srv.PingMs < 200 {
											pingCol = theme.ColorAccent
										} else {
											pingCol = theme.InkSecondary
										}
									} else if srv.PingMs < 0 {
										pingText = "Offline"
										pingCol = theme.StatusCrimson
										dotCol = theme.StatusCrimson
									}
									ui.Row().Style(
										s.Grow(1),
										s.MinWidth(0),
										s.Padding(theme.Sp2, theme.Sp3),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(theme.Sp2),
									).Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
											ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
												ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dotCol), s.Shrink(0))
												ui.Text(srv.Name).Style(
													s.FontSize(theme.TypeSM),
													s.FontWeight(s.Semibold),
													s.TextColor(nameColor),
													s.SingleLine(true),
												)
											})
											ui.Text(fmt.Sprintf("%s:%d", srv.Address, srv.DuelPort)).Style(
												s.FontSize(theme.TypeXS),
												s.TextColor(theme.InkMuted),
												s.SingleLine(true),
											)
										})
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

func (a *App) selectedServerConfig() (data.ServerConfig, bool) {
	srvs := a.Servers.Get()
	idx := a.SelectedServer.Get()
	if idx < 0 || idx >= len(srvs) {
		return data.ServerConfig{}, false
	}
	return srvs[idx], true
}

func (a *App) renderRoomsToolbar(compact bool) {
	padH := theme.Sp4
	if compact {
		padH = theme.Sp3
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Shrink(0),
		s.Background(theme.ColorSurface),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Gap(0),
	).Children(func() {
		// Row 1: Nickname, SrvPro quick-join (when SrvPro server selected), Host, Direct IP, Refresh
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(theme.Sp2, padH),
			s.Wrap(true),
			s.Align(s.Center),
			s.Gap(theme.Sp2),
		).Children(func() {
			if compact {
				ui.TextInput(a.SetNickname).Placeholder(a.T("servers.nickname")).Style(s.Width(116))
				ui.Dynamic(func() {
					if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() {
						ui.TextInput(a.CustomRoomPass).Placeholder(a.T("servers.room")).Style(s.Grow(1), s.MinWidth(72))
						ui.PrimaryButton(a.T("servers.join")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
							a.joinSelectedServerRoom(0, a.CustomRoomPass.Get(), "Custom")
						})
					}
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

			ui.TextInput(a.SetNickname).Placeholder(a.T("servers.nickname")).Style(s.Width(148))
			ui.Dynamic(func() {
				if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() {
					ui.TextInput(a.CustomRoomPass).Placeholder(a.T("servers.room_pass")).Style(s.Width(136))
					ui.PrimaryButton(a.T("servers.join")).OnClick(func() {
						a.joinSelectedServerRoom(0, a.CustomRoomPass.Get(), "Custom")
					})
				}
			})
			ui.Button(a.T("servers.host")).OnClick(func() {
				a.HostOpen.Set(true)
			})
			ui.Button(a.T("servers.direct_ip")).OnClick(func() {
				a.DirectOpen.Set(true)
			})
			ui.Spacer()
			ui.TextInput(a.RoomFilter).Placeholder(a.T("servers.filter")).Style(s.Width(180))
			ui.Button(a.T("common.refresh")).OnClick(func() { a.RefreshRooms() })
		})

		// Row 2: Vanilla EDOPro Filter Bar (Allowed Cards, Forbidden List, Relay, Show locked/started rooms)
		if !compact {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(theme.Sp1, padH, theme.Sp2, padH),
				s.Wrap(true),
				s.Align(s.Center),
				s.Gap(theme.Sp2),
			).Children(func() {
				allowedOpts := []string{"All Cards", "OCG", "TCG", "OCG/TCG", "Prerelease", "Anything goes"}
				ui.Select(a.RoomAllowedFilter, allowedOpts).Style(s.Width(144))

				ui.Dynamic(func() {
					banOpts := []string{"All Banlists", "N/A"}
					seen := map[string]bool{"All Banlists": true, "N/A": true}
					for _, bn := range a.BanlistNames.Get() {
						if bn == "N/A (Unlimited)" || seen[bn] {
							continue
						}
						seen[bn] = true
						banOpts = append(banOpts, bn)
					}
					ui.Select(a.RoomBanlistFilter, banOpts).Style(s.Width(176))
				})

				ui.Dynamic(func() {
					active := a.RoomRelayOnly.Get()
					bg := theme.ColorCanvas
					bc := theme.ColorBorder
					fg := theme.InkSecondary
					if active {
						bg = theme.AccentSubtle
						bc = theme.ColorAccent
						fg = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(4, 10),
						s.Radius(5),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(bc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.RoomRelayOnly.Set(!active)
					}).Children(func() {
						ui.Text(a.T("servers.relay")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				})

				ui.Checkbox(a.ShowLockedRoom, a.T("servers.locked"))
				ui.Checkbox(a.ShowStartedRoom, a.T("servers.started"))
			})
		}
	})
}

func (a *App) renderRoomsList(compact bool) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
		// Sticky Vanilla EDOPro Column Headers (desktop)
		if !compact {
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
				hdrStyle := []s.Attr{s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.SingleLine(true)}
				ui.Box().Style(s.Width(20), s.Shrink(0))
				ui.Text(a.T("servers.col_allowed")).Style(append([]s.Attr{s.Width(104), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_mode")).Style(append([]s.Attr{s.Width(164), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_rule")).Style(append([]s.Attr{s.Width(76), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_banlist")).Style(append([]s.Attr{s.Width(132), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_players")).Style(append([]s.Attr{s.Grow(1), s.MinWidth(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_notes")).Style(append([]s.Attr{s.Grow(1), s.MinWidth(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_status")).Style(append([]s.Attr{s.Width(58), s.Shrink(0)}, hdrStyle...)...)
				ui.Box().Style(s.Width(64), s.Shrink(0))
			})
		}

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
				showLocked := a.ShowLockedRoom.Get()
				allowedFilter := a.RoomAllowedFilter.Get()
				banlistFilter := a.RoomBanlistFilter.Get()
				relayOnly := a.RoomRelayOnly.Get()

				var filtered []data.RoomInfo
				for _, rm := range rooms {
					if rm.Locked && !showLocked {
						continue
					}
					if rm.Started && !showStarted {
						continue
					}
					if relayOnly && !rm.IsRelay {
						continue
					}
					if allowedFilter != "" && allowedFilter != "All Cards" && !strings.EqualFold(rm.AllowedCards, allowedFilter) {
						continue
					}
					if banlistFilter != "" && banlistFilter != "All Banlists" && !strings.EqualFold(rm.Banlist, banlistFilter) {
						continue
					}
					if q != "" {
						hay := strings.ToLower(rm.Name + " " + rm.Players + " " + rm.Banlist + " " + rm.Notes + " " + rm.Mode + " " + rm.Rule + " " + rm.AllowedCards)
						if !strings.Contains(hay, q) {
							continue
						}
					}
					filtered = append(filtered, rm)
				}

				if len(filtered) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp6), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Icon(theme.IconGlobe).Style(s.Width(26), s.Height(26), s.TextColor(theme.InkMuted))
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
	})
}

func (a *App) renderRoomRow(room data.RoomInfo, compact bool) {
	onJoin := func() {
		a.joinRoomInfo(room)
	}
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
				title := room.Mode + " · " + room.Rule
				if room.Locked {
					title = "🔒 " + title
				}
				ui.Text(title).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
				meta := fmt.Sprintf("%s · %s", room.AllowedCards, room.Banlist)
				if room.Players != "" {
					meta = room.Players + " · " + room.Banlist
				}
				ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
			})
			btnText := a.T("servers.join")
			if room.Started {
				btnText = a.T("replays.watch")
			}
			ui.Button(btnText).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(onJoin)
		})
		return
	}

	// Match vanilla EDOPro row color semantics: Started = dimmed, Custom = accent highlight, Normal MR5 = primary ink
	primaryCol := theme.ColorInk
	secondaryCol := theme.InkSecondary
	ruleCol := theme.ColorInk
	banCol := theme.ColorAccent
	statusCol := theme.StatusEmerald
	if room.Started {
		primaryCol = theme.InkMuted
		secondaryCol = theme.InkMuted
		ruleCol = theme.InkMuted
		banCol = theme.InkMuted
		statusCol = theme.InkMuted
	} else if room.IsCustom {
		ruleCol = theme.ColorAccent
		primaryCol = theme.ColorAccent
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.ColorBorder),
		s.Padding(theme.Sp2, theme.Sp3),
		s.Align(s.Center),
		s.Gap(theme.Sp2),
		s.Hover(s.Background(theme.ColorSurfaceHover)),
	).Children(func() {
		lockTxt := ""
		if room.Locked {
			lockTxt = "🔒"
		}
		ui.Text(lockTxt).Style(s.Width(20), s.Shrink(0), s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent), s.TextAlign(s.Center))
		ui.Text(room.AllowedCards).Style(s.Width(104), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(secondaryCol), s.SingleLine(true))
		ui.Text(room.Mode).Style(s.Width(164), s.Shrink(0), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(primaryCol), s.SingleLine(true))
		ui.Text(room.Rule).Style(s.Width(76), s.Shrink(0), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(ruleCol), s.SingleLine(true))
		ui.Text(room.Banlist).Style(s.Width(132), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(banCol), s.SingleLine(true))

		players := room.Players
		if players == "" {
			players = room.Name
		}
		ui.Text(players).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(secondaryCol), s.SingleLine(true))
		ui.Text(room.Notes).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.SingleLine(true))
		ui.Text(room.Status).Style(s.Width(58), s.Shrink(0), s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(statusCol), s.SingleLine(true))

		btnText := a.T("servers.join")
		if room.Started {
			btnText = a.T("replays.watch")
		}
		ui.Button(btnText).Style(s.Width(64), s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(onJoin)
	})
}

func (a *App) joinRoomInfo(room data.RoomInfo) {
	srv, ok := a.selectedServerConfig()
	if !ok {
		return
	}
	if room.Locked && !room.IsPreset {
		cp := room
		a.LockedRoomTarget.Set(&cp)
		a.LockedRoomPass.Set("")
		a.LockedRoomOpen.Set(true)
		return
	}
	if srv.IsSrvPro() {
		a.joinSelectedServerRoom(0, room.Pass, room.Mode)
		return
	}
	// Vanilla EDOPro server: join by numeric roomid (GameID) with empty password for unlocked rooms.
	a.joinSelectedServerRoom(room.NumericID, "", room.Mode)
}

func (a *App) joinSelectedServerRoom(gameID uint32, pass, label string) {
	a.launchSelectedServerRoom(gameID, pass, label, nil)
}

func (a *App) launchSelectedServerRoom(gameID uint32, pass, label string, createRoom *data.RoomPreset) {
	srv, ok := a.selectedServerConfig()
	if !ok {
		return
	}
	a.LaunchDuel(DuelLaunchConfig{
		Mode:          "online",
		Title:         srv.Name + " · " + label,
		Host:          srv.ConnectHost(),
		Port:          srv.DuelPort,
		GameID:        gameID,
		Pass:          pass,
		IsSrvPro:      srv.IsSrvPro(),
		SrvProVersion: srv.SrvProVersion,
		CreateRoom:    createRoom,
		PlayerName:    a.SetNickname.Get(),
		PlayerDeck:    a.CurrentDeck.Get(),
	})
}

func (a *App) renderLockedRoomModal() {
	ui.Dynamic(func() {
		if !a.LockedRoomOpen.Get() {
			return
		}
		rm := a.LockedRoomTarget.Get()
		if rm == nil {
			return
		}
		room := *rm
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
				s.MaxWidth(380),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.AccentBorder),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
				s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)}),
			).Children(func() {
				ui.Text("🔒 "+a.T("servers.locked_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				if room.Players != "" {
					ui.Text(room.Mode+" · "+room.Players).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
				}
				ui.TextInput(a.LockedRoomPass).Placeholder(a.T("servers.locked_hint")).Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() {
						a.LockedRoomOpen.Set(false)
					})
					ui.PrimaryButton(a.T("servers.join")).OnClick(func() {
						pw := strings.TrimSpace(a.LockedRoomPass.Get())
						if pw == "" {
							return
						}
						a.LockedRoomOpen.Set(false)
						if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() && room.ID != "" {
							a.joinSelectedServerRoom(0, room.ID+"$"+pw, room.Mode)
							return
						}
						a.joinSelectedServerRoom(room.NumericID, pw, room.Mode)
					})
				})
			})
		})
	})
}

func (a *App) applyHostPreset(p data.RoomPreset) {
	if p.Banlist != "" {
		a.HostBanlist.Set(p.Banlist)
	}
	if p.AllowedCards != "" {
		a.HostAllowedCards.Set(p.AllowedCards)
	} else {
		a.HostAllowedCards.Set("OCG/TCG")
	}
	if p.Mode != "" {
		a.lastHostMode = p.Mode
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
	if p.Team1 != "" {
		a.HostTeam1.Set(p.Team1)
	} else if p.Mode == "Tag (2v2)" || p.Mode == "Relay" {
		a.HostTeam1.Set("2")
	} else {
		a.HostTeam1.Set("1")
	}
	if p.Team2 != "" {
		a.HostTeam2.Set(p.Team2)
	} else if p.Mode == "Tag (2v2)" || p.Mode == "Relay" {
		a.HostTeam2.Set("2")
	} else {
		a.HostTeam2.Set("1")
	}
	if p.BestOf != "" {
		a.HostBestOf.Set(p.BestOf)
	} else if p.Mode == "Match (Bo3)" {
		a.HostBestOf.Set("3")
	} else {
		a.HostBestOf.Set("1")
	}
	a.HostRelay.Set(p.Relay || p.Mode == "Relay")
	a.HostNoCheck.Set(p.NoCheck)
	a.HostNoCheckSize.Set(p.NoCheckSize)
	a.HostNoShuffle.Set(p.NoShuffle)
	a.HostMainMin.Set(defaultStr(p.MainMin, "40"))
	a.HostMainMax.Set(defaultStr(p.MainMax, "60"))
	a.HostExtraMin.Set(defaultStr(p.ExtraMin, "0"))
	a.HostExtraMax.Set(defaultStr(p.ExtraMax, "15"))
	a.HostSideMin.Set(defaultStr(p.SideMin, "0"))
	a.HostSideMax.Set(defaultStr(p.SideMax, "15"))
	a.HostNotes.Set(p.Notes)
	a.HostPass.Set(p.Password)
}

func defaultStr(val, fallback string) string {
	if strings.TrimSpace(val) == "" {
		return fallback
	}
	return val
}

func (a *App) currentHostPreset(name string) data.RoomPreset {
	banlistName := strings.TrimSpace(a.HostBanlist.Get())
	var banlistHash uint32
	if db := a.GetDB(); db != nil && banlistName != "" {
		if bl := db.BanlistByName(banlistName); bl != nil {
			banlistHash = bl.Hash
		}
	}
	return data.RoomPreset{
		Name:         strings.TrimSpace(name),
		Banlist:      banlistName,
		BanlistHash:  banlistHash,
		AllowedCards: a.HostAllowedCards.Get(),
		Mode:         a.HostMode.Get(),
		Rule:         a.HostRule.Get(),
		LP:           a.HostLP.Get(),
		Hand:         a.HostHand.Get(),
		Draw:         a.HostDraw.Get(),
		Time:         a.HostTime.Get(),
		Team1:        a.HostTeam1.Get(),
		Team2:        a.HostTeam2.Get(),
		BestOf:       a.HostBestOf.Get(),
		Relay:        a.HostRelay.Get(),
		NoCheck:      a.HostNoCheck.Get(),
		NoCheckSize:  a.HostNoCheckSize.Get(),
		NoShuffle:    a.HostNoShuffle.Get(),
		MainMin:      a.HostMainMin.Get(),
		MainMax:      a.HostMainMax.Get(),
		ExtraMin:     a.HostExtraMin.Get(),
		ExtraMax:     a.HostExtraMax.Get(),
		SideMin:      a.HostSideMin.Get(),
		SideMax:      a.HostSideMax.Get(),
		Notes:        a.HostNotes.Get(),
		Password:     a.HostPass.Get(),
	}
}

func (a *App) renderHostRoomModal() {
	ui.Dynamic(func() {
		if !a.HostOpen.Get() {
			return
		}
		presets := a.HostPresets.Get()
		liveCode := a.buildHostRoomCode()
		compact := a.isCompact()
		ctrlW := s.Width(240)
		if compact {
			ctrlW = s.Width(s.Fill)
		}

		// Sync Team1/Team2/BestOf/Relay defaults only when the user switches Duel Mode directly
		if mode := a.HostMode.Get(); mode != a.lastHostMode {
			a.lastHostMode = mode
			switch mode {
			case "Single (Bo1)":
				a.HostTeam1.Set("1")
				a.HostTeam2.Set("1")
				a.HostBestOf.Set("1")
				a.HostRelay.Set(false)
			case "Match (Bo3)":
				a.HostTeam1.Set("1")
				a.HostTeam2.Set("1")
				a.HostBestOf.Set("3")
				a.HostRelay.Set(false)
			case "Tag (2v2)":
				a.HostTeam1.Set("2")
				a.HostTeam2.Set("2")
				a.HostBestOf.Set("1")
				a.HostRelay.Set(false)
			case "Relay":
				a.HostTeam1.Set("2")
				a.HostTeam2.Set("2")
				a.HostBestOf.Set("1")
				a.HostRelay.Set(true)
			}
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
				s.MaxWidth(580),
				s.MaxHeight(780),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.AccentBorder),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
				s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)}),
			).Children(func() {
				// Modal Header
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(0, 0, theme.Sp3, 0),
					s.Gap(theme.Sp2),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
						ui.Text(a.T("host.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					ui.Box().Style(
						s.Padding(2, 8),
						s.Radius(4),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
					).Children(func() {
						ui.Text(liveCode).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.StatusEmerald))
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
					s.Shrink(0),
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
								s.Hover(s.BorderColor(theme.ColorAccent)),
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
										ui.Text("×").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.StatusCrimson))
									})
								}
							})
						}
					})
				})

				// Scrollable Room Configuration Form
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3), s.Padding(0, theme.Sp1, 0, 0)).Children(func() {
						formRow(a.T("host.banlist"), func() {
							ui.Dynamic(func() {
								lists := a.BanlistNames.Get()
								if len(lists) == 0 {
									lists = []string{"N/A (Unlimited)"}
								}
								ui.Select(a.HostBanlist, lists).Style(ctrlW)
							})
						})
						formRow(a.T("host.allowed_cards"), func() {
							ui.Select(a.HostAllowedCards, data.AllowedCardsOptions()).Style(ctrlW)
						})
						formRow(a.T("host.duel_mode"), func() {
							ui.Select(a.HostMode, []string{"Match (Bo3)", "Single (Bo1)", "Tag (2v2)", "Relay"}).Style(ctrlW)
						})
						formRow(a.T("host.master_rule"), func() {
							ui.Select(a.HostRule, data.MasterRuleOptions()).Style(ctrlW)
						})
						formRow(a.T("host.starting_lp"), func() {
							ui.Combobox(a.HostLP, []string{"8000", "4000", "16000"}).Placeholder("8000").Style(ctrlW)
						})
						formRow(a.T("host.hand_draw_time"), func() {
							ui.Row().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
								ui.TextInput(a.HostHand).Placeholder("5").Style(s.Grow(1), s.MinWidth(0))
								ui.TextInput(a.HostDraw).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
								ui.TextInput(a.HostTime).Placeholder("180").Style(s.Grow(1), s.MinWidth(0))
							})
						})
						formRow(a.T("host.teams_bestof"), func() {
							ui.Row().Style(ctrlW, s.Gap(theme.Sp1), s.Align(s.Center)).Children(func() {
								ui.TextInput(a.HostTeam1).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
								ui.TextInput(a.HostTeam2).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
								ui.TextInput(a.HostBestOf).Placeholder("3").Style(s.Grow(1), s.MinWidth(0))
								ui.Checkbox(a.HostRelay, a.T("host.relay"))
							})
						})
						formRow(a.T("host.deck_rules"), func() {
							ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp3)).Children(func() {
								ui.Checkbox(a.HostNoCheck, a.T("host.no_check"))
								ui.Checkbox(a.HostNoCheckSize, a.T("host.no_check_size"))
								ui.Checkbox(a.HostNoShuffle, a.T("host.no_shuffle"))
							})
						})
						ui.Dynamic(func() {
							if a.HostNoCheckSize.Get() {
								return
							}
							formRow(a.T("host.deck_sizes"), func() {
								ui.Column().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
										ui.Text("Main").Style(s.Width(38), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.TextInput(a.HostMainMin).Placeholder("40").Style(s.Grow(1), s.MinWidth(0))
										ui.Text("–").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										ui.TextInput(a.HostMainMax).Placeholder("60").Style(s.Grow(1), s.MinWidth(0))
									})
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
										ui.Text("Extra").Style(s.Width(38), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.TextInput(a.HostExtraMin).Placeholder("0").Style(s.Grow(1), s.MinWidth(0))
										ui.Text("–").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										ui.TextInput(a.HostExtraMax).Placeholder("15").Style(s.Grow(1), s.MinWidth(0))
									})
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
										ui.Text("Side").Style(s.Width(38), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.TextInput(a.HostSideMin).Placeholder("0").Style(s.Grow(1), s.MinWidth(0))
										ui.Text("–").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										ui.TextInput(a.HostSideMax).Placeholder("15").Style(s.Grow(1), s.MinWidth(0))
									})
								})
							})
						})
						formRow(a.T("host.notes"), func() {
							ui.TextInput(a.HostNotes).Placeholder(a.T("host.notes_hint")).Style(ctrlW)
						})
						formRow(a.T("host.password"), func() {
							ui.TextInput(a.HostPass).Placeholder(a.T("host.optional")).Style(ctrlW)
						})
					})
				})

				// Save current configuration as a reusable preset
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(theme.Sp2),
					s.BorderWidth(1, 0, 0, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(theme.Sp3, 0, 0, 0),
					s.Shrink(0),
				).Children(func() {
					ui.TextInput(a.HostPresetName).Placeholder(a.T("host.save_preset_hint")).Style(s.Grow(1))
					ui.Button(a.T("host.save_preset")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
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

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2), s.Shrink(0)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() { a.HostOpen.Set(false) })
					ui.PrimaryButton(a.T("host.create_room")).OnClick(func() {
						preset := a.currentHostPreset("")
						a.HostOpen.Set(false)
						if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() {
							passCode := data.BuildRoomCode(preset)
							a.CustomRoomPass.Set(passCode)
							a.joinSelectedServerRoom(0, passCode, "Host "+a.HostMode.Get())
							return
						}
						a.launchSelectedServerRoom(0, preset.Password, "Host "+a.HostMode.Get(), &preset)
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
									ui.Text("★ "+a.T("direct.bookmarks")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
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
					ui.Button("★ "+a.T("direct.save_bookmark")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
