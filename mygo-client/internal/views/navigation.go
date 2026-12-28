package views

import (
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const railWidth float32 = 64

func useRail() bool {
	size := ui.Current().Size().Get()
	return size.Width >= 1000 && size.Height >= 560
}

func workspaceWidth() float32 {
	w := ui.Current().Size().Get().Width
	if useRail() {
		w -= railWidth
	}
	return w
}

func (a *App) showNavigation() bool {
	return a.ActiveTab.Get() != TabDuel || (!a.DuelActive.Get() && a.DuelViewFunc == nil)
}

func (a *App) renderRail() {
	ui.Column().Style(s.Width(railWidth), s.Height(s.Fill), s.Shrink(0), s.Background(theme.WorkspaceGlass),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.NeosRim), s.Padding(6, 0, 14), s.Align(s.Center), s.Gap(8)).Children(func() {
		for _, item := range navItems {
			if item.tab == TabDuel && !a.DuelActive.Get() && a.ActiveTab.Get() != TabDuel {
				continue
			}
			a.railTab(item.tab, item.icon, a.T(item.key))
			if item.tab == TabHome {
				ui.Box().Style(s.Width(28), s.Height(1), s.Margin(4, 0, 8), s.Background(theme.NeosRim))
			}
		}
		ui.Box().Style(s.Grow(1))
		ui.Column().Style(s.Align(s.Center), s.Gap(4), s.Padding(5), s.Radius(22), s.Background(theme.NeosBtnTint), s.BorderWidth(1), s.BorderColor(theme.NeosRim.Alpha(0.65))).Children(func() {
			ui.Dynamic(func() {
				jukeOpen := a.JukeboxOpen.Get()
				col := theme.NeosSignal
				bg := s.Transparent
				if jukeOpen {
					col = theme.NeosGold
					bg = theme.AccentSubtle
				}
				ui.ButtonBase().Label(a.T("nav.jukebox")).Tooltip(a.T("nav.jukebox")).Style(
					s.Width(34), s.Height(34), s.Shrink(0), s.Radius(10),
					s.Background(bg),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.ColorSurfaceHover)),
				).OnClick(func() { a.JukeboxOpen.Set(!jukeOpen) }).Children(func() {
					ui.Icon(theme.IconMusic).Style(s.Width(16), s.Height(16), s.TextColor(col))
				})
			})
			ui.Dynamic(func() {
				if a.AudioMuted.Get() {
					a.renderUtilityIcon(theme.IconMuted, a.T("jukebox.unmute"), theme.InkMuted, a.ToggleMute)
				} else {
					a.renderUtilityIcon(theme.IconVolume, a.T("jukebox.mute"), theme.ColorInk, a.ToggleMute)
				}
			})
		})
		a.railTab(TabSettings, theme.IconSettings, a.T("nav.settings"))
		if a.Exit != nil {
			ui.ButtonBase().Label(a.T("home.exit")).Tooltip(a.T("home.exit")).Style(
				s.Width(38), s.Height(38), s.Shrink(0), s.Radius(11),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(theme.StatusCrimson.Alpha(0.18))),
			).OnClick(a.Exit).Children(func() {
				ui.Icon(theme.IconExit).Style(s.Width(17), s.Height(17), s.TextColor(theme.InkSecondary))
			})
		}
	})
}

func (a *App) railTab(tab NavTab, icon *ui.SVG, label string) {
	active := a.ActiveTab.Get() == tab
	bg, ink, rim, barCol := s.Transparent, theme.InkSecondary, s.Transparent, theme.NeosSignal
	if active {
		if tab == TabHome {
			bg, ink, rim, barCol = theme.AccentSubtle, theme.NeosGold, theme.AccentBorder, theme.NeosGold
		} else {
			bg, ink, rim = theme.BlueSubtle, theme.NeosSignal, theme.BlueBorder
		}
	}
	ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		if active {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(10), s.Bottom(10), s.Width(3), s.Radius(2), s.Background(barCol))
		}
		ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(44), s.Height(44), s.Shrink(0), s.Radius(13), s.Background(bg),
			s.BorderWidth(1), s.BorderColor(rim), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(theme.NeosRim))).OnClick(func() { a.SwitchTab(tab) }).Children(func() {
			if tab == TabHome {
				ui.Box().Style(s.Width(32), s.Height(32)).Draw(theme.PaintMillenniumEmblem)
			} else {
				ui.Icon(icon).Style(s.Width(21), s.Height(21), s.TextColor(ink))
			}
		})
	})
}

func (a *App) renderPageHeader() {
	tab := a.ActiveTab.Get()
	key := map[NavTab]string{TabHome: "home.title", TabServers: "home.online", TabDeck: "home.decks", TabSolo: "home.duel", TabReplays: "home.replays", TabSettings: "nav.settings", TabDuel: "nav.duel"}[tab]
	h, pad, font := float32(56), theme.Sp3, theme.TypeXL
	if tab == TabHome {
		pad = max(theme.Sp5, (workspaceWidth()-lobbyWidth)/2)
		h, font = 74, 34
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(h), s.Shrink(0), s.Padding(0, pad), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text(a.T(key)).Style(s.FontWeight(s.Bold), s.LetterSpacing(-.6), s.FontSize(font), s.TextColor(theme.ColorInk))
		ui.Row().Style(
			s.Background(theme.NeosGlass),
			s.BorderWidth(1), s.BorderColor(theme.NeosRim),
			s.Radius(12), s.Padding(3, 4, 3, 10), s.Gap(8), s.Align(s.Center),
			s.Shadow(theme.SoftCardShadow),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X+12, r.Y+1, r.X+r.W-12, r.Y+1, 1, theme.NeosRimTop.Alpha(0.55))
		}).Children(func() {
			a.renderInlineTopFPS()
			a.renderClockPill()
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(theme.ColorBorder))
			ui.Select(a.SetUILang, i18n.Options()).Label(a.T("settings.ui_language")).Style(s.Width(112))
		})
	})
}
