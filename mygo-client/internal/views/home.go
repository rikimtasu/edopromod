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
			cols, pad := 2, theme.Sp4
			if ui.Current().Size().Get().Height <= 820 {
				pad = theme.Sp3
			}
			if compact {
				cols, pad = 1, theme.Sp3
			}
			ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(pad)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1120), s.Gap(pad)).Children(func() {
					a.renderHomeDeckCard(compact)
					a.renderHomeDestinations(compact)
					a.renderHomeStatsStrip(compact)
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(pad)).Children(func() {
						homePanel(func() { ui.Dynamic(a.renderHomeRecentMatches) })
						homePanel(func() { ui.Dynamic(a.renderHomeRecentReplays) })
					})
				})
			})
		})
	})
}

func (a *App) renderHomeDestinations(compact bool) {
	cols, gap, pad := 4, theme.Sp3, theme.Sp4
	showDetail := ui.Current().Size().Get().Width >= 1000
	if compact {
		cols, gap, pad = 2, theme.Sp2, theme.Sp2
	} else if !showDetail {
		gap, pad = theme.Sp2, theme.Sp3
	}
	ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(gap)).Children(func() {
		for _, item := range []struct {
			icon   *ui.SVG
			key    string
			tab    NavTab
			accent s.Color
		}{
			{theme.IconSwords, "home.duel", TabSolo, theme.ColorAccentBright},
			{theme.IconGlobe, "home.online", TabServers, theme.DuelCyan},
			{theme.IconCards, "home.decks", TabDeck, theme.CatLavender},
			{theme.IconPlay, "home.replays", TabReplays, theme.CatTeal},
		} {
			label := a.T(item.key)
			ui.ButtonBase().Label(label).Style(
				s.Width(s.Fill), s.MinWidth(0), s.MinHeight(56), s.Padding(pad), s.Gap(theme.Sp2),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Radius(9), s.Cursor(s.CursorPointer),
				s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(item.accent.Alpha(0.25)),
				s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(item.accent)),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{From: item.accent.Alpha(0.10), To: item.accent.Alpha(0), Angle: 115}, 9)
			}).OnClick(func() {
				if item.tab == TabReplays {
					a.ReplaysSubTab.Set("replays")
				}
				a.SwitchTab(item.tab)
			}).Children(func() {
				homeBadge(item.accent, func() { homeIcon(item.icon, 19, item.accent) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(label).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
					if showDetail {
						ui.Text(a.T(item.key+"_desc")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
					}
				})
				if showDetail {
					homeIcon(theme.IconChevronRight, 16, item.accent)
				}
			})
		}
	})
}

func homePanel(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(theme.ColorSurface), s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder), s.Radius(8), s.Padding(theme.Sp4), s.Gap(theme.Sp3)).Children(content)
}

func homeIcon(icon *ui.SVG, size float32, ink s.Color) {
	ui.Icon(icon).Style(s.Width(size), s.Height(size), s.Shrink(0), s.TextColor(ink))
}

func homeBadge(ink s.Color, content func()) {
	ui.Box().Style(s.Width(32), s.Height(32), s.Shrink(0), s.Radius(8), s.Background(ink.Alpha(0.12)),
		s.Align(s.Center), s.Justify(s.Center)).Children(content)
}

