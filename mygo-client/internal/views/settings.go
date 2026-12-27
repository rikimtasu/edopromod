package views

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The same picker is used before and during a duel. Decode first, then save
// only successful selections so a failed load leaves the active image intact.
func (a *App) applyFieldImage(path string, playmat bool) {
	if playmat {
		p2 := a.SetCustomPlaymatP2.Get()
		var ok bool
		if path != "" && p2 != "" {
			ok = a.Art.SetSplitPlaymat(path, p2)
		} else {
			ok = a.Art.SetCustomPlaymat(path)
		}
		a.uiDo(func() {
			if !ok {
				a.ShowToast("Could not load " + filepath.Base(path) + ". Choose another image.")
				return
			}
			a.Config.DisableAutoPlaymat = path == "" && p2 == ""
			a.SetCustomPlaymat.Set(path)
			a.saveSettings()
		})
		return
	}
	ok := a.Art.SetCustomBackground(path)
	a.uiDo(func() {
		if !ok {
			a.ShowToast("Could not load " + filepath.Base(path) + ". Choose another image.")
			return
		}
		a.SetCustomBG.Set(path)
		a.saveSettings()
	})
}

func (a *App) applySplitPlaymatP2(p2Path string) {
	p1 := a.SetCustomPlaymat.Get()
	var ok bool
	if p2Path == "" {
		ok = a.Art.SetCustomPlaymat(p1)
	} else if p1 != "" {
		ok = a.Art.SetSplitPlaymat(p1, p2Path)
	} else {
		ok = a.Art.SetCustomPlaymat(p2Path)
	}
	a.uiDo(func() {
		if !ok {
			a.ShowToast("Could not load " + filepath.Base(p2Path) + ". Choose another image.")
			return
		}
		a.SetCustomPlaymatP2.Set(p2Path)
		a.saveSettings()
	})
}

func (a *App) applyActiveAssetPack(packID string) {
	packID = strings.TrimSpace(packID)
	if packID == "" {
		if a.Audio != nil {
			a.Audio.SetAssetPack("")
		}
		a.Art.SetAssetPackDir("")
		// Restore user's configured playmat/sleeve or default
		p1, p2 := a.SetCustomPlaymat.Get(), a.SetCustomPlaymatP2.Get()
		if p1 != "" && p2 != "" {
			a.Art.SetSplitPlaymat(p1, p2)
		} else {
			a.Art.SetCustomPlaymat(p1)
		}
		a.Art.SetCustomCardBack(a.SetCustomCover.Get())
		a.SetActiveAssetPack.Set("")
		a.saveSettings()
		a.ShowToast("Switched to default asset pack")
		return
	}
	pack, ok := data.FindAssetPack(a.Root, packID)
	if !ok {
		a.ShowToast("Asset pack not found: " + packID)
		return
	}
	if a.Audio != nil {
		a.Audio.SetAssetPack(pack.Dir)
	}
	a.Art.SetAssetPackDir(pack.Dir)
	if pack.HasSplitField() {
		a.Art.SetSplitPlaymat(pack.FieldP1Path, pack.FieldP2Path)
	} else if pack.PlaymatPath != "" {
		a.Art.SetCustomPlaymat(pack.PlaymatPath)
	} else {
		// Audio-only pack: preserve/restore the user's configured playmat.
		p1, p2 := a.SetCustomPlaymat.Get(), a.SetCustomPlaymatP2.Get()
		if p1 != "" && p2 != "" {
			a.Art.SetSplitPlaymat(p1, p2)
		} else {
			a.Art.SetCustomPlaymat(p1)
		}
	}
	if pack.SleevePath != "" {
		a.Art.SetCustomCardBack(pack.SleevePath)
	} else {
		a.Art.SetCustomCardBack(a.SetCustomCover.Get())
	}
	a.SetActiveAssetPack.Set(pack.ID)
	a.saveSettings()
	a.ShowToast(fmt.Sprintf("Loaded pack: %s (%s)", pack.Name, pack.SummaryLine()))
}

func (a *App) renderSplitPlaymatP2Picker() {
	ui.Dynamic(func() {
		_ = a.Art.Version.Get()
		p2 := a.SetCustomPlaymatP2.Get()
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			if p2 != "" {
				ui.Text(filepath.Base(p2)).Style(s.FontSize(11), s.TextColor(theme.ColorAccent))
			} else {
				ui.Text("Single Mat").Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
			}
			ui.Button(a.T("common.browse")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
				go func() {
					if p, ok := data.PickImageFile("Select Opponent Half-Field (Split Board)", filepath.Join(a.Root, "textures")); ok && p != "" {
						a.applySplitPlaymatP2(p)
					}
				}()
			})
			if p2 != "" {
				ui.Button(a.T("common.reset")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() { a.applySplitPlaymatP2("") })
			}
		})
	})
}

func (a *App) buildImportPackOptions() data.ImportPackOptions {
	opts := data.DefaultImportPackOptions()
	if a.PackImportSFX != nil {
		opts.IncludeSFX = a.PackImportSFX.Get()
	}
	if a.PackImportBGM != nil {
		opts.IncludeBGM = a.PackImportBGM.Get()
	}
	if a.PackImportFields != nil {
		opts.IncludeFields = a.PackImportFields.Get()
	}
	if a.PackImportSleeves != nil {
		opts.IncludeSleeves = a.PackImportSleeves.Get()
	}
	if a.PackImportCutIns != nil {
		opts.IncludeCutIns = a.PackImportCutIns.Get()
	}
	return opts
}

