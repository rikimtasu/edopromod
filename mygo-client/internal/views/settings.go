package views

import (
	"fmt"

	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSettings() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(760),
			s.Padding(24, 28),
			s.Gap(16),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("Settings").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
				ui.PrimaryButton("Save").Style(s.Padding(8, 20)).OnClick(func() {
					a.saveSettings()
				})
			})

			settingsCard("Profile & Art", func() {
				settingRow("Nickname", func() {
					ui.TextInput(a.SetNickname).Style(s.Width(220))
				})
				ui.Divider()
				settingRow("Prefer OCG Card Art", func() {
					ui.Switch(a.SetPreferOCG, "")
				})
			})

			settingsCard("Audio", func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
					ui.Text("Sound Effects").Style(s.Width(130), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary))
					ui.Slider(a.SetSoundVol, 0, 1).Style(s.Grow(1))
					ui.Dynamic(func() {
						ui.Text(fmt.Sprintf("%d%%", int(a.SetSoundVol.Get()*100+0.5))).Style(
							s.Width(38), s.FontSize(12), s.TextColor(theme.TextMuted),
						)
					})
					ui.Switch(a.SetEnableSound, "")
				})
				ui.Divider()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
					ui.Text("Music").Style(s.Width(130), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary))
					ui.Slider(a.SetMusicVol, 0, 1).Style(s.Grow(1))
					ui.Dynamic(func() {
						ui.Text(fmt.Sprintf("%d%%", int(a.SetMusicVol.Get()*100+0.5))).Style(
							s.Width(38), s.FontSize(12), s.TextColor(theme.TextMuted),
						)
					})
					ui.Switch(a.SetEnableMusic, "")
				})
			})

			settingsCard("Duel & Display", func() {
				settingRow("Auto-Chain Prompts", func() {
					ui.Switch(a.SetAutoChain, "")
				})
				ui.Divider()
				settingRow("Ignore Deck Check", func() {
					ui.Switch(a.SetNoCheckDeck, "")
				})
				ui.Divider()
				settingRow("VSync", func() {
					ui.Switch(a.SetVSync, "")
				})
				ui.Divider()
				settingRow("Asset Directory", func() {
					ui.Text(a.Root).Style(s.FontSize(12), s.TextColor(theme.TextMuted), s.SingleLine(true))
				})
			})
		})
	})
}

func settingsCard(title string, body func()) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(12),
		s.Padding(16, 20),
		s.Gap(12),
	).Children(func() {
		ui.Text(title).Style(
			s.FontSize(13.5),
			s.FontWeight(s.Bold),
			s.TextColor(theme.AccentFrost),
		)
		body()
	})
}

func settingRow(title string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary))
		control()
	})
}

func (a *App) saveSettings() {
	a.Config.Nickname = a.SetNickname.Get()
	a.Config.PreferOCGArt = a.SetPreferOCG.Get()
	a.Config.EnableSound = a.SetEnableSound.Get()
	a.Config.EnableMusic = a.SetEnableMusic.Get()
	a.Config.SoundVolume = a.SetSoundVol.Get()
	a.Config.MusicVolume = a.SetMusicVol.Get()
	a.Config.VSync = a.SetVSync.Get()
	a.Config.ShowFPS = a.SetShowFPS.Get()
	a.Config.AutoChain = a.SetAutoChain.Get()
	a.Config.NoCheckDeck = a.SetNoCheckDeck.Get()
	a.Art.SetPreferOCG(a.Config.PreferOCGArt)
	if err := a.Config.Save(); err != nil {
		a.ShowToast("Save failed: " + err.Error())
		return
	}
	a.ShowToast("Settings saved")
}
