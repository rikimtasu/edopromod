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
	ui.Column().Style(s.Width(railWidth), s.Height(s.Fill), s.Shrink(0), s.Background(theme.ColorTopBar),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.ColorBorder), s.Padding(6, 0, 12), s.Align(s.Center), s.Gap(6)).Draw(func(p *ui.Painter, r ui.Rect) {
		// Subtle metallic gold top-right edge accent along the rail divider
		p.Line(r.X+r.W-1, r.Y, r.X+r.W-1, r.Y+min(r.H, 110), 1.5, theme.ColorAccent.Alpha(0.45))
	}).Children(func() {
		for _, item := range navItems {
			if item.tab == TabDuel && !a.DuelActive.Get() && a.ActiveTab.Get() != TabDuel {
				continue
			}
			a.railTab(item.tab, item.icon, a.T(item.key))
			if item.tab == TabHome {
				ui.Box().Style(s.Width(32), s.Height(7), s.Margin(2, 0, 4)).Draw(func(p *ui.Painter, r ui.Rect) {
					cy := r.Y + r.H/2
					p.Line(r.X, cy, r.X+r.W/2-5, cy, 1, theme.ColorAccent.Alpha(0.35))
					p.Line(r.X+r.W/2+5, cy, r.X+r.W, cy, 1, theme.ColorAccent.Alpha(0.35))
					theme.PaintDiamondEmblem(p, ui.Rect{X: r.X + r.W/2 - 3, Y: cy - 3, W: 6, H: 6}, theme.ColorAccent.Alpha(0.7))
				})
			}
		}
		ui.Box().Style(s.Grow(1))
		// Sleek recessed console utility cluster (angular bevel, no bubbly pill capsule)
		ui.Column().Style(s.Align(s.Center), s.Gap(4), s.Padding(4), s.Radius(4), s.Background(theme.BgInput), s.BorderWidth(1), s.BorderColor(theme.ColorBorder)).Children(func() {
			ui.Dynamic(func() {
				jukeOpen := a.JukeboxOpen.Get()
				col := theme.ColorSecondary
				bg := s.Transparent
				if jukeOpen {
					col = theme.ColorAccentBright
					bg = theme.AccentSubtle
				}
				ui.ButtonBase().Label(a.T("nav.jukebox")).Tooltip(a.T("nav.jukebox")).Style(
					s.Width(34), s.Height(34), s.Shrink(0), s.Radius(3),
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
				s.Width(38), s.Height(36), s.Shrink(0), s.Radius(4),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(theme.StatusCrimson.Alpha(0.20))),
			).OnClick(a.Exit).Children(func() {
				ui.Icon(theme.IconExit).Style(s.Width(17), s.Height(17), s.TextColor(theme.InkSecondary))
			})
		}
	})
}

func (a *App) railTab(tab NavTab, icon *ui.SVG, label string) {
	active := a.ActiveTab.Get() == tab
	bg, ink, rim, barCol := s.Transparent, theme.InkMuted, s.Transparent, theme.ColorSecondary
	if active {
		if tab == TabHome {
			bg, ink, rim, barCol = theme.AccentSubtle, theme.ColorAccentBright, theme.AccentBorder, theme.ColorAccent
		} else {
			bg, ink, rim = theme.BlueSubtle, theme.ColorSecondary, theme.BlueBorder
		}
	}
	ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		if active {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(6), s.Bottom(6), s.Width(3), s.Background(barCol))
		}
		ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(44), s.Height(42), s.Shrink(0), s.Radius(4), s.Background(bg),
			s.BorderWidth(1), s.BorderColor(rim), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(theme.BorderStrong))).OnClick(func() { a.SwitchTab(tab) }).Children(func() {
			if tab == TabHome {
				ui.Box().Style(s.Width(32), s.Height(32)).Draw(theme.PaintMillenniumEmblem)
			} else {
				ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(ink))
			}
		})
	})
}

func (a *App) renderPageHeader() {
	tab := a.ActiveTab.Get()
	key := map[NavTab]string{TabHome: "home.title", TabServers: "home.online", TabDeck: "home.decks", TabSolo: "home.duel", TabReplays: "home.replays", TabSettings: "nav.settings", TabDuel: "nav.duel"}[tab]
	h, pad := float32(48), theme.Sp4
	if tab == TabHome {
		pad = max(theme.Sp5, (workspaceWidth()-lobbyWidth)/2)
		h = 52
	}
	ui.Row().Style(
		s.Width(s.Fill), s.Height(h), s.Shrink(0),
		s.Padding(0, pad), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, theme.SimHeaderBarGradient, 0)
		// Subtle imperial gold accent underline under the left title band
		p.Line(r.X, r.Y+r.H-1, r.X+min(r.W*0.26, 260), r.Y+r.H-1, 1.5, theme.ColorAccent.Alpha(0.55))
	}).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Box().Style(s.Width(10), s.Height(10), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
			})
			ui.Text(a.T(key)).Style(
				s.FontWeight(s.Bold), s.LetterSpacing(0.6), s.FontSize(theme.TypeLG), s.TextColor(theme.ColorInk),
				ui.TextShadow(0, 1, 3, s.RGBA(0, 0, 0, 0.7)),
			)
		})
		ui.Row().Style(
			s.Background(theme.BgInput),
			s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
			s.Radius(4), s.Padding(2, 4, 2, 10), s.Gap(8), s.Align(s.Center),
		).Children(func() {
			a.renderInlineTopFPS()
			a.renderClockPill()
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(theme.ColorBorder))
			ui.Select(a.SetUILang, i18n.Options()).Label(a.T("settings.ui_language")).Style(s.Width(108))
		})
	})
}
