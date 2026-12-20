package views

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSettings() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Padding(24),
		).Children(func() {
			ui.Column().Style(s.Width(640), s.Gap(16)).Children(func() {
				// Panel 1: Client, Audio & Duel Settings
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.BgGlassDeep),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderGold),
					s.Radius(10),
					s.Padding(22),
					s.Gap(12),
				).Children(func() {
					formRow("Nickname", func() {
						ui.TextInput(a.SetNickname).Style(s.Width(240))
					})
					formRow("Card Language", func() {
						ui.Dynamic(func() {
							langs := a.Languages.Get()
							if len(langs) == 0 {
								langs = []string{"English"}
							}
							ui.Select(a.SetLanguage, langs).Style(s.Width(240))
						})
					})
					formRow("Prefer OCG Card Art", func() {
						ui.Switch(a.SetPreferOCG, "")
					})
					formRow("Sound Effects", func() {
						ui.Row().Style(s.Width(290), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Slider(a.SetSoundVol, 0, 1).Style(s.Grow(1))
							ui.Dynamic(func() {
								ui.Text(fmt.Sprintf("%d%%", int(a.SetSoundVol.Get()*100+0.5))).Style(s.Width(34), s.FontSize(12), s.TextColor(theme.TextMuted))
							})
							ui.Switch(a.SetEnableSound, "")
						})
					})
					formRow("Music", func() {
						ui.Row().Style(s.Width(290), s.Align(s.Center), s.Gap(10)).Children(func() {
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
					formRow("No Shuffle Deck (Test / Solo)", func() {
						ui.Switch(a.SetNoShuffle, "")
					})
					formRow("Hide Passcodes & Scopes", func() {
						ui.Switch(a.SetHidePasscodes, "")
					})
					formRow("Save Card Names in .ydk", func() {
						ui.Switch(a.SetAddCardNames, "")
					})
					formRow("Auto-Save Replays", func() {
						ui.Switch(a.SetAutoSaveReplay, "")
					})
					formRow("VSync", func() {
						ui.Switch(a.SetVSync, "")
					})
					formRow("Show FPS Overlay", func() {
						ui.Switch(a.SetShowFPS, "")
					})
					formRow("Custom Background", func() {
						ui.Dynamic(func() {
							bgPath := a.SetCustomBG.Get()
							lbl := "Default"
							if bgPath != "" {
								lbl = filepath.Base(bgPath)
							}
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(lbl).Style(s.FontSize(11.5), s.TextColor(theme.TextMuted), s.MaxWidth(150), s.SingleLine(true))
								ui.Button("Browse").Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
									go func() {
										if p, ok := data.PickImageFile("Select Custom Background", filepath.Join(a.Root, "textures")); ok && p != "" {
											if a.Art.SetCustomBackground(p) {
												a.uiDo(func() {
													a.SetCustomBG.Set(p)
													a.saveSettings()
												})
											}
										}
									}()
								})
								if bgPath != "" {
									ui.Button("Reset").Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {
										a.Art.SetCustomBackground("")
										a.SetCustomBG.Set("")
										a.saveSettings()
									})
								}
							})
						})
					})
					formRow("Custom Card Sleeve", func() {
						ui.Dynamic(func() {
							covPath := a.SetCustomCover.Get()
							lbl := "Default"
							if covPath != "" {
								lbl = filepath.Base(covPath)
							}
							ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(lbl).Style(s.FontSize(11.5), s.TextColor(theme.TextMuted), s.MaxWidth(150), s.SingleLine(true))
								ui.Button("Browse").Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
									go func() {
										if p, ok := data.PickImageFile("Select Custom Card Back", filepath.Join(a.Root, "textures")); ok && p != "" {
											if a.Art.SetCustomCardBack(p) {
												a.uiDo(func() {
													a.SetCustomCover.Set(p)
													a.saveSettings()
												})
											}
										}
									}()
								})
								if covPath != "" {
									ui.Button("Reset").Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {
										a.Art.SetCustomCardBack("")
										a.SetCustomCover.Set("")
										a.saveSettings()
									})
								}
							})
						})
					})

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(6, 0, 0, 0)).Children(func() {
						ui.Text(a.Root).Style(s.FontSize(11.5), s.TextColor(theme.TextDim), s.SingleLine(true))
						ui.PrimaryButton("Save").Style(s.Padding(8, 22)).OnClick(func() { a.saveSettings() })
					})
				})

				// Panel 2: BGM Jukebox & SE/BGM Customization
				a.renderAudioCustomizerPanel()

				// Panel 3: Vanilla EDOPro Repositories Manager (DeltaBagooska, LFLists, Puzzles, Languages)
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.BgGlassDeep),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderGold),
					s.Radius(10),
					s.Padding(22),
					s.Gap(12),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("Repositories").Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
						ui.Dynamic(func() {
							syncing := a.ReposSyncing.Get()
							lbl := "Sync All"
							if syncing {
								lbl = "Syncing..."
							}
							ui.PrimaryButton(lbl).Style(s.Padding(6, 16)).OnClick(func() {
								if !syncing {
									a.syncAllRepos()
								}
							})
						})
					})

					ui.Dynamic(func() {
						repos := a.Repos.Get()
						if len(repos) == 0 {
							ui.Text("No repositories configured in config/configs.json").Style(s.FontSize(12), s.TextColor(theme.TextMuted))
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for _, item := range repos {
								r := item
								stColor := theme.DuelEmerald
								if !r.Installed {
									stColor = theme.MillenniumAmber
								}
								ui.Row().Style(
									s.Width(s.Fill),
									s.BorderWidth(0, 0, 1, 0),
									s.BorderColor(theme.BorderSubtle),
									s.Padding(0, 0, 8, 0),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(10),
								).Children(func() {
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(r.Name).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
										ui.Text(r.RepoPath).Style(s.FontSize(11), s.TextColor(theme.TextDim), s.SingleLine(true))
									})
									ui.Text(r.Status).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(stColor), s.Shrink(0))
								})
							}
						})
					})

					ui.Dynamic(func() {
						if msg := a.ReposStatus.Get(); msg != "" {
							ui.Text(msg).Style(s.FontSize(12), s.TextColor(theme.MillenniumGold))
						}
					})
				})
			})
		})
	})
}

