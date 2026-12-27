package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderHome() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			cols, pad := 2, float32(theme.Sp5)
			if compact {
				cols, pad = 1, theme.Sp3
			}
			ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(pad)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1080), s.Gap(theme.Sp4)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
						homeHeading(a.T("home.current_deck"))
						status := a.SyncBanner.Get()
						if status == "" {
							status = a.T("home.loading")
							if db := a.GetDB(); a.DBReady.Get() && db != nil {
								status = a.Tf("home.ready", len(db.Cards))
							}
						}
						ui.Text(status).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
					})
					homePanel(func() {
						a.renderHomeDeckCard(compact)
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.ColorBorder))
						ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2*cols, s.Fr(1))), s.Gap(theme.Sp1)).Children(func() {
							for _, action := range []struct {
								icon *ui.SVG
								key  string
								tab  NavTab
							}{
								{theme.IconSwords, "home.duel", TabSolo},
								{theme.IconGlobe, "home.online", TabServers},
								{theme.IconCards, "home.decks", TabDeck},
								{theme.IconPlay, "home.replays", TabReplays},
							} {
								ui.Row().Style(s.Width(s.Fill), s.Padding(10, 4), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Sp2),
									s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(theme.ColorSurfaceHover))).OnClick(func() {
									a.SwitchTab(action.tab)
								}).Children(func() {
									ui.Icon(action.icon).Style(s.Width(18), s.Height(18), s.TextColor(theme.ColorAccent))
									ui.Text(a.T(action.key)).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
								})
							}
						})
					})
					a.renderHomeStatsStrip(compact)
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(theme.Sp4)).Children(func() {
						homePanel(a.renderHomeRecentMatches)
						homePanel(a.renderHomeQuickDecksAndReplays)
					})
				})
			})
		})
	})
}

func homePanel(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(theme.ColorSurface), s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder), s.Radius(8), s.Padding(theme.Sp4), s.Gap(theme.Sp3)).Children(content)
}

func homeHeading(label string) {
	ui.Text(label).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
}

func pickDeckShowcaseCard(d *data.Deck, db *data.CardDB, pinnedKey uint32) uint32 {
	if pinnedKey != 0 {
		return pinnedKey
	}
	if d == nil {
		return 0
	}
	if db != nil {
		var bestID uint32
		bestScore := -1
		scoreList := func(ids []uint32, bonus int) {
			for _, id := range ids {
				c := db.Cards[id]
				if c == nil || !c.IsMonster() {
					continue
				}
				sc := max(0, int(c.ATK)) + bonus
				if sc > bestScore {
					bestScore = sc
					bestID = id
				}
			}
		}
		scoreList(d.Extra, 400)
		scoreList(d.Main, 0)
		if bestID != 0 {
			return bestID
		}
	}
	if len(d.Extra) > 0 {
		return d.Extra[0]
	}
	if len(d.Main) > 0 {
		return d.Main[0]
	}
	return 0
}

func (a *App) renderHomeDeckCard(compact bool) {
	ui.Dynamic(func() {
		_ = a.DeckVersion.Get()
		_ = a.Art.Version.Get()
		d := a.CurrentDeck.Get()
		if d == nil || d.Name == "" {
			ui.Text(a.T("common.no_decks")).Style(s.TextColor(theme.InkSecondary))
			return
		}
		var pinnedKey uint32
		name := d.Name
		if org := a.DeckOrganizer.Get(); org != nil {
			meta := org.GetMeta(d.Name)
			pinnedKey = meta.KeyCard
			if meta.Folder != "" {
				name = meta.Folder + " / " + name
			}
			if meta.Pinned {
				name = "★ " + name
			}
		}
		db := a.GetDB()
		key := pickDeckShowcaseCard(d, db, pinnedKey)
		buttons := func() {
			ui.Row().Style(s.Gap(theme.Sp2), s.Shrink(0), s.Wrap(true)).Children(func() {
				ui.Button(a.T("home.edit")).OnClick(func() { a.SwitchTab(TabDeck) })
				ui.PrimaryButton(a.T("deck.test_hand")).OnClick(a.launchConfiguredHandTest)
			})
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp4)).Children(func() {
			if key != 0 {
				w := float32(92)
				if compact {
					w = 64
				}
				ui.Box().Style(s.Shrink(0), s.Cursor(s.CursorPointer)).OnClick(func() {
					if db != nil && db.Cards[key] != nil {
						a.InspectedCard.Set(db.Cards[key])
					}
					a.SwitchTab(TabDeck)
				}).Children(func() { ui.Image(a.Art.Get(key)).Fit(ui.Cover).Style(s.Width(w), s.Height(w*1.45), s.Radius(4)) })
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp2)).Children(func() {
				ui.Text(name).Style(s.FontSize(theme.TypeXL), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(2))
				ui.Text(fmt.Sprintf("%d %s · %d %s · %d %s", len(d.Main), a.T("deck.main"), len(d.Extra), a.T("deck.extra"), len(d.Side), a.T("deck.side"))).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
				if db != nil && len(d.Main) > 0 {
					m, sp, tr := d.MainBreakdown(db)
					ui.Text(a.Tf("home.breakdown", m, sp, tr)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
				}
				if a.DeckDirty.Get() {
					ui.Text(a.T("home.unsaved")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
				}
			})
			if !compact {
				buttons()
			}
		})
		if compact {
			buttons()
		}
	})
}

