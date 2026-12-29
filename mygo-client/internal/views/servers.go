package views

import (
	"fmt"
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderServers() {
	ui.Dynamic(func() {
		compact := workspaceWidth() < 980
		if compact {
			// Mobile 390px: Server selector strip on top + Quick Match + wrapped toolbar + clean 2-line room cards
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.NeosGlass), s.Gap(0)).Children(func() {
				a.renderCompactServerBar()
				a.renderQuickMatchBar(true)
				a.renderRoomsToolbar(true)
				a.renderRoomsList(true)
			})
			return
		}

		// Desktop 1440px: 274px Server Rail + Rooms Workspace
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(4, 10, 10), s.Gap(8)).Children(func() {
			ui.Column().Style(
				s.Width(274),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Background(theme.ColorSurface),
				s.Radius(4), s.Overflow(s.Clip),
				s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
				s.Gap(0),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintSimPanel(p, r, theme.ColorAccent)
			}).Children(func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.Padding(theme.Sp2, theme.Sp3),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Background(theme.BgInput),
				).Children(func() {
					ui.Text(strings.ToUpper(a.T("servers.title"))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.LetterSpacing(1.0), s.TextColor(theme.ColorAccentBright))
				})
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						srvs := a.Servers.Get()
						sel := a.SelectedServer.Get()
						ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp2), s.Gap(4)).Children(func() {
							for i, sv := range srvs {
								idx := i
								srv := sv
								active := idx == sel
								bg := s.Transparent
								bc := s.Transparent
								nameColor := theme.ColorInk
								if active {
									bg = theme.AccentSubtle
									bc = theme.AccentBorder
									nameColor = theme.ColorAccentBright
								}
								ui.Row().Style(
									s.Width(s.Fill),
									s.Background(bg),
									s.BorderWidth(1, 1, 1, func() float32 {
										if active {
											return 3
										}
										return 1
									}()),
									s.BorderColor(bc),
									s.Radius(3),
									s.Padding(7, 9),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(theme.Sp2),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(func() s.Color {
										if active {
											return theme.AccentSubtle
										}
										return theme.ColorSurfaceRaised.Alpha(0.65)
									}())),
								).OnClick(func() {
									a.SelectedServer.Set(idx)
									a.CustomRoomPass.Set(data.DefaultRoomCodeForServer(srv))
									a.RefreshRooms()
								}).Children(func() {
									pingText := "···"
									pingCol := theme.InkMuted
									dotCol := theme.InkMuted
									if srv.Online && srv.PingMs >= 0 {
										pingText = fmt.Sprintf("%dms", srv.PingMs)
										dotCol = theme.StatusEmerald
										if srv.PingMs < 100 {
											pingCol = theme.StatusEmerald
										} else if srv.PingMs < 200 {
											pingCol = theme.ColorAccentBright
										} else {
											pingCol = theme.InkSecondary
										}
									} else if srv.PingMs < 0 {
										pingText = "Offline"
										pingCol = theme.StatusCrimson
										dotCol = theme.StatusCrimson
									}
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
											ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dotCol), s.Shrink(0))
											ui.Text(srv.Name).Style(
												s.FontSize(theme.TypeSM),
												s.FontWeight(s.Semibold),
												s.TextColor(nameColor),
												s.MaxLines(2),
											)
										})
										ui.Text(fmt.Sprintf("%s:%d", srv.Address, srv.DuelPort)).Style(
											s.Font(theme.UIFontMono),
											s.FontSize(11),
											s.TextColor(theme.InkMuted),
											s.SingleLine(true),
										)
									})
									ui.Box().Style(
										s.Padding(2, 6),
										s.Radius(5),
										s.Background(theme.ColorCanvas.Alpha(0.65)),
										s.Shrink(0),
									).Children(func() {
										ui.Text(pingText).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pingCol))
									})
								})
							}
						})
					})
				})
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0),
				s.Background(theme.ColorSurface), s.Radius(4), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(theme.ColorBorder)).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintSimPanel(p, r, theme.ColorSecondary)
			}).Children(func() {
				a.renderQuickMatchBar(false)
				a.renderRoomsToolbar(false)
				a.renderRoomsList(workspaceWidth() < 1224)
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
					a.CustomRoomPass.Set(data.DefaultRoomCodeForServer(sv))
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
			if sel >= 0 && sel < len(srvs) {
				srv := srvs[sel]
				if srv.Online {
					ui.Text(fmt.Sprintf("%d ms", srv.PingMs)).Style(s.FontSize(12), s.TextColor(theme.StatusEmerald))
				} else if srv.PingMs < 0 {
					ui.Text(a.T("servers.offline")).Style(s.FontSize(12), s.TextColor(theme.StatusCrimson))
				}
			}
		})
	})
}

