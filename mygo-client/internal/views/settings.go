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
		ui.Dynamic(func() {
			compact := a.isCompact()
			outerPad := theme.Sp5
			cardPad := theme.Sp5
			ctrlW := s.Width(240)
			sliderW := s.Width(260)
			if compact {
				outerPad = theme.Sp3
				cardPad = theme.Sp4
				ctrlW = s.Width(s.Fill)
				sliderW = s.Width(s.Fill)
			}

			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(outerPad),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Gap(theme.Sp4)).Children(func() {
					// Section 1: Profile & Display
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(cardPad),
						s.Gap(theme.Sp3),
					).Children(func() {
						ui.Text("Profile & Display").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))

						formRow("Nickname", func() {
							ui.TextInput(a.SetNickname).Style(ctrlW)
						})
						formRow("Card Language", func() {
							ui.Dynamic(func() {
								langs := a.Languages.Get()
								if len(langs) == 0 {
									langs = []string{"English"}
								}
								ui.Select(a.SetLanguage, langs).Style(ctrlW)
							})
						})
						formRow("Prefer OCG Card Art", func() {
							ui.Switch(a.SetPreferOCG, "")
						})
						formRow("Show FPS Overlay", func() {
							ui.Switch(a.SetShowFPS, "")
						})
						formRow("VSync", func() {
							ui.Switch(a.SetVSync, "")
						})
						formRow("Custom Background", func() {
							ui.Dynamic(func() {
								bgPath := a.SetCustomBG.Get()
								lbl := "Default"
								if bgPath != "" {
									lbl = filepath.Base(bgPath)
								}
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.MaxWidth(140), s.SingleLine(true))
									ui.Button("Browse").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
										ui.Button("Reset").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.MaxWidth(140), s.SingleLine(true))
									ui.Button("Browse").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
										ui.Button("Reset").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.Art.SetCustomCardBack("")
											a.SetCustomCover.Set("")
											a.saveSettings()
										})
									}
								})
							})
						})
					})

					// Section 2: Audio Levels & Duel Rules
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(cardPad),
						s.Gap(theme.Sp3),
					).Children(func() {
						ui.Text("Audio & Duel Rules").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))

						formRow("Sound Effects", func() {
							ui.Row().Style(sliderW, s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								ui.Slider(a.SetSoundVol, 0, 1).Style(s.Grow(1), s.MinWidth(0))
								ui.Dynamic(func() {
									ui.Text(fmt.Sprintf("%d%%", int(a.SetSoundVol.Get()*100+0.5))).Style(s.Width(36), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
								})
								ui.Switch(a.SetEnableSound, "")
							})
						})
						formRow("Music", func() {
							ui.Row().Style(sliderW, s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
								ui.Slider(a.SetMusicVol, 0, 1).Style(s.Grow(1), s.MinWidth(0))
								ui.Dynamic(func() {
									ui.Text(fmt.Sprintf("%d%%", int(a.SetMusicVol.Get()*100+0.5))).Style(s.Width(36), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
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
						formRow("No Shuffle (Test / Solo)", func() {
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

						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2), s.Padding(theme.Sp2, 0, 0, 0)).Children(func() {
							ui.Text(a.Root).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
							ui.PrimaryButton("Save").Style(s.Padding(theme.Sp2, theme.Sp5)).OnClick(func() { a.saveSettings() })
						})
					})

					// Section 3: BGM Jukebox & SE/BGM Customization
					a.renderAudioCustomizerPanel()

					// Section 4: Repositories
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(cardPad),
						s.Gap(theme.Sp3),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text("Repositories").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							ui.Dynamic(func() {
								syncing := a.ReposSyncing.Get()
								lbl := "Sync All"
								if syncing {
									lbl = "Syncing..."
								}
								ui.PrimaryButton(lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									if !syncing {
										a.syncAllRepos()
									}
								})
							})
						})

						ui.Dynamic(func() {
							repos := a.Repos.Get()
							if len(repos) == 0 {
								ui.Text("No repositories configured").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
								return
							}
							ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								for _, item := range repos {
									r := item
									stColor := theme.ColorAccent
									if !r.Installed {
										stColor = theme.InkMuted
									}
									ui.Row().Style(
										s.Width(s.Fill),
										s.BorderWidth(0, 0, 1, 0),
										s.BorderColor(theme.ColorBorder),
										s.Padding(0, 0, theme.Sp2, 0),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(theme.Sp2),
									).Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
											ui.Text(r.Name).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
											ui.Text(r.RepoPath).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
										})
										ui.Text(r.Status).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(stColor), s.Shrink(0))
									})
								}
							})
						})

						ui.Dynamic(func() {
							if msg := a.ReposStatus.Get(); msg != "" {
								ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
							}
						})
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
	if a.Audio != nil {
		a.Audio.ApplySettings(a.Config.EnableSound, a.Config.EnableMusic, a.Config.SoundVolume, a.Config.MusicVolume)
	}
	if err := a.Config.Save(); err != nil {
		a.ShowToast("Save failed: " + err.Error())
		return
	}
	if prevLang != a.Config.Language {
		a.ReloadDBAsync(a.Config.Language)
		a.ShowToast("Saved · reloading " + a.Config.Language + " cards...")
		return
	}
	a.ShowToast("Saved")
}

func (a *App) syncAllRepos() {
	a.ReposSyncing.Set(true)
	a.ReposStatus.Set("Syncing repositories...")
	repos := a.Repos.Get()
	go func() {
		okCount, failCount := 0, 0
		for _, r := range repos {
			if !r.ShouldUpdate {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			_, err := data.SyncRepo(ctx, r)
			cancel()
			if err != nil {
				failCount++
			} else {
				okCount++
			}
		}
		summary := fmt.Sprintf("Synced %d repo(s)", okCount)
		if failCount > 0 {
			summary = fmt.Sprintf("Synced %d, %d failed", okCount, failCount)
		}
		updated := data.LoadRepos(a.Root)
		a.uiDo(func() {
			a.Repos.Set(updated)
			a.ReposSyncing.Set(false)
			a.ReposStatus.Set(summary)
			a.ShowToast(summary)
		})
		a.ReloadDBAsync(a.SetLanguage.Get())
	}()
}
