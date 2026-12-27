package views

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderJukeboxModal renders the flat, 5-token responsive BGM Jukebox modal (1440px & 390px).
func (a *App) renderJukeboxModal() {
	ui.Dynamic(func() {
		if !a.JukeboxOpen.Get() {
			return
		}
		_ = a.AudioRev.Get()
		eng := a.Audio
		if eng == nil {
			return
		}

		compact := a.isCompact()
		st := eng.PlaybackStatus()
		tracks := eng.ListAllBGMTracks()
		filter := strings.ToLower(strings.TrimSpace(a.JukeboxFilter.Get()))
		query := strings.ToLower(strings.TrimSpace(a.JukeboxQuery.Get()))

		modalW := s.Width(640)
		pad := theme.Sp4
		if compact {
			modalW = s.Width(s.Fill)
			pad = theme.Sp3
		}

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(theme.ScrimOverlay),
			s.Padding(theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				modalW,
				s.MaxWidth(640),
				s.MaxHeight(720),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.AccentBorder),
				s.Radius(10),
				s.Padding(pad),
				s.Gap(theme.Sp2),
				s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)}),
				s.Enter(s.Opacity(0), s.Scale(0.95), s.Y(12)),
				s.Exit(s.Opacity(0), s.Scale(0.96), s.Y(8)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Icon(theme.IconMusic).Style(s.Width(18), s.Height(18), s.TextColor(theme.ColorAccent))
						ui.Text(a.T("jukebox.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Button(a.T("jukebox.add_track")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
							go a.pickAndAddJukeboxTrack()
						})
						ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
							a.JukeboxOpen.Set(false)
						})
					})
				})

				// Now Playing Deck + Flat Progress Bar + Transport Controls
				a.renderJukeboxNowPlaying(eng, st)

				// Track Search + Category Filter Row (wraps cleanly on 390px)
				ui.TextInput(a.JukeboxQuery).Placeholder(a.T("jukebox.search_hint")).Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp1), s.Wrap(true)).Children(func() {
					cats := []struct {
						id, label string
					}{
						{"", a.T("common.all")},
						{"menu", a.T("jukebox.menu")},
						{"deck", a.T("jukebox.deck")},
						{"duel", a.T("jukebox.duel")},
						{"advantage", a.T("jukebox.advantage")},
						{"disadvantage", a.T("jukebox.disadv")},
						{"win", a.T("jukebox.win")},
						{"lose", a.T("jukebox.lose")},
						{"custom", a.T("jukebox.custom")},
					}
					for _, c := range cats {
						cat := c
						active := filter == cat.id
						bg := theme.ColorCanvas
						fg := theme.InkSecondary
						bc := theme.ColorBorder
						if active {
							bg = theme.AccentSubtle
							fg = theme.ColorAccent
							bc = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(theme.Sp1, theme.Sp2),
							s.Radius(6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.JukeboxFilter.Set(cat.id)
						}).Children(func() {
							ui.Text(cat.label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})

				// Track Library List
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(230)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
						shown := 0
						for _, tr := range tracks {
							if filter != "" && string(tr.Category) != filter {
								continue
							}
							if query != "" && !strings.Contains(strings.ToLower(tr.Title), query) && !strings.Contains(strings.ToLower(tr.Format), query) {
								continue
							}
							shown++
							track := tr
							isPlaying := strings.EqualFold(track.Path, st.Path)
							rowBg := theme.ColorCanvas
							rowBorder := theme.ColorBorder
							titleCol := theme.ColorInk
							if isPlaying {
								rowBg = theme.AccentSubtle
								rowBorder = theme.ColorAccent
								titleCol = theme.ColorAccent
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(theme.Sp2, theme.Sp3),
								s.Radius(6),
								s.Background(rowBg),
								s.BorderWidth(1),
								s.BorderColor(rowBorder),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(theme.Sp2),
								s.Cursor(s.CursorPointer),
								s.Hover(s.BorderColor(theme.ColorAccent)),
							).OnClick(func() {
								eng.PlayTrack(track.Path, track.Category)
								a.bumpAudioUI()
							}).Children(func() {
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
									marker := "♪"
									if isPlaying && !st.Paused {
										marker = "▶"
									}
									ui.Text(marker).Style(s.Width(14), s.FontSize(theme.TypeSM), s.TextColor(titleCol))
									ui.Text(track.Title).Style(
										s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold),
										s.TextColor(titleCol), s.SingleLine(true),
									)
								})
								ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2), s.Shrink(0)).Children(func() {
									if !compact {
										ui.Text(strings.ToUpper(string(track.Category))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
									}
									ui.Text(track.Format).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
									if track.Custom {
										ui.Button("×").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											_ = eng.RemoveJukeboxTrack(track.Path)
											a.bumpAudioUI()
										})
									}
								})
							})
						}
						if shown == 0 {
							ui.Box().Style(s.Width(s.Fill), s.Padding(theme.Sp5), s.Align(s.Center)).Children(func() {
								ui.Text(a.T("jukebox.empty_hint")).Style(
									s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted),
								)
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) renderJukeboxNowPlaying(eng *audio.Engine, st audio.JukeboxStatus) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(theme.Sp3),
		s.Gap(theme.Sp2),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
			title := st.Title
			if title == "" {
				title = a.T("jukebox.no_track")
			}
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				ui.Text(title).Style(
					s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeMD), s.FontWeight(s.Bold),
					s.TextColor(theme.ColorInk), s.SingleLine(true),
				)
				if st.Format != "" {
					ui.Text(st.Format).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent), s.Shrink(0))
				}
			})
			ui.Text(fmt.Sprintf("%s / %s", formatClock(st.ElapsedSec), formatClock(st.DurationSec))).Style(
				s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Shrink(0),
			)
		})

		// Interactive 20-segment Seek Scrubber + Live Progress Repaint
		ui.Row().Style(s.Width(s.Fill), s.Height(10), s.Gap(2), s.Align(s.Center)).Children(func() {
			const segs = 20
			for i := 0; i < segs; i++ {
				idx := i
				frac := float32(idx) / float32(segs)
				ui.Box().Style(s.Grow(1), s.Height(6), s.Radius(2), s.Cursor(s.CursorPointer)).OnClick(func() {
					eng.SeekBGM(frac)
					a.bumpAudioUI()
				}).Draw(func(p *ui.Painter, r ui.Rect) {
					live := eng.PlaybackStatus()
					segEnd := float32(idx+1) / float32(segs)
					col := theme.ColorBorder
					if live.Progress >= segEnd || (live.Progress > frac && idx == 0) {
						col = theme.ColorAccent
					} else if live.Progress > frac {
						p.Fill(r, theme.ColorBorder, 2)
						fillRatio := (live.Progress - frac) * float32(segs)
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * fillRatio, H: r.H}, theme.ColorAccent, 2)
						if !live.Paused && live.DurationSec > 0 && idx == 0 {
							p.RepaintAfter(250 * time.Millisecond)
						}
						return
					}
					p.Fill(r, col, 2)
					if !live.Paused && live.DurationSec > 0 && idx == 0 {
						p.RepaintAfter(250 * time.Millisecond)
					}
				})
			}
		})

		// Wrapped Transport + Mute + Playback Mode Controls (clean at 1440px and 390px)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
				ui.Button(a.T("jukebox.prev")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.PlayPrevTrack()
					a.bumpAudioUI()
				})
				playLbl := a.T("jukebox.pause")
				if st.Paused {
					playLbl = a.T("jukebox.play")
				}
				ui.PrimaryButton(playLbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.TogglePauseBGM()
					a.bumpAudioUI()
				})
				ui.Button(a.T("jukebox.next")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.PlayNextTrack()
					a.bumpAudioUI()
				})
				muteLbl := a.T("jukebox.mute")
				if eng.IsMuted() {
					muteLbl = a.T("jukebox.unmute")
				}
				ui.Button(muteLbl).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.ToggleMute()
					a.bumpAudioUI()
				})
				stickActive := st.Mode == audio.JukeboxLock || st.Mode == audio.JukeboxLoopOne
				stickLbl := "Stick to BGM"
				stickBg := theme.ColorSurface
				stickFg := theme.InkSecondary
				stickBc := theme.ColorBorder
				if stickActive {
					stickLbl = "✓ Sticking to BGM"
					stickBg = theme.AccentSubtle
					stickFg = theme.ColorAccent
					stickBc = theme.ColorAccent
				}
				ui.Box().Style(
					s.Padding(theme.Sp1, theme.Sp2), s.Radius(6),
					s.Background(stickBg), s.BorderWidth(1), s.BorderColor(stickBc),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if stickActive {
						eng.SetJukeboxMode(audio.JukeboxAuto)
					} else if st.Path != "" {
						eng.StickTrack(st.Path, st.Category)
					} else {
						eng.SetJukeboxMode(audio.JukeboxLock)
					}
					a.bumpAudioUI()
				}).Children(func() {
					ui.Text(stickLbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(stickFg))
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
				modes := []struct {
					m     audio.JukeboxMode
					label string
				}{
					{audio.JukeboxAuto, a.T("jukebox.mode_auto")},
					{audio.JukeboxLock, a.T("jukebox.mode_lock")},
					{audio.JukeboxLoopOne, a.T("jukebox.mode_loop1")},
					{audio.JukeboxShuffle, a.T("jukebox.mode_shuffle")},
				}
				for _, md := range modes {
					item := md
					active := st.Mode == item.m
					bg := theme.ColorSurface
					fg := theme.InkMuted
					bc := theme.ColorBorder
					if active {
						bg = theme.AccentSubtle
						fg = theme.ColorAccent
						bc = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(theme.Sp1, theme.Sp2), s.Radius(6),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(bc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						eng.SetJukeboxMode(item.m)
						a.bumpAudioUI()
					}).Children(func() {
						ui.Text(item.label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})
		})

		// 1-Click Per-State Duel/Screen BGM Override Strip
		if st.Path != "" {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text(a.T("jukebox.pin_state")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
				states := []struct {
					cat   audio.BGMCategory
					label string
				}{
					{audio.BGMMenu, a.T("jukebox.menu")},
					{audio.BGMDeck, a.T("jukebox.deck")},
					{audio.BGMDuel, a.T("jukebox.duel")},
					{audio.BGMAdvantage, a.T("jukebox.advantage")},
					{audio.BGMDisadvantage, a.T("jukebox.disadv")},
					{audio.BGMWin, a.T("jukebox.win")},
					{audio.BGMLose, a.T("jukebox.lose")},
				}
				for _, sc := range states {
					item := sc
					pinned := eng.IsTrackAssignedTo(item.cat, st.Path)
					bg := theme.ColorSurface
					fg := theme.InkSecondary
					bc := theme.ColorBorder
					lbl := item.label
					if pinned {
						bg = s.Hex("#1E3A30")
						fg = s.Hex("#3FA982")
						bc = s.Hex("#3FA982")
						lbl = "✓ " + item.label
					}
					ui.Box().Style(
						s.Padding(2, 7),
						s.Radius(4),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(bc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						if pinned {
							if err := eng.ClearCustomBGM(item.cat); err == nil {
								a.ShowToast(a.Tf("jukebox.unpinned_toast", item.label))
							}
						} else {
							if err := eng.SetCustomBGM(item.cat, st.Path); err == nil {
								a.ShowToast(a.Tf("jukebox.pinned_toast", item.label))
							}
						}
						a.bumpAudioUI()
					}).Children(func() {
						ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})
		}
	})
}

// renderAudioCustomizerPanel renders the SE & BGM Customization section inside Settings.
func (a *App) renderAudioCustomizerPanel() {
	eng := a.Audio
	if eng == nil {
		return
	}
	ui.Dynamic(func() {
		_ = a.AudioRev.Get()
		st := eng.PlaybackStatus()
		bgmCats := eng.AllBGMCategories()
		sfxList := eng.AllSFXEvents()
		tab := a.AudioCustTab.Get()

		ui.Column().Style(
			s.Width(s.Fill),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Radius(8),
			s.Padding(theme.Sp4),
			s.Gap(theme.Sp3),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
				ui.Text(a.T("jukebox.panel_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.Row().Style(s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("jukebox.open")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.JukeboxOpen.Set(true)
					})
					ui.Button(a.T("jukebox.add_track")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
						go a.pickAndAddJukeboxTrack()
					})
				})
			})

			a.renderJukeboxNowPlaying(eng, st)

			// Sub-tabs: Custom BGM | Custom SE
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				for _, t := range []struct{ id, lbl string }{
					{"bgm", a.T("jukebox.custom_bgm")},
					{"se", a.T("jukebox.custom_se")},
				} {
					item := t
					active := tab == item.id
					bg := theme.ColorCanvas
					fg := theme.InkSecondary
					bc := theme.ColorBorder
					if active {
						bg = theme.AccentSubtle
						fg = theme.ColorAccent
						bc = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(theme.Sp1, theme.Sp3), s.Radius(6), s.Background(bg),
						s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.AudioCustTab.Set(item.id)
					}).Children(func() {
						ui.Text(item.lbl).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})

			if tab == "bgm" {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
					for _, info := range bgmCats {
						bi := info
						activeText := a.Tf("jukebox.default_tracks", bi.TrackCount)
						if bi.CustomPath != "" {
							activeText = filepath.Base(bi.CustomPath)
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(theme.Sp2, theme.Sp3), s.Radius(6),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
							s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2),
						).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
								ui.Text(bi.Label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
								ui.Text(activeText).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
							})
							ui.Row().Style(s.Gap(theme.Sp1), s.Shrink(0)).Children(func() {
								ui.Button(a.T("jukebox.play")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
									if bi.CustomPath != "" {
										eng.PlayTrack(bi.CustomPath, bi.Category)
									} else {
										eng.PlayBGM(bi.Category)
									}
									a.bumpAudioUI()
								})
								ui.Button(a.T("common.browse")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
									go a.pickCustomBGM(bi.Category, bi.Label)
								})
								if bi.CustomPath != "" {
									ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										_ = eng.ClearCustomBGM(bi.Category)
										a.bumpAudioUI()
									})
								}
							})
						})
					}
				})
			} else {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(320)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
						for _, info := range sfxList {
							si := info
							fileLbl := a.T("common.default")
							if si.CustomPath != "" {
								fileLbl = filepath.Base(si.CustomPath)
							} else if si.ActivePath != "" {
								fileLbl = filepath.Base(si.ActivePath)
							}
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(theme.Sp2, theme.Sp3), s.Radius(6),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
								s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
									ui.Text(si.Label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
									ui.Text(fileLbl).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
								})
								ui.Row().Style(s.Gap(theme.Sp1), s.Shrink(0)).Children(func() {
									ui.Button(a.T("common.test")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										eng.PlaySFX(si.Key)
									})
									ui.Button(a.T("common.browse")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										go a.pickCustomSFX(si.Key, si.Label)
									})
									if si.CustomPath != "" {
										ui.Button(a.T("common.reset")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
											_ = eng.ClearCustomSFX(si.Key)
											a.bumpAudioUI()
										})
									}
								})
							})
						}
					})
				})
			}
		})
	})
}