func (a *App) saveSettings() {
	prevLang := a.Config.Language
	a.Config.Nickname = a.SetNickname.Get()
	a.Config.Language = a.SetLanguage.Get()
	a.Config.PreferOCGArt = a.SetPreferOCG.Get()
	a.Config.EnableSound = a.SetEnableSound.Get()
	a.Config.EnableMusic = a.SetEnableMusic.Get()
	a.Config.SoundVolume = a.SetSoundVol.Get()
	a.Config.MusicVolume = a.SetMusicVol.Get()
	a.Config.VSync = a.SetVSync.Get()
	a.Config.ShowFPS = a.SetShowFPS.Get()
	a.Config.AutoChain = a.SetAutoChain.Get()
	a.Config.NoCheckDeck = a.SetNoCheckDeck.Get()
	a.Config.NoShuffleDeck = a.SetNoShuffle.Get()
	a.Config.HidePasscodes = a.SetHidePasscodes.Get()
	a.Config.AddCardNames = a.SetAddCardNames.Get()
	a.Config.AutoSaveReplay = a.SetAutoSaveReplay.Get()
	a.Config.ShowFPS = a.SetShowFPS.Get()
	a.Config.CustomBG = a.SetCustomBG.Get()
	a.Config.CustomCover = a.SetCustomCover.Get()
	a.Art.SetPreferOCG(a.Config.PreferOCGArt)

	if err := a.Config.Save(); err != nil {
		a.ShowToast("Save failed: " + err.Error())
		return
	}
	if prevLang != a.Config.Language {
		a.ReloadDBAsync(a.Config.Language)
	}
	a.ShowToast("Settings saved")
}

func (a *App) syncAllRepos() {
	repos := a.Repos.Get()
	if len(repos) == 0 {
		return
	}
	a.ReposSyncing.Set(true)
	a.ReposStatus.Set("Updating repositories...")
	go func() {
		updated := make([]data.RepoInfo, len(repos))
		copy(updated, repos)
		okCount := 0
		for i := range updated {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			st, err := data.SyncRepo(ctx, updated[i])
			cancel()
			if err != nil {
				updated[i].Status = "Error"
			} else {
				updated[i].Installed = true
				updated[i].Status = st
				okCount++
			}
			snap := make([]data.RepoInfo, len(updated))
			copy(snap, updated)
			a.uiDo(func() {
				a.Repos.Set(snap)
			})
		}
		a.uiDo(func() {
			a.ReposSyncing.Set(false)
			a.ReposStatus.Set(fmt.Sprintf("Synced %d/%d repositories", okCount, len(updated)))
			a.ReloadDBAsync(a.SetLanguage.Get())
		})
	}()
}
