package views

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) quickMatchPingLabel(maxPing int) string {
	if maxPing <= 0 {
		return a.T("qm.ping_any")
	}
	return a.Tf("qm.ping_cap_fmt", maxPing)
}

func (a *App) quickMatchServerLabel(name string, srvs []data.ServerConfig) string {
	if name == "" || name == data.MatchServerAny {
		return a.T("qm.server_any")
	}
	for _, sv := range srvs {
		if sv.Name == name {
			if sv.Online && sv.PingMs >= 0 {
				return fmt.Sprintf("%s (%dms)", sv.Name, sv.PingMs)
			}
			if sv.PingMs < 0 {
				return fmt.Sprintf("%s (%s)", sv.Name, a.T("servers.offline"))
			}
			return sv.Name
		}
	}
	return name
}

func (a *App) renderQuickMatchBar(compact bool) {
	optionsOpen := ui.NewSignal(false)
	padH := theme.Sp4
	if compact {
		padH = theme.Sp3
	}
	ui.Dynamic(func() {
		_ = a.SetUILang.Get()
		srvs := a.Servers.Get()
		searching := a.QuickMatchSearching.Get()
		status := a.QuickMatchStatus.Get()
		curServer := a.QuickMatchServer.Get()
		curPing := a.QuickMatchMaxPing.Get()

		// Build server dropdown labels + reverse map to ServerConfig.Name
		serverLabels := make([]string, 0, len(srvs)+1)
		labelToName := make(map[string]string, len(srvs)+1)
		anyLbl := a.T("qm.server_any")
		serverLabels = append(serverLabels, anyLbl)
		labelToName[anyLbl] = data.MatchServerAny
		curServerLbl := anyLbl
		for _, sv := range srvs {
			lbl := a.quickMatchServerLabel(sv.Name, srvs)
			serverLabels = append(serverLabels, lbl)
			labelToName[lbl] = sv.Name
			if strings.EqualFold(curServer, sv.Name) {
				curServerLbl = lbl
			}
		}
		serverPickerSig := ui.NewSignal(curServerLbl)
		ui.Effect(func() {
			picked := serverPickerSig.Get()
			if mapped, ok := labelToName[picked]; ok && mapped != a.QuickMatchServer.Peek() {
				a.QuickMatchServer.Set(mapped)
			}
		})

		// Build ping range dropdown labels + reverse map to MaxPingMs
		pingCaps := data.MatchmakingPingCaps()
		pingLabels := make([]string, 0, len(pingCaps))
		pingToMs := make(map[string]int, len(pingCaps))
		curPingLbl := a.quickMatchPingLabel(curPing)
		for _, ms := range pingCaps {
			lbl := a.quickMatchPingLabel(ms)
			pingLabels = append(pingLabels, lbl)
			pingToMs[lbl] = ms
		}
		pingPickerSig := ui.NewSignal(curPingLbl)
		ui.Effect(func() {
			picked := pingPickerSig.Get()
			if ms, ok := pingToMs[picked]; ok && ms != a.QuickMatchMaxPing.Peek() {
				a.QuickMatchMaxPing.Set(ms)
			}
		})

		heading := func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Icon(theme.IconGlobe).Style(s.Width(14), s.Height(14), s.TextColor(theme.ColorAccentBright))
				ui.Text(a.T("qm.title")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
			})
		}
		action := func() {
			if searching {
				ui.Button(a.T("common.cancel")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM),
					s.BorderColor(theme.StatusCrimson.Alpha(0.65)), s.TextColor(theme.StatusCrimson)).OnClick(a.cancelQuickMatchSearch)
			} else {
				ui.PrimaryButton(a.T("qm.find_match")).Style(s.Padding(theme.Sp1, theme.Sp4), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold)).OnClick(func() {
					a.startQuickMatch(nil)
				})
			}
		}
		ui.Column().Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Background(theme.AccentSubtle.Alpha(0.32)),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.AccentBorder),
			s.Padding(theme.Sp2, padH),
			s.Gap(theme.Sp2),
		).Children(func() {
			if compact {
				a.renderCompactQuickMatch(heading, action, optionsOpen, serverPickerSig, serverLabels, pingPickerSig, pingLabels)
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
						heading()
						ui.Select(a.QuickMatchFormat, data.MatchmakingFormats()).Style(s.Width(96))
						ui.Select(a.QuickMatchMode, data.MatchmakingModes()).Style(s.Width(122))
						ui.Select(serverPickerSig, serverLabels).Style(s.Width(190))
						ui.Select(pingPickerSig, pingLabels).Style(s.Width(104))
					})
					action()
				})
			}
			if status != "" {
				ui.Text(status).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			}
		})
	})
}

