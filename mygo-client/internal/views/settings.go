package views

import (
	"fmt"

	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSettings() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(28, 24),
		).Children(func() {
			ui.Column().Style(
				s.Width(580),
				s.Background(theme.BgGlassDeep),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderGold),
				s.Radius(10),
				s.Padding(24),
				s.Gap(12),
			).Children(func() {
				formRow("Nickname", func() {
					ui.TextInput(a.SetNickname).Style(s.Width(220))
				})
				formRow("Prefer OCG Card Art", func() {
					ui.Switch(a.SetPreferOCG, "")
				})
				formRow("Sound Effects", func() {
					ui.Row().Style(s.Width(280), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Slider(a.SetSoundVol, 0, 1).Style(s.Grow(1))
						ui.Dynamic(func() {
							ui.Text(fmt.Sprintf("%d%%", int(a.SetSoundVol.Get()*100+0.5))).Style(s.Width(34), s.FontSize(12), s.TextColor(theme.TextMuted))
						})
						ui.Switch(a.SetEnableSound, "")
					})
				})
				formRow("Music", func() {
					ui.Row().Style(s.Width(280), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Slider(a.SetMusicVol, 0, 1).Style(s.Grow(1))
						ui.Dynamic(func() {
							ui.Text(fmt.Sprintf("%d%%", int(a.SetMusicVol.Get()*100+0.5))).Style(s.Width(34), s.FontSize(12), s.TextColor(theme.TextMuted))
						})
						ui.Switch(a.SetEnableMusic, "")
					})
				})
				formRow("Auto-Chain Prompts", func() {
					ui.Switch(a.SetAutoChain, "")
				})
				formRow("Ignore Deck Check", func() {
					ui.Switch(a.SetNoCheckDeck, "")
				})
				formRow("VSync", func() {
					ui.Switch(a.SetVSync, "")
				})

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(8, 0, 0, 0)).Children(func() {
					ui.Text(a.Root).Style(s.FontSize(11.5), s.TextColor(theme.TextDim), s.SingleLine(true))
					ui.PrimaryButton("Save").Style(s.Padding(8, 20)).OnClick(func() { a.saveSettings() })
				})
			})
		})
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
	a.ShowToast("Saved")
}
