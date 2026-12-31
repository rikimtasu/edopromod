package views

import (
	"fmt"
	"math"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const lobbyWidth float32 = 1344

// Keep the star chart fixed behind the scrolling lobby. The outer orbits are
// visible beside the panels on wide screens and through the gaps on laptops.
func paintLobbySky(p *ui.Painter, r ui.Rect) {
	p.FillGradient(r, ui.LinearGradient{From: s.Hex("#302B54"), To: s.Hex("#09142C"), Angle: 150}, 0)
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.88, Y: 0.29},
		Stops: []ui.GradientStop{
			{Color: s.Hex("#17608A"), At: 0},
			{Color: s.RGBA(26, 67, 112, 0.68), At: 0.42},
			{Color: s.RGBA(13, 29, 57, 0), At: 1},
		},
	}, 0)
	gold, ice := s.Hex("#F6CE83"), s.Hex("#98DFFF")
	for i := 1; i <= 180; i++ {
		x := r.X + r.W*float32(i*317%997)/997
		y := r.Y + r.H*float32(i*i*43%991)/991
		if i%11 == 0 {
			paintDiamond(p, x, y, 2.6, gold.Alpha(0.75))
		} else {
			p.Fill(ui.Rect{X: x, Y: y, W: 1.5, H: 1.5}, ice.Alpha(0.55), 0)
		}
	}
	for side, ink := range []s.Color{gold, ice} {
		cx := r.X + r.W*(0.18+0.64*float32(side))
		cy := r.Y + r.H*(0.67-0.36*float32(side))
		rad := min32(r.W*0.26, r.H*0.48)
		for _, k := range []float32{0.58, 0.94, 1} {
			p.StrokePath(polygonPath(cx, cy, rad*k, 144, 0), 1, ink.Alpha(0.24))
		}
		p.StrokePath(polygonPath(cx, cy, rad, 6, 0), 1, ink.Alpha(0.19))
		for i := range 36 {
			a := float64(i) * math.Pi / 18
			dx, dy := rad*float32(math.Cos(a)), rad*float32(math.Sin(a))
			p.Line(cx+0.96*dx, cy+0.96*dy, cx+dx, cy+dy, 1, ink.Alpha(0.36))
			if i%6 == 0 {
				paintDiamond(p, cx+dx, cy+dy, 4, ink)
			}
		}
	}
}

func (a *App) renderHome() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			cols, pad, gap := 2, theme.Sp5, theme.Sp4
			if ui.Current().Size().Get().Height <= 820 {
				gap = theme.Sp3
			}
			if compact {
				cols, pad, gap = 1, theme.Sp3, theme.Sp2
			}
			top := gap
			if useRail() {
				top = 0
			}
			ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(top, pad, pad)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(lobbyWidth), s.Gap(gap)).Children(func() {
					a.renderPlayModes(compact, gap)
					a.renderHomeDestinations(compact)
					a.renderHomeDeckCard(compact)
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

func (a *App) renderPlayModes(compact bool, gap float32) {
	width := min(workspaceWidth(), lobbyWidth)
	height := max(108, min(width*.112, ui.Current().Size().Get().Height*.155))
	bar, font, pad := float32(46), float32(22), theme.Sp4
	if width < 1000 {
		bar, font, pad = 40, 18, theme.Sp3
	}
	if compact {
		height, bar, font, pad = 80, 34, theme.TypeMD, theme.Sp2
	}
	ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(gap)).Children(func() {
		for _, m := range []struct {
			key        string
			tab        NavTab
			accent     s.Color
			fillGrad   ui.LinearGradient
			borderGrad ui.LinearGradient
			icon       *ui.SVG
			tag        string
		}{
			{"home.online", TabServers, theme.ColorAccent, theme.SimGoldBannerGradient, theme.MetallicGoldBorder, theme.IconTrophy, "PVP"},
			{"home.duel", TabSolo, theme.ColorSecondary, theme.SimCyanBannerGradient, theme.MetallicCyanBorder, theme.IconSwords, "PVE"},
		} {
			label := a.T(m.key)
			accent := m.accent
			fillG := m.fillGrad
			borderG := m.borderGrad
			cut := float32(18)
			if compact {
				cut = 10
			}
			ui.ButtonBase().Label(label).Tooltip(a.T(m.key+"_desc")).Style(
				s.Width(s.Fill), s.MinWidth(0), s.Height(height), s.Overflow(s.Clip),
				s.Background(s.Transparent), s.Padding(0, pad),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp3),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(accent.Alpha(0.08))),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintAsymPlaque(p, r, cut, fillG, borderG, accent)
			}).OnClick(func() { a.SwitchTab(m.tab) }).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
					ui.Box().Style(
						s.Width(bar), s.Height(bar), s.Shrink(0), s.Radius(3),
						s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.55)),
						s.Align(s.Center), s.Justify(s.Center),
					).DrawOver(func(p *ui.Painter, r ui.Rect) {
						theme.PaintCornerBrackets(p, r, 6, 1.2, accent)
					}).Children(func() {
						homeIcon(m.icon, bar*.48, accent)
					})
					ui.Column().Style(s.Grow(1), s.Gap(3), s.MinWidth(0)).Children(func() {
						if !compact {
							ui.Text(m.tag).Style(
								s.Font(theme.UIFontMono), s.FontSize(10), s.FontWeight(s.Bold),
								s.LetterSpacing(1.4), s.TextColor(accent),
							)
						}
						ui.Text(label).Style(
							s.FontSize(font), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.MaxLines(1),
							ui.TextShadow(0, 1, 4, s.RGBA(0, 0, 0, 0.8)),
						)
						if !compact {
							ui.Text(a.T(m.key+"_desc")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary), s.SingleLine(true))
						}
					})
				})
				if !compact {
					ui.Box().Style(
						s.Shrink(0), s.Padding(6, 12), s.Radius(3),
						s.Background(accent.Alpha(0.14)), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.55)),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text("▸").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(accent))
					})
				}
			})
		}
	})
}