func homeHeading(icon *ui.SVG, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
		homeIcon(icon, 17, theme.ColorAccent)
		ui.Text(label).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
	})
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
		d := a.CurrentDeck.Get()
		if d == nil {
			d = &data.Deck{}
		}
		var pinnedKey uint32
		name := d.Name
		if org := a.DeckOrganizer.Get(); org != nil && name != "" {
			meta := org.GetMeta(d.Name)
			pinnedKey = meta.KeyCard
			if meta.Folder != "" {
				name = meta.Folder + " / " + name
			}
			if meta.Pinned {
				name = "★ " + name
			}
		}
		ready := a.DBReady.Get()
		db := a.GetDB()
		key := pickDeckShowcaseCard(d, db, pinnedKey)
		size := ui.Current().Size().Get()
		wide := size.Width >= 1000 && db != nil && db.Cards[key] != nil
		pad, cardWidth, titleSize := theme.Sp5, float32(112), float32(30)
		if compact {
			pad, cardWidth, titleSize = theme.Sp3, 68, 22
		} else if size.Width < 960 || size.Height <= 820 {
			pad, cardWidth, titleSize = theme.Sp4, 96, theme.TypeXL
		}
		if wide {
			cardWidth += 16
		}
		// A background art download should update both images without disturbing a deck search.
		cover := ui.NewMemo(func() *ui.Bitmap {
			_ = a.Art.Version.Get()
			return a.Art.GetFullCard(key)
		})
		open := func() { a.OpenCardArtLightbox(key) }
		renderCover := func() {
			ui.ButtonBase().Label(a.T("home.key_card")).Tooltip(a.T("card.preview")).Style(s.Shrink(0), s.Cursor(s.CursorPointer),
				s.Radius(5), s.Shadow(theme.SoftCardShadow), s.BorderWidth(1), s.BorderColor(theme.BorderStrong),
				s.Hover(s.BorderColor(theme.ColorAccent))).OnClick(open).Children(func() {
				ui.Dynamic(func() {
					ui.Image(cover.Get()).Fit(ui.Contain).Style(s.Width(cardWidth), s.Height(cardWidth*1.45), s.Radius(4))
				})
			})
		}
		renderStatus := func() {
			status, ink := a.T("home.loading"), theme.ColorAccent
			if ready && db != nil {
				status, ink = a.Tf("home.ready", len(db.Cards)), theme.StatusEmerald
			}
			badge := ui.Row().Style(s.Align(s.Center), s.Gap(6))
			if !compact && !wide {
				badge = badge.Style(s.Position(s.Absolute), s.Right(theme.Sp4), s.Top(theme.Sp4), s.Radius(12), s.Background(theme.BgGlass), s.Padding(5, 10))
			}
			badge.Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(ink))
				ui.Text(status).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(theme.AccentBorder),
			s.Radius(10), s.Overflow(s.Clip), s.Padding(pad), s.Gap(theme.Sp3)).Children(func() {
			ui.Dynamic(func() {
				a.renderHomeDeckBackdrop(cover.Get(), compact)
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(pad)).Children(func() {
				if key != 0 && !wide {
					renderCover()
				}
				info := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp2))
				if wide {
					info = info.Style(s.Width(420), s.Grow(0), s.Shrink(0))
				} else if !compact {
					info = info.Style(s.MaxWidth(440))
				}
				info.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
						homeIcon(theme.IconCards, 15, theme.ColorAccentBright)
						ui.Text(strings.ToUpper(a.T("home.current_deck"))).Style(s.FontSize(theme.TypeXS), s.LetterSpacing(1.1), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
						if a.DeckDirty.Get() {
							ui.Text(a.T("home.unsaved")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
						} else if wide {
							ui.Box().Style(s.Width(1), s.Height(12), s.Margin(0, 6), s.Background(theme.BorderStrong))
							renderStatus()
						}
					})
					if name == "" {
						ui.Text(a.T("common.no_decks")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkSecondary))
					} else {
						ui.Text(name).Style(s.FontSize(titleSize), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(2)).TooltipTruncated()
						ui.Text(fmt.Sprintf("%d %s · %d %s · %d %s", len(d.Main), a.T("deck.main"), len(d.Extra), a.T("deck.extra"), len(d.Side), a.T("deck.side"))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Medium), s.TextColor(theme.ColorInk))
					}
					if db != nil && len(d.Main) > 0 {
						a.renderHomeBreakdown(d, db)
					}
					if !compact {
						a.renderHomeDeckActions(d)
					}
				})
				if wide {
					card := db.Cards[key]
					lang := a.SetLanguage.Get()
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp2), s.Padding(0, 0, 0, pad),
						s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.BorderStrong)).Children(func() {
						ui.Text(card.DisplayName(lang)).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.MaxLines(2), s.TextColor(theme.ColorInk))
						if stats := card.StatSummary(); stats != "" {
							ui.Text(stats).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccentBright))
						}
						if text := strings.TrimSpace(card.DisplayDesc(lang)); text != "" {
							ui.Text(text).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.LineHeight(1.3), s.MaxLines(3), s.TextColor(theme.ColorInk))
						}
						ui.Button(a.T("card.preview")).Style(s.AlignSelf(s.Start), s.FontSize(theme.TypeXS)).OnClick(open)
					})
					renderCover()
				}
			})
			if compact {
				a.renderHomeDeckActions(d)
			} else if !wide && key != 0 {
				ui.Button(a.T("card.preview")).Style(s.Position(s.Absolute), s.Right(theme.Sp4), s.Bottom(theme.Sp4),
					s.FontSize(theme.TypeSM), s.Background(theme.BgGlass), s.BorderColor(theme.BorderStrong)).OnClick(open)
			}
			if !wide {
				renderStatus()
			}
		})
	})
}