func (a *App) renderAssetPacksSection() {
	ui.Dynamic(func() {
		_ = a.AssetPacksVersion.Get()
		activeID := a.SetActiveAssetPack.Get()
		packs := data.DiscoverAssetPacks(a.Root)
		statusMsg := a.PackImportStatus.Get()

		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Lightweight Asset Packs & Master Duel Importer").Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text("Drop-in packs under packs/<name>/ (SFX, BGM, split playfields, sleeves, 2D Ace Cut-ins — ~50–180 MB instead of 30 GB).").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Gap(theme.Sp1)).Children(func() {
					ui.Button("Rescan Packs").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.AssetPacksVersion.Set(a.AssetPacksVersion.Get() + 1)
					})
					ui.Button("Detect Steam MD").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						go func() {
							paths := data.DetectSteamMasterDuelPaths()
							if len(paths) == 0 {
								a.uiDo(func() {
									a.PackImportStatus.Set("Steam Master Duel not found automatically. Enter a local Master Duel install or custom pack folder path below.")
								})
								return
							}
							info := data.InspectMasterDuelInstall(paths[0])
							msg := fmt.Sprintf("Detected Steam MD: %s — ready for direct 1-click extraction (~55–75 MB, skipping 3D bloat).", info.Path)
							a.uiDo(func() {
								a.PackImportPath.Set(info.Path)
								a.PackImportStatus.Set(msg)
							})
						}()
					})
					ui.PrimaryButton("1-Click Steam MD Extract").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						opts := a.buildImportPackOptions()
						if !opts.HasAnyCategory() {
							a.PackImportStatus.Set("Select at least one category (SFX, BGM, Playfields, Sleeves, or Cut-Ins) first.")
							return
						}
						a.PackImportStatus.Set("Locating Steam Master Duel & extracting selected categories...")
						go func() {
							src := strings.TrimSpace(a.PackImportPath.Get())
							if src == "" || !data.IsRawMasterDuelInstall(src) {
								paths := data.DetectSteamMasterDuelPaths()
								if len(paths) == 0 {
									a.uiDo(func() {
										a.PackImportStatus.Set("Steam Master Duel not found automatically. Enter your Master Duel folder path below and click Import.")
									})
									return
								}
								src = paths[0]
							}
							res, err := data.ExtractMasterDuelLocalData(a.Root, src, "master-duel", opts)
							a.uiDo(func() {
								a.PackImportPath.Set(src)
								if err != nil {
									a.PackImportStatus.Set("Extraction failed: " + err.Error())
									return
								}
								a.PackImportStatus.Set(fmt.Sprintf("Extracted %q (%s): %d SFX, %d BGM, %d fields, %d sleeves, %d cut-ins — ready!",
									res.PackID, data.FormatByteSize(res.TotalBytes), res.SFXImported, res.BGMImported, res.FieldsCopied, res.SleevesFound, res.CutInsCopied))
								a.AssetPacksVersion.Set(a.AssetPacksVersion.Get() + 1)
								a.applyActiveAssetPack(res.PackID)
							})
						}()
					})
				})
			})

			// Selective category filter pills + quick presets (SFX / BGM / Playfields / Sleeves / Cut-Ins)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
				ui.Text("Import:").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
				renderTogglePill := func(label string, sig *ui.Signal[bool]) {
					if sig == nil {
						return
					}
					on := sig.Get()
					bg, bd, fg := theme.ColorCanvas, theme.ColorBorder, theme.InkMuted
					prefix := "[ ] "
					if on {
						bg, bd, fg = theme.AccentSubtle, theme.ColorAccent, theme.ColorAccent
						prefix = "[✓] "
					}
					ui.Box().Style(
						s.Padding(3, 8), s.Radius(5),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(bd),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						sig.Set(!on)
					}).Children(func() {
						ui.Text(prefix+label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
				renderTogglePill("SFX", a.PackImportSFX)
				renderTogglePill("BGM", a.PackImportBGM)
				renderTogglePill("Playfields", a.PackImportFields)
				renderTogglePill("Sleeves", a.PackImportSleeves)
				renderTogglePill("Cut-Ins", a.PackImportCutIns)

				setCats := func(sfx, bgm, fields, sleeves, cutins bool) {
					a.PackImportSFX.Set(sfx)
					a.PackImportBGM.Set(bgm)
					a.PackImportFields.Set(fields)
					a.PackImportSleeves.Set(sleeves)
					a.PackImportCutIns.Set(cutins)
				}
				ui.Box().Style(s.Width(6))
				ui.Button("SFX + BGM Only").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					setCats(true, true, false, false, false)
				})
				ui.Button("SFX Only").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					setCats(true, false, false, false, false)
				})
				ui.Button("All").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					setCats(true, true, true, true, true)
				})
			})

			// Pack switcher chips
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
				renderPackChip := func(id, label, detail string) {
					isActive := strings.EqualFold(activeID, id)
					bg := theme.ColorCanvas
					bd := theme.ColorBorder
					fg := theme.InkSecondary
					if isActive {
						bg = theme.AccentSubtle
						bd = theme.ColorAccent
						fg = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(5, 10), s.Radius(6),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(bd),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.applyActiveAssetPack(id)
					}).Children(func() {
						ui.Column().Style(s.Gap(1)).Children(func() {
							ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(fg))
							if detail != "" {
								ui.Text(detail).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
							}
						})
					})
				}
				renderPackChip("", "Default", "Built-in procedural FX + base audio")
				for _, pk := range packs {
					renderPackChip(pk.ID, pk.Name, pk.SummaryLine())
				}
			})

			// Selective zero-bloat folder importer bar
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				ui.TextInput(a.PackImportPath).Placeholder("Path to extracted Master Duel / MDPro3-Lite / custom pack folder...").Style(
					s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS),
				)
				ui.PrimaryButton("Import Selective Pack").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
					src := strings.TrimSpace(a.PackImportPath.Get())
					if src == "" {
						a.PackImportStatus.Set("Enter a folder path containing extracted audio/textures or click Detect Steam MD first.")
						return
					}
					opts := a.buildImportPackOptions()
					if !opts.HasAnyCategory() {
						a.PackImportStatus.Set("Select at least one category (SFX, BGM, Playfields, Sleeves, or Cut-Ins) first.")
						return
					}
					a.PackImportStatus.Set("Importing selected lightweight assets (skipping 3D bundles & bloat)...")
					go func() {
						res, err := data.ImportAssetPackFromDir(a.Root, src, "", opts)
						a.uiDo(func() {
							if err != nil {
								a.PackImportStatus.Set("Import failed: " + err.Error())
								return
							}
							total := res.SFXImported + res.BGMImported + res.FieldsCopied + res.SleevesFound + res.CutInsCopied
							if total == 0 {
								a.PackImportStatus.Set(fmt.Sprintf("No matching assets found for selected categories (skipped %d bloat files).", res.SkippedBloat))
								return
							}
							a.PackImportStatus.Set(fmt.Sprintf("Imported %q (%s): %d SFX, %d BGM, %d fields, %d sleeves, %d cut-ins.",
								res.PackID, data.FormatByteSize(res.TotalBytes), res.SFXImported, res.BGMImported, res.FieldsCopied, res.SleevesFound, res.CutInsCopied))
							a.AssetPacksVersion.Set(a.AssetPacksVersion.Get() + 1)
							a.applyActiveAssetPack(res.PackID)
						})
					}()
				})
			})
			if statusMsg != "" {
				ui.Text(statusMsg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			}
		})
	})
}