func (a *App) renderCompactQuickMatch(heading, action func(), open *ui.Signal[bool], server *ui.Signal[string], servers []string, ping *ui.Signal[string], pings []string) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp2), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		heading()
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
			label := a.T("qm.options")
			ui.Dynamic(func() {
				expanded := open.Get()
				ui.ButtonBase().Label(label).Expanded(expanded).Style(s.Padding(4, 8), s.Gap(4), s.Radius(6),
					s.Background(theme.ColorSurfaceRaised), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover))).OnClick(func() { open.Set(!expanded) }).Children(func() {
					ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
					icon := theme.IconChevronDown
					if expanded {
						icon = theme.IconChevronUp
					}
					ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(theme.InkSecondary))
				})
			})
			action()
		})
	})
	ui.Dynamic(func() {
		if open.Get() {
			ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(theme.Sp2)).Children(func() {
				ui.Select(a.QuickMatchFormat, data.MatchmakingFormats()).Label(a.T("qm.format")).Style(s.Width(s.Fill), s.MinWidth(0))
				ui.Select(a.QuickMatchMode, data.MatchmakingModes()).Label(a.T("host.duel_mode")).Style(s.Width(s.Fill), s.MinWidth(0))
				ui.Select(server, servers).Label(a.T("servers.title")).Style(s.Width(s.Fill), s.MinWidth(0))
				ui.Select(ping, pings).Label(a.T("qm.max_ping")).Style(s.Width(s.Fill), s.MinWidth(0))
			})
			return
		}
		ui.Text(strings.Join([]string{a.QuickMatchFormat.Get(), a.QuickMatchMode.Get(), server.Get(), ping.Get()}, " · ")).Style(
			s.Width(s.Fill), s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.SingleLine(true))
	})
}

func (a *App) cancelQuickMatchSearch() {
	if a.cancelQuickMatch != nil {
		a.cancelQuickMatch()
		a.cancelQuickMatch = nil
	}
	a.quickMatchSeq++
	a.QuickMatchSearching.Set(false)
	a.QuickMatchStatus.Set("")
}

