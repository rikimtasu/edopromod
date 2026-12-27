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
		ui.Box().Style(s.Width(s.Fill), s.Shrink(0), s.Align(s.Center), s.Padding(theme.Sp2, pad),
			s.Background(theme.ColorTopBar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.BorderDefault)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MaxWidth(1280), s.Wrap(true), s.Gap(theme.Sp2), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
					for i, key := range [...]string{"settings.jump_profile", "settings.jump_duel", "settings.jump_audio", "settings.jump_updates"} {
						ui.Button(a.T(key)).Style(s.FontSize(theme.TypeSM), s.Padding(5, 9)).OnClick(func() {
							anchors[i].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start, NearestContainer: true})
						})
					}
				})
				ui.PrimaryButton(a.T("common.save")).Style(s.FontSize(theme.TypeSM), s.Padding(5, 12), s.Shrink(0)).OnClick(a.saveSettings)
			})
		})
	})
}