func (a *App) renderHomeDeckBackdrop(cover *ui.Bitmap, compact bool) {
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Draw(func(p *ui.Painter, r ui.Rect) {
		if cover == nil || cover == a.Art.CardBack() {
			p.FillGradient(r, theme.HeroCardGradient, 10)
			return
		}
		width, fade := r.W*0.62, float32(0.65)
		if compact {
			width, fade = r.W*0.78, 0.68
		} else if r.W < 900 {
			fade = 0.35
		}
		area := ui.Rect{X: r.X + r.W - width, Y: r.Y, W: width, H: r.H}
		w, h := cover.Size()
		fieldImage{bm: cover, card: h > w*5/4}.draw(p, area)
		p.FillGradient(area, ui.LinearGradient{From: theme.ColorSurface, To: theme.ColorSurface.Alpha(fade), Angle: 90, End: 0.78}, 0)
	})
}

func (a *App) renderHomeBreakdown(d *data.Deck, db *data.CardDB) {
	monsters, spells, traps := d.MainBreakdown(db)
	total := len(d.Main)
	ui.Box().Style(s.Width(s.Fill), s.MaxWidth(240), s.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, theme.ColorSurfaceHover, 1)
		segment := func(n int, ink s.Color) {
			w := r.W * float32(n) / float32(total)
			if w > 1 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w - 1, H: r.H}, ink, 1)
			}
			r.X += w
		}
		segment(monsters, theme.CatPeach)
		segment(spells, theme.CatTeal)
		segment(traps, theme.CatPink)
	})
	ui.Text(a.Tf("home.breakdown", monsters, spells, traps)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
}

func (a *App) renderHomeDeckActions(d *data.Deck) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Align(s.Center), s.Wrap(true)).Children(func() {
		if len(d.Main) > 0 {
			ui.PrimaryButton(a.T("deck.test_hand")).Style(s.Height(34), s.Padding(0, 12), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold)).OnClick(a.launchConfiguredHandTest)
		}
		ui.Button(a.T("home.edit")).Style(s.Height(34), s.Padding(0, 12), s.FontSize(theme.TypeSM)).OnClick(func() { a.SwitchTab(TabDeck) })
		if a.DeckDirty.Get() || len(a.DeckNames.Get()) == 0 {
			return
		}
		ui.Box().Style(s.Grow(1), s.MinWidth(132), s.MaxWidth(190)).Children(func() { a.renderHomeDeckSearch(d.Name) })
	})
	if a.DeckDirty.Get() {
		ui.Text(a.T("home.save_first")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
	}
}

