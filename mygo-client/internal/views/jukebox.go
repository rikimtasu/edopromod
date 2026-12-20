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

// renderJukeboxModal renders the interactive BGM Jukebox player reachable from the top bar or in-duel HUD.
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

		st := eng.PlaybackStatus()
		tracks := eng.ListAllBGMTracks()
		filter := strings.ToLower(strings.TrimSpace(a.JukeboxFilter.Get()))

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(5, 7, 13, 0.72)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(620),
				s.MaxHeight(680),
				s.Background(theme.BgGlassDeep),
				s.BorderWidth(1.5),
				s.BorderColor(theme.BorderGold),
				s.Radius(12),
				s.Padding(20),
				s.Gap(14),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(theme.IconMusic).Style(s.Width(18), s.Height(18), s.TextColor(theme.MillenniumGoldBright))
						ui.Text("BGM Jukebox").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Button("+ Add Track").Style(s.Padding(5, 11), s.FontSize(12)).OnClick(func() {
							go a.pickAndAddJukeboxTrack()
						})
						ui.Button("Close").Style(s.Padding(5, 12), s.FontSize(12)).OnClick(func() {
							a.JukeboxOpen.Set(false)
						})
					})
				})

				// Now Playing Deck + Live Progress Bar + Transport Controls
				a.renderJukeboxNowPlaying(eng, st)

				// Category Filter Row
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
					cats := []struct {
						id, label string
					}{
						{"", "All"},
						{"menu", "Menu"},
						{"deck", "Deck"},
						{"duel", "Duel"},
						{"advantage", "Advantage"},
						{"disadvantage", "Disadvantage"},
						{"win", "Win"},
						{"lose", "Lose"},
						{"custom", "Custom"},
					}
					for _, c := range cats {
						cat := c
						active := filter == cat.id
						bg := theme.BgSurface
						fg := theme.TextSecondary
						bc := theme.BorderSubtle
						if active {
							bg = s.RGBA(229, 188, 97, 0.16)
							fg = theme.MillenniumGoldBright
							bc = theme.MillenniumGold
						}
						ui.Box().Style(
							s.Padding(4, 10),
							s.Radius(6),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.JukeboxFilter.Set(cat.id)
						}).Children(func() {
							ui.Text(cat.label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})

				// Track Library List
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(300)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						shown := 0
						for _, tr := range tracks {
							if filter != "" && string(tr.Category) != filter {
								continue
							}
							shown++
							track := tr
							isPlaying := strings.EqualFold(track.Path, st.Path)
							rowBg := s.RGBA(14, 19, 32, 0.72)
							rowBorder := theme.BorderSubtle
							titleCol := theme.TextPrimary
							if isPlaying {
								rowBg = s.RGBA(229, 188, 97, 0.14)
								rowBorder = theme.MillenniumGold
								titleCol = theme.MillenniumGoldBright
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(8, 12),
								s.Radius(7),
								s.Background(rowBg),
								s.BorderWidth(1),
								s.BorderColor(rowBorder),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(10),
								s.Cursor(s.CursorPointer),
								s.Hover(s.BorderColor(theme.MillenniumGold)),
							).OnClick(func() {
								eng.PlayTrack(track.Path, track.Category)
								a.bumpAudioUI()
							}).Children(func() {
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
									marker := "♪"
									if isPlaying && !st.Paused {
										marker = "▶"
									}
									ui.Text(marker).Style(s.Width(14), s.FontSize(12), s.TextColor(titleCol))
									ui.Text(track.Title).Style(
										s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(s.Semibold),
										s.TextColor(titleCol), s.SingleLine(true),
									)
								})
								ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
									ui.Text(strings.ToUpper(string(track.Category))).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.TextMuted))
									ui.Box().Style(
										s.Padding(2, 6), s.Radius(4),
										s.Background(s.RGBA(88, 199, 234, 0.14)),
									).Children(func() {
										ui.Text(track.Format).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.DuelCyan))
									})
									if track.Custom {
										ui.Button("×").Style(s.Padding(2, 6), s.FontSize(11)).OnClick(func() {
											_ = eng.RemoveJukeboxTrack(track.Path)
											a.bumpAudioUI()
										})
									}
								})
							})
						}
						if shown == 0 {
							ui.Box().Style(s.Width(s.Fill), s.Padding(24), s.Align(s.Center)).Children(func() {
								ui.Text("No tracks in this category — click + Add Track to import MP3 / OGG / FLAC / WAV").Style(
									s.FontSize(12), s.TextColor(theme.TextMuted),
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
		s.Background(s.RGBA(12, 17, 30, 0.92)),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(229, 188, 97, 0.35)),
		s.Radius(10),
		s.Padding(14),
		s.Gap(10),
	).Children(func() {
		// Title + Format + Time Readout
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10)).Children(func() {
			title := st.Title
			if title == "" {
				title = "No Track Playing"
			}
			ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(title).Style(
					s.Grow(1), s.MinWidth(0), s.FontSize(14), s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary), s.SingleLine(true),
				)
				if st.Format != "" {
					ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(s.RGBA(229, 188, 97, 0.16))).Children(func() {
						ui.Text(st.Format).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
					})
				}
			})
			ui.Text(fmt.Sprintf("%s / %s", formatClock(st.ElapsedSec), formatClock(st.DurationSec))).Style(
				s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextMuted), s.Shrink(0),
			)
		})

		// Live Animated Progress Gauge (updates smoothly every 250ms while open and playing)
		ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(3)).Draw(func(p *ui.Painter, r ui.Rect) {
			live := eng.PlaybackStatus()
			p.Fill(r, s.RGBA(255, 255, 255, 0.10), 3)
			if live.Progress > 0 {
				fr := ui.Rect{X: r.X, Y: r.Y, W: r.W * live.Progress, H: r.H}
				p.FillGradient(fr, ui.LinearGradient{
					Angle: 90,
					Stops: []ui.GradientStop{
						{At: 0, Color: theme.DuelCyan},
						{At: 1, Color: theme.MillenniumGoldBright},
					},
				}, 3)
			}
			if !live.Paused && live.DurationSec > 0 {
				p.RepaintAfter(250 * time.Millisecond)
			}
		})

		// Transport + Playback Mode Controls
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Button("Prev").Style(s.Padding(5, 11), s.FontSize(12)).OnClick(func() {
					eng.PlayPrevTrack()
					a.bumpAudioUI()
				})
				playLbl := "Pause"
				if st.Paused {
					playLbl = "Play"
				}
				ui.PrimaryButton(playLbl).Style(s.Padding(5, 16), s.FontSize(12)).OnClick(func() {
					eng.TogglePauseBGM()
					a.bumpAudioUI()
				})
				ui.Button("Next").Style(s.Padding(5, 11), s.FontSize(12)).OnClick(func() {
					eng.PlayNextTrack()
					a.bumpAudioUI()
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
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
					bg := theme.BgSurface
					fg := theme.TextMuted
					bc := theme.BorderSubtle
					if active {
						bg = s.RGBA(229, 188, 97, 0.18)
						fg = theme.MillenniumGoldBright
						bc = theme.MillenniumGold
					}
					ui.Box().Style(
						s.Padding(4, 9), s.Radius(6),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(bc),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						eng.SetJukeboxMode(item.m)
						a.bumpAudioUI()
					}).Children(func() {
						ui.Text(item.label).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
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
			s.Background(theme.BgGlassDeep),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(22),
			s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("BGM Jukebox & Audio Customization").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
				ui.Row().Style(s.Gap(6)).Children(func() {
					ui.Button("Open Jukebox").Style(s.Padding(5, 11), s.FontSize(12)).OnClick(func() {
						a.JukeboxOpen.Set(true)
					})
					ui.Button("+ Add Track").Style(s.Padding(5, 11), s.FontSize(12)).OnClick(func() {
						go a.pickAndAddJukeboxTrack()
					})
				})
			})

			a.renderJukeboxNowPlaying(eng, st)

			// Sub-tabs: Custom BGM | Custom Sound Effects
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, t := range []struct{ id, lbl string }{
					{"bgm", "Custom BGM by Context"},
					{"se", "Custom Sound Effects (SE)"},
				} {
					item := t
					active := tab == item.id
					bg := theme.BgSurface
					fg := theme.TextSecondary
					bc := theme.BorderSubtle
					if active {
						bg = s.RGBA(229, 188, 97, 0.16)
						fg = theme.MillenniumGoldBright
						bc = theme.MillenniumGold
					}
					ui.Box().Style(
						s.Padding(6, 12), s.Radius(6), s.Background(bg),
						s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.AudioCustTab.Set(item.id)
					}).Children(func() {
						ui.Text(item.lbl).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fg))
					})
				}
			})

			if tab == "bgm" {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, info := range bgmCats {
						bi := info
						activeText := fmt.Sprintf("Default (%d tracks)", bi.TrackCount)
						if bi.CustomPath != "" {
							activeText = "Custom: " + filepath.Base(bi.CustomPath)
						}
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(7, 10), s.Radius(6),
							s.Background(s.RGBA(14, 19, 32, 0.72)),
							s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
						).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(bi.Label).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
								ui.Text(activeText).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.SingleLine(true))
							})
							ui.Row().Style(s.Gap(6), s.Shrink(0)).Children(func() {
								ui.Button("Play").Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {
									if bi.CustomPath != "" {
										eng.PlayTrack(bi.CustomPath, bi.Category)
									} else {
										eng.PlayBGM(bi.Category)
									}
									a.bumpAudioUI()
								})
								ui.Button("Browse").Style(s.Padding(4, 10), s.FontSize(11.5)).OnClick(func() {
									go a.pickCustomBGM(bi.Category, bi.Label)
								})
								if bi.CustomPath != "" {
									ui.Button("Reset").Style(s.Padding(4, 9), s.FontSize(11.5)).OnClick(func() {
										_ = eng.ClearCustomBGM(bi.Category)
										a.bumpAudioUI()
									})
								}
							})
						})
					}
				})
			} else {
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(340)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						for _, info := range sfxList {
							si := info
							fileLbl := "Default"
							if si.CustomPath != "" {
								fileLbl = "Custom: " + filepath.Base(si.CustomPath)
							} else if si.ActivePath != "" {
								fileLbl = filepath.Base(si.ActivePath)
							} else {
								fileLbl = "None"
							}
							ui.Row().Style(
								s.Width(s.Fill), s.Padding(6, 10), s.Radius(6),
								s.Background(s.RGBA(14, 19, 32, 0.72)),
								s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(si.Label).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
									ui.Text(fileLbl).Style(s.FontSize(10.5), s.TextColor(theme.TextMuted), s.SingleLine(true))
								})
								ui.Row().Style(s.Gap(6), s.Shrink(0)).Children(func() {
									ui.Button("Test").Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() {
										eng.PlaySFX(si.Key)
									})
									ui.Button("Browse").Style(s.Padding(3, 9), s.FontSize(11)).OnClick(func() {
										go a.pickCustomSFX(si.Key, si.Label)
									})
									if si.CustomPath != "" {
										ui.Button("Reset").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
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