const (
	onlineCoreAuto = "Auto (Server)"
	onlineCoreYGO  = "Fluorohydride (YGOPro)"
	onlineCoreEDO  = "EDOPro (ocgcore64)"
)

func onlineCoreOptions() []string {
	return []string{onlineCoreAuto, onlineCoreYGO, onlineCoreEDO}
}

func onlineCoreLabel(raw string) string {
	switch data.NormalizeOnlineCore(raw) {
	case "edopro":
		return onlineCoreEDO
	case "ygopro":
		return onlineCoreYGO
	default:
		return onlineCoreAuto
	}
}

func onlineCoreConfigKey(label string) string {
	return data.NormalizeOnlineCore(label)
}

func (a *App) onlineCoreKind(isSrvPro bool) duel.CoreKind {
	if a != nil && a.OnlineCore != nil {
		switch data.NormalizeOnlineCore(a.OnlineCore.Get()) {
		case "edopro":
			return duel.CoreEDOPro
		case "ygopro":
			return duel.CoreYGOPro
		}
	}
	return duel.ServerCore(isSrvPro)
}

func (a *App) serverDB() *data.CardDB {
	srv, _ := a.selectedServerConfig()
	return a.GetDBForProfile(a.onlineCoreKind(srv.IsSrvPro()).DBProfile())
}

func (a *App) serverBanlists() []string {
	_ = a.DBReady.Get()
	if db := a.serverDB(); db != nil && len(db.BanlistNames) > 0 {
		return db.BanlistNames
	}
	return a.BanlistNames.Get()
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
					if srv, ok := a.selectedServerConfig(); ok && srv.SupportsRoomCodeBar() {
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
					a.refreshSelectedServer()
				})
				ui.Button(a.T("servers.filters")).Style(s.Padding(4, 8), s.FontSize(theme.TypeSM)).OnClick(func() { a.RoomFiltersOpen.Set(!a.RoomFiltersOpen.Get()) })
				return
			}

			ui.TextInput(a.SetNickname).Placeholder(a.T("servers.nickname")).Style(s.Width(148))
			ui.Dynamic(func() {
				if srv, ok := a.selectedServerConfig(); ok && srv.SupportsRoomCodeBar() {
					ui.TextInput(a.CustomRoomPass).Placeholder(a.T("servers.room_pass")).Style(s.Width(164))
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
			ui.Button(a.T("common.refresh")).OnClick(a.refreshSelectedServer)
		})

		// Server-Scoped Room-Code Preset Builder (only shown on servers that support password room codes)
		ui.Dynamic(func() {
			if compact && !a.RoomFiltersOpen.Get() {
				return
			}
			srv, ok := a.selectedServerConfig()
			if !ok || !srv.SupportsRoomCodeBar() {
				return
			}
			label, chips := data.RoomCodeChipsForServer(srv)
			if len(chips) == 0 {
				return
			}
			curPass := a.CustomRoomPass.Get()
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(2, padH, theme.Sp1, padH),
				s.Wrap(true),
				s.Align(s.Center),
				s.Gap(6),
			).Children(func() {
				ui.Text(label+":").Style(
					s.FontSize(theme.TypeXS),
					s.FontWeight(s.Semibold),
					s.TextColor(theme.InkMuted),
					s.Shrink(0),
				)
				for _, ch := range chips {
					chip := ch
					active := data.HasRoomCode(curPass, chip.Code)
					bg := theme.ColorCanvas
					bc := theme.ColorBorder
					fg := theme.InkSecondary
					if active {
						bg = theme.AccentSubtle
						bc = theme.ColorAccent
						fg = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(2, 8),
						s.Radius(4),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(bc),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
					).OnClick(func() {
						a.CustomRoomPass.Set(data.ToggleRoomCode(a.CustomRoomPass.Get(), chip.Code))
					}).Children(func() {
						ui.Text(chip.Code+" · "+chip.Label).Style(
							s.FontSize(theme.TypeXS),
							s.FontWeight(s.Semibold),
							s.TextColor(fg),
						)
					})
				}
				if strings.TrimSpace(curPass) != "" {
					ui.Box().Style(
						s.Padding(2, 8),
						s.Radius(4),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.ColorSurfaceHover)),
					).OnClick(func() {
						a.CustomRoomPass.Set("")
					}).Children(func() {
						ui.Text(a.T("common.clear")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
					})
				}
			})
		})

		// Row 2: Vanilla EDOPro Filter Bar (Allowed Cards, Forbidden List, Relay, Show locked/started rooms)
		ui.Dynamic(func() {
			if compact && !a.RoomFiltersOpen.Get() {
				return
			}
			if compact {
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, padH)).Children(func() { ui.TextInput(a.RoomFilter).Placeholder(a.T("servers.filter")).Style(s.Width(s.Fill)) })
			}
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(2, padH, theme.Sp1, padH),
				s.Wrap(true),
				s.Align(s.Center),
				s.Gap(theme.Sp2),
			).Children(func() {
				allowedOpts := []string{"All Cards", "OCG", "TCG", "OCG/TCG", "Prerelease", "Anything goes"}
				ui.Select(a.RoomAllowedFilter, allowedOpts).Style(s.Width(144))

				ui.Dynamic(func() {
					banOpts := []string{"All Banlists", "N/A"}
					seen := map[string]bool{"All Banlists": true, "N/A": true}
					for _, bn := range a.serverBanlists() {
						if bn == "N/A (Unlimited)" || seen[bn] {
							continue
						}
						seen[bn] = true
						banOpts = append(banOpts, bn)
					}
					ui.Select(a.RoomBanlistFilter, banOpts).Style(s.Width(176))
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Tooltip(a.T("servers.core_override_hint")).Children(func() {
					ui.Text(a.T("servers.core")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary), s.Shrink(0))
					ui.Select(a.OnlineCore, onlineCoreOptions()).Style(s.Width(176))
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
		})
	})
}

