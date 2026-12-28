package views

import (
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsSection int

const (
	settingsProfile settingsSection = iota
	settingsDuel
	settingsAudio
	settingsUpdates
	settingsSectionCount
)

func (a *App) renderSettingsNavigation(anchors *[settingsSectionCount]ui.Element) {
	ui.Dynamic(func() {
		compact := a.isCompact()
		pad := theme.Sp5
		if compact {
			pad = theme.Sp3
		}
		ui.Box().Style(s.Width(s.Fill), s.Shrink(0), s.Align(s.Center), s.Padding(theme.Sp1, pad, theme.Sp2, pad)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill), s.MaxWidth(1280), s.Wrap(true), s.Gap(theme.Sp2),
				s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.Padding(6, 10), s.Radius(12),
				s.Background(theme.WorkspaceGlass), s.BorderWidth(1), s.BorderColor(theme.NeosRim),
				s.Shadow(theme.SoftCardShadow),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X+12, r.Y+1, r.X+r.W-12, r.Y+1, 1, theme.NeosRimTop.Alpha(0.45))
			}).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
					for i, key := range [...]string{"settings.jump_profile", "settings.jump_duel", "settings.jump_audio", "settings.jump_updates"} {
						ui.Button(a.T(key)).Style(s.FontSize(theme.TypeSM), s.Padding(5, 10)).OnClick(func() {
							anchors[i].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true})
						})
					}
				})
				ui.PrimaryButton(a.T("common.save")).Style(s.FontSize(theme.TypeSM), s.Padding(5, 14), s.Shrink(0)).OnClick(a.saveSettings)
			})
		})
	})
}
