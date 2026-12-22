package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openBanlistDiff() {
	names := a.BanlistNames.Get()
	cur := a.SelectedBanlist.Get()
	if cur == "" && len(names) > 0 {
		cur = names[0]
	}
	a.BanlistDiffNew.Set(cur)

	oldName := a.BanlistDiffOld.Get()
	if oldName == "" || oldName == cur {
		// Pick the next banlist in the list (typically the immediately preceding banlist).
		idx := -1
		for i, n := range names {
			if n == cur {
				idx = i
				break
			}
		}
		if idx >= 0 && idx+1 < len(names) {
			oldName = names[idx+1]
		} else if len(names) > 1 {
			oldName = names[0]
		} else {
			oldName = cur
		}
		a.BanlistDiffOld.Set(oldName)
	}
	a.BanlistDiffQuery.Set("")
	a.BanlistDiffOpen.Set(true)
}

func (a *App) renderBanlistDiffModal() {
	ui.Dynamic(func() {
		if !a.BanlistDiffOpen.Get() {
			return
		}
		_ = a.DeckVersion.Get()
		_ = a.Art.Version.Get()
		names := a.BanlistNames.Get()
		oldName := a.BanlistDiffOld.Get()
		newName := a.BanlistDiffNew.Get()
		query := a.BanlistDiffQuery.Get()
		onlyDeck := a.BanlistDiffOnlyDeck.Get()
		useJA := strings.HasPrefix(strings.ToLower(a.SetLanguage.Get()), "ja")

		db := a.GetDB()
		var oldBL, newBL *data.Banlist
		if db != nil {
			oldBL = db.BanlistByName(oldName)
			newBL = db.BanlistByName(newName)
		}
		fullRep := data.CompareBanlists(oldBL, newBL, db, a.CurrentDeck.Get(), useJA)
		rep := data.FilterBanlistDiff(fullRep, query, onlyDeck)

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
				s.MaxWidth(760),
				s.MaxHeight(720),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(a.T("banlist.diff_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.BanlistDiffOpen.Set(false)
					})
				})

				// Selector bar: Old -> Swap -> New
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Text(a.T("banlist.old")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					if len(names) > 0 {
						ui.Select(a.BanlistDiffOld, names).Style(s.Grow(1), s.MinWidth(180))
					}
					ui.Button("⇄ "+a.T("banlist.swap")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						o, n := a.BanlistDiffOld.Get(), a.BanlistDiffNew.Get()
						a.BanlistDiffOld.Set(n)
						a.BanlistDiffNew.Set(o)
					})
					ui.Text(a.T("banlist.new")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					if len(names) > 0 {
						ui.Select(a.BanlistDiffNew, names).Style(s.Grow(1), s.MinWidth(180))
					}
				})

				// Filter bar: Search + In Deck Only + summary counts
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.TextInput(a.BanlistDiffQuery).Placeholder(a.T("banlist.search_placeholder")).Style(s.Grow(1), s.MinWidth(180))
					btnStyle := []s.Attr{
						s.Padding(theme.Sp1, theme.Sp3),
						s.FontSize(theme.TypeXS),
						s.Radius(4),
						s.BorderWidth(1),
					}
					if onlyDeck {
						btnStyle = append(btnStyle, s.Background(theme.ColorAccent), s.BorderColor(theme.ColorAccent), s.TextColor(theme.ColorCanvas), s.FontWeight(s.Bold))
					} else {
						btnStyle = append(btnStyle, s.Background(theme.ColorCanvas), s.BorderColor(theme.ColorBorder), s.TextColor(theme.ColorInk))
					}
					deckLbl := fmt.Sprintf("%s (%d)", a.T("banlist.only_deck"), fullRep.DeckImpacted)
					ui.Button(deckLbl).Style(btnStyle...).OnClick(func() {
						a.BanlistDiffOnlyDeck.Set(!a.BanlistDiffOnlyDeck.Get())
					})
					ui.Text(fmt.Sprintf("%d %s", rep.TotalChanges, a.T("diff.changes"))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})

				// KPI summary strip
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
					renderBanlistKPI(a.T("banlist.forbidden"), len(rep.Forbidden), s.Hex("#E06666"))
					renderBanlistKPI(a.T("banlist.limited"), len(rep.Limited), s.Hex("#D98C3F"))
					renderBanlistKPI(a.T("banlist.semi_limited"), len(rep.SemiLimited), theme.ColorAccent)
					renderBanlistKPI(a.T("banlist.unlimited"), len(rep.Unlimited), s.Hex("#3FA982"))
				})

				// Diff body
				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						if fullRep.TotalChanges == 0 {
							ui.Text(a.T("banlist.identical")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#3FA982")))
							return
						}
						if rep.TotalChanges == 0 {
							ui.Text(a.T("banlist.no_matches")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
							return
						}
						a.renderBanlistDiffSection(a.T("banlist.forbidden"), rep.Forbidden, s.Hex("#E06666"))
						a.renderBanlistDiffSection(a.T("banlist.limited"), rep.Limited, s.Hex("#D98C3F"))
						a.renderBanlistDiffSection(a.T("banlist.semi_limited"), rep.SemiLimited, theme.ColorAccent)
						a.renderBanlistDiffSection(a.T("banlist.unlimited"), rep.Unlimited, s.Hex("#3FA982"))
					})
				})
			})
		})
	})
}

func renderBanlistKPI(label string, count int, col s.Color) {
	ui.Row().Style(
		s.Grow(1), s.MinWidth(130),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
		s.Radius(6), s.Padding(6, 10),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(theme.InkMuted), s.SingleLine(true))
		ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(col))
	})
}

func (a *App) renderBanlistDiffSection(title string, entries []data.BanlistDiffEntry, col s.Color) {
	if len(entries) == 0 {
		return
	}
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(theme.Sp3),
		s.Gap(5),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(title).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(col))
			ui.Text(fmt.Sprintf("%d", len(entries))).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
		})
		for _, e := range entries {
			a.renderBanlistDiffRow(e, col)
		}
	})
}

func (a *App) renderBanlistDiffRow(e data.BanlistDiffEntry, col s.Color) {
	code := e.Code
	badge := fmt.Sprintf("%d → %d", e.OldLimit, e.NewLimit)
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(3, 6),
		s.Radius(4),
		s.Align(s.Center),
		s.Gap(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.ColorSurface)),
	).OnClick(func() {
		if db := a.GetDB(); db != nil {
			if c := db.Cards[code]; c != nil {
				a.InspectedCard.Set(c)
			}
		}
	}).Children(func() {
		ui.Image(a.Art.Get(code)).Fit(ui.Cover).Style(s.Width(22), s.Height(32), s.Radius(2), s.Shrink(0))
		ui.Box().Style(
			s.Width(52), s.Padding(2, 4), s.Radius(4),
			s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(col),
			s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
		).Children(func() {
			ui.Text(badge).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(col))
		})
		ui.Text(e.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk), s.SingleLine(true))
		if e.InCurrentDeck {
			ui.Box().Style(
				s.Padding(2, 6), s.Radius(4),
				s.Background(theme.ColorAccent),
				s.Shrink(0),
			).Children(func() {
				ui.Text(a.T("banlist.in_deck")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorCanvas))
			})
		}
	})
}