func (a *App) renderFieldImagePicker(playmat bool) {
	ui.Dynamic(func() {
		_ = a.Art.Version.Get()
		title, path, bitmap := "Select Custom Background", a.SetCustomBG.Get(), a.Art.CustomBackground()
		if playmat {
			title, path, bitmap = "Select Custom Playmat", a.SetCustomPlaymat.Get(), a.Art.Playmat()
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			if bitmap != nil {
				ui.Image(bitmap).Fit(ui.Cover).Style(s.Width(44), s.Height(26), s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.ColorBorder))
			} else if path != "" {
				ui.Text("Unavailable").Style(s.FontSize(11), s.TextColor(theme.DuelCrimson))
			} else {
				ui.Text(a.T("common.default")).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
			}
			ui.Button(a.T("common.browse")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
				go func() {
					if p, ok := data.PickImageFile(title, filepath.Join(a.Root, "textures")); ok && p != "" {
						a.applyFieldImage(p, playmat)
					}
				}()
			})
			if path != "" || bitmap != nil {
				ui.Button(a.T("common.reset")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() { a.applyFieldImage("", playmat) })
			}
		})
	})
}

func (a *App) renderSettings() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			outerPad := theme.Sp5
			cardPad := theme.Sp4
			ctrlW := s.Width(244)
			sliderW := s.Width(244)
			cols := 2
			if compact {
				outerPad = theme.Sp3
				cardPad = theme.Sp3
				ctrlW = s.Width(s.Fill)
				sliderW = s.Width(s.Fill)
				cols = 1
			}

			ui.Box().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(outerPad),
			).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.MaxWidth(1280), s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(theme.Sp4), s.Align(s.Start)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp4)).Children(func() {
						// Section 1: Profile & Display
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(12),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
							s.Shadow(theme.SoftCardShadow),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(theme.BorderSubtle),
								s.Padding(0, 0, theme.Sp3, 0),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text(a.T("settings.profile_display")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Button("⌨ "+a.T("shortcuts.title")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
									a.ShortcutsOpen.Set(true)
								})
							})
							formRow(a.T("settings.display_fullscreen"), func() {
								ui.Switch(a.DisplayFullscreen, "")
							})
							formRow(a.T("settings.display_resolution"), func() {
								ui.Dynamic(func() {
									modes := a.DisplayModes
									if len(modes) == 0 {
										modes = []string{a.DisplayResolution.Peek()}
									}
									ui.Select(a.DisplayResolution, modes).Style(ctrlW)
								})
							})

							formRow(a.T("settings.ui_language"), func() {
								ui.Select(a.SetUILang, i18n.Options()).Style(ctrlW)
							})
							formRow(a.T("settings.nickname"), func() {
								ui.TextInput(a.SetNickname).Style(ctrlW)
							})
							formRow(a.T("settings.player_avatar"), func() {
								ui.Dynamic(func() {
									avatarPath := a.SetPlayerAvatar.Get()
									_ = a.Art.Version.Get()
									label := a.T("common.default")
									if avatarPath != "" {
										label = filepath.Base(avatarPath)
									}
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										if avatar := a.Art.PlayerAvatar(); avatar != nil {
											ui.Image(avatar).Fit(ui.Cover).Style(s.Width(30), s.Height(30), s.Radius(15), s.Shrink(0))
										} else {
											ui.Box().Style(s.Width(30), s.Height(30), s.Radius(15), s.Background(theme.AccentSubtle), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0)).Children(func() {
												ui.Text("P").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
											})
										}
										ui.Text(label).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.MaxWidth(120), s.SingleLine(true))
										ui.Button(a.T("common.browse")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											go func() {
												if path, ok := data.PickImageFile("Select Player Avatar", filepath.Join(a.Root, "textures")); ok && path != "" {
													if a.Art.SetCustomPlayerAvatar(path) {
														a.uiDo(func() {
															a.SetPlayerAvatar.Set(path)
															a.saveSettings()
														})
													}
												}
											}()
										})
										if avatarPath != "" {
											ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.Art.SetCustomPlayerAvatar("")
												a.SetPlayerAvatar.Set("")
												a.saveSettings()
											})
										}
									})
								})
							})
							formRow(a.T("settings.card_language"), func() {
								ui.Dynamic(func() {
									langs := a.Languages.Get()
									if len(langs) == 0 {
										langs = []string{"English"}
									}
									ui.Select(a.SetLanguage, langs).Style(ctrlW)
								})
							})
							formRow(a.T("settings.card_art_style"), func() {
								ui.Dynamic(func() {
									curLabel := a.SetCardArtStyle.Get()
									curLang := a.SetLanguage.Get()
									style := data.ParseCardArtStyle(curLabel)
									eff := data.ResolveCardArtStyle(style, curLang)
									ui.Column().Style(s.Align(s.End), s.Gap(3)).Children(func() {
										ui.Select(a.SetCardArtStyle, data.CardArtStyleLabels()).Style(ctrlW)
										if style == data.ArtStyleAuto {
											ui.Text("→ " + data.CardArtStyleLabel(eff)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
										}
									})
								})
							})
							formRow(a.T("settings.show_fps"), func() {
								ui.Switch(a.SetShowFPS, "")
							})
							formRow(a.T("settings.vsync"), func() {
								ui.Switch(a.SetVSync, "")
							})
							formRow(a.T("settings.custom_bg"), func() { a.renderFieldImagePicker(false) })
							formRow(a.T("settings.custom_sleeve"), func() {
								ui.Dynamic(func() {
									covPath := a.SetCustomCover.Get()
									lbl := a.T("common.default")
									if covPath != "" {
										lbl = filepath.Base(covPath)
									}
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.MaxWidth(140), s.SingleLine(true))
										ui.Button(a.T("common.browse")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
											ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.Art.SetCustomCardBack("")
												a.SetCustomCover.Set("")
												a.saveSettings()
											})
										}
									})
								})
							})
							a.renderDuelLayoutPicker()
							formRow("Hand arrangement", a.renderHandArrangement)
							formRow("3D Duel Field", func() {
								ui.Switch(a.SetField3D, "")
							})
							formRow(a.T("settings.field_spell_backdrop"), func() {
								ui.Switch(a.SetFieldSpellBackdrop, "")
							})
							formRow("Duel Action Speed", func() {
								ui.Dynamic(func() {
									cur := a.SetDuelPace.Get()
									ui.Row().Style(s.Gap(theme.Sp1), s.Align(s.Center)).Children(func() {
										for _, opt := range []struct {
											id, lbl string
										}{
											{duel.DuelPaceSlow, "Slow"},
											{duel.DuelPaceNormal, "Normal"},
											{duel.DuelPaceFast, "Fast"},
											{duel.DuelPaceTurbo, "Turbo"},
										} {
											o := opt
											if cur == o.id {
												ui.PrimaryButton(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {})
											} else {
												ui.Button(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
													a.SetDuelPace.Set(o.id)
													a.saveSettings()
												})
											}
										}
									})
								})
							})
							formRow("Custom Playmat", func() { a.renderFieldImagePicker(true) })
							formRow("Opponent Half-Field (Split Board)", func() { a.renderSplitPlaymatP2Picker() })
							// 1-Click Quick Presets discovered from textures/
							if bgPresets := discoverTexturePresets(a.Root, "bg"); len(bgPresets) > 0 {
								formRow(a.T("settings.quick_presets")+" (BG)", func() {
									ui.Dynamic(func() {
										cur := a.SetCustomBG.Get()
										ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp1), s.Justify(s.End)).Children(func() {
											for _, p := range bgPresets {
												path := p
												name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
												active := strings.EqualFold(cur, path)
												bgCol := theme.ColorCanvas
												bCol := theme.ColorBorder
												fgCol := theme.InkMuted
												if active {
													bgCol = theme.AccentSubtle
													bCol = theme.ColorAccent
													fgCol = theme.ColorAccent
												}
												ui.Box().Style(
													s.Padding(2, 7), s.Radius(4),
													s.Background(bgCol), s.BorderWidth(1), s.BorderColor(bCol),
													s.Cursor(s.CursorPointer),
												).OnClick(func() {
													a.applyFieldImage(path, false)
												}).Children(func() {
													ui.Text(name).Style(s.FontSize(theme.TypeXS), s.TextColor(fgCol))
												})
											}
										})
									})
								})
							}
							if covPresets := discoverTexturePresets(a.Root, "cover"); len(covPresets) > 0 {
								formRow(a.T("settings.quick_presets")+" (Sleeve)", func() {
									ui.Dynamic(func() {
										cur := a.SetCustomCover.Get()
										ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp1), s.Justify(s.End)).Children(func() {
											for _, p := range covPresets {
												path := p
												name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
												active := strings.EqualFold(cur, path)
												bgCol := theme.ColorCanvas
												bCol := theme.ColorBorder
												fgCol := theme.InkMuted
												if active {
													bgCol = theme.AccentSubtle
													bCol = theme.ColorAccent
													fgCol = theme.ColorAccent
												}
												ui.Box().Style(
													s.Padding(2, 7), s.Radius(4),
													s.Background(bgCol), s.BorderWidth(1), s.BorderColor(bCol),
													s.Cursor(s.CursorPointer),
												).OnClick(func() {
													if a.Art.SetCustomCardBack(path) {
														a.SetCustomCover.Set(path)
														a.saveSettings()
													}
												}).Children(func() {
													ui.Text(name).Style(s.FontSize(theme.TypeXS), s.TextColor(fgCol))
												})
											}
										})
									})
								})
							}
							if pmPresets := append(discoverTexturePresets(a.Root, "playmat"), discoverTexturePresets(a.Root, "field")...); len(pmPresets) > 0 {
								formRow(a.T("settings.quick_presets")+" (Playmat)", func() {
									ui.Dynamic(func() {
										cur := a.SetCustomPlaymat.Get()
										ui.Row().Style(s.Wrap(true), s.Gap(theme.Sp1), s.Justify(s.End)).Children(func() {
											for _, p := range pmPresets {
												path := p
												name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
												active := strings.EqualFold(cur, path)
												bgCol := theme.ColorCanvas
												bCol := theme.ColorBorder
												fgCol := theme.InkMuted
												if active {
													bgCol = theme.AccentSubtle
													bCol = theme.ColorAccent
													fgCol = theme.ColorAccent
												}
												ui.Box().Style(
													s.Padding(2, 7), s.Radius(4),
													s.Background(bgCol), s.BorderWidth(1), s.BorderColor(bCol),
													s.Cursor(s.CursorPointer),
												).OnClick(func() {
													a.applyFieldImage(path, true)
												}).Children(func() {
													ui.Text(name).Style(s.FontSize(theme.TypeXS), s.TextColor(fgCol))
												})
											}
										})
									})
								})
							}
							ui.Box().Style(s.Width(s.Fill), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorder), s.Padding(theme.Sp3, 0, 0, 0)).Children(func() {
								a.renderAssetPacksSection()
							})
						})

						// Section 2: Audio Levels & Duel Rules
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(10),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
								ui.Text(a.T("settings.audio_rules")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							})

							formRow(a.T("settings.sound_effects"), func() {
								ui.Row().Style(sliderW, s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Slider(a.SetSoundVol, 0, 1.5).Style(s.Grow(1), s.MinWidth(0))
									ui.Dynamic(func() {
										sv := a.SetSoundVol.Get()
										enS := a.SetEnableSound.Get()
										if a.Audio != nil {
											a.Audio.ApplySettings(enS, a.SetEnableMusic.Get(), sv, a.SetMusicVol.Get())
										}
										ui.Text(fmt.Sprintf("%d%%", int(sv*100+0.5))).Style(s.Width(42), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
									})
									ui.Button("Test").Style(s.Padding(3, 7), s.FontSize(theme.TypeXS)).OnClick(func() {
										if a.Audio != nil {
											a.Audio.ApplySettings(a.SetEnableSound.Get(), a.SetEnableMusic.Get(), a.SetSoundVol.Get(), a.SetMusicVol.Get())
											a.Audio.PlaySFX(audio.SFXSummonSynchro)
										}
									})
									ui.Switch(a.SetEnableSound, "")
								})
							})
							formRow(a.T("settings.music"), func() {
								ui.Row().Style(sliderW, s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Slider(a.SetMusicVol, 0, 1.5).Style(s.Grow(1), s.MinWidth(0))
									ui.Dynamic(func() {
										mv := a.SetMusicVol.Get()
										enM := a.SetEnableMusic.Get()
										if a.Audio != nil {
											a.Audio.ApplySettings(a.SetEnableSound.Get(), enM, a.SetSoundVol.Get(), mv)
										}
										ui.Text(fmt.Sprintf("%d%%", int(mv*100+0.5))).Style(s.Width(42), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
									})
									ui.Switch(a.SetEnableMusic, "")
								})
							})
							formRow(a.T("settings.auto_chain"), func() {
								ui.Switch(a.SetAutoChain, "")
							})
							formRow(a.T("settings.ignore_deck"), func() {
								ui.Switch(a.SetNoCheckDeck, "")
							})
							formRow(a.T("settings.no_shuffle"), func() {
								ui.Switch(a.SetNoShuffle, "")
							})
							formRow(a.T("settings.auto_save_replay"), func() {
								ui.Switch(a.SetAutoSaveReplay, "")
							})
							formRow("Auto-Save Retention", func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Select(a.SetAutoSaveReplayLimit, []string{"20", "50", "100", "200", "Unlimited"}).Style(s.Width(120))
									ui.Text("Starred & renamed replays are kept").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								})
							})

							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2), s.Padding(theme.Sp2, 0, 0, 0)).Children(func() {
								ui.Text(a.Root).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
								ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp2, theme.Sp5)).OnClick(func() { a.saveSettings() })
							})
						})

						// Section 2B: EDOPro Client Quick Settings
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder), s.Radius(10), s.Padding(cardPad), s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text("Client Options").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() { a.saveSettings() })
							})

							formRow("Show scope labels on card art", func() {
								ui.Switch(a.SetShowScopeLabels, "")
							})
							formRow("Hide archetypes in card display", func() {
								ui.Switch(a.SetHideArchetypes, "")
							})
							formRow("Hide passcodes and scopes in card display", func() {
								ui.Switch(a.SetHidePasscodes, "")
							})
							formRow("Filter available WindBots by Master Rule", func() {
								ui.Switch(a.SetFilterBotsByMR, "")
							})
							formRow("UI Scale (%)", func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.TextInput(a.SetUIScale).Placeholder("100").Style(s.Width(72))
									ui.Text("%").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
									ui.Button("Apply").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() { a.saveSettings() })
								})
							})
							formRow("Hide hands in replays", func() {
								ui.Switch(a.SetHideHandsInReplays, "")
							})
							formRow("Ignore Deck edit limitations", func() {
								ui.Switch(a.SetIgnoreDeckLimits, "")
							})
							formRow("Skip client and YGOPro update checks", func() {
								ui.Switch(a.SetNoCheckUpdates, "")
							})
							formRow("Ask for confirmation when clearing Deck", func() {
								ui.Switch(a.SetConfirmClearDeck, "")
							})
							formRow("Save card names in deck files", func() {
								ui.Switch(a.SetAddCardNames, "")
							})
						})
					})

					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp4)).Children(func() {
						// Section 2C: EDOPro Duel Quick Settings
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder), s.Radius(10), s.Padding(cardPad), s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text("Duel Options").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() { a.saveSettings() })
							})

							formRow("Mute opponents", func() {
								ui.Switch(a.SetMuteOpponents, "")
							})
							formRow("Mute spectators", func() {
								ui.Switch(a.SetMuteSpectators, "")
							})
							formRow("Quick animations", func() {
								ui.Switch(a.SetQuickAnimations, "")
							})
							formRow("Topdown field view", func() {
								ui.Switch(a.SetTopdownField, "")
							})
							formRow("Keep game field aspect ratio", func() {
								ui.Switch(a.SetKeepFieldAspect, "")
							})
							formRow("Keep card picture aspect ratio", func() {
								ui.Switch(a.SetKeepCardAspect, "")
							})
							formRow("Align phase buttons to the right", func() {
								ui.Switch(a.SetAlignPhaseRight, "")
							})
							formRow("Hide Chain buttons", func() {
								ui.Switch(a.SetHideChainButtons, "")
							})
							formRow("Automatic Chain Link order", func() {
								ui.Switch(a.SetAutoChainOrder, "")
							})
							formRow("Draw dotted lines", func() {
								ui.Switch(a.SetDrawDottedLines, "")
							})
							formRow("Automatic Monster Card placement", func() {
								ui.Switch(a.SetAutoMonsterPlace, "")
							})
							ui.Dynamic(func() {
								if a.SetAutoMonsterPlace.Get() || a.SetAutoSTPlace.Get() {
									formRow("  ↳ Randomize card placement", func() {
										ui.Switch(a.SetRandomizePlace, "")
									})
								}
							})
							formRow("Automatic Spell/Trap Card placement", func() {
								ui.Switch(a.SetAutoSTPlace, "")
							})
							formRow("Random Delay Chain (0.5–2.5s anti-tell)", func() {
								ui.Switch(a.SetFakeDelay, "")
							})
							formRow("Start-of-duel Chain Mode", func() {
								ui.Dynamic(func() {
									cur := a.SetStartDuelChainMode.Get()
									ui.Row().Style(s.Gap(4)).Children(func() {
										for _, opt := range []struct{ id, lbl string }{
											{"auto", "Auto"},
											{"off", "Off"},
											{"on", "On"},
											{"smart", "Smart"},
										} {
											o := opt
											bg, fg, bc := theme.ColorCanvas, theme.InkMuted, theme.ColorBorder
											if cur == o.id {
												bg, fg, bc = theme.AccentSubtle, theme.ColorAccent, theme.ColorAccent
											}
											ui.Box().Style(s.Padding(3, 8), s.Radius(4), s.Background(bg), s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer)).OnClick(func() {
												a.SetStartDuelChainMode.Set(o.id)
											}).Children(func() {
												ui.Text(o.lbl).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
											})
										}
									})
								})
							})
							formRow("Auto-reset Chain ON after window/phase", func() {
								ui.Switch(a.SetAutoResetChainOn, "")
							})
							formRow("Mouse-Hold Chain Override (RMB=Hide, MMB=Bluff)", func() {
								ui.Switch(a.SetMouseHoldChain, "")
							})
							formRow("Auto-pick blind random face-down cards", func() {
								ui.Switch(a.SetAutoPickBlindFacedown, "")
							})
							formRow("1-Target Auto-Skip (auto-select sole legal target)", func() {
								ui.Switch(a.SetAutoSkipSingleTarget, "")
							})
							formRow("Per-Card Self-Chain Blacklist", func() {
								ui.Dynamic(func() {
									codes := a.SetSelfChainBlacklist.Get()
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										ui.Text(fmt.Sprintf("%d card(s) muted (toggle SC in Duel Tracker)", len(codes))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
										if len(codes) > 0 {
											ui.Button("Clear").Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.SetSelfChainBlacklist.Set(nil)
												a.saveSettings()
											})
										}
									})
								})
							})
							formRow("Automatically choose RPS at duel start", func() {
								ui.Switch(a.SetAutoRPS, "")
							})
							formRow("Show Chinese tri-standard search pills in English UI", func() {
								ui.Switch(a.SetShowCNToolsInEnglish, "")
							})
						})

						// Section 3: BGM Jukebox & SE/BGM Customization
						a.renderAudioCustomizerPanel()

						// Section 3B: Modular Voicepacks & Mod Overlay Dir (mods/)
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder), s.Radius(10), s.Padding(cardPad), s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text("Voicepacks & Mod Overlays (mods/)").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Button("Rescan").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
									if a.Audio != nil {
										a.Audio.Rescan()
									}
									a.Art.ClearCache()
									a.ModOverlaysRev.Set(a.ModOverlaysRev.Get() + 1)
									a.ShowToast("Rescanned mods/ and voicepacks")
								})
							})

							ui.Dynamic(func() {
								_ = a.ModOverlaysRev.Get()
								var vpNames []string
								vpNames = append(vpNames, "Off (None)")
								if a.Audio != nil {
									for _, vp := range a.Audio.ListVoicePacks() {
										vpNames = append(vpNames, vp.Name)
									}
								}
								formRow("Active Voicepack (sound/voices/ or mods/)", func() {
									ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
										ui.Select(a.VoicePackSelected, vpNames).Style(s.Width(200))
										ui.Button("Apply").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											v := a.VoicePackSelected.Get()
											if v == "Off (None)" {
												v = ""
											}
											if a.Audio != nil {
												a.Audio.SetVoicePack(v)
												a.ShowToast("Voicepack updated")
											}
										})
										ui.Button("Test").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											if a.Audio != nil {
												a.Audio.PlayVoiceEvent(audio.VoiceSummon, 0)
											}
										})
									})
								})

								packs := data.ListModOverlays(a.Root)
								if len(packs) == 0 {
									ui.Text("Drop custom art (pics/), textures/, or sound/ packs into mods/<pack-name>/ to override assets cleanly.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								} else {
									for _, pk := range packs {
										pack := pk
										statusText := "Disabled"
										statusCol := theme.InkMuted
										if pack.Enabled {
											statusText = "Enabled"
											statusCol = theme.StatusEmerald
										}
										ui.Row().Style(
											s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
											s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
											s.Radius(6), s.Padding(theme.Sp2, theme.Sp3),
										).Children(func() {
											ui.Column().Style(s.Gap(2)).Children(func() {
												ui.Text(pack.Name).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
												var tags []string
												if pack.HasPics {
													tags = append(tags, "Art")
												}
												if pack.HasTextures {
													tags = append(tags, "Textures")
												}
												if pack.HasSound {
													tags = append(tags, "Audio")
												}
												if pack.HasVoices {
													tags = append(tags, "Voices")
												}
												if pack.HasScripts {
													tags = append(tags, "Scripts")
												}
												if pack.HasCDB {
													tags = append(tags, "CDB")
												}
												desc := "Overlay Pack"
												if len(tags) > 0 {
													desc = strings.Join(tags, " · ")
												}
												ui.Text(desc).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
											})
											ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
												ui.Text(statusText).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(statusCol))
												btnLbl := "Enable"
												if pack.Enabled {
													btnLbl = "Disable"
												}
												ui.Button(btnLbl).Style(s.Padding(2, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
													_ = data.SaveModOverlayEnabled(a.Root, pack.Name, !pack.Enabled)
													a.Art.ClearCache()
													if a.Audio != nil {
														a.Audio.Rescan()
													}
													a.ModOverlaysRev.Set(a.ModOverlaysRev.Get() + 1)
												})
											})
										})
									}
								}
							})
						})

						// Section 4: Client Updater
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.ColorSurface), s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder), s.Radius(10), s.Padding(cardPad), s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text(a.T("settings.client_update")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Dynamic(func() {
									busy := a.ClientUpdating.Get()
									available := a.ClientUpdateAvailable.Get()
									label := a.T("settings.client_check")
									if busy {
										label = a.T("settings.client_checking")
									} else if available {
										label = a.T("settings.client_install")
									}
									ui.PrimaryButton(label).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
										if busy {
											return
										}
										if available {
											a.InstallClientUpdateNow()
										} else {
											a.CheckClientUpdateNow()
										}
									})
								})
							})
							ui.Text(a.T("settings.client_update_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							ui.Dynamic(func() {
								if status := a.ClientUpdateStatus.Get(); status != "" {
									ui.Text(status).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								}
							})
						})

						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(10),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text(a.T("settings.builtin_bot")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Dynamic(func() {
									updating := a.BotUpdating.Get()
									lbl := a.T("settings.bot_update")
									if updating {
										lbl = a.T("settings.bot_updating")
									}
									ui.PrimaryButton(lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
										if !updating {
											a.UpdateBotNow()
										}
									})
								})
							})

							formRow(a.T("settings.bot_version"), func() {
								ui.Dynamic(func() {
									ver := a.BotVersion.Get()
									ok := a.BotInstalledOK.Get()
									statusLbl := a.T("settings.bot_ready")
									stColor := theme.ColorAccent
									if !ok {
										statusLbl = a.T("settings.bot_missing")
										stColor = theme.InkMuted
									}
									verLbl := ver
									if verLbl == "" || verLbl == "bundled" {
										if ok {
											verLbl = a.T("settings.bot_bundled")
										} else {
											verLbl = "—"
										}
									}
									ui.Text(verLbl+" · "+statusLbl).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(stColor))
								})
							})

							formRow(a.T("settings.bot_source"), func() {
								ui.Text("github.com/rikimtasu/edopbot").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							})

							formRow(a.T("settings.bot_auto_update"), func() {
								ui.Switch(a.SetAutoUpdateBot, "")
							})

							ui.Text(a.T("settings.bot_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))

							ui.Dynamic(func() {
								if msg := a.BotUpdateStatus.Get(); msg != "" {
									ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								}
							})
						})

						// Section 4b: Local OBS Browser-Source Overlay & Session Stats
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(10),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text("OBS Stream Overlay & Session Stats").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Button("Reset Session").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
									a.ResetSessionStats()
								})
							})

							formRow("Streaming Mode (Playmaker / Challenger)", func() {
								ui.Switch(a.SetStreamingMode, "")
							})

							formRow("Zero-Clutter Speed Mode (Skip Heavy FX)", func() {
								ui.Switch(a.SetSuppressHeavyFX, "")
							})

							formRow("Distinct Extra Deck Sleeve Accent", func() {
								ui.Switch(a.SetDistinctExtraSleeve, "")
							})

							formRow("Enable Local OBS Overlay (127.0.0.1)", func() {
								ui.Switch(a.SetOBSOverlayEnabled, "")
							})

							formRow("Loopback Port (1024-65535)", func() {
								ui.TextInput(a.SetOBSOverlayPort).Placeholder("47321").Style(s.Width(110))
							})

							ui.Dynamic(func() {
								status := a.OBSOverlayStatus.Get()
								urlStr := ""
								liveURL := ""
								deckURL := ""
								if a.OBSOverlay != nil {
									urlStr = a.OBSOverlay.URL()
									liveURL = a.OBSOverlay.LiveURL()
									deckURL = a.OBSOverlay.DeckURL()
								}
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
									ui.Text("Status: "+status).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
									if urlStr != "" {
										ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
											copyBtn := func(label, target, toast string) {
												ui.Button(label).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
													if err := data.WriteClipboard(target); err != nil {
														a.ShowToast("Clipboard error: " + err.Error())
													} else {
														a.ShowToast(toast)
													}
												})
											}
											copyBtn("Copy /overlay", urlStr, "Copied /overlay URL")
											if liveURL != "" {
												copyBtn("Copy /live", liveURL, "Copied /live Match URL")
											}
											if deckURL != "" {
												copyBtn("Copy /deck", deckURL, "Copied /deck Decklist URL")
											}
										})
									}
								})
							})

							ui.Text("OBS Browser Sources (transparent background, 127.0.0.1 only): /overlay (stats, ?mode=overall&compact=1), /live (scoreboard, ?hide_idle=1), /deck (decklist, ?side=1&compact=1).").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
						})

						// Section 5: Repositories
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(10),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(3), s.Height(18), s.Radius(2), s.Background(theme.ColorAccent))
									ui.Text(a.T("settings.repositories")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Dynamic(func() {
									syncing := a.ReposSyncing.Get()
									lbl := a.T("settings.sync_all")
									if syncing {
										lbl = a.T("settings.syncing")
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
									ui.Text(a.T("settings.no_repos")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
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
								if msg := a.YGOProStatus.Get(); msg != "" {
									ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
								}
								if msg := a.ReposStatus.Get(); msg != "" {
									ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								}
							})
						})
					})
				})
			})
		})
	})
}