func (a *App) renderHomeDestinations(compact bool) {
	cols, gap, padV, padH := 4, theme.Sp3, theme.Sp2, theme.Sp3
	if compact {
		cols, gap, padV, padH = 2, theme.Sp2, theme.Sp1, theme.Sp2
	}
	ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(gap)).Children(func() {
		for _, item := range []struct {
			icon   *ui.SVG
			key    string
			tab    NavTab
			accent s.Color
		}{
			{theme.IconCards, "home.decks", TabDeck, theme.ColorAccent},
			{theme.IconSparkles, "solo.puzzles", TabSolo, theme.ColorSecondary},
			{theme.IconPlay, "home.replays", TabReplays, theme.CatTeal},
			{theme.IconSettings, "home.settings", TabSettings, theme.InkSecondary},
		} {
			if compact && (item.tab == TabSolo || item.tab == TabSettings) {
				continue
			}
			label := a.T(item.key)
			accent := item.accent
			ui.ButtonBase().Label(label).Style(
				s.Width(s.Fill), s.MinWidth(0), s.Padding(padV, padH), s.Gap(theme.Sp2),
				s.Direction(s.Horizontal), s.Align(s.Center), s.Radius(4), s.Cursor(s.CursorPointer),
				s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
				s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(accent.Alpha(0.75))),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, theme.SimPanelGradient, 4)
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 4, W: 2.5, H: max(0, r.H-8)}, accent.Alpha(0.85), 0)
			}).OnClick(func() {
				if item.tab == TabSolo {
					a.SoloSubMode.Set("Puzzles")
				}
				if item.tab == TabReplays {
					a.ReplaysSubTab.Set("replays")
				}
				a.SwitchTab(item.tab)
			}).Children(func() {
				homeIcon(item.icon, 16, accent)
				ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
				if !compact {
					homeIcon(theme.IconChevronRight, 13, theme.InkMuted)
				}
			})
		}
	})
}

func homePanel(content func()) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Background(theme.ColorSurface), s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder), s.Radius(4), s.Padding(theme.Sp3, theme.Sp4), s.Gap(theme.Sp2)).Draw(func(p *ui.Painter, r ui.Rect) {
		theme.PaintSimPanel(p, r, theme.ColorAccent)
	}).Children(content)
}

func homeIcon(icon *ui.SVG, size float32, ink s.Color) {
	ui.Icon(icon).Style(s.Width(size), s.Height(size), s.Shrink(0), s.TextColor(ink))
}

func homeBadge(ink s.Color, content func()) {
	ui.Box().Style(s.Width(28), s.Height(28), s.Shrink(0), s.Radius(3), s.Background(ink.Alpha(0.14)),
		s.BorderWidth(1), s.BorderColor(ink.Alpha(0.45)),
		s.Align(s.Center), s.Justify(s.Center)).Children(content)
}