func (a *App) renderHomeStatsStrip(compact bool) {
	ui.Dynamic(func() {
		recs := a.MatchHistory.Get()
		session, _ := data.ComputeMatchStats(data.FilterMatchRecordsSince(recs, a.SessionStartedAt.Get()))
		all, _ := data.ComputeMatchStats(recs)
		cols := 4
		if all.CoinTotal > 0 {
			cols++
		}
		if all.Total == 0 {
			cols = 2
		}
		if compact {
			cols = 2
		}
		homePanel(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				homeHeading(a.T("home.stats"))
				if a.OBSOverlayStatus != nil && strings.HasPrefix(a.OBSOverlayStatus.Get(), "Running") {
					ui.Text(a.T("home.obs_live")).Style(s.TextColor(theme.StatusEmerald))
				}
				if a.SetStreamingMode.Get() {
					ui.Text(a.T("home.streaming_badge")).Style(s.TextColor(theme.InkSecondary))
				}
				ui.Button(a.T("home.reset")).Style(s.FontSize(theme.TypeXS), s.Padding(4, 10)).OnClick(a.ResetSessionStats)
			})
			ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(theme.Sp3)).Children(func() {
				cell := func(label, value, detail string) {
					ui.Column().Style(s.Gap(3)).Children(func() {
						ui.Text(label).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
						ui.Text(value).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
						if detail != "" {
							ui.Text(detail).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
						}
					})
				}
				rate := func(n int, percent float64) string {
					if n == 0 {
						return "—"
					}
					return fmt.Sprintf("%.0f%%", percent)
				}
				cell(a.T("home.session"), fmt.Sprintf("%dW · %dL", session.Wins, session.Losses), rate(session.Total, session.WinRate))
				cell(a.T("history.overall"), fmt.Sprintf("%dW · %dL", all.Wins, all.Losses), rate(all.Total, all.WinRate))
				if all.Total == 0 {
					return
				}
				cell(a.T("history.first")+" / "+a.T("history.second"), rate(all.FirstTotal, all.FirstWinRate)+" / "+rate(all.SecondTotal, all.SecondWinRate), fmt.Sprintf("%d / %d", all.FirstTotal, all.SecondTotal))
				streak := "—"
				if all.Streak > 0 {
					streak = fmt.Sprintf("W%d", all.Streak)
				} else if all.Streak < 0 {
					streak = fmt.Sprintf("L%d", -all.Streak)
				}
				cell(a.T("history.streak"), streak, a.Tf("home.best", all.BestStreak))
				if all.CoinTotal > 0 {
					cell(a.T("home.rps"), rate(all.CoinTotal, all.CoinWinRate), fmt.Sprintf("%d / %d", all.CoinWins, all.CoinTotal))
				}
			})
		})
	})
}

func (a *App) renderHomeRecentMatches() {
	homeHeading(a.T("history.recent"))
	recs := a.MatchHistory.Get()
	if len(recs) == 0 {
		ui.Text(a.T("history.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
	}
	for _, m := range recs[:min(5, len(recs))] {
		opp := m.OpponentArchetype
		if opp == "" || opp == "Unknown" {
			opp = a.DisplayPlayerName(m.Opponent, true)
		}
		title := m.DeckName + " vs " + opp
		result, ink := "L", theme.DuelCrimson
		if m.Won {
			result, ink = "W", theme.StatusEmerald
		}
		order := a.T("history.second")
		if m.WentFirst {
			order = a.T("history.first")
		}
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
			ui.Text(result).Style(s.Width(18), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(ink))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk), s.SingleLine(true))
				ui.Text(fmt.Sprintf("%s · T%d · %s", order, m.Turns, m.Timestamp.Format("Jan 02 15:04"))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			})
			if m.ReplayPath != "" {
				ui.Button(a.T("replays.watch")).Style(s.Shrink(0), s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() { a.LaunchDuel(DuelLaunchConfig{Mode: "replay", Title: title, ReplayPath: m.ReplayPath}) })
			}
		})
	}
}

func (a *App) renderHomeQuickDecksAndReplays() {
	homeHeading(a.T("home.switch"))
	if names := a.DeckNames.Get(); len(names) > 0 && !a.DeckDirty.Get() {
		ui.Select(a.SelectedDeck, names).Style(s.Width(s.Fill))
		ui.Effect(func() {
			name, d := a.SelectedDeck.Get(), a.CurrentDeck.Get()
			if name != "" && !a.DeckDirty.Get() && (d == nil || d.Name != name) {
				a.loadDeckByName(name)
			}
		})
	} else if a.DeckDirty.Get() {
		ui.Text(a.T("home.save_first")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
	} else {
		ui.Text(a.T("common.no_decks")).Style(s.TextColor(theme.InkSecondary))
	}
	homeHeading(a.T("home.recent_replays"))
	replays := a.Replays.Get()
	if len(replays) == 0 {
		ui.Text(a.T("replays.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
	}
	for _, rp := range replays[:min(3, len(replays))] {
		ui.Row().Style(s.Width(s.Fill), s.Padding(5, 0), s.Align(s.Center), s.Gap(theme.Sp2), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover))).OnClick(func() {
			a.LaunchDuel(DuelLaunchConfig{Mode: "replay", Title: rp.Name, ReplayPath: rp.Path})
		}).Children(func() {
			ui.Icon(theme.IconPlay).Style(s.Width(14), s.Height(14), s.TextColor(theme.ColorAccent))
			ui.Text(rp.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk), s.SingleLine(true))
			ui.Text(rp.Format).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
		})
	}
}