// discoverTexturePresets scans textures/ (and textures/bg or textures/sleeves) for quick-pick playmats or card sleeves.
func discoverTexturePresets(root, kind string) []string {
	if root == "" {
		return nil
	}
	texDir := filepath.Join(root, "textures")
	dirs := []string{texDir}
	if kind == "bg" {
		dirs = append(dirs, filepath.Join(texDir, "bg"))
	} else {
		dirs = append(dirs, filepath.Join(texDir, "sleeves"), filepath.Join(texDir, "covers"))
	}
	var out []string
	seen := map[string]bool{}
	for idx, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
				continue
			}
			low := strings.ToLower(e.Name())
			// In root textures/, match standard naming prefixes; in dedicated subfolders, include all images.
			if idx == 0 {
				if kind == "bg" && !strings.HasPrefix(low, "bg") {
					continue
				}
				if kind == "cover" && !strings.HasPrefix(low, "cover") && !strings.HasPrefix(low, "sleeve") {
					continue
				}
			}
			full := filepath.Join(dir, e.Name())
			if !seen[full] {
				seen[full] = true
				out = append(out, full)
			}
		}
	}
	sort.Strings(out)
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}

func (a *App) saveSettings() {
	prevLang := a.Config.Language
	a.Config.Nickname = a.SetNickname.Get()
	a.Config.UILanguage = i18n.NormalizeCode(a.SetUILang.Get())
	a.Config.Language = a.SetLanguage.Get()
	a.Config.CardArtStyle = data.ParseCardArtStyle(a.SetCardArtStyle.Get())
	a.Config.PreferOCGArt = a.Config.EffectiveArtStyle() == data.ArtStyleOCG
	a.SetPreferOCG.Set(a.Config.PreferOCGArt)
	a.SetCardArtStyle.Set(data.CardArtStyleLabel(a.Config.CardArtStyle))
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
	a.Config.AutoSaveReplayLimit = a.autoSaveReplayLimit()
	a.Config.AutoUpdateBot = a.SetAutoUpdateBot.Get()
	a.Config.ShowFPS = a.SetShowFPS.Get()
	// Sync Topdown field view <-> Field3D
	if a.SetTopdownField.Get() == a.Config.Field3D {
		a.SetField3D.Set(!a.SetTopdownField.Get())
	} else {
		a.SetTopdownField.Set(!a.SetField3D.Get())
	}
	a.Config.Field3D = a.SetField3D.Get()
	a.Config.DuelLayout = a.SetDuelLayout.Get()
	a.Config.FanHands = a.SetFanHands.Get()
	a.Config.FieldSpellBackdrop = a.SetFieldSpellBackdrop.Get()
	if a.SetQuickAnimations.Get() && !a.Config.QuickAnimations {
		a.SetDuelPace.Set("fast")
	}
	a.Config.DuelPace = a.SetDuelPace.Get()
	a.Config.CustomBG = a.SetCustomBG.Get()
	a.Config.CustomCover = a.SetCustomCover.Get()
	a.Config.CustomPlaymat = a.SetCustomPlaymat.Get()
	a.Config.CustomPlaymatP2 = a.SetCustomPlaymatP2.Get()
	a.Config.ActiveAssetPack = a.SetActiveAssetPack.Get()
	a.Config.PlayerAvatar = a.SetPlayerAvatar.Get()
	// EDOPro Client Quick Settings
	a.Config.ShowScopeLabels = a.SetShowScopeLabels.Get()
	a.Config.HideArchetypes = a.SetHideArchetypes.Get()
	a.Config.FilterBotsByMR = a.SetFilterBotsByMR.Get()
	if sc, err := strconv.Atoi(strings.TrimSpace(a.SetUIScale.Get())); err == nil && sc >= 75 && sc <= 150 {
		a.Config.UIScale = sc
	} else {
		a.Config.UIScale = 100
		a.SetUIScale.Set("100")
	}
	a.Config.HideHandsInReplays = a.SetHideHandsInReplays.Get()
	a.Config.IgnoreDeckLimits = a.SetIgnoreDeckLimits.Get()
	a.Config.NoCheckUpdates = a.SetNoCheckUpdates.Get()
	a.Config.ConfirmClearDeck = a.SetConfirmClearDeck.Get()
	// EDOPro Duel Quick Settings
	a.Config.MuteOpponents = a.SetMuteOpponents.Get()
	a.Config.MuteSpectators = a.SetMuteSpectators.Get()
	a.Config.QuickAnimations = a.SetQuickAnimations.Get()
	a.Config.KeepFieldAspect = a.SetKeepFieldAspect.Get()
	a.Config.KeepCardAspect = a.SetKeepCardAspect.Get()
	a.Config.AlignPhaseRight = a.SetAlignPhaseRight.Get()
	a.Config.HideChainButtons = a.SetHideChainButtons.Get()
	a.Config.AutoChainOrder = a.SetAutoChainOrder.Get()
	a.Config.DrawDottedLines = a.SetDrawDottedLines.Get()
	a.Config.AutoMonsterPlace = a.SetAutoMonsterPlace.Get()
	a.Config.RandomizePlace = a.SetRandomizePlace.Get()
	a.Config.AutoSTPlace = a.SetAutoSTPlace.Get()
	a.Config.FakeDelay = a.SetFakeDelay.Get()
	a.Config.AutoRPS = a.SetAutoRPS.Get()
	a.Config.StartDuelChainMode = a.SetStartDuelChainMode.Get()
	a.Config.AutoResetChainOn = a.SetAutoResetChainOn.Get()
	a.Config.MouseHoldChain = a.SetMouseHoldChain.Get()
	a.Config.AutoPickBlindFacedown = a.SetAutoPickBlindFacedown.Get()
	a.Config.AutoSkipSingleTarget = a.SetAutoSkipSingleTarget.Get()
	a.Config.SelfChainBlacklist = append([]uint32(nil), a.SetSelfChainBlacklist.Get()...)
	a.Config.ShowCNToolsInEnglish = a.SetShowCNToolsInEnglish.Get()
	a.Config.StreamingMode = a.SetStreamingMode.Get()
	a.Config.SuppressHeavyFX = a.SetSuppressHeavyFX.Get()
	a.Config.DistinctExtraSleeve = a.SetDistinctExtraSleeve.Get()
	a.Config.BossCardCode = a.SetBossCardCode.Get()
	a.Config.OBSOverlayEnabled = a.SetOBSOverlayEnabled.Get()
	if p, err := strconv.Atoi(strings.TrimSpace(a.SetOBSOverlayPort.Get())); err == nil && p >= 1024 && p <= 65535 {
		a.Config.OBSOverlayPort = p
	} else {
		a.Config.OBSOverlayPort = data.DefaultOBSOverlayPort
		a.SetOBSOverlayPort.Set(strconv.Itoa(data.DefaultOBSOverlayPort))
	}
	a.SyncOBSOverlay()
	if a.OnSettingsSaved != nil {
		a.OnSettingsSaved()
	}
	a.Art.SetArtStyle(a.Config.CardArtStyle, a.Config.Language)
	if a.Audio != nil {
		a.Audio.ApplySettings(a.Config.EnableSound, a.Config.EnableMusic, a.Config.SoundVolume, a.Config.MusicVolume)
	}
	if err := a.Config.Save(); err != nil {
		a.ShowToast("Save failed: " + err.Error())
		return
	}
	if prevLang != a.Config.Language {
		a.ReloadDBAsync(a.Config.Language)
		a.ShowToast(a.Tf("settings.reloading_cards", a.Config.Language))
		return
	}
	a.ShowToast(a.T("common.saved"))
}

func formatAutoSaveReplayLimit(n int) string {
	if n <= 0 {
		return "Unlimited"
	}
	return strconv.Itoa(n)
}

func (a *App) autoSaveReplayLimit() int {
	if a == nil || a.SetAutoSaveReplayLimit == nil {
		return 50
	}
	raw := strings.TrimSpace(a.SetAutoSaveReplayLimit.Get())
	if raw == "" || strings.EqualFold(raw, "Unlimited") {
		return 0
	}
	if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
		return n
	}
	return 50
}

func (a *App) syncAllRepos() {
	if a.ReposSyncing.Get() {
		return
	}
	a.syncYGOPro()
	go func() {
		a.runAutoBootstrap(true)
	}()
}