func (a *App) renderRoomsList(compact bool) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
		ui.Dynamic(func() {
			if a.RoomsLoading.Get() || a.RoomError.Get() != "" {
				return
			}
			source := a.RoomSource.Get()
			if source == "" {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.Padding(8, 14), s.Background(theme.ColorCanvas), s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Icon(theme.IconGlobe).Style(s.Width(14), s.Height(14), s.TextColor(theme.ColorAccent))
				ui.Text(source).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkSecondary))
			})
		})
		// Sticky Vanilla EDOPro Column Headers (desktop)
		if !compact {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Background(theme.ColorSurface),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.ColorBorder),
				s.Padding(theme.Sp1, theme.Sp3),
				s.Align(s.Center),
				s.Gap(theme.Sp2),
			).Children(func() {
				hdrStyle := []s.Attr{s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.SingleLine(true)}
				ui.Box().Style(s.Width(20), s.Shrink(0))
				ui.Text(a.T("servers.col_allowed")).Style(append([]s.Attr{s.Width(104), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_mode")).Style(append([]s.Attr{s.Width(164), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_rule")).Style(append([]s.Attr{s.Width(76), s.Shrink(0)}, hdrStyle...)...)
				ui.Text(a.T("servers.col_banlist")).Style(append([]s.Attr{s.Width(132), s.Shrink(0)}, hdrStyle...)...)
				ui.Dynamic(func() {
					label := a.T("servers.col_players")
					if rooms := a.Rooms.Get(); len(rooms) > 0 && rooms[0].IsPreset {
						label = "Room code"
					}
					ui.Text(label).Style(append([]s.Attr{s.Grow(1), s.MinWidth(0)}, hdrStyle...)...)
				})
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
				if msg := a.RoomError.Get(); msg != "" {
					ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text(a.T("servers.load_error")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Text(msg).Style(s.FontSize(12), s.TextColor(theme.InkSecondary), s.MaxLines(3))
						ui.Button(a.T("common.retry")).OnClick(a.refreshSelectedServer)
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
						if len(rooms) == 0 {
							ui.Text(a.T("servers.no_rooms")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkSecondary))
						} else {
							ui.Text(a.T("servers.no_match_filters")).Style(s.FontSize(14), s.TextColor(theme.InkSecondary))
							ui.Button(a.T("servers.show_all_rooms")).OnClick(func() {
								a.RoomFilter.Set("")
								a.RoomRelayOnly.Set(false)
								a.RoomAllowedFilter.Set("All Cards")
								a.RoomBanlistFilter.Set("All Banlists")
								a.ShowStartedRoom.Set(true)
								a.ShowLockedRoom.Set(true)
							})
						}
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
				if room.IsPreset && room.Notes != "" {
					title = room.Notes
				}
				if room.Locked {
					title = "🔒 " + title
				}
				ui.Text(title).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
				meta := fmt.Sprintf("%s · %s", room.AllowedCards, room.Banlist)
				if room.Players != "" {
					meta = room.Players + " · " + room.Banlist
				}
				ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.SingleLine(true))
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
		s.Background(theme.ColorSurface.Alpha(0.45)),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(10, theme.Sp3),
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
		ui.Text(room.Rule).Style(s.Width(76), s.Shrink(0), s.Font(theme.UIFontMono), s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(ruleCol), s.SingleLine(true))
		ui.Text(room.Banlist).Style(s.Width(132), s.Shrink(0), s.FontSize(theme.TypeSM), s.TextColor(banCol), s.SingleLine(true))

		players := room.Players
		if players == "" {
			players = room.Name
		}
		ui.Text(players).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(secondaryCol), s.SingleLine(true))
		ui.Text(room.Notes).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(theme.InkSecondary), s.MaxLines(2))
		status := room.Status
		if room.IsPreset {
			status = "Preset"
			statusCol = theme.ColorAccentBright
		}
		ui.Box().Style(s.Width(58), s.Shrink(0), s.Align(s.Start)).Children(func() {
			ui.Box().Style(s.Padding(2, 7), s.Radius(5), s.Background(statusCol.Alpha(0.14))).Children(func() {
				ui.Text(status).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(statusCol), s.SingleLine(true))
			})
		})

		btnText := a.T("servers.join")
		if room.Started {
			btnText = a.T("replays.watch")
		}
		ui.Button(btnText).Style(s.Width(64), s.Padding(4, 10), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(onJoin)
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
	deck := a.CurrentDeck.Get()
	if deck != nil {
		db := a.GetDB()
		var roomFormat string
		if createRoom != nil {
			if strings.EqualFold(strings.TrimSpace(createRoom.Rule), "rush") ||
				strings.Contains(strings.ToLower(createRoom.Banlist), "rush") ||
				strings.Contains(strings.ToLower(createRoom.AllowedCards), "rush") {
				roomFormat = "rush"
			} else {
				roomFormat = "ocg"
			}
		} else {
			low := strings.ToLower(srv.Name + " " + label + " " + pass)
			if strings.Contains(low, "rush") {
				roomFormat = "rush"
			} else if srv.IsSrvPro() || strings.Contains(low, "ocg") || strings.Contains(low, "tcg") || strings.Contains(low, "goat") || strings.Contains(low, "edison") || strings.Contains(low, "genesys") {
				roomFormat = "ocg"
			}
		}
		if roomFormat != "" {
			if err := data.ValidateDeckFormatMatch("Player", deck, db, roomFormat); err != nil {
				a.ShowToast(err.Error())
				return
			}
		} else if rush, std := data.DeckCardPool(deck, db); rush > 0 && std > 0 {
			a.ShowToast(fmt.Sprintf("Player deck mixes Rush Duel (%d) and OCG/TCG (%d) cards — they cannot be combined", rush, std))
			return
		}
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
	a.HostPort.Set(defaultStr(p.HostPort, "7911"))
	flags, forb := data.HostMasterRuleFlags(p.Rule)
	if p.UseCustomFlags || p.CustomFlags != 0 {
		flags = p.CustomFlags
		forb = p.ForbiddenTypes
	} else if p.ForbiddenTypes != 0 {
		forb |= p.ForbiddenTypes
	}
	a.lastHostRule = a.HostRule.Get()
	a.HostCustomFlags.Set(flags)
	a.HostForbiddenTypes.Set(forb)
	a.HostTCGSegoc.Set(p.TCGSegoc || (flags&data.DuelFlagTCGSegoc() != 0))
	a.HostExtraRules.Set(p.ExtraRules)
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
	if db := a.serverDB(); db != nil && banlistName != "" {
		if bl := db.FindBanlist(banlistName); bl != nil {
			banlistHash = bl.Hash
		}
	}
	rule := a.HostRule.Get()
	customFlags := a.HostCustomFlags.Get()
	if a.HostTCGSegoc.Get() {
		customFlags |= data.DuelFlagTCGSegoc()
	} else {
		customFlags &^= data.DuelFlagTCGSegoc()
	}
	forbTypes := a.HostForbiddenTypes.Get()
	dfltFlags, dfltForb := data.HostMasterRuleFlags(rule)
	useCustom := rule == "Custom" || customFlags != dfltFlags || forbTypes != dfltForb
	return data.RoomPreset{
		Name:           strings.TrimSpace(name),
		Banlist:        banlistName,
		BanlistHash:    banlistHash,
		AllowedCards:   a.HostAllowedCards.Get(),
		Mode:           a.HostMode.Get(),
		Rule:           rule,
		LP:             a.HostLP.Get(),
		Hand:           a.HostHand.Get(),
		Draw:           a.HostDraw.Get(),
		Time:           a.HostTime.Get(),
		Team1:          a.HostTeam1.Get(),
		Team2:          a.HostTeam2.Get(),
		BestOf:         a.HostBestOf.Get(),
		Relay:          a.HostRelay.Get(),
		TCGSegoc:       a.HostTCGSegoc.Get(),
		NoCheck:        a.HostNoCheck.Get(),
		NoCheckSize:    a.HostNoCheckSize.Get(),
		NoShuffle:      a.HostNoShuffle.Get(),
		MainMin:        a.HostMainMin.Get(),
		MainMax:        a.HostMainMax.Get(),
		ExtraMin:       a.HostExtraMin.Get(),
		ExtraMax:       a.HostExtraMax.Get(),
		SideMin:        a.HostSideMin.Get(),
		SideMax:        a.HostSideMax.Get(),
		Notes:          a.HostNotes.Get(),
		Password:       a.HostPass.Get(),
		HostPort:       a.HostPort.Get(),
		UseCustomFlags: useCustom,
		CustomFlags:    customFlags,
		ForbiddenTypes: forbTypes,
		ExtraRules:     a.HostExtraRules.Get(),
	}
}

const (
	hostThisPC = "This PC · Fluorohydride (YGOPro)"
	hostRemote = "Selected server"
)

func (a *App) startLocalRoom() {
	port, err := strconv.Atoi(strings.TrimSpace(a.HostPort.Get()))
	if err != nil || port < 1 || port > 65535 {
		a.ShowToast(a.T("servers.err_port"))
		return
	}
	list := a.LocalRoomBanlist.Get()
	if a.GetDBForProfile(data.DBProfileYGOPro).FindBanlist(list) == nil {
		a.ShowToast(a.T("servers.err_banlist"))
		return
	}
	if deck := a.CurrentDeck.Get(); deck != nil {
		if err := data.ValidateDeckFormatMatch("Player", deck, a.GetDB(), "ocg"); err != nil {
			a.ShowToast(err.Error())
			return
		}
	}
	opts := &duel.HostedRoomOptions{Port: port, Password: a.HostPass.Get(), Banlist: list, Single: a.LocalRoomMode.Get() == "Single (Bo1)", Public: true}
	a.HostOpen.Set(false)
	a.LaunchDuel(DuelLaunchConfig{Mode: "online", Title: a.LocalRoomMode.Get() + " · " + list, IsSrvPro: true, LocalRoom: opts, PlayerName: a.SetNickname.Get(), PlayerDeck: a.CurrentDeck.Get()})
}

func (a *App) renderLocalRoomForm() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
		formRow(a.T("host.duel_mode"), func() { ui.Select(a.LocalRoomMode, []string{"Match (Bo3)", "Single (Bo1)"}).Style(s.Width(240)) })
		formRow(a.T("host.banlist"), func() {
			_ = a.DBReady.Get()
			names := []string{data.January2027OCG}
			if db := a.GetDBForProfile(data.DBProfileYGOPro); db != nil {
				for _, list := range db.Banlists {
					if !list.Whitelist && list.Name != data.January2027OCG {
						names = append(names, list.Name)
					}
				}
			}
			ui.Select(a.LocalRoomBanlist, names).Style(s.Width(240))
		})
		formRow(a.T("direct.port"), func() { ui.TextInput(a.HostPort).Placeholder("7911").Style(s.Width(125)) })
		formRow(a.T("host.password"), func() { ui.TextInput(a.HostPass).Placeholder(a.T("host.optional")).Style(s.Width(240)) })
		ui.Text(a.T("servers.local_host_summary")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
		ui.Text(a.T("servers.local_host_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
			ui.Button(a.T("common.cancel")).OnClick(func() { a.HostOpen.Set(false) })
			ui.PrimaryButton(a.T("host.create_room")).OnClick(a.startLocalRoom)
		})
	})
}

