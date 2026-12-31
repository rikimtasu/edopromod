package views

import (
	"context"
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
		a.applyPlaymat(path, a.SetCustomPlaymatP2.Get(), path)
		return
	}
	ok := a.Art.SetCustomBackground(path)
	a.uiDo(func() {
		if !ok {
			a.ShowToast(a.Tf("settings.image_load_err", filepath.Base(path)))
			return
		}
		a.SetCustomBG.Set(path)
		a.saveSettings()
	})
}

func (a *App) applySplitPlaymatP2(p2Path string) {
	a.applyPlaymat(a.SetCustomPlaymat.Get(), p2Path, p2Path)
}

func (a *App) applyPlaymat(p1, p2, picked string) {
	ok := a.Art.SetSplitPlaymat(p1, p2)
	a.uiDo(func() {
		if !ok {
			a.ShowToast(a.Tf("settings.image_load_err", filepath.Base(picked)))
			return
		}
		a.Config.DisableAutoPlaymat = p1 == "" && p2 == ""
		a.SetCustomPlaymat.Set(p1)
		a.SetCustomPlaymatP2.Set(p2)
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
		a.Art.SetSplitPlaymat(a.SetCustomPlaymat.Get(), a.SetCustomPlaymatP2.Get())
		a.Art.SetCustomCardBack(a.SetCustomCover.Get())
		a.Art.SetCustomCardBackP2(a.SetCustomCoverP2.Get())
		a.SetActiveAssetPack.Set("")
		a.saveSettings()
		a.ShowToast(a.T("settings.packs_toast_default"))
		return
	}
	pack, ok := data.FindAssetPack(a.Root, packID)
	if !ok {
		a.ShowToast(a.Tf("settings.packs_toast_not_found", packID))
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
		a.Art.SetSplitPlaymat(a.SetCustomPlaymat.Get(), a.SetCustomPlaymatP2.Get())
	}
	if pack.SleevePath != "" {
		a.Art.SetCustomCardBack(pack.SleevePath)
		if a.SetCustomCoverP2.Get() == "" {
			a.Art.SetCustomCardBackP2(pack.SleevePath)
		}
	} else {
		a.Art.SetCustomCardBack(a.SetCustomCover.Get())
		a.Art.SetCustomCardBackP2(a.SetCustomCoverP2.Get())
	}
	a.SetActiveAssetPack.Set(pack.ID)
	a.saveSettings()
	a.ShowToast(a.Tf("settings.packs_toast_loaded", pack.Name, pack.SummaryLine()))
}

func (a *App) renderSplitPlaymatP2Picker() {
	ui.Dynamic(func() {
		_ = a.Art.Version.Get()
		p2 := a.SetCustomPlaymatP2.Get()
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			if p2 != "" {
				ui.Text(filepath.Base(p2)).Style(s.FontSize(11), s.TextColor(theme.ColorAccent))
			} else {
				ui.Text(a.T("settings.single_mat")).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
			}
			ui.Button(a.T("common.browse")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
				p1 := a.SetCustomPlaymat.Get()
				go func() {
					if p, ok := data.PickImageFile("Select Opponent Half-Field (Split Board)", filepath.Join(a.Root, "textures")); ok && p != "" {
						a.applyPlaymat(p1, p, p)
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
					ui.Text(a.T("settings.packs_title")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text(a.T("settings.packs_desc")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Gap(theme.Sp1)).Children(func() {
					ui.Button(a.T("settings.packs_rescan")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.AssetPacksVersion.Set(a.AssetPacksVersion.Get() + 1)
					})
					ui.Button(a.T("settings.packs_detect_md")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						go func() {
							paths := data.DetectSteamMasterDuelPaths()
							if len(paths) == 0 {
								a.uiDo(func() {
									a.PackImportStatus.Set(a.T("settings.packs_status_not_found"))
								})
								return
							}
							info := data.InspectMasterDuelInstall(paths[0])
							a.uiDo(func() {
								a.PackImportPath.Set(info.Path)
								a.PackImportStatus.Set(a.Tf("settings.packs_status_detected", info.Path))
							})
						}()
					})
					ui.PrimaryButton(a.T("settings.packs_extract_md")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						opts := a.buildImportPackOptions()
						if !opts.HasAnyCategory() {
							a.PackImportStatus.Set(a.T("settings.packs_status_none_selected"))
							return
						}
						a.PackImportStatus.Set(a.T("settings.packs_status_extracting"))
						src := strings.TrimSpace(a.PackImportPath.Get())
						go func() {
							if src == "" || !data.IsRawMasterDuelInstall(src) {
								paths := data.DetectSteamMasterDuelPaths()
								if len(paths) == 0 {
									a.uiDo(func() {
										a.PackImportStatus.Set(a.T("settings.packs_status_not_found"))
									})
									return
								}
								src = paths[0]
							}
							res, err := data.ExtractMasterDuelLocalData(a.Root, src, "master-duel", opts)
							a.uiDo(func() {
								a.PackImportPath.Set(src)
								if err != nil {
									a.PackImportStatus.Set(a.Tf("settings.packs_status_extract_failed", err.Error()))
									return
								}
								a.PackImportStatus.Set(a.Tf("settings.packs_status_extracted",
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
				ui.Text(a.T("settings.packs_import_label")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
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
				renderTogglePill(a.T("settings.packs_cat_sfx"), a.PackImportSFX)
				renderTogglePill(a.T("settings.packs_cat_bgm"), a.PackImportBGM)
				renderTogglePill(a.T("settings.packs_cat_fields"), a.PackImportFields)
				renderTogglePill(a.T("settings.packs_cat_sleeves"), a.PackImportSleeves)
				renderTogglePill(a.T("settings.packs_cat_cutins"), a.PackImportCutIns)

				setCats := func(sfx, bgm, fields, sleeves, cutins bool) {
					a.PackImportSFX.Set(sfx)
					a.PackImportBGM.Set(bgm)
					a.PackImportFields.Set(fields)
					a.PackImportSleeves.Set(sleeves)
					a.PackImportCutIns.Set(cutins)
				}
				ui.Box().Style(s.Width(6))
				ui.Button(a.T("settings.packs_preset_audio")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					setCats(true, true, false, false, false)
				})
				ui.Button(a.T("settings.packs_preset_sfx")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					setCats(true, false, false, false, false)
				})
				ui.Button(a.T("common.all")).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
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
				renderPackChip("", a.T("common.default"), a.T("settings.packs_default_desc"))
				for _, pk := range packs {
					renderPackChip(pk.ID, pk.Name, pk.SummaryLine())
				}
			})

			// Selective zero-bloat folder importer bar
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				ui.TextInput(a.PackImportPath).Placeholder(a.T("settings.packs_path_hint")).Style(
					s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeXS),
				)
				ui.PrimaryButton(a.T("settings.packs_import_btn")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
					src := strings.TrimSpace(a.PackImportPath.Get())
					if src == "" {
						a.PackImportStatus.Set(a.T("settings.packs_status_enter_path"))
						return
					}
					opts := a.buildImportPackOptions()
					if !opts.HasAnyCategory() {
						a.PackImportStatus.Set(a.T("settings.packs_status_none_selected"))
						return
					}
					a.PackImportStatus.Set(a.T("settings.packs_status_importing"))
					go func() {
						res, err := data.ImportAssetPackFromDir(a.Root, src, "", opts)
						a.uiDo(func() {
							if err != nil {
								a.PackImportStatus.Set(a.Tf("settings.packs_status_import_failed", err.Error()))
								return
							}
							total := res.SFXImported + res.BGMImported + res.FieldsCopied + res.SleevesFound + res.CutInsCopied
							if total == 0 {
								a.PackImportStatus.Set(a.Tf("settings.packs_status_no_match", res.SkippedBloat))
								return
							}
							a.PackImportStatus.Set(a.Tf("settings.packs_status_imported",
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
				ui.Text(a.T("common.unavailable")).Style(s.FontSize(11), s.TextColor(theme.DuelCrimson))
			} else {
				ui.Text(a.T("common.default")).Style(s.FontSize(11), s.TextColor(theme.TextSecondary))
			}
			ui.Button(a.T("common.browse")).Style(s.Padding(5, 9), s.FontSize(11.5)).OnClick(func() {
				p2 := a.SetCustomPlaymatP2.Get()
				go func() {
					if p, ok := data.PickImageFile(title, filepath.Join(a.Root, "textures")); ok && p != "" {
						if playmat {
							a.applyPlaymat(p, p2, p)
						} else {
							a.applyFieldImage(p, false)
						}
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
	var anchors [settingsSectionCount]ui.Element
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.renderSettingsNavigation(&anchors)
		a.renderSettingsContents(&anchors)
	})
}

func (a *App) renderSettingsContents(anchors *[settingsSectionCount]ui.Element) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Dynamic(func() {
			compact := a.isCompact()
			outerPad := theme.Sp5
			cardPad := theme.Sp4
			ctrlW := s.Width(244)
			sliderW := s.Width(244)
			cols := 2
			if workspaceWidth() < 960 {
				cols = 1
			}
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
						profile := ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
							s.Shadow(theme.SoftCardShadow),
						)
						anchors[settingsProfile] = profile
						profile.Children(func() {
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
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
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
							formRow(a.T("settings.show_fps"), a.renderShowFPSSwitch)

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
									curStyle := data.ParseCardArtStyle(a.SetCardArtStyle.Get())
									ui.Row().Style(s.Gap(theme.Sp1), s.Align(s.Center)).Children(func() {
										for _, st := range data.AllCardArtStyles() {
											opt := st
											lbl := data.CardArtStyleLabel(opt)
											if curStyle == opt {
												ui.PrimaryButton(lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {})
											} else {
												ui.Button(lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
													a.applyCardArtStyle(opt)
												})
											}
										}
									})
								})
							})
							formRow(a.T("settings.card_art_quality"), func() {
								ui.Dynamic(func() {
									curQ := data.ParseCardArtQuality(a.SetCardArtQuality.Get())
									ui.Column().Style(s.Align(s.End), s.Gap(3)).Children(func() {
										ui.Row().Style(s.Gap(theme.Sp1), s.Align(s.Center)).Children(func() {
											for _, opt := range []struct {
												q   data.CardArtQuality
												lbl string
											}{
												{data.ArtQualitySD, a.T("settings.card_art_quality_sd")},
												{data.ArtQualityHD, a.T("settings.card_art_quality_hd")},
											} {
												o := opt
												if curQ == o.q {
													ui.PrimaryButton(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {})
												} else {
													ui.Button(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
														a.applyCardArtQuality(o.q)
													})
												}
											}
										})
										ui.Text(a.T("settings.card_art_quality_hint")).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
									})
								})
							})
							a.renderCardArtDownloadControls()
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
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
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
											ui.Button(a.T("settings.apply_both")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												if a.Art.SetCustomCardBackP2(covPath) {
													a.SetCustomCoverP2.Set(covPath)
													a.saveSettings()
												}
											})
											ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.Art.SetCustomCardBack("")
												a.SetCustomCover.Set("")
												a.saveSettings()
											})
										}
									})
								})
							})
							formRow(a.T("settings.custom_sleeve_p2"), func() {
								ui.Dynamic(func() {
									covP2 := a.SetCustomCoverP2.Get()
									lbl := a.T("common.default")
									if covP2 != "" {
										lbl = filepath.Base(covP2)
									}
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
										ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.MaxWidth(140), s.SingleLine(true))
										ui.Button(a.T("common.browse")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											go func() {
												if p, ok := data.PickImageFile("Select Opponent Card Back", filepath.Join(a.Root, "textures")); ok && p != "" {
													if a.Art.SetCustomCardBackP2(p) {
														a.uiDo(func() {
															a.SetCustomCoverP2.Set(p)
															a.saveSettings()
														})
													}
												}
											}()
										})
										if covP2 != "" {
											ui.Button(a.T("settings.apply_both")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												if a.Art.SetCustomCardBack(covP2) {
													a.SetCustomCover.Set(covP2)
													a.saveSettings()
												}
											})
											ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.Art.SetCustomCardBackP2("")
												a.SetCustomCoverP2.Set("")
												a.saveSettings()
											})
										}
									})
								})
							})
							a.renderDuelLayoutPicker()
							formRow(a.T("duel.hand_arrangement"), a.renderHandArrangement)
							formRow(a.T("settings.field_3d"), func() {
								ui.Switch(a.SetField3D, "")
							})
							formRow(a.T("duel.show_field_icons"), a.renderFieldIconsSwitch)
							a.renderFieldAppearance(formRow)
							formRow(a.T("settings.field_spell_backdrop"), func() {
								ui.Switch(a.SetFieldSpellBackdrop, "")
							})
							formRow(a.T("settings.duel_action_speed"), func() {
								ui.Dynamic(func() {
									cur := a.SetDuelPace.Get()
									noAnim := a.noAnimations()
									ui.Row().Style(s.Gap(theme.Sp1), s.Align(s.Center), s.Wrap(true)).Children(func() {
										for _, opt := range []struct {
											id, lbl string
										}{
											{duel.DuelPaceSlow, a.T("duel.pace_slow")},
											{duel.DuelPaceNormal, a.T("duel.pace_normal")},
											{duel.DuelPaceFast, a.T("duel.pace_fast")},
											{duel.DuelPaceTurbo, a.T("duel.pace_turbo")},
										} {
											o := opt
											if cur == o.id && !noAnim {
												ui.PrimaryButton(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {})
											} else {
												ui.Button(o.lbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
													if a.SetNoAnimations != nil && a.SetNoAnimations.Get() {
														a.SetNoAnimations.Set(false)
													}
													a.SetDuelPace.Set(o.id)
													a.saveSettings()
												})
											}
										}
										if noAnim {
											ui.PrimaryButton(a.T("duel.no_animations_short")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {})
										} else {
											ui.Button(a.T("duel.no_animations_short")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
												if a.SetNoAnimations != nil {
													a.SetNoAnimations.Set(true)
												}
												a.saveSettings()
											})
										}
									})
								})
							})
							formRow(a.T("settings.custom_playmat"), func() { a.renderFieldImagePicker(true) })
							formRow(a.T("settings.split_playmat_p2"), func() { a.renderSplitPlaymatP2Picker() })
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
							if pmPresets := discoverTexturePresets(a.Root, "playmat"); len(pmPresets) > 0 {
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
						audioOptions := ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						)
						anchors[settingsAudio] = audioOptions
						audioOptions.Children(func() {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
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
									ui.Button(a.T("common.test")).Style(s.Padding(3, 7), s.FontSize(theme.TypeXS)).OnClick(func() {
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
							formRow(a.T("settings.auto_save_replay"), a.renderReplayAutoSaveSwitch)
							ui.Dynamic(func() {
								if !a.SetAutoSaveReplay.Get() {
									return
								}
								formRow(a.T("settings.auto_save_retention"), func() {
									ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
										ui.Select(a.SetAutoSaveReplayLimit, []string{"20", "50", "100", "200", "Unlimited"}).Style(s.Width(120)).OnChange(a.saveReplaySettings)
										ui.Text(a.T("settings.auto_save_kept_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
									})
								})
							})
							formRow("Replay Save Format", func() {
								ui.Dynamic(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										curFmt := data.NormalizeReplaySaveFormat(a.SetReplaySaveFormat.Get())
										for _, opt := range []struct {
											id  string
											lbl string
										}{
											{"yrpX", ".yrpX (Stream)"},
											{"yrp3d", ".yrp3d (Neos / MDPro3)"},
										} {
											o := opt
											if curFmt == o.id {
												ui.PrimaryButton(o.lbl).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
													a.SetReplaySaveFormat.Set(o.id)
													a.saveReplaySettings()
												})
											} else {
												ui.Button(o.lbl).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
													a.SetReplaySaveFormat.Set(o.id)
													a.saveReplaySettings()
												})
											}
										}
									})
								})
							})

							ui.Text(a.Root).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.SingleLine(true))
						})

						// Section 2B: Client Quick Settings
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.WorkspaceGlass), s.BorderWidth(1),
							s.BorderColor(theme.NeosRim), s.Radius(12), s.Padding(cardPad), s.Gap(theme.Sp3), s.Shadow(theme.SoftCardShadow),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.client_options")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() { a.saveSettings() })
							})

							formRow(a.T("settings.opt_show_scope_labels"), func() {
								ui.Switch(a.SetShowScopeLabels, "")
							})
							formRow(a.T("settings.opt_hide_archetypes"), func() {
								ui.Switch(a.SetHideArchetypes, "")
							})
							formRow(a.T("settings.opt_hide_passcodes"), func() {
								ui.Switch(a.SetHidePasscodes, "")
							})
							formRow(a.T("settings.opt_filter_bots_mr"), func() {
								ui.Switch(a.SetFilterBotsByMR, "")
							})
							formRow(a.T("settings.opt_ui_scale"), func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.TextInput(a.SetUIScale).Placeholder("100").Style(s.Width(72))
									ui.Text("%").Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
									ui.Button(a.T("common.apply")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() { a.saveSettings() })
								})
							})
							formRow(a.T("settings.opt_hide_hands_replays"), func() {
								ui.Switch(a.SetHideHandsInReplays, "")
							})
							formRow(a.T("settings.opt_hide_names_replays"), func() {
								ui.Switch(a.SetHideNamesInReplays, "")
							})
							formRow(a.T("settings.opt_ignore_deck_limits"), func() {
								ui.Switch(a.SetIgnoreDeckLimits, "")
							})
							formRow(a.T("settings.opt_skip_updates"), func() {
								ui.Switch(a.SetNoCheckUpdates, "")
							})
							formRow(a.T("settings.opt_confirm_clear_deck"), func() {
								ui.Switch(a.SetConfirmClearDeck, "")
							})
							formRow(a.T("settings.opt_save_card_names"), func() {
								ui.Switch(a.SetAddCardNames, "")
							})
						})
					})

					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp4)).Children(func() {
						// Section 2C: Duel Quick Settings
						duelOptions := ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.WorkspaceGlass), s.BorderWidth(1),
							s.BorderColor(theme.NeosRim), s.Radius(12), s.Padding(cardPad), s.Gap(theme.Sp3), s.Shadow(theme.SoftCardShadow),
						)
						anchors[settingsDuel] = duelOptions
						duelOptions.Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.duel_options")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
							})

							formRow(a.T("settings.opt_mute_opponents"), func() {
								ui.Switch(a.SetMuteOpponents, "")
							})
							formRow(a.T("settings.opt_mute_spectators"), func() {
								ui.Switch(a.SetMuteSpectators, "")
							})
							formRow(a.T("settings.opt_quick_animations"), func() {
								ui.Switch(a.SetQuickAnimations, "")
							})
							formRow(a.T("settings.opt_no_animations"), func() {
								ui.Switch(a.SetNoAnimations, "")
							})
							formRow(a.T("settings.opt_topdown_field"), func() {
								ui.Switch(a.SetTopdownField, "")
							})
							formRow(a.T("settings.opt_keep_field_aspect"), func() {
								ui.Switch(a.SetKeepFieldAspect, "")
							})
							formRow(a.T("settings.opt_keep_card_aspect"), func() {
								ui.Switch(a.SetKeepCardAspect, "")
							})
							formRow(a.T("settings.opt_align_phase_right"), func() {
								ui.Switch(a.SetAlignPhaseRight, "")
							})
							formRow(a.T("settings.opt_hide_chain_buttons"), func() {
								ui.Switch(a.SetHideChainButtons, "")
							})
							formRow(a.T("settings.opt_auto_chain_order"), func() {
								ui.Switch(a.SetAutoChainOrder, "")
							})
							formRow(a.T("settings.opt_draw_dotted_lines"), func() {
								ui.Switch(a.SetDrawDottedLines, "")
							})
							formRow(a.T("settings.opt_auto_monster_place"), func() {
								ui.Switch(a.SetAutoMonsterPlace, "")
							})
							ui.Dynamic(func() {
								if a.SetAutoMonsterPlace.Get() || a.SetAutoSTPlace.Get() {
									formRow(a.T("settings.opt_randomize_place"), func() {
										ui.Switch(a.SetRandomizePlace, "")
									})
								}
							})
							formRow(a.T("settings.opt_auto_st_place"), func() {
								ui.Switch(a.SetAutoSTPlace, "")
							})
							formRow(a.T("settings.opt_fake_delay"), func() {
								ui.Switch(a.SetFakeDelay, "")
							})
							formRow(a.T("settings.opt_start_chain_mode"), func() {
								ui.Dynamic(func() {
									cur := a.SetStartDuelChainMode.Get()
									ui.Row().Style(s.Gap(4)).Children(func() {
										for _, opt := range []struct{ id, lbl string }{
											{"auto", a.T("duel.chain_short_auto")},
											{"off", a.T("duel.chain_short_off")},
											{"on", a.T("duel.chain_short_on")},
											{"smart", a.T("duel.chain_short_smart")},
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
							formRow(a.T("settings.opt_auto_reset_chain_on"), func() {
								ui.Switch(a.SetAutoResetChainOn, "")
							})
							formRow(a.T("settings.opt_mouse_hold_chain"), func() {
								ui.Switch(a.SetMouseHoldChain, "")
							})
							formRow(a.T("settings.opt_auto_pick_blind"), func() {
								ui.Switch(a.SetAutoPickBlindFacedown, "")
							})
							formRow(a.T("settings.opt_auto_skip_single"), func() {
								ui.Switch(a.SetAutoSkipSingleTarget, "")
							})
							formRow(a.T("settings.opt_self_chain_blacklist"), func() {
								ui.Dynamic(func() {
									codes := a.SetSelfChainBlacklist.Get()
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										ui.Text(a.Tf("settings.opt_self_chain_count", len(codes))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
										if len(codes) > 0 {
											ui.Button(a.T("common.clear")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
												a.SetSelfChainBlacklist.Set(nil)
												a.saveSettings()
											})
										}
									})
								})
							})
							formRow(a.T("settings.opt_auto_rps"), func() {
								ui.Switch(a.SetAutoRPS, "")
							})
							formRow(a.T("settings.opt_cn_tools_en"), func() {
								ui.Switch(a.SetShowCNToolsInEnglish, "")
							})
						})

						// Section 3: BGM Jukebox & SE/BGM Customization
						a.renderAudioCustomizerPanel()

						// Section 3B: Modular Voicepacks & Mod Overlay Dir (mods/)
						ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.WorkspaceGlass), s.BorderWidth(1),
							s.BorderColor(theme.NeosRim), s.Radius(12), s.Padding(cardPad), s.Gap(theme.Sp3), s.Shadow(theme.SoftCardShadow),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.voicepacks_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Button(a.T("common.rescan")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
									if a.Audio != nil {
										a.Audio.Rescan()
									}
									a.Art.ClearCache()
									a.ModOverlaysRev.Set(a.ModOverlaysRev.Get() + 1)
									a.ShowToast(a.T("settings.voicepacks_rescanned"))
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
								formRow(a.T("settings.voicepacks_active"), func() {
									ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
										ui.Select(a.VoicePackSelected, vpNames).Style(s.Width(200))
										ui.Button(a.T("common.apply")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											v := a.VoicePackSelected.Get()
											if v == "Off (None)" {
												v = ""
											}
											if a.Audio != nil {
												a.Audio.SetVoicePack(v)
												a.ShowToast(a.T("settings.voicepacks_updated"))
											}
										})
										ui.Button(a.T("common.test")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											if a.Audio != nil {
												a.Audio.PlayVoiceEvent(audio.VoiceSummon, 0)
											}
										})
									})
								})

								packs := data.ListModOverlays(a.Root)
								if len(packs) == 0 {
									ui.Text(a.T("settings.voicepacks_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
								} else {
									for _, pk := range packs {
										pack := pk
										statusText := a.T("common.disabled")
										statusCol := theme.InkMuted
										if pack.Enabled {
											statusText = a.T("common.enabled")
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
						updates := ui.Column().Style(
							s.Width(s.Fill), s.Background(theme.WorkspaceGlass), s.BorderWidth(1),
							s.BorderColor(theme.NeosRim), s.Radius(12), s.Padding(cardPad), s.Gap(theme.Sp3), s.Shadow(theme.SoftCardShadow),
						)
						anchors[settingsUpdates] = updates
						updates.Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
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
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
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
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.obs_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Button(a.T("replays.reset_session")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
									a.ResetSessionStats()
								})
							})

							formRow(a.T("settings.obs_streaming_mode"), func() {
								ui.Switch(a.SetStreamingMode, "")
							})

							formRow(a.T("settings.obs_speed_mode"), func() {
								ui.Switch(a.SetSuppressHeavyFX, "")
							})

							formRow(a.T("settings.obs_enable"), func() {
								ui.Switch(a.SetOBSOverlayEnabled, "")
							})

							formRow(a.T("settings.obs_port"), func() {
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
									ui.Text(a.Tf("common.status_fmt", status)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
									if urlStr != "" {
										ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
											copyBtn := func(label, target, toast string) {
												ui.Button(label).Style(s.Padding(3, 9), s.FontSize(theme.TypeXS)).OnClick(func() {
													if err := data.WriteClipboard(target); err != nil {
														a.ShowToast(a.Tf("common.clipboard_err", err.Error()))
													} else {
														a.ShowToast(toast)
													}
												})
											}
											copyBtn(a.T("settings.obs_copy_overlay"), urlStr, a.T("settings.obs_copied_overlay"))
											if liveURL != "" {
												copyBtn(a.T("settings.obs_copy_live"), liveURL, a.T("settings.obs_copied_live"))
											}
											if deckURL != "" {
												copyBtn(a.T("settings.obs_copy_deck"), deckURL, a.T("settings.obs_copied_deck"))
											}
										})
									}
								})
							})

							ui.Text(a.T("settings.obs_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
						})

						// Section 5: Repositories
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.repositories")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Dynamic(func() {
									syncing := a.ReposSyncing.Get()
									lbl := a.T("settings.sync_all")
									if syncing {
										lbl = a.T("settings.syncing")
									}
									ui.PrimaryButton(lbl).Disabled(syncing || a.YGOProSyncing.Get()).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(a.syncAllRepos)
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
								ui.Button(a.T("settings.sync_ygopro_scripts")).Disabled(a.YGOProSyncing.Get()).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									a.syncYGOPro(true)
								})
								if msg := a.YGOProStatus.Get(); msg != "" {
									ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
								}
								if msg := a.ReposStatus.Get(); msg != "" {
									ui.Text(msg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
								}
							})
						})

						// Section 6: YGOPro / MyCard Deck & Replay Importer
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(4),
							s.Padding(cardPad),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Row().Style(
								s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2),
								s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.ColorBorder),
								s.Padding(0, 0, theme.Sp3, 0),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									ui.Box().Style(s.Width(8), s.Height(8), s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) {
										theme.PaintDiamondEmblem(p, r, theme.ColorAccent)
									})
									ui.Text(a.T("settings.legacy_import_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
								})
								ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
									ui.Button(a.T("settings.legacy_import_detect")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										go func() {
											paths := data.DetectYGOProPaths()
											if len(paths) == 0 {
												a.uiDo(func() {
													a.LegacyImportStatus.Set(a.T("settings.legacy_import_not_found"))
												})
												return
											}
											plan, err := data.ScanLegacyYGOPro(a.Root, paths[0])
											a.uiDo(func() {
												a.LegacyImportPath.Set(paths[0])
												if err != nil {
													a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_failed", err.Error()))
													return
												}
												a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_detected", paths[0], len(plan.NewDecks), len(plan.NewReplays), plan.DuplicateDecks+plan.DuplicateReplays))
											})
										}()
									})
									ui.Button(a.T("settings.legacy_import_scan")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										src := strings.TrimSpace(a.LegacyImportPath.Get())
										go func() {
											if src == "" {
												if paths := data.DetectYGOProPaths(); len(paths) > 0 {
													src = paths[0]
												}
											}
											if src == "" {
												a.uiDo(func() {
													a.LegacyImportStatus.Set(a.T("settings.legacy_import_not_found"))
												})
												return
											}
											plan, err := data.ScanLegacyYGOPro(a.Root, src)
											a.uiDo(func() {
												a.LegacyImportPath.Set(src)
												if err != nil {
													a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_failed", err.Error()))
													return
												}
												a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_scanned", len(plan.NewDecks), len(plan.NewReplays), plan.DuplicateDecks+plan.DuplicateReplays))
											})
										}()
									})
									ui.PrimaryButton(a.T("settings.legacy_import_run")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
										incDecks := a.LegacyImportDecks == nil || a.LegacyImportDecks.Get()
										incReplays := a.LegacyImportReplays == nil || a.LegacyImportReplays.Get()
										if !incDecks && !incReplays {
											a.LegacyImportStatus.Set(a.T("settings.legacy_import_none"))
											return
										}
										src := strings.TrimSpace(a.LegacyImportPath.Get())
										go func() {
											if src == "" {
												if paths := data.DetectYGOProPaths(); len(paths) > 0 {
													src = paths[0]
												}
											}
											if src == "" {
												a.uiDo(func() {
													a.LegacyImportStatus.Set(a.T("settings.legacy_import_not_found"))
												})
												return
											}
											plan, err := data.ScanLegacyYGOPro(a.Root, src)
											if err != nil {
												a.uiDo(func() {
													a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_failed", err.Error()))
												})
												return
											}
											res, err := data.ImportLegacyYGOPro(a.Root, plan, incDecks, incReplays)
											a.uiDo(func() {
												a.LegacyImportPath.Set(src)
												if err != nil {
													a.LegacyImportStatus.Set(a.Tf("settings.legacy_import_failed", err.Error()))
													return
												}
												msg := a.Tf("settings.legacy_import_done", res.DecksImported, res.ReplaysImported, res.DuplicatesSkipped)
												a.LegacyImportStatus.Set(msg)
												if res.DecksImported > 0 {
													a.RefreshDeckList("")
												}
												if res.ReplaysImported > 0 {
													a.RefreshReplays()
												}
												a.ShowToast(msg)
											})
										}()
									})
								})
							})

							ui.Text(a.T("settings.legacy_import_desc")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
								ui.TextInput(a.LegacyImportPath).Placeholder(a.T("settings.legacy_import_placeholder")).Style(s.Grow(1), s.MinWidth(220))
								ui.Switch(a.LegacyImportDecks, a.T("settings.legacy_import_decks"))
								ui.Switch(a.LegacyImportReplays, a.T("settings.legacy_import_replays"))
							})
							ui.Dynamic(func() {
								if msg := a.LegacyImportStatus.Get(); msg != "" {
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

// discoverTexturePresets scans textures/ (and dedicated subfolders) for quick-pick backgrounds, playmats, or card sleeves.
func discoverTexturePresets(root, kind string) []string {
	if root == "" {
		return nil
	}
	texDir := filepath.Join(root, "textures")
	dirs := []string{texDir}
	switch kind {
	case "bg":
		dirs = append(dirs, filepath.Join(texDir, "bg"))
	case "playmat", "field":
		dirs = append(dirs, filepath.Join(texDir, "playmats"), filepath.Join(texDir, "fields"))
	default:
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
				switch kind {
				case "bg":
					if !strings.HasPrefix(low, "bg") {
						continue
					}
				case "playmat", "field":
					if !strings.HasPrefix(low, "playmat") && !strings.HasPrefix(low, "field") {
						continue
					}
				case "cover":
					if !strings.HasPrefix(low, "cover") && !strings.HasPrefix(low, "sleeve") {
						continue
					}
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

func (a *App) renderShowFPSSwitch() {
	ui.Switch(a.SetShowFPS, "").Label(a.T("settings.show_fps")).OnChange(func() {
		a.Config.ShowFPS = a.SetShowFPS.Get()
		if err := a.Config.Save(); err != nil {
			a.ShowToast("Save failed: " + err.Error())
		}
	})
}

func (a *App) renderReplayAutoSaveSwitch() {
	ui.Switch(a.SetAutoSaveReplay, "").Label(a.T("settings.auto_save_replay")).OnChange(a.saveReplaySettings)
}

func (a *App) syncReplaySettings() {
	a.Config.AutoSaveReplay = a.SetAutoSaveReplay.Get()
	a.Config.AutoSaveReplayLimit = a.autoSaveReplayLimit()
	a.Config.ReplaySaveFormat = data.NormalizeReplaySaveFormat(a.SetReplaySaveFormat.Get())
	if a.SetHideNamesInReplays != nil {
		a.Config.HideNamesInReplays = a.SetHideNamesInReplays.Get()
	}
	if a.onReplaySettingsChange != nil {
		a.onReplaySettingsChange()
	}
}

// Replay controls are also available outside Settings. Apply only their
// values so an in-match toggle doesn't change the current chain mode.
func (a *App) saveReplaySettings() {
	a.syncReplaySettings()
	if err := a.Config.Save(); err != nil {
		a.ShowToast(a.Tf("common.save_failed", err.Error()))
	}
}

func (a *App) saveSettings() {
	prevLang := a.Config.Language
	a.Config.Nickname = a.SetNickname.Get()
	a.Config.UILanguage = i18n.NormalizeCode(a.SetUILang.Get())
	a.Config.Language = a.SetLanguage.Get()
	a.Config.CardArtStyle = data.ParseCardArtStyle(a.SetCardArtStyle.Get())
	a.Config.CardArtQuality = data.ParseCardArtQuality(a.SetCardArtQuality.Get())
	a.Config.PreferOCGArt = a.Config.EffectiveArtStyle() == data.ArtStyleOCG
	a.SetPreferOCG.Set(a.Config.PreferOCGArt)
	a.SetCardArtStyle.Set(data.CardArtStyleLabel(a.Config.CardArtStyle))
	a.SetCardArtQuality.Set(string(a.Config.CardArtQuality))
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
	a.syncReplaySettings()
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
	a.Config.PlaymatTint = a.SetPlaymatTint.Get()
	a.Config.FieldDimming = a.SetFieldDimming.Get()
	a.Config.ZoneOutline = a.SetZoneOutline.Get()
	a.Config.FanHands = a.SetFanHands.Get()
	a.Config.ShowFieldIcons = a.showFieldIcons()
	a.Config.FieldSpellBackdrop = a.SetFieldSpellBackdrop.Get()
	if a.SetQuickAnimations.Get() && !a.Config.QuickAnimations {
		a.SetDuelPace.Set("fast")
	}
	a.Config.DuelPace = a.SetDuelPace.Get()
	a.Config.CustomBG = a.SetCustomBG.Get()
	a.Config.CustomCover = a.SetCustomCover.Get()
	a.Config.CustomCoverP2 = a.SetCustomCoverP2.Get()
	a.Config.CustomPlaymat = a.SetCustomPlaymat.Get()
	a.Config.CustomPlaymatP2 = a.SetCustomPlaymatP2.Get()
	a.Config.ActiveAssetPack = a.SetActiveAssetPack.Get()
	a.Config.PlayerAvatar = a.SetPlayerAvatar.Get()
	// Client Quick Settings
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
	if a.SetHideNamesInReplays != nil {
		a.Config.HideNamesInReplays = a.SetHideNamesInReplays.Get()
	}
	a.Config.IgnoreDeckLimits = a.SetIgnoreDeckLimits.Get()
	a.Config.NoCheckUpdates = a.SetNoCheckUpdates.Get()
	a.Config.ConfirmClearDeck = a.SetConfirmClearDeck.Get()
	// Duel Quick Settings
	a.Config.MuteOpponents = a.SetMuteOpponents.Get()
	a.Config.MuteSpectators = a.SetMuteSpectators.Get()
	a.Config.QuickAnimations = a.SetQuickAnimations.Get()
	a.Config.NoAnimations = a.SetNoAnimations.Get()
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
	a.Art.SetArtQuality(a.Config.CardArtQuality)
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
	a.syncYGOPro(false)
	a.ReposSyncing.Set(true)
	go a.runAutoBootstrap(true, a.SetLanguage.Get(), a.DeckAIFormat.Get())
}

func (a *App) applyCardArtQuality(q data.CardArtQuality) {
	q = data.ParseCardArtQuality(string(q))
	a.SetCardArtQuality.Set(string(q))
	a.Config.CardArtQuality = q
	if a.Art != nil {
		a.Art.SetArtQuality(q)
	}
	_ = a.Config.Save()
}

func (a *App) renderCardArtDownloadControls() {
	// Tie scans to the settings view. MyGo posts results on the UI thread and
	// discards an old style's result if the user switches before it finishes.
	count := ui.NewAsync(func() data.CardArtStyle {
		return data.ParseCardArtStyle(a.SetCardArtStyle.Get())
	}, func(_ context.Context, style data.CardArtStyle) (int, error) {
		return data.CountDownloadedArtForStyle(a.Root, style), nil
	})
	ui.Watch(count.Get, func(n, _ int) { a.ArtDownloadedCount.Set(n) })
	ui.Watch(a.ArtDownloadRunning.Get, func(running, prev bool) {
		if prev && !running {
			ui.Refresh(count)
		}
	})
	ui.Dynamic(func() {
		running := a.ArtDownloadRunning.Get()
		status := a.ArtDownloadStatus.Get()
		scope := a.ArtDownloadScope.Get()
		localCount := a.ArtDownloadedCount.Get()

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorCanvas.Alpha(0.55)),
			s.BorderWidth(1),
			s.BorderColor(theme.NeosRim.Alpha(0.55)),
			s.Radius(10),
			s.Padding(theme.Sp2, theme.Sp3),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(a.T("settings.card_art_downloads")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text(a.Tf("settings.card_art_local_count", localCount)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
					renderScopePill := func(id, label string) {
						active := scope == id
						bg, bd, fg := theme.ColorSurface, theme.ColorBorder, theme.InkMuted
						if active {
							bg, bd, fg = theme.AccentSubtle, theme.ColorAccent, theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(3, 8), s.Radius(4),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(bd),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if !running {
								a.ArtDownloadScope.Set(id)
							}
						}).Children(func() {
							ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
					renderScopePill("all", a.T("settings.card_art_scope_all"))
					renderScopePill("decks", a.T("settings.card_art_scope_decks"))
				})
			})

			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				if running {
					ui.Button(a.T("common.cancel")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.cancelBulkCardArtDownload()
					})
				} else {
					ui.PrimaryButton(a.T("settings.card_art_download_missing")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.startBulkCardArtDownload(false)
					})
					ui.Button(a.T("settings.card_art_replace_downloaded")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.startBulkCardArtDownload(true)
					})
				}
			})

			if status != "" {
				ui.Text(status).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			}
		})
	})
}