func (a *App) bumpAudioUI() {
	a.uiDo(func() {
		a.AudioRev.Set(a.AudioRev.Get() + 1)
	})
}

func (a *App) pickAndAddJukeboxTrack() {
	path, ok := data.PickAudioFile("Add Audio Track to BGM Jukebox", filepath.Join(a.Root, "sound", "BGM"))
	if !ok || path == "" || a.Audio == nil {
		return
	}
	if err := a.Audio.AddJukeboxTrack(path); err != nil {
		a.uiDo(func() { a.ShowToast("Failed to add track: " + err.Error()) })
		return
	}
	a.Audio.PlayTrack(path, audio.BGMCustom)
	a.bumpAudioUI()
	a.uiDo(func() { a.ShowToast("Added to Jukebox: " + filepath.Base(path)) })
}

func (a *App) pickCustomBGM(cat audio.BGMCategory, label string) {
	path, ok := data.PickAudioFile("Select Custom BGM for "+label, filepath.Join(a.Root, "sound", "BGM"))
	if !ok || path == "" || a.Audio == nil {
		return
	}
	if err := a.Audio.SetCustomBGM(cat, path); err != nil {
		a.uiDo(func() { a.ShowToast("BGM error: " + err.Error()) })
		return
	}
	a.bumpAudioUI()
	a.uiDo(func() { a.ShowToast("Custom BGM set: " + filepath.Base(path)) })
}

func (a *App) pickCustomSFX(key, label string) {
	path, ok := data.PickAudioFile("Select Custom SE for "+label, filepath.Join(a.Root, "sound"))
	if !ok || path == "" || a.Audio == nil {
		return
	}
	if err := a.Audio.SetCustomSFX(key, path); err != nil {
		a.uiDo(func() { a.ShowToast("SE error: " + err.Error()) })
		return
	}
	a.Audio.PlaySFX(key)
	a.bumpAudioUI()
	a.uiDo(func() { a.ShowToast("Custom SE set: " + filepath.Base(path)) })
}

func formatClock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec + 0.5)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