func (a *App) renderHostRoomModal() {
	ui.Watch(a.HostMode.Get, func(mode, _ string) {
		if mode == a.lastHostMode {
			return
		}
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
	})
	ui.Watch(a.HostRule.Get, func(rule, _ string) {
		if rule == a.lastHostRule {
			return
		}
		a.lastHostRule = rule
		if rule != "Custom" {
			f, forb := data.HostMasterRuleFlags(rule)
			a.HostCustomFlags.Set(f)
			a.HostForbiddenTypes.Set(forb)
			a.HostTCGSegoc.Set(f&data.DuelFlagTCGSegoc() != 0)
		}
	})
	ui.Watch(a.HostTCGSegoc.Get, func(on, _ bool) {
		cur := a.HostCustomFlags.Peek()
		next := cur
		if on {
			next |= data.DuelFlagTCGSegoc()
		} else {
			next &^= data.DuelFlagTCGSegoc()
		}
		if next != cur {
			a.HostCustomFlags.Set(next)
		}
	})
	ui.Dynamic(func() {
		if !a.HostOpen.Get() {
			return
		}
		presets := a.HostPresets.Get()
		local := a.HostTarget.Get() == hostThisPC
		liveCode := "Direct IP"
		if !local {
			liveCode = a.buildHostRoomCode()
		}
		compact := a.isCompact()
		ctrlW := s.Width(240)
		if compact {
			ctrlW = s.Width(s.Fill)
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
				s.MaxWidth(700),
				s.MaxHeight(840),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(12),
				s.Padding(theme.Sp4),
				s.Gap(theme.Sp2),
				s.Shadow(theme.ModalCardShadow),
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

				ui.Select(a.HostTarget, []string{hostThisPC, hostRemote}).Style(s.Width(s.Fill))
				if local {
					a.renderLocalRoomForm()
					return
				}
				if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() {
					ui.Text(a.T("servers.srvpro_banlist_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
				}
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

				// Vanilla EDOPro 3-Tab Switcher: Duel | Deck Options | Custom Rule
				ui.Dynamic(func() {
					curTab := a.HostTab.Get()
					tabs := []struct{ id, label string }{
						{"duel", "Duel"},
						{"deck", "Deck Options"},
						{"custom", "Custom Rule"},
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Shrink(0)).Children(func() {
						for _, t := range tabs {
							id, lbl := t.id, t.label
							active := curTab == id
							bg := theme.ColorCanvas
							fg := theme.InkMuted
							bc := theme.ColorBorder
							if active {
								bg = theme.AccentSubtle
								fg = theme.ColorAccent
								bc = theme.ColorAccent
							}
							ui.Box().Style(
								s.Grow(1), s.Padding(6, 10), s.Radius(6),
								s.Background(bg), s.BorderWidth(1), s.BorderColor(bc),
								s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
							).OnClick(func() { a.HostTab.Set(id) }).Children(func() {
								ui.Text(lbl).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
							})
						}
					})
				})

				// Scrollable Room Configuration Form (switches by active tab)
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Dynamic(func() {
						tab := a.HostTab.Get()
						ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Padding(0, theme.Sp2, theme.Sp3, 0)).Children(func() {
							switch tab {
							case "deck":
								// EDOPro Deck Options tab
								ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
									ui.Checkbox(a.HostNoShuffle, a.T("host.no_shuffle"))
									ui.Checkbox(a.HostNoCheck, a.T("host.no_check"))
									ui.Checkbox(a.HostNoCheckSize, a.T("host.no_check_size"))
								})
								ui.Dynamic(func() {
									if a.HostNoCheckSize.Get() {
										ui.Text(a.T("servers.deck_limits_disabled")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										return
									}
									formRow(a.T("servers.min_main"), func() {
										ui.TextInput(a.HostMainMin).Placeholder("40").Style(s.Width(96))
									})
									formRow(a.T("servers.max_main"), func() {
										ui.TextInput(a.HostMainMax).Placeholder("60").Style(s.Width(96))
									})
									formRow(a.T("servers.min_extra"), func() {
										ui.TextInput(a.HostExtraMin).Placeholder("0").Style(s.Width(96))
									})
									formRow(a.T("servers.max_extra"), func() {
										ui.TextInput(a.HostExtraMax).Placeholder("15").Style(s.Width(96))
									})
									formRow(a.T("servers.min_side"), func() {
										ui.TextInput(a.HostSideMin).Placeholder("0").Style(s.Width(96))
									})
									formRow(a.T("servers.max_side"), func() {
										ui.TextInput(a.HostSideMax).Placeholder("15").Style(s.Width(96))
									})
								})

							case "custom":
								// EDOPro Custom Rule tab: ==Game rules== (32 flags) & ==Card Type filter== (5 flags)
								curFlags := a.HostCustomFlags.Get()
								curForb := a.HostForbiddenTypes.Get()
								ui.Text("==Game rules==").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									for _, r := range data.CustomDuelRules() {
										rule := r
										checked := (curFlags & rule.Mask) != 0
										boxBg := theme.ColorCanvas
										boxBorder := theme.ColorBorder
										mark := ""
										if checked {
											boxBg = theme.AccentSubtle
											boxBorder = theme.ColorAccent
											mark = "✓"
										}
										ui.Row().Style(
											s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
											s.Padding(3, 6), s.Radius(4),
											s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover)),
										).OnClick(func() {
											next := a.HostCustomFlags.Get() ^ rule.Mask
											a.HostCustomFlags.Set(next)
											if rule.Mask == data.DuelFlagTCGSegoc() {
												a.HostTCGSegoc.Set((next & rule.Mask) != 0)
											}
											a.lastHostRule = "Custom"
											a.HostRule.Set("Custom")
										}).Children(func() {
											ui.Box().Style(
												s.Width(16), s.Height(16), s.Radius(3),
												s.Background(boxBg), s.BorderWidth(1), s.BorderColor(boxBorder),
												s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
											).Children(func() {
												ui.Text(mark).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
											})
											ui.Text(rule.Label).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorInk))
										})
									}
								})
								ui.Text("==Card Type filter==").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent), s.Padding(theme.Sp2, 0, 0, 0))
								ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
									for _, cf := range data.CardTypeFilters() {
										filter := cf
										checked := (curForb & filter.Mask) != 0
										boxBg := theme.ColorCanvas
										boxBorder := theme.ColorBorder
										mark := ""
										if checked {
											boxBg = theme.AccentSubtle
											boxBorder = theme.ColorAccent
											mark = "✓"
										}
										ui.Row().Style(
											s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
											s.Padding(3, 6), s.Radius(4),
											s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover)),
										).OnClick(func() {
											a.HostForbiddenTypes.Set(a.HostForbiddenTypes.Get() ^ filter.Mask)
											a.lastHostRule = "Custom"
											a.HostRule.Set("Custom")
										}).Children(func() {
											ui.Box().Style(
												s.Width(16), s.Height(16), s.Radius(3),
												s.Background(boxBg), s.BorderWidth(1), s.BorderColor(boxBorder),
												s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
											).Children(func() {
												ui.Text(mark).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
											})
											ui.Text(filter.Label).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorInk))
										})
									}
								})

							default:
								// EDOPro Duel tab
								formRow(a.T("servers.core"), func() {
									ui.Select(a.OnlineCore, onlineCoreOptions()).Tooltip(a.T("servers.core_override_hint")).Style(ctrlW)
								})
								formRow(a.T("host.banlist"), func() {
									ui.Dynamic(func() {
										lists := a.serverBanlists()
										if len(lists) == 0 {
											lists = []string{"N/A (Unlimited)"}
										}
										if srv, ok := a.selectedServerConfig(); ok && srv.IsSrvPro() {
											ui.Text(a.T("servers.server_default")).Style(s.TextColor(theme.InkSecondary))
										} else {
											ui.Select(a.HostBanlist, lists).Style(ctrlW)
										}
									})
								})
								formRow(a.T("host.allowed_cards"), func() {
									ui.Select(a.HostAllowedCards, data.AllowedCardsOptions()).Style(ctrlW)
								})
								formRow(a.T("host.duel_mode"), func() {
									ui.Select(a.HostMode, []string{"Match (Bo3)", "Single (Bo1)", "Tag (2v2)", "Relay"}).Style(ctrlW)
								})
								formRow(a.T("host.teams_bestof"), func() {
									ui.Row().Style(ctrlW, s.Gap(theme.Sp1), s.Align(s.Center)).Children(func() {
										ui.TextInput(a.HostTeam1).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
										ui.Text("vs.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										ui.TextInput(a.HostTeam2).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
										ui.Text("Bo").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
										ui.TextInput(a.HostBestOf).Placeholder("3").Style(s.Grow(1), s.MinWidth(0))
										ui.Checkbox(a.HostRelay, a.T("host.relay"))
									})
								})
								formRow(a.T("host.master_rule"), func() {
									ui.Select(a.HostRule, data.MasterRuleOptions()).Style(ctrlW)
								})
								formRow(a.T("host.deck_rules"), func() {
									ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
										ui.Checkbox(a.HostNoShuffle, a.T("host.no_shuffle"))
										ui.Checkbox(a.HostTCGSegoc, "TCG SEGOC")
										ui.Checkbox(a.HostNoCheck, a.T("host.no_check"))
										ui.Checkbox(a.HostNoCheckSize, a.T("host.no_check_size"))
									})
								})
								formRow(a.T("servers.lp_and_port"), func() {
									ui.Row().Style(ctrlW, s.Gap(theme.Sp2), s.Align(s.Center)).Children(func() {
										ui.Combobox(a.HostLP, []string{"8000", "4000", "16000"}).Placeholder("8000").Style(s.Grow(1), s.MinWidth(0))
										ui.TextInput(a.HostPort).Placeholder("7911").Style(s.Width(76))
									})
								})
								formRow(a.T("host.hand_draw_time"), func() {
									ui.Row().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
										ui.TextInput(a.HostHand).Placeholder("5").Style(s.Grow(1), s.MinWidth(0))
										ui.TextInput(a.HostDraw).Placeholder("1").Style(s.Grow(1), s.MinWidth(0))
										ui.TextInput(a.HostTime).Placeholder("180").Style(s.Grow(1), s.MinWidth(0))
									})
								})
								formRow(a.T("servers.notes_and_pass"), func() {
									ui.Row().Style(ctrlW, s.Gap(theme.Sp1)).Children(func() {
										ui.TextInput(a.HostNotes).Placeholder(a.T("host.notes_hint")).Style(s.Grow(1), s.MinWidth(0))
										ui.TextInput(a.HostPass).Placeholder(a.T("host.optional")).Style(s.Width(96))
									})
								})
								formRow(a.T("servers.extra_rules"), func() {
									ui.Row().Style(ctrlW, s.Gap(theme.Sp2), s.Align(s.Center)).Children(func() {
										extraLabel := a.T("servers.config_extra_rules")
										if er := a.HostExtraRules.Get(); er != 0 {
											extraLabel = fmt.Sprintf("%s (0x%X)", a.T("servers.extra_rules"), er)
										}
										ui.Button(extraLabel).Style(s.Width(s.Fill), s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.HostExtraRulesOpen.Set(!a.HostExtraRulesOpen.Get())
										})
									})
								})
								// Inline Extra Rules picker when expanded
								ui.Dynamic(func() {
									if !a.HostExtraRulesOpen.Get() {
										return
									}
									curExtra := a.HostExtraRules.Get()
									ui.Column().Style(
										s.Width(s.Fill), s.Background(theme.ColorCanvas),
										s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
										s.Radius(6), s.Padding(theme.Sp2), s.Gap(4),
									).Children(func() {
										ui.Text(a.T("servers.extra_rules")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
										ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
											for _, opt := range data.ExtraRuleOptions() {
												o := opt
												on := (curExtra & o.Mask) != 0
												bg := theme.ColorSurface
												fg := theme.InkSecondary
												bc := theme.ColorBorder
												if on {
													bg = theme.AccentSubtle
													fg = theme.ColorAccent
													bc = theme.ColorAccent
												}
												ui.Box().Style(
													s.Padding(3, 8), s.Radius(4),
													s.Background(bg), s.BorderWidth(1), s.BorderColor(bc),
													s.Cursor(s.CursorPointer),
												).OnClick(func() {
													a.HostExtraRules.Set(a.HostExtraRules.Get() ^ o.Mask)
												}).Children(func() {
													ui.Text(o.Label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
												})
											}
										})
									})
								})
							}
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
	port, _ := strconv.Atoi(strings.TrimSpace(a.DirectPort.Get()))
	return data.DirectServerEntry{
		Name:     strings.TrimSpace(name),
		Host:     host,
		Port:     port,
		Pass:     strings.TrimSpace(a.DirectPass.Get()),
		IsSrvPro: a.DirectCompat.Get(),
	}
}

func (a *App) validDirectEntry(e data.DirectServerEntry) bool {
	if strings.TrimSpace(e.Host) == "" || e.Port < 1 || e.Port > 65535 {
		a.ShowToast(a.T("servers.err_host_port"))
		return false
	}
	return true
}

func (a *App) connectDirectEntry(e data.DirectServerEntry) {
	if !a.validDirectEntry(e) {
		return
	}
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
		PlayerName: a.SetNickname.Get(),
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
				formRow(a.T("servers.core"), func() {
					ui.Select(a.OnlineCore, onlineCoreOptions()).Tooltip(a.T("servers.core_override_hint")).Style(s.Width(210))
				})

				// Save Bookmark row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.TextInput(a.DirectBookmarkName).Placeholder(a.T("direct.bookmark_hint")).Style(s.Grow(1))
					ui.Button("★ "+a.T("direct.save_bookmark")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						bmName := strings.TrimSpace(a.DirectBookmarkName.Get())
						entry := a.currentDirectEntry(bmName)
						if !a.validDirectEntry(entry) {
							return
						}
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