func (a *App) cancelBulkCardArtDownload() {
	a.artDownloadMu.Lock()
	cancel := a.artDownloadCancel
	a.artDownloadMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func collectCardArtIDsForScope(root, scope string, cur *data.Deck, db *data.CardDB) []uint32 {
	seen := make(map[uint32]struct{}, 1024)
	var ids []uint32
	add := func(id uint32) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if scope == "decks" {
		if cur != nil {
			for _, id := range cur.Main {
				add(id)
			}
			for _, id := range cur.Extra {
				add(id)
			}
			for _, id := range cur.Side {
				add(id)
			}
		}
		for _, name := range data.ListDecks(root) {
			if d, err := data.LoadDeck(filepath.Join(data.DeckDir(root), name+".ydk")); err == nil && d != nil {
				for _, id := range d.Main {
					add(id)
				}
				for _, id := range d.Extra {
					add(id)
				}
				for _, id := range d.Side {
					add(id)
				}
			}
		}
		return ids
	}
	if db != nil {
		for id := range db.Cards {
			add(id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	return ids
}

func (a *App) startBulkCardArtDownload(replace bool) {
	if a.ArtDownloadRunning.Get() || a.Art == nil {
		return
	}
	// Apply currently selected style & quality immediately so downloads match on-screen settings.
	style := data.ParseCardArtStyle(a.SetCardArtStyle.Get())
	lang := a.SetLanguage.Get()
	quality := data.ParseCardArtQuality(a.SetCardArtQuality.Get())
	a.Config.CardArtStyle = style
	a.Config.CardArtQuality = quality
	a.Config.PreferOCGArt = data.ResolveCardArtStyle(style, lang) == data.ArtStyleOCG
	a.Art.SetArtStyle(style, lang)
	a.Art.SetArtQuality(quality)
	db := a.GetDB()
	if db != nil {
		a.Art.SetFallbackResolver(db.ArtFallbackID)
	}
	_ = a.Config.Save()

	scope := a.ArtDownloadScope.Get()
	deck := a.CurrentDeck.Get().Clone()
	a.ArtDownloadRunning.Set(true)
	a.ArtDownloadStatus.Set(a.T("settings.card_art_scanning"))

	ctx, cancel := context.WithCancel(context.Background())
	a.artDownloadMu.Lock()
	a.artDownloadCancel = cancel
	a.artDownloadMu.Unlock()

	go func() {
		defer func() {
			cancel()
			a.artDownloadMu.Lock()
			a.artDownloadCancel = nil
			a.artDownloadMu.Unlock()
		}()

		var ids []uint32
		if replace {
			ids = data.ListDownloadedArtIDs(a.Root)
			if len(ids) == 0 {
				a.uiDo(func() {
					a.ArtDownloadRunning.Set(false)
					a.ArtDownloadStatus.Set(a.T("settings.card_art_none_downloaded"))
				})
				return
			}
		} else {
			ids = collectCardArtIDsForScope(a.Root, scope, deck, db)
			if len(ids) == 0 {
				a.uiDo(func() {
					a.ArtDownloadRunning.Set(false)
					a.ArtDownloadStatus.Set(a.T("settings.card_art_none_in_scope"))
				})
				return
			}
		}

		res := a.Art.BulkDownloadArt(ctx, ids, replace, 0, func(p data.ArtDownloadProgress) {
			a.uiDo(func() {
				if replace {
					a.ArtDownloadStatus.Set(a.Tf("settings.card_art_progress_replace", p.Completed, p.Total, p.Downloaded, p.Failed))
				} else {
					a.ArtDownloadStatus.Set(a.Tf("settings.card_art_progress_missing", p.Completed, p.Total, p.Downloaded, p.Skipped, p.Failed))
				}
			})
		})
		a.uiDo(func() {
			a.ArtDownloadRunning.Set(false)
			if res.Canceled {
				a.ArtDownloadStatus.Set(a.Tf("settings.card_art_canceled", res.Downloaded, res.Failed))
				return
			}
			if replace {
				a.ArtDownloadStatus.Set(a.Tf("settings.card_art_done_replace", res.Downloaded, res.Failed))
			} else {
				a.ArtDownloadStatus.Set(a.Tf("settings.card_art_done_missing", res.Downloaded, res.Skipped, res.Failed))
			}
		})
	}()
}