func (a *App) renderHomeDeckSearch(current string) {
	query := ui.NewSignal("")
	box := ui.ComboboxBase(query)
	label := a.T("home.switch")
	box.Input.AutoComplete(ui.AutoCompleteList).Placeholder(label).Label(label).Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 8, 0, 30), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk),
		s.Background(theme.ColorSurfaceRaised), s.BorderWidth(1), s.BorderColor(theme.BorderStrong), s.Radius(7),
		s.Hover(s.BorderColor(theme.AccentBorder)), s.Focused(s.BorderColor(theme.ColorAccent)))
	ui.Icon(theme.IconSearch).IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(9), s.Top(10), s.Width(14), s.Height(14), s.TextColor(theme.InkSecondary))
	// Dismissing the popup also cancels the query, even when Escape keeps input focus.
	ui.Watch(box.Open, func(open, _ bool) {
		if !open && query.Get() != "" {
			query.Set("")
			box.Close()
		}
	})
	box.Popup(func(panel ui.Element) {
		panel.Style(s.Width(min(360, ui.Current().Size().Get().Width-24)), s.MaxHeight(300), s.Overflow(s.Scroll),
			s.Padding(theme.Sp1), s.Background(theme.ColorSurfaceRaised), s.BorderWidth(1), s.BorderColor(theme.BorderStrong),
			s.Radius(8), s.Shadow(theme.SoftCardShadow))
		ui.Dynamic(func() {
			filter := strings.ToLower(strings.TrimSpace(box.Filter()))
			for _, name := range a.DeckNames.Get() {
				if filter != "" && !strings.Contains(strings.ToLower(name), filter) {
					continue
				}
				box.Item(name).Label(name).Style(s.Width(s.Fill), s.Padding(9, 10), s.Shrink(0), s.Radius(5), s.Cursor(s.CursorPointer),
					s.Checked(s.Background(theme.AccentSubtle))).OnClick(func() {
					if name != current && !a.DeckDirty.Get() {
						a.loadDeckByName(name)
					}
				}).Children(func() {
					ink := theme.ColorInk
					if name == current {
						ink = theme.ColorAccentBright
					}
					ui.Text(name).Style(s.FontSize(theme.TypeSM), s.TextColor(ink), s.MaxLines(2)).TooltipTruncated()
				})
			}
		})
		box.Empty(func() {
			ui.Text(a.T("org.no_match")).Style(s.Padding(theme.Sp2), s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
		})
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
				homeHeading(theme.IconTrophy, a.T("home.stats"))
				if a.OBSOverlayStatus != nil && strings.HasPrefix(a.OBSOverlayStatus.Get(), "Running") {
					ui.Text(a.T("home.obs_live")).Style(s.TextColor(theme.StatusEmerald))
				}
				if a.SetStreamingMode.Get() {
					ui.Text(a.T("home.streaming_badge")).Style(s.TextColor(theme.InkSecondary))
				}
				ui.Button(a.T("home.reset")).Style(s.FontSize(theme.TypeXS), s.Padding(4, 10)).OnClick(a.ResetSessionStats)
			})
			ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(theme.Sp3)).Children(func() {
				index := 0
				cell := func(label, value, detail string) {
					column := ui.Column().Style(s.MinWidth(0), s.Gap(3))
					if index%cols != 0 {
						column = column.Style(s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.ColorBorder), s.Padding(0, 0, 0, theme.Sp4))
					}
					index++
					column.Children(func() {
						ui.Text(label).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
						ui.Text(value).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
						ui.Text(detail).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
					})
				}
				rate := func(n int, percent float64) string {
					if n == 0 {
						return "—"
					}
					return fmt.Sprintf("%.0f%%", percent)
				}
				cell(a.T("home.session"), fmt.Sprintf("%dW · %dL", session.Wins, session.Losses), a.T("history.win_rate")+"  "+rate(session.Total, session.WinRate))
				cell(a.T("history.overall"), fmt.Sprintf("%dW · %dL", all.Wins, all.Losses), a.T("history.win_rate")+"  "+rate(all.Total, all.WinRate))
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

func (a *App) homeListHeader(icon *ui.SVG, title, action, subTab string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp1), s.Wrap(true)).Children(func() {
		homeHeading(icon, title)
		ui.ButtonBase().Label(action).Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(3), s.Padding(5, 6),
			s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.AccentSubtle))).OnClick(func() {
			if subTab == "history" {
				a.ReloadMatchHistory()
			} else {
				a.ReplayQuery.Set("")
				a.ReplayStarOnly.Set(false)
			}
			a.ReplaysSubTab.Set(subTab)
			a.SwitchTab(TabReplays)
		}).Children(func() {
			ui.Text(action).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Medium), s.TextColor(theme.ColorAccentBright))
			homeIcon(theme.IconChevronRight, 13, theme.ColorAccentBright)
		})
	})
}

func homeListText(title, detail string) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
		ui.Text(title).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Medium), s.TextColor(theme.ColorInk), s.SingleLine(true)).TooltipTruncated()
		ui.Text(detail).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.SingleLine(true))
	})
}

func (a *App) renderHomeRecentMatches() {
	a.homeListHeader(theme.IconHistory, a.T("history.recent"), a.T("home.all_matches"), "history")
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
			homeBadge(ink, func() {
				ui.Text(result).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(ink))
			})
			homeListText(title, fmt.Sprintf("%s · T%d · %s", order, m.Turns, m.Timestamp.Format("01/02 15:04")))
			if m.ReplayPath != "" {
				ui.Button(a.T("replays.watch")).Style(s.Shrink(0), s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() { a.LaunchDuel(DuelLaunchConfig{Mode: "replay", Title: title, ReplayPath: m.ReplayPath}) })
			}
		})
	}
}

func (a *App) renderHomeRecentReplays() {
	a.homeListHeader(theme.IconPlay, a.T("home.recent_replays"), a.T("home.all_replays"), "replays")
	replays := a.Replays.Get()
	if len(replays) == 0 {
		ui.Text(a.T("replays.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
	}
	for _, rp := range replays[:min(5, len(replays))] {
		title := a.replayDisplayName(rp.Name)
		ui.ButtonBase().Label(title).Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.Sp3),
			s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover))).OnClick(func() {
			a.LaunchDuel(DuelLaunchConfig{Mode: "replay", Title: rp.Name, ReplayPath: rp.Path})
		}).Children(func() {
			homeBadge(theme.CatTeal, func() { homeIcon(theme.IconPlay, 16, theme.CatTeal) })
			homeListText(title, rp.ModTime.Format("2006/01/02 15:04"))
			ui.Text(rp.Format).Style(s.Shrink(0), s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			homeIcon(theme.IconChevronRight, 14, theme.InkMuted)
		})
	}
}
