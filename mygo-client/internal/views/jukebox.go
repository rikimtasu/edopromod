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

		modalW := s.Width(580)
		pad := theme.Sp5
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
				s.MaxWidth(580),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(pad),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Icon(theme.IconMusic).Style(s.Width(18), s.Height(18), s.TextColor(theme.ColorAccent))
						ui.Text("BGM Jukebox").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Button("+ Track").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
							go a.pickAndAddJukeboxTrack()
						})
						ui.Button("Close").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
							a.JukeboxOpen.Set(false)
						})
					})
				})

				// Now Playing Deck + Flat Progress Bar + Transport Controls
				a.renderJukeboxNowPlaying(eng, st)

				// Category Filter Row (wraps cleanly on 390px)
				ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp1), s.Wrap(true)).Children(func() {
					cats := []struct {
						id, label string
					}{
						{"", "All"},
						{"menu", "Menu"},
						{"deck", "Deck"},
						{"duel", "Duel"},
						{"advantage", "Advantage"},
						{"disadvantage", "Disadv"},
						{"win", "Win"},
						{"lose", "Lose"},
						{"custom", "Custom"},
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
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(280)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp1)).Children(func() {
						shown := 0
						for _, tr := range tracks {
							if filter != "" && string(tr.Category) != filter {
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
								ui.Text("No tracks — click + Track to import MP3 / OGG / FLAC / WAV").Style(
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
				title = "No Track Playing"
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

		// Flat Solid Progress Gauge (zero gradients)
		ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2)).Draw(func(p *ui.Painter, r ui.Rect) {
			live := eng.PlaybackStatus()
			p.Fill(r, theme.ColorBorder, 2)
			if live.Progress > 0 {
				fr := ui.Rect{X: r.X, Y: r.Y, W: r.W * live.Progress, H: r.H}
				p.Fill(fr, theme.ColorAccent, 2)
			}
			if !live.Paused && live.DurationSec > 0 {
				p.RepaintAfter(250 * time.Millisecond)
			}
		})

		// Wrapped Transport + Playback Mode Controls (clean at 1440px and 390px)
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
				ui.Button("Prev").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.PlayPrevTrack()
					a.bumpAudioUI()
				})
				playLbl := "Pause"
				if st.Paused {
					playLbl = "Play"
				}
				ui.PrimaryButton(playLbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.TogglePauseBGM()
					a.bumpAudioUI()
				})
				ui.Button("Next").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
					eng.PlayNextTrack()
					a.bumpAudioUI()
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
				modes := []struct {
					m     audio.JukeboxMode
					label string
				}{
					{audio.JukeboxAuto, "Auto"},
					{audio.JukeboxLock, "Lock"},
					{audio.JukeboxLoopOne, "Loop 1"},
					{audio.JukeboxShuffle, "Shuffle"},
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
				ui.Text("BGM Jukebox & Audio").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.Row().Style(s.Gap(theme.Sp2)).Children(func() {
					ui.Button("Open Jukebox").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.JukeboxOpen.Set(true)
					})
					ui.Button("+ Track").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeSM)).OnClick(func() {
						go a.pickAndAddJukeboxTrack()
					})
				})
			})

			a.renderJukeboxNowPlaying(eng, st)

			// Sub-tabs: Custom BGM | Custom SE
			ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
				for _, t := range []struct{ id, lbl string }{
					{"bgm", "Custom BGM"},
					{"se", "Custom SE"},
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
						activeText := fmt.Sprintf("Default (%d)", bi.TrackCount)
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
								ui.Button("Play").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
									if bi.CustomPath != "" {
										eng.PlayTrack(bi.CustomPath, bi.Category)
									} else {
										eng.PlayBGM(bi.Category)
									}
									a.bumpAudioUI()
								})
								ui.Button("Browse").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
									go a.pickCustomBGM(bi.Category, bi.Label)
								})
								if bi.CustomPath != "" {
									ui.Button("Reset").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
							fileLbl := "Default"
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
									ui.Button("Test").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										eng.PlaySFX(si.Key)
									})
									ui.Button("Browse").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										go a.pickCustomSFX(si.Key, si.Label)
									})
									if si.CustomPath != "" {
										ui.Button("Reset").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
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
