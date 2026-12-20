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
			s.MaxWidth(860),
			s.Padding(26, 30),
			s.Gap(18),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("Settings").Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(theme.TextPrimary))
					ui.Text("Synced directly with config/system.conf so both MyGo and classic EDOPro share your setup.").Style(
						s.FontSize(12.5),
						s.TextColor(theme.TextMuted),
					)
				})
				ui.PrimaryButton("Save Settings").Style(s.Padding(9, 18)).OnClick(func() {
					a.saveSettings()
				})
			})

			// Profile & Card Artwork
			settingsCard("Profile & Card Artwork", func() {
				settingRow("Player Nickname", "Displayed in Online / SrvPro rooms and Solo duels.", func() {
					ui.TextInput(a.SetNickname).Style(s.Width(220))
				})
				ui.Divider()
				settingRow("Prefer OCG Card Artwork", "Automatically fetch and display Japanese OCG card art from ./pics/ocg/ first.", func() {
					ui.Switch(a.SetPreferOCG, "")
				})
			})

			// Audio
			settingsCard("Audio & Music", func() {
				settingRow("Sound Effects", "Duel SFX, summons, chains, and UI feedback.", func() {
					ui.Switch(a.SetEnableSound, "")
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("SFX Volume").Style(s.Width(110), s.FontSize(12), s.TextColor(theme.TextSecondary))
					ui.Slider(a.SetSoundVol, 0, 1).Style(s.Grow(1))
					ui.Dynamic(func() {
						ui.Text(fmt.Sprintf("%d%%", int(a.SetSoundVol.Get()*100+0.5))).Style(
							s.Width(42), s.FontSize(12), s.TextColor(theme.TextPrimary),
						)
					})
				})
				ui.Divider()
				settingRow("Background Music", "Menu, Deck Studio, and Duel BGM tracks.", func() {
					ui.Switch(a.SetEnableMusic, "")
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text("Music Volume").Style(s.Width(110), s.FontSize(12), s.TextColor(theme.TextSecondary))
					ui.Slider(a.SetMusicVol, 0, 1).Style(s.Grow(1))
					ui.Dynamic(func() {
						ui.Text(fmt.Sprintf("%d%%", int(a.SetMusicVol.Get()*100+0.5))).Style(
							s.Width(42), s.FontSize(12), s.TextColor(theme.TextPrimary),
						)
					})
				})
			})

			// Gameplay & Graphics
			settingsCard("Gameplay & Renderer", func() {
				settingRow("Auto-Chain Prompts", "Automatically prompt for chainable effects during duels.", func() {
					ui.Switch(a.SetAutoChain, "")
				})
				ui.Divider()
				settingRow("Relaxed Deck Checks", "Allow testing custom / cross-format decks in local duels.", func() {
					ui.Switch(a.SetNoCheckDeck, "")
				})
				ui.Divider()
				settingRow("VSync", "Synchronize frame presentation with your monitor refresh rate.", func() {
					ui.Switch(a.SetVSync, "")
				})
				ui.Divider()
				settingRow("Runtime Asset Root", a.Root, func() {
					pill("Detected", theme.Green, theme.BgElevated)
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
		s.Padding(18, 20),
		s.Gap(12),
	).Children(func() {
		ui.Text(title).Style(
			s.FontSize(14.5),
			s.FontWeight(s.Bold),
			s.TextColor(theme.AccentFrost),
		)
		body()
	})
}

func settingRow(title, desc string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(16),
	).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
			ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(theme.TextMuted))
		})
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
	a.ShowToast("Settings saved to config/system.conf")
}