func homeHeading(icon *ui.SVG, label string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
		homeIcon(icon, 15, theme.ColorAccent)
		ui.Text(strings.ToUpper(label)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.LetterSpacing(0.9), s.TextColor(theme.ColorAccentBright))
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
		pad, cardWidth, titleSize := theme.Sp4, float32(108), float32(30)
		if compact {
			pad, cardWidth, titleSize = theme.Sp3, 68, 22
		} else if size.Width < 960 || size.Height <= 820 {
			pad, cardWidth, titleSize = theme.Sp4, 96, theme.TypeXL
		}
		open := func() { a.OpenCardArtLightbox(key) }
		renderCover := func() {
			ui.ButtonBase().Label(a.T("home.key_card")).Tooltip(a.T("card.preview")).Style(s.Shrink(0), s.Cursor(s.CursorPointer),
				s.Radius(3), s.Shadow(theme.SoftCardShadow), s.BorderWidth(1.5), s.BorderColor(theme.ColorAccent.Alpha(0.7)),
				s.Padding(2), s.Background(theme.BgInput),
				s.Hover(s.BorderColor(theme.ColorAccentBright))).DrawOver(func(p *ui.Painter, r ui.Rect) {
				theme.PaintCornerBrackets(p, r, 10, 1.6, theme.ColorAccentBright)
			}).OnClick(open).Children(func() {
				ui.Dynamic(func() {
					_ = a.Art.Version.Get()
					if a.Art.FullVersion != nil {
						_ = a.Art.FullVersion.Get()
					}
					ui.Image(a.Art.GetFullCard(key)).Fit(ui.Contain).Style(s.Width(cardWidth), s.Height(cardWidth*1.45), s.Radius(2))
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
				badge = badge.Style(s.Position(s.Absolute), s.Right(theme.Sp4), s.Top(theme.Sp4), s.Radius(3),
					s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Padding(4, 8))
			}
			badge.Children(func() {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(1), s.Background(ink))
				ui.Text(status).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkSecondary))
			})
		}
		ui.Column().Style(s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1), ui.BorderGradient(&theme.MetallicGoldBorder),
			s.Radius(4), s.Overflow(s.Clip), s.Padding(pad), s.Gap(theme.Sp3), s.Shadow(theme.SoftCardShadow)).Draw(func(p *ui.Painter, r ui.Rect) {
			theme.PaintArenaBackdrop(p, r, theme.ColorAccent)
		}).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(pad)).Children(func() {
				if key != 0 && !wide {
					renderCover()
				}
				info := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp2))
				if wide {
					leftW := min(float32(410), max(float32(344), workspaceWidth()*0.34))
					info = info.Style(s.Width(leftW), s.Grow(0), s.Shrink(0))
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
						s.BorderWidth(0, 0, 0, 1), s.BorderColor(theme.ColorBorder)).Children(func() {
						ui.Text(card.DisplayName(lang)).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.MaxLines(2), s.TextColor(theme.ColorInk))
						if stats := card.StatSummary(); stats != "" {
							ui.Text(stats).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccentBright))
						}
						if text := strings.TrimSpace(card.DisplayDesc(lang)); text != "" {
							ui.Text(text).Style(s.Width(s.Fill), s.FontSize(theme.TypeSM), s.LineHeight(1.34), s.MaxLines(3), s.TextColor(theme.InkSecondary))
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

func (a *App) renderHomeBreakdown(d *data.Deck, db *data.CardDB) {
	monsters, spells, traps := d.MainBreakdown(db)
	total := len(d.Main)
	ui.Box().Style(s.Width(s.Fill), s.MaxWidth(240), s.Height(5)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, theme.BgInput, 1)
		segment := func(n int, ink s.Color) {
			w := r.W * float32(n) / float32(total)
			if w > 1.5 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w - 1.5, H: r.H}, ink, 1)
			}
			r.X += w
		}
		segment(monsters, theme.CatPeach)
		segment(spells, theme.CatTeal)
		segment(traps, theme.CatPink)
	})
	ui.Text(a.Tf("home.breakdown", monsters, spells, traps)).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.TextColor(theme.InkSecondary))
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
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
					homeHeading(theme.IconTrophy, a.T("home.stats"))
					if a.OBSOverlayStatus != nil && strings.HasPrefix(a.OBSOverlayStatus.Get(), "Running") {
						renderSmallPill(a.T("home.obs_live"), theme.StatusEmerald, theme.StatusEmerald.Alpha(0.14), theme.StatusEmerald.Alpha(0.4))
					}
					if a.SetStreamingMode.Get() {
						renderSmallPill(a.T("home.streaming_badge"), theme.NeosSignal, theme.BlueSubtle, theme.BlueBorder)
					}
				})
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
						ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.LetterSpacing(0.3), s.TextColor(theme.InkMuted))
						ui.Text(value).Style(s.Font(theme.UIFontMono), s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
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
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp3), s.Padding(5, 8), s.Radius(3),
			s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(theme.BorderSubtle)).Children(func() {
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
		fmtCol, fmtBg := theme.ColorAccent, theme.AccentSubtle
		if rp.Format == "yrp3d" {
			fmtCol, fmtBg = theme.DuelCyan, theme.BlueSubtle
		} else if rp.Format != "yrpX" {
			fmtCol, fmtBg = theme.InkMuted, theme.ColorSurface
		}
		ui.ButtonBase().Label(title).Style(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.Sp3),
			s.Padding(5, 8), s.Radius(3), s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(theme.BorderSubtle),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(theme.ColorAccent.Alpha(0.55)))).OnClick(func() {
			a.LaunchDuel(DuelLaunchConfig{Mode: "replay", Title: rp.Name, ReplayPath: rp.Path})
		}).Children(func() {
			homeBadge(theme.CatTeal, func() { homeIcon(theme.IconPlay, 16, theme.CatTeal) })
			homeListText(title, rp.ModTime.Format("2006/01/02 15:04"))
			ui.Box().Style(s.Shrink(0), s.Padding(2, 6), s.Radius(4), s.Background(fmtBg)).Children(func() {
				ui.Text("."+rp.Format).Style(s.Font(theme.UIFontMono), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(fmtCol))
			})
			homeIcon(theme.IconChevronRight, 14, theme.InkMuted)
		})
	}
}