func (a *App) startQuickMatch(overrideReq *data.MatchmakingRequest) {
	a.cancelQuickMatchSearch()
	deck := a.CurrentDeck.Get()
	if deck == nil || len(deck.Main) < 40 {
		a.ShowToast(a.T("qm.err_deck_empty"))
		return
	}

	req := data.MatchmakingRequest{
		Format:     a.QuickMatchFormat.Get(),
		Mode:       a.QuickMatchMode.Get(),
		ServerName: a.QuickMatchServer.Get(),
		MaxPingMs:  a.QuickMatchMaxPing.Get(),
		AutoReady:  true,
	}
	if overrideReq != nil {
		req = *overrideReq
		req.AutoReady = true
	}
	req = req.Normalized()
	if err := data.ValidateDeckFormatMatch("Player", deck, a.GetDB(), req.Format); err != nil {
		a.QuickMatchStatus.Set(err.Error())
		a.ShowToast(err.Error())
		return
	}

	seq := a.quickMatchSeq
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	a.cancelQuickMatch = cancel
	a.QuickMatchSearching.Set(true)
	a.QuickMatchStatus.Set(a.T("qm.status_probing"))

	serversSnapshot := append([]data.ServerConfig(nil), a.Servers.Get()...)
	nick := a.SetNickname.Get()
	deckCopy := deck.Clone()
	profile, lang := a.onlineCoreKind(false).DBProfile(), a.SetLanguage.Get()

	go func() {
		defer cancel()
		stillActive := func() bool {
			return ctx.Err() == nil
		}
		setStatus := func(key string, args ...any) {
			a.uiDo(func() {
				if a.quickMatchSeq == seq {
					a.QuickMatchStatus.Set(a.Tf(key, args...))
				}
			})
		}
		failWith := func(key string, args ...any) {
			a.uiDo(func() {
				if a.quickMatchSeq == seq {
					msg := a.Tf(key, args...)
					a.cancelQuickMatch = nil
					a.QuickMatchSearching.Set(false)
					a.QuickMatchStatus.Set(msg)
					a.ShowToast(msg)
				}
			})
		}
		defer func() {
			if ctx.Err() == context.DeadlineExceeded {
				failWith("qm.err_no_online")
			}
		}()

		// Probe servers if any haven't been probed yet (or if all currently appear offline)
		needsProbe := len(serversSnapshot) == 0
		anyOnline := false
		for _, sv := range serversSnapshot {
			if sv.Online && sv.PingMs >= 0 {
				anyOnline = true
			}
			if !sv.Online && sv.PingMs == 0 {
				needsProbe = true
			}
		}
		if !anyOnline {
			needsProbe = true
		}
		if needsProbe && len(serversSnapshot) > 0 {
			probeCtx, probeCancel := context.WithTimeout(ctx, 3500*time.Millisecond)
			probed := data.ProbeServers(probeCtx, serversSnapshot)
			probeCancel()
			if !stillActive() {
				return
			}
			serversSnapshot = probed
			a.uiDo(func() {
				if a.quickMatchSeq == seq {
					a.Servers.Set(probed)
				}
			})
		}

		candidates, errCode := data.FilterMatchmakingServers(serversSnapshot, req)
		if errCode != "" || len(candidates) == 0 {
			switch errCode {
			case "server_offline":
				failWith("qm.err_server_offline", req.ServerName)
			case "server_over_ping":
				failWith("qm.err_server_over_ping", req.ServerName, req.MaxPingMs)
			case "no_servers_in_ping":
				failWith("qm.err_no_servers_ping", req.MaxPingMs)
			default:
				failWith("qm.err_no_online")
			}
			return
		}

		var fallbackEDO *data.ServerConfig
		var fallbackSrvPro *data.ServerConfig
		var edoCandidates []data.ServerConfig
		reqCopy := req

		for i := range candidates {
			if !stillActive() {
				return
			}
			srv := candidates[i]
			if srv.IsSrvPro() {
				// If user explicitly chose this SrvPro server, or if it's 233 (native random queue)
				// and ranks first with no EDOPro ahead, join its queue directly; otherwise keep as fallback.
				if req.ServerName != data.MatchServerAny || (srv.RoomCodeProfile() == "ygo233" && fallbackEDO == nil && len(edoCandidates) == 0) {
					pw := data.BuildSrvProQueuePassword(srv, req)
					setStatus("qm.status_joining_queue", srv.Name, srv.PingMs)
					a.uiDo(func() {
						if a.quickMatchSeq != seq {
							return
						}
						a.QuickMatchSearching.Set(false)
						a.QuickMatchStatus.Set("")
						a.LaunchDuel(DuelLaunchConfig{
							Mode:          "online",
							Title:         fmt.Sprintf("%s · %s %s", srv.Name, req.Format, req.Mode),
							Host:          srv.ConnectHost(),
							Port:          srv.DuelPort,
							Pass:          pw,
							IsSrvPro:      true,
							SrvProVersion: srv.SrvProVersion,
							QuickMatch:    &reqCopy,
							PlayerName:    nick,
							PlayerDeck:    deckCopy,
						})
					})
					return
				}
				if fallbackSrvPro == nil {
					cp := srv
					fallbackSrvPro = &cp
				}
				continue
			}

			if fallbackEDO == nil {
				cp := srv
				fallbackEDO = &cp
			}
			edoCandidates = append(edoCandidates, srv)
		}

		// Scan all eligible EDOPro servers in parallel (bounded 3.5s cap) instead of serially,
		// cutting multi-server Quick Match scan latency from up to 13s down to ~1 RTT.
		if len(edoCandidates) > 0 && stillActive() {
			setStatus("qm.status_scanning", edoCandidates[0].Name, edoCandidates[0].PingMs)
			db := a.dbForLanguage(profile, lang)
			scanCtx, scanCancel := context.WithTimeout(ctx, 3500*time.Millisecond)
			type scanResult struct {
				idx  int
				srv  data.ServerConfig
				room data.RoomInfo
				ok   bool
			}
			results := make([]scanResult, len(edoCandidates))
			var wg sync.WaitGroup
			for i, srv := range edoCandidates {
				wg.Add(1)
				go func(idx int, s data.ServerConfig) {
					defer wg.Done()
					rooms, _, err := data.FetchRooms(scanCtx, s, db)
					if err != nil {
						return
					}
					if bestRoom, ok := data.PickBestWaitingRoom(rooms, req); ok {
						results[idx] = scanResult{idx: idx, srv: s, room: bestRoom, ok: true}
					}
				}(i, srv)
			}
			wg.Wait()
			scanCancel()
			if !stillActive() {
				return
			}
			// candidates are already sorted by lowest ping / priority; pick the best matching room.
			for _, res := range results {
				if !res.ok {
					continue
				}
				setStatus("qm.status_found_room", res.srv.Name, res.srv.PingMs)
				a.uiDo(func() {
					if a.quickMatchSeq != seq {
						return
					}
					a.QuickMatchSearching.Set(false)
					a.QuickMatchStatus.Set("")
					a.LaunchDuel(DuelLaunchConfig{
						Mode:       "online",
						Title:      fmt.Sprintf("%s · %s", res.srv.Name, res.room.Mode),
						Host:       res.srv.ConnectHost(),
						Port:       res.srv.DuelPort,
						GameID:     res.room.NumericID,
						Pass:       "",
						IsSrvPro:   false,
						QuickMatch: &reqCopy,
						PlayerName: nick,
						PlayerDeck: deckCopy,
					})
				})
				return
			}
		}

		if !stillActive() {
			return
		}

		// No instant open waiting room found — automatically host a public Quick Match room on the best eligible EDOPro server!
		if fallbackEDO != nil {
			srv := *fallbackEDO
			db := a.dbForLanguage(profile, lang)
			preset := data.BuildQuickMatchHostPreset(req, db)
			setStatus("qm.status_hosting", srv.Name, srv.PingMs)
			a.uiDo(func() {
				if a.quickMatchSeq != seq {
					return
				}
				a.QuickMatchSearching.Set(false)
				a.QuickMatchStatus.Set("")
				a.LaunchDuel(DuelLaunchConfig{
					Mode:       "online",
					Title:      fmt.Sprintf("%s · %s %s", srv.Name, req.Format, req.Mode),
					Host:       srv.ConnectHost(),
					Port:       srv.DuelPort,
					CreateRoom: &preset,
					QuickMatch: &reqCopy,
					PlayerName: nick,
					PlayerDeck: deckCopy,
				})
			})
			return
		}

		// Final fallback: eligible SrvPro queue
		if fallbackSrvPro != nil {
			srv := *fallbackSrvPro
			pw := data.BuildSrvProQueuePassword(srv, req)
			setStatus("qm.status_joining_queue", srv.Name, srv.PingMs)
			a.uiDo(func() {
				if a.quickMatchSeq != seq {
					return
				}
				a.QuickMatchSearching.Set(false)
				a.QuickMatchStatus.Set("")
				a.LaunchDuel(DuelLaunchConfig{
					Mode:          "online",
					Title:         fmt.Sprintf("%s · %s %s", srv.Name, req.Format, req.Mode),
					Host:          srv.ConnectHost(),
					Port:          srv.DuelPort,
					Pass:          pw,
					IsSrvPro:      true,
					SrvProVersion: srv.SrvProVersion,
					QuickMatch:    &reqCopy,
					PlayerName:    nick,
					PlayerDeck:    deckCopy,
				})
			})
			return
		}

		failWith("qm.err_no_online")
	}()
}
