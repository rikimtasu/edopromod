package views

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Use the name portion of our autosave filenames in the list. Keep paths and
// user-chosen names intact for file operations and keep the raw name searchable.
func (a *App) replayDisplayName(name string) string {
	if name == "_LastReplay" {
		return a.T("replays.last_duel")
	}
	hideNames := a.IsHideReplayNames()
	parts := strings.SplitN(name, "_", 5)
	if len(parts) != 5 || parts[0]+"_" != duel.AutoSaveReplayPrefix || (parts[3] != "solo" && parts[3] != "online") {
		if hideNames {
			if left, right, ok := strings.Cut(name, "_vs_"); ok && left != "" && right != "" {
				return data.ReplayPlayer1Alias + " vs " + data.ReplayPlayer2Alias
			}
			if left, right, ok := strings.Cut(name, " vs "); ok && left != "" && right != "" {
				return data.ReplayPlayer1Alias + " vs " + data.ReplayPlayer2Alias
			}
		}
		return name
	}
	ts, err := time.Parse("20060102_150405", parts[1]+"_"+parts[2])
	if err != nil {
		return name
	}
	left, right, ok := strings.Cut(parts[4], "_vs_")
	if !ok || left == "" || right == "" {
		return name
	}
	if hideNames {
		return fmt.Sprintf("%s vs %s (%s)", data.ReplayPlayer1Alias, data.ReplayPlayer2Alias, ts.Format("01-02 15:04"))
	}
	return left + " vs " + right
}

func (a *App) renderReplaySaveControls(compact bool) {
	attrs := []s.Attr{s.Align(s.Center), s.Shrink(0), s.Wrap(true), s.Gap(theme.Sp3)}
	if compact {
		attrs = append(attrs, s.Width(s.Fill), s.Justify(s.SpaceBetween))
	}
	ui.Row().Style(attrs...).Children(func() {
		ui.Switch(a.SetAutoSaveReplay, a.T("settings.auto_save_replay")).
			Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.Shrink(0)).
			OnChange(a.saveReplaySettings)
		ui.Switch(a.SetHideNamesInReplays, a.T("settings.opt_hide_names_replays")).
			Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.Shrink(0)).
			OnChange(a.saveReplaySettings)
		// The format remains available for manual saves when auto-save is off.
		ui.Dynamic(func() {
			current := data.NormalizeReplaySaveFormat(a.SetReplaySaveFormat.Get())
			ui.Row().Style(
				s.Align(s.Center), s.Gap(4), s.Shrink(0),
				s.Padding(2, 6), s.Radius(8),
				s.Background(theme.ColorCanvas.Alpha(0.78)),
				s.BorderWidth(1), s.BorderColor(theme.NeosRim.Alpha(0.65)),
			).Children(func() {
				ui.Text(a.T("deck.save_as")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
				for _, opt := range []struct {
					id     string
					accent s.Color
				}{{"yrpX", theme.ColorAccent}, {"yrp3d", theme.DuelCyan}} {
					bg, fg, bc := s.Transparent, theme.InkMuted, s.Transparent
					if current == opt.id {
						bg, fg, bc = opt.accent.Alpha(0.18), opt.accent, opt.accent.Alpha(0.55)
					}
					ui.Box().Style(
						s.Padding(2, 7), s.Radius(4), s.Background(bg), s.BorderWidth(1),
						s.BorderColor(bc), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.SetReplaySaveFormat.Set(opt.id)
						a.saveReplaySettings()
					}).Children(func() {
						ui.Text("."+opt.id).Style(s.Font(theme.UIFontMono), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(fg))
					})
				}
			})
		})
	})
}

func (a *App) renderReplays() {
	visible := ui.NewMemoFunc(func() []duel.ReplayEntry {
		list, rm := a.Replays.Get(), a.ReplayMeta.Get()
		q, tag, starred := a.ReplayQuery.Get(), a.ReplayTagFilter.Get(), a.ReplayStarOnly.Get()
		filtered := make([]duel.ReplayEntry, 0, len(list))
		for _, item := range list {
			if rm.Matches(item.Path, item.Name+" "+a.replayDisplayName(item.Name), tag, q, starred) {
				filtered = append(filtered, item)
			}
		}
		return filtered
	}, nil)
	// Toolbar actions (especially Delete) must never target an invisible row.
	ui.Watch(func() bool {
		path := a.SelectedReplay.Get()
		if path == "" {
			return false
		}
		for _, item := range visible.Get() {
			if item.Path == path {
				return false
			}
		}
		return true
	}, func(hidden, _ bool) {
		if hidden {
			a.SelectedReplay.Set("")
		}
	})
	ui.Dynamic(func() {
		compact := a.isCompact()
		subTab := a.ReplaysSubTab.Get()
		padH := theme.Sp4
		if compact {
			padH = theme.Sp3
		}
		tagEditorOpen := ui.NewSignal(false)

		shellAttrs := []s.Attr{s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)}
		cardAttrs := []s.Attr{s.Width(s.Fill), s.Height(s.Fill), s.Gap(0), s.Background(theme.ColorSurface)}
		if !compact {
			shellAttrs = append(shellAttrs, s.Padding(4, 10, 10))
			cardAttrs = append(cardAttrs, s.Radius(4), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(theme.ColorBorder))
		}
		ui.Box().Style(shellAttrs...).Children(func() {
			ui.Column().Style(cardAttrs...).Draw(func(p *ui.Painter, r ui.Rect) {
				theme.PaintSimPanel(p, r, theme.ColorAccent)
			}).Children(func() {
				// Top toolbar with Replays | Match History switcher + contextual actions
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Background(theme.BgInput),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(theme.Sp2, padH),
					s.Wrap(true),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(theme.Sp2),
				).Children(func() {
				// Left: Replays | Match History segmented switcher
				ui.Row().Style(
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(3),
					s.Padding(2),
					s.Align(s.Center),
					s.Gap(2),
				).Children(func() {
					for _, tab := range []struct {
						id, label string
					}{
						{"replays", a.T("replays.tab_replays")},
						{"history", a.T("replays.tab_history")},
					} {
						tb := tab
						active := subTab == tb.id
						bg := s.Transparent
						fg := theme.InkMuted
						if active {
							bg = theme.AccentSubtle
							fg = theme.ColorInk
						}
						ui.Box().Style(
							s.Padding(5, 14),
							s.Background(bg),
							s.Radius(6),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.ReplaysSubTab.Set(tb.id)
							if tb.id == "history" {
								a.ReloadMatchHistory()
							}
						}).Children(func() {
							ui.Text(tb.label).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
				})

				// Right: Contextual actions (clean secondary button hierarchy)
				if subTab == "history" {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Button(a.T("history.clear")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
							_ = data.ClearMatchHistory(a.Root)
							a.ReloadMatchHistory()
							a.ShowToast(a.T("history.cleared"))
						})
						ui.Button(a.T("common.refresh")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
							a.ReloadMatchHistory()
						})
					})
				} else {
					actions := func(add func(string, func())) {
						add(a.T("replays.check_shuffle"), func() {
							path := a.SelectedReplay.Get()
							if path == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							err := duel.CheckOpeningShuffle(path)
							switch {
							case err == nil:
								a.ShowToast(a.T("replays.shuffle_ok"))
							case os.IsNotExist(err):
								a.ShowToast(a.T("replays.shuffle_missing"))
							default:
								a.ShowToast(a.Tf("replays.shuffle_error", err.Error()))
							}
						})
						add(a.T("replays.combo_roadmap"), func() {
							if a.SelectedReplay.Get() == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							a.ReplayRoadmapOpen.Set(!a.ReplayRoadmapOpen.Get())
						})
						add(a.T("replays.export_video"), func() {
							sel := a.SelectedReplay.Get()
							if sel == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							a.VideoProgress.Set("")
							a.VideoProgressPct.Set(0)
							a.VideoExportOpen.Set(true)
						})
						add(a.T("common.rename"), func() {
							sel := a.SelectedReplay.Get()
							if sel == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							base := strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel))
							a.ReplayRenameName.Set(base)
							a.ReplayRenameOpen.Set(true)
						})
						add(a.T("replays.copy_opp_deck"), func() {
							sel := a.SelectedReplay.Get()
							if sel == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							rf, err := duel.LoadReplay(sel)
							if err != nil {
								a.ShowToast(a.Tf("common.load_failed", err.Error()))
								return
							}
							extracted := rf.ExtractDecks(a.GetDB())
							if len(extracted) == 0 {
								a.ShowToast(a.T("replays.no_embedded_decks"))
								return
							}
							oppSeat := rf.OpponentSeat(a.replayLocalAliases()...)
							chosen := extracted[0]
							foundOpp := false
							for _, ed := range extracted {
								if ed.Seat == oppSeat {
									chosen = ed
									foundOpp = true
									break
								}
							}
							if !foundOpp && len(extracted) > 1 {
								chosen = extracted[len(extracted)-1]
							}
							suffix := ""
							if chosen.Partial {
								suffix = "_observed"
							}
							dName := data.SanitizeDeckName(fmt.Sprintf("Opp_%s%s", chosen.PlayerName, suffix))
							if dName == "" {
								dName = "Opp_Deck"
							}
							dk := &data.Deck{
								Name:  dName,
								Main:  chosen.Main,
								Extra: chosen.Extra,
							}
							saved, err := data.SaveDeckCopy(a.Root, dk, a.GetDB(), a.SetAddCardNames.Get())
							if err != nil {
								a.RefreshDeckList("")
								a.ShowToast(a.Tf("common.save_failed", err.Error()))
								return
							}
							_ = data.WriteClipboard(data.ExportYDKE(saved))
							a.RefreshDeckList(saved.Name)
							kindTag := "Full"
							if chosen.Partial {
								kindTag = "Observed"
							}
							if !a.DeckDirty.Get() {
								a.SwitchTab(TabDeck)
								a.ShowToast(fmt.Sprintf("Copied opponent deck (%s: %d Main / %d Extra) → %s.ydk (+ YDKE)", kindTag, len(saved.Main), len(saved.Extra), saved.Name))
							} else {
								a.ShowToast(fmt.Sprintf("Saved opponent deck (%s: %d Main / %d Extra) as %s.ydk (+ YDKE)", kindTag, len(saved.Main), len(saved.Extra), saved.Name))
							}
						})
						add(a.T("replays.export_decks"), func() {
							sel := a.SelectedReplay.Get()
							if sel == "" {
								a.ShowToast(a.T("replays.select_first"))
								return
							}
							rf, err := duel.LoadReplay(sel)
							if err != nil {
								a.ShowToast(a.Tf("common.load_failed", err.Error()))
								return
							}
							extracted := rf.ExtractDecks(a.GetDB())
							if len(extracted) == 0 {
								a.ShowToast(a.T("replays.no_embedded_decks"))
								return
							}
							exported := 0
							var firstName string
							for _, rd := range extracted {
								if len(rd.Main) == 0 && len(rd.Extra) == 0 {
									continue
								}
								suffix := ""
								if rd.Partial {
									suffix = "_observed"
								}
								dName := data.SanitizeDeckName(fmt.Sprintf("%s_%s%s", rf.Name, rd.PlayerName, suffix))
								dk := &data.Deck{
									Name:  dName,
									Main:  rd.Main,
									Extra: rd.Extra,
								}
								saved, err := data.SaveDeckCopy(a.Root, dk, a.GetDB(), a.SetAddCardNames.Get())
								if err != nil {
									a.RefreshDeckList("")
									a.ShowToast(a.Tf("common.save_failed", err.Error()))
									return
								}
								exported++
								if firstName == "" {
									firstName = saved.Name
								}
							}
							if exported > 0 {
								a.RefreshDeckList(firstName)
								a.ShowToast(fmt.Sprintf("Exported %d deck(s) into deck/", exported))
							}
						})
						add(a.T("common.delete"), func() {
							sel := a.SelectedReplay.Get()
							if sel == "" {
								return
							}
							if err := duel.DeleteReplay(sel); err != nil {
								a.ShowToast(a.Tf("common.delete_failed", err.Error()))
								return
							}
							if rm := a.ReplayMeta.Get(); rm != nil {
								rm.Delete(sel)
								_ = data.SaveReplayMeta(a.Root, rm)
								a.ReplayMeta.Set(rm)
							}
							a.SelectedReplay.Set("")
							a.RefreshReplays()
							if err := a.updateReplayLinks(sel, ""); err != nil {
								a.ShowToast(a.Tf("common.save_failed", err.Error()))
								return
							}
							a.ShowToast(a.T("replays.deleted"))
						})
						add(a.T("common.refresh"), a.RefreshReplays)
					}
					if compact {
						ui.PopoverMenuButton(a.T("replays.actions"), func(m *ui.Menu) {
							actions(func(label string, run func()) { m.Item(label).OnClick(run) })
						}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).Style(s.FontSize(theme.TypeSM), s.Padding(5, 9))
					} else {
						ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(6)).Children(func() {
							actions(func(label string, run func()) {
								ui.Button(label).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(run)
							})
						})
					}
				}
			})

			if subTab == "history" {
				a.renderMatchHistoryBody(compact, padH)
				return
			}

			// Replay Bookmark & Tag Filter Bar
			ui.Dynamic(func() {
				rm := a.ReplayMeta.Get()
				starOnly := a.ReplayStarOnly.Get()
				activeTag := a.ReplayTagFilter.Get()
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(theme.Sp1, padH),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(theme.Sp2),
				).Children(func() {
					input := ui.TextInput(a.ReplayQuery).Placeholder(a.T("replays.search_hint"))
					if compact {
						input.Style(s.Grow(1), s.MinWidth(0))
					} else {
						input.Style(s.Width(220))
					}
					starBG := theme.ColorSurface
					starFG := theme.InkSecondary
					starBC := theme.ColorBorder
					if starOnly {
						starBG = theme.AccentSubtle
						starFG = theme.ColorAccent
						starBC = theme.ColorAccent
					}
					ui.Box().Style(
						s.Padding(theme.Sp1, theme.Sp2),
						s.Radius(6),
						s.Background(starBG),
						s.BorderWidth(1),
						s.BorderColor(starBC),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.ReplayStarOnly.Set(!starOnly)
					}).Children(func() {
						ui.Text("★ "+a.T("replays.starred")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(starFG))
					})
					if rm != nil {
						tags := rm.AllTags()
						if len(tags) > 0 {
							renderTagFilter := func(id, label string) {
								sel := activeTag == id
								bg := theme.ColorSurface
								fg := theme.InkSecondary
								bc := theme.ColorBorder
								if sel {
									bg = s.Hex("#1E3A30")
									fg = s.Hex("#3FA982")
									bc = s.Hex("#3FA982")
								}
								ui.Box().Style(
									s.Padding(3, 8),
									s.Radius(5),
									s.Background(bg),
									s.BorderWidth(1),
									s.BorderColor(bc),
									s.Cursor(s.CursorPointer),
								).OnClick(func() {
									a.ReplayTagFilter.Set(id)
								}).Children(func() {
									ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
								})
							}
							renderTagFilter(data.FolderAll, a.T("common.all"))
							for _, t := range tags {
								renderTagFilter(t, "#"+t)
							}
						}
					}
					if !compact {
						ui.Box().Style(s.Grow(1))
					}
					a.renderReplaySaveControls(compact)
				})
			})

			// Sticky Column Headers (desktop) — mirrors row geometry identically so columns align cleanly.
			if !compact {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Background(theme.ColorSurface),
					s.BorderWidth(0, 0, 1, 0),
					s.BorderColor(theme.ColorBorder),
					s.Align(s.Center),
				).Children(func() {
					hdrStyle := []s.Attr{s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.SingleLine(true)}
					ui.Box().Style(s.Width(3), s.Shrink(0))
					ui.Box().Style(s.Width(30), s.Shrink(0))
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp1, theme.Sp3), s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
						ui.Text(a.T("replays.tab_replays")).Style(append([]s.Attr{s.Grow(1), s.MinWidth(0)}, hdrStyle...)...)
						ui.Text(a.T("replays.col_fmt")).Style(append([]s.Attr{s.Width(58), s.Shrink(0)}, hdrStyle...)...)
						ui.Text(a.T("replays.col_size")).Style(append([]s.Attr{s.Width(68), s.Shrink(0)}, hdrStyle...)...)
						ui.Text(a.T("replays.col_date")).Style(append([]s.Attr{s.Width(126), s.Shrink(0)}, hdrStyle...)...)
						ui.Box().Style(s.Width(176), s.Shrink(0))
					})
				})
			}

			// Replay list
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					list := a.Replays.Get()
					sel := a.SelectedReplay.Get()
					rm := a.ReplayMeta.Get()
					if len(list) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp6), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							ui.Icon(theme.IconPlay).Style(s.Width(26), s.Height(26), s.TextColor(theme.InkMuted))
							ui.Text(a.T("replays.empty")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
						})
						return
					}
					filtered := visible.Get()
					if len(filtered) == 0 {
						ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp6), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							ui.Icon(theme.IconSearch).Style(s.Width(24), s.Height(24), s.TextColor(theme.InkMuted))
							ui.Text(a.T("replays.no_match")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
						})
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
						for _, item := range filtered {
							rp := item
							name := a.replayDisplayName(rp.Name)
							active := rp.Path == sel
							var rMeta data.ReplayMeta
							if rm != nil {
								rMeta = rm.Get(rp.Path)
							}
							bg := theme.ColorSurface.Alpha(0.88)
							borderL := s.Transparent
							nameC := theme.ColorInk
							if active {
								bg = theme.AccentSubtle
								borderL = theme.ColorAccent
								nameC = theme.ColorAccentBright
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Background(bg),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(theme.BorderSubtle),
								s.Align(s.Center),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.ColorSurfaceHover)),
							).OnClick(func() {
								a.SelectedReplay.Set(rp.Path)
							}).Children(func() {
								ui.Box().Style(s.Width(3), s.AlignSelf(s.Stretch), s.Background(borderL), s.Shrink(0))
								starChar := "☆"
								starCol := theme.InkMuted
								if rMeta.Starred {
									starChar = "★"
									starCol = theme.ColorAccent
								}
								ui.Box().Style(s.Width(30), s.Padding(theme.Sp1, 0), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Shrink(0)).OnClick(func() {
									if rm != nil {
										rm.ToggleStar(rp.Path)
										_ = data.SaveReplayMeta(a.Root, rm)
										a.ReplayMeta.Set(rm)
									}
								}).Children(func() {
									ui.Text(starChar).Style(s.FontSize(theme.TypeMD), s.TextColor(starCol))
								})
								if compact {
									ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp2, theme.Sp2), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
											ui.Text(name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
											meta := fmt.Sprintf(".%s · %s", rp.Format, rp.ModTime.Format("2006-01-02 15:04:05"))
											ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.SingleLine(true))
										})
										button := ui.Button[string]
										if active {
											button = ui.PrimaryButton[string]
										}
										button(a.T("replays.watch")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(func() {
											a.SelectedReplay.Set(rp.Path)
											a.LaunchDuel(DuelLaunchConfig{
												Mode:       "replay",
												Title:      "Replay · " + rp.Name,
												ReplayPath: rp.Path,
											})
										})
									})
								} else {
									ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp1, theme.Sp3), s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
										ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
											ui.Text(name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(nameC))
											for _, t := range rMeta.Tags {
												ui.Box().Style(
													s.Padding(1, 6),
													s.Radius(4),
													s.Background(theme.ColorSurface),
													s.BorderWidth(1),
													s.BorderColor(s.Hex("#3FA982")),
												).Children(func() {
													ui.Text("#"+t).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
												})
											}
										})
										fmtColor := theme.ColorAccent
										fmtBg := theme.AccentSubtle
										if rp.Format == "yrp3d" {
											fmtColor = theme.DuelCyan
											fmtBg = theme.DuelCyan.Alpha(0.16)
										} else if rp.Format != "yrpX" {
											fmtColor = theme.InkMuted
											fmtBg = theme.ColorSurface
										}
										ui.Box().Style(s.Width(58), s.Shrink(0), s.Align(s.Start)).Children(func() {
											ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(fmtBg)).Children(func() {
												ui.Text("."+rp.Format).Style(s.Font(theme.UIFontMono), s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(fmtColor))
											})
										})
										ui.Text(fmt.Sprintf("%.1f KB", float64(rp.Size)/1024.0)).Style(s.Width(68), s.Font(theme.UIFontMono), s.FontSize(12), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.Text(rp.ModTime.Format("2006-01-02 15:04")).Style(s.Width(126), s.Font(theme.UIFontMono), s.FontSize(12), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.Row().Style(s.Width(176), s.Shrink(0), s.Align(s.Center), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
											ui.Button("MP4/MKV").Style(s.Padding(4, 9), s.FontSize(11), s.Shrink(0)).OnClick(func() {
												a.SelectedReplay.Set(rp.Path)
												a.VideoProgress.Set("")
												a.VideoProgressPct.Set(0)
												a.VideoExportOpen.Set(true)
											})
											watchAction := func() {
												a.SelectedReplay.Set(rp.Path)
												a.LaunchDuel(DuelLaunchConfig{
													Mode:       "replay",
													Title:      "Replay · " + rp.Name,
													ReplayPath: rp.Path,
												})
											}
											if active {
												ui.PrimaryButton("▶ "+a.T("replays.watch")).Style(s.Padding(4, 12), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(watchAction)
											} else {
												ui.Button("▶ "+a.T("replays.watch")).Style(s.Padding(4, 12), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(watchAction)
											}
										})
									})
								}
							})
						}
					})
				})
			})

			// Replay Combo Roadmap Panel
			a.renderReplayRoadmapPanel(padH)

			// Selected Replay Quick-Tagging Footer Bar
			ui.Dynamic(func() {
				sel := a.SelectedReplay.Get()
				rm := a.ReplayMeta.Get()
				if sel == "" || rm == nil {
					return
				}
				curMeta := rm.Get(sel)
				if compact {
					ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.Align(s.Center), s.Gap(theme.Sp2), s.Padding(theme.Sp2, padH),
						s.Background(theme.ColorSurface), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.ColorBorder)).Children(func() {
						open := tagEditorOpen.Get()
						label := a.T("replays.edit_tags")
						if open {
							label = a.T("common.done")
						}
						ui.Button(label).Expanded(open).Style(s.FontSize(theme.TypeXS)).OnClick(func() { tagEditorOpen.Set(!open) })
						if len(curMeta.Tags) > 0 {
							ui.Text("#"+strings.Join(curMeta.Tags, "  #")).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
						}
					})
					if !tagEditorOpen.Get() {
						return
					}
				}
				hasTag := func(tag string) bool {
					for _, t := range curMeta.Tags {
						if strings.EqualFold(t, tag) {
							return true
						}
					}
					return false
				}
				ui.Row().Style(
					s.Width(s.Fill),
					s.Shrink(0),
					s.Background(theme.ColorSurface),
					s.BorderWidth(1, 0, 0, 0),
					s.BorderColor(theme.ColorBorder),
					s.Padding(theme.Sp2, padH),
					s.Wrap(true),
					s.Align(s.Center),
					s.Gap(6),
				).Children(func() {
					ui.Text(a.T("replays.tag_label")+":").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					for _, pt := range data.DefaultReplayTags {
						tag := pt
						active := hasTag(tag)
						bg := theme.ColorCanvas
						fg := theme.InkSecondary
						bc := theme.ColorBorder
						if active {
							bg = s.Hex("#1E3A30")
							fg = s.Hex("#3FA982")
							bc = s.Hex("#3FA982")
						}
						ui.Box().Style(
							s.Padding(2, 7),
							s.Radius(4),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bc),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							rm.ToggleTag(sel, tag)
							_ = data.SaveReplayMeta(a.Root, rm)
							a.ReplayMeta.Set(rm)
						}).Children(func() {
							ui.Text("#"+tag).Style(s.FontSize(theme.TypeXS), s.TextColor(fg))
						})
					}
					ui.TextInput(a.ReplayNewTag).Placeholder(a.T("replays.new_tag_hint")).Style(s.Width(140))
					ui.Button("+ "+a.T("replays.add_tag")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
						nt := strings.TrimSpace(a.ReplayNewTag.Get())
						if nt == "" {
							return
						}
						rm.ToggleTag(sel, nt)
						_ = data.SaveReplayMeta(a.Root, rm)
						a.ReplayNewTag.Set("")
						a.ReplayMeta.Set(rm)
					})
				})
			})
			})
		})
	})
}

func (a *App) renderMatchHistoryBody(compact bool, padH float32) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			records := a.MatchHistory.Get()
			if len(records) == 0 {
				ui.Box().Style(s.Padding(theme.Sp5)).Children(func() {
					ui.Text(a.T("history.empty")).Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
				})
				return
			}

			deckFilter := strings.TrimSpace(a.HistoryDeckFilter.Get())
			sessStart := a.SessionStartedAt.Get()
			sessRecords := data.FilterMatchRecordsSince(records, sessStart)
			sessStats, _ := data.ComputeMatchStats(sessRecords)
			overall, deckStats := data.ComputeMatchStats(records)
			matchupStats := data.ComputeMatchupStats(records, deckFilter)
			archStats := data.ComputeArchetypeStats(records, deckFilter)
			colWin := s.Hex("#3FA982")
			colLoss := s.Hex("#E06666")
			colGold := s.Hex("#E5B454")

			ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp3, padH), s.Gap(theme.Sp3)).Children(func() {
				// 0. Live Session Stats Strip (Winrate / Coin / Streak + Reset)
				ui.Row().Style(
					s.Width(s.Fill), s.Padding(theme.Sp2, theme.Sp3), s.Radius(8),
					s.Background(theme.ColorSurface), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
					s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp3),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp3)).Children(func() {
						ui.Text(a.T("replays.live_session")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Text(fmt.Sprintf("%dW - %dL (%.1f%%)", sessStats.Wins, sessStats.Losses, sessStats.WinRate)).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						if sessStats.CoinTotal > 0 {
							ui.Text(a.Tf("replays.coin_stats", sessStats.CoinWinRate, sessStats.CoinWins, sessStats.CoinTotal)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(colGold))
						}
						sessStreak := "—"
						sessStreakCol := theme.InkMuted
						if sessStats.Streak > 0 {
							sessStreak = fmt.Sprintf("W%d", sessStats.Streak)
							sessStreakCol = colWin
						} else if sessStats.Streak < 0 {
							sessStreak = fmt.Sprintf("L%d", -sessStats.Streak)
							sessStreakCol = colLoss
						}
						ui.Text(a.Tf("replays.streak_best", sessStreak, sessStats.BestStreak)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(sessStreakCol))
					})
					ui.Button(a.T("replays.reset_session")).Style(s.Padding(3, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.ResetSessionStats()
					})
				})

				// 1. Overall KPI summary cards
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(theme.Sp3)).Children(func() {
					renderStatTile(a.T("history.overall"), fmt.Sprintf("%dW - %dL", overall.Wins, overall.Losses), fmt.Sprintf("%.1f%% %s", overall.WinRate, a.T("history.win_rate")), theme.ColorAccent)
					renderStatTile(a.T("history.going_first"), fmt.Sprintf("%.1f%%", overall.FirstWinRate), fmt.Sprintf("%dW / %d", overall.FirstWins, overall.FirstTotal), colWin)
					renderStatTile(a.T("history.going_second"), fmt.Sprintf("%.1f%%", overall.SecondWinRate), fmt.Sprintf("%dW / %d", overall.SecondWins, overall.SecondTotal), theme.DuelViolet)
					coinVal := "—"
					if overall.CoinTotal > 0 {
						coinVal = fmt.Sprintf("%.1f%%", overall.CoinWinRate)
					}
					renderStatTile(a.T("replays.coin_flip"), coinVal, fmt.Sprintf("%dW / %d", overall.CoinWins, overall.CoinTotal), colGold)
					streakVal := "—"
					streakCol := theme.InkMuted
					if overall.Streak > 0 {
						streakVal = fmt.Sprintf("W%d", overall.Streak)
						streakCol = colWin
					} else if overall.Streak < 0 {
						streakVal = fmt.Sprintf("L%d", -overall.Streak)
						streakCol = colLoss
					}
					renderStatTile(a.T("history.streak"), streakVal, fmt.Sprintf("Best W%d · %d total", overall.BestStreak, overall.Total), streakCol)
				})

				// 2. Side-by-side Per-Deck Win Rates & Per-Matchup Breakdown on desktop
				statsCols := 2
				if compact {
					statsCols = 1
				}
				ui.Box().Style(
					s.Width(s.Fill),
					s.Columns(s.Repeat(statsCols, s.Fr(1))),
					s.Gap(theme.Sp3),
				).Children(func() {
					// 2a. Per-Deck Win Rates (click any deck row to filter Matchup Breakdown)
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(a.T("history.by_deck")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							if deckFilter != "" {
								ui.Button(a.T("replays.show_all_decks")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
									a.HistoryDeckFilter.Set("")
								})
							}
						})
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(8),
							s.Gap(0),
						).Children(func() {
							for i, ds := range deckStats {
								item := ds
								bBot := 1.0
								if i == len(deckStats)-1 {
									bBot = 0
								}
								wrCol := theme.ColorInk
								if item.WinRate >= 55 {
									wrCol = colWin
								} else if item.WinRate < 45 {
									wrCol = colLoss
								}
								rowBg := theme.ColorSurface
								if strings.EqualFold(deckFilter, item.DeckName) {
									rowBg = theme.AccentSubtle
								}
								ui.Row().Style(
									s.Width(s.Fill),
									s.Padding(theme.Sp2, theme.Sp3),
									s.Background(rowBg),
									s.BorderWidth(0, 0, float32(bBot), 0),
									s.BorderColor(theme.ColorBorder),
									s.Align(s.Center),
									s.Wrap(compact),
									s.Gap(theme.Sp2),
									s.Cursor(s.CursorPointer),
								).OnClick(func() {
									if strings.EqualFold(a.HistoryDeckFilter.Get(), item.DeckName) {
										a.HistoryDeckFilter.Set("")
									} else {
										a.HistoryDeckFilter.Set(item.DeckName)
									}
								}).Children(func() {
									ui.Text(item.DeckName).Style(s.Grow(1), s.MinWidth(90), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
									ui.Text(fmt.Sprintf("%dW-%dL", item.Wins, item.Losses)).Style(s.Width(64), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
									ui.Text(fmt.Sprintf("%.1f%%", item.WinRate)).Style(s.Width(54), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(wrCol), s.Shrink(0))
									ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.first"), item.FirstWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(colWin), s.Shrink(0))
									ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.second"), item.SecondWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(theme.DuelViolet), s.Shrink(0))
									ui.Text(fmt.Sprintf("%.1f%s", item.AvgTurns, a.T("history.turns"))).Style(s.Width(44), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
								})
							}
						})
					})

					// 2b. Per-Matchup Win-Rate Breakdown
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
						muTitle := a.T("replays.matchup_all")
						if deckFilter != "" {
							muTitle = a.Tf("replays.matchup_deck_fmt", deckFilter)
						}
						ui.Text(muTitle).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						if len(matchupStats) == 0 {
							ui.Text(a.T("replays.no_deck_matches")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
						} else {
							ui.Column().Style(
								s.Width(s.Fill),
								s.Background(theme.ColorSurface),
								s.BorderWidth(1),
								s.BorderColor(theme.ColorBorder),
								s.Radius(8),
								s.Gap(0),
							).Children(func() {
								for i, ms := range matchupStats {
									bBot := 1.0
									if i == len(matchupStats)-1 {
										bBot = 0
									}
									wrCol := theme.ColorInk
									if ms.WinRate >= 55 {
										wrCol = colWin
									} else if ms.WinRate < 45 {
										wrCol = colLoss
									}
									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(theme.Sp2, theme.Sp3),
										s.BorderWidth(0, 0, float32(bBot), 0),
										s.BorderColor(theme.ColorBorder),
										s.Align(s.Center),
										s.Wrap(compact),
										s.Gap(theme.Sp2),
									).Children(func() {
										ui.Text("vs "+ms.Opponent).Style(s.Grow(1), s.MinWidth(90), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
										ui.Text(fmt.Sprintf("%dW-%dL", ms.Wins, ms.Losses)).Style(s.Width(64), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.Text(fmt.Sprintf("%.1f%%", ms.WinRate)).Style(s.Width(54), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(wrCol), s.Shrink(0))
										ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.first"), ms.FirstWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(colWin), s.Shrink(0))
										ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.second"), ms.SecondWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(theme.DuelViolet), s.Shrink(0))
										ui.Text(fmt.Sprintf("%.1f%s", ms.AvgTurns, a.T("history.turns"))).Style(s.Width(44), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
									})
								}
							})
						}
					})
				})

				// 2c. Detected Opponent Archetype Breakdown
				if len(archStats) > 0 {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
						archTitle := "Opponent Archetypes (Auto-Detected)"
						if deckFilter != "" {
							archTitle = fmt.Sprintf("Opponent Archetypes · %s", deckFilter)
						}
						ui.Text(archTitle).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(8),
							s.Gap(0),
						).Children(func() {
							for i, as := range archStats {
								bBot := 1.0
								if i == len(archStats)-1 {
									bBot = 0
								}
								wrCol := theme.ColorInk
								if as.WinRate >= 55 {
									wrCol = colWin
								} else if as.WinRate < 45 {
									wrCol = colLoss
								}
								ui.Row().Style(
									s.Width(s.Fill),
									s.Padding(theme.Sp2, theme.Sp3),
									s.BorderWidth(0, 0, float32(bBot), 0),
									s.BorderColor(theme.ColorBorder),
									s.Align(s.Center),
									s.Wrap(compact),
									s.Gap(theme.Sp2),
								).Children(func() {
									ui.Text(as.Archetype).Style(s.Grow(1), s.MinWidth(90), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
									ui.Text(fmt.Sprintf("%dW-%dL", as.Wins, as.Losses)).Style(s.Width(64), s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.Shrink(0))
									ui.Text(fmt.Sprintf("%.1f%%", as.WinRate)).Style(s.Width(54), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(wrCol), s.Shrink(0))
									ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.first"), as.FirstWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(colWin), s.Shrink(0))
									ui.Text(fmt.Sprintf("%s %.0f%%", a.T("history.second"), as.SecondWinRate)).Style(s.Width(72), s.FontSize(theme.TypeXS), s.TextColor(theme.DuelViolet), s.Shrink(0))
								})
							}
						})
					})
				}

				// 3. Recent Matches
				ui.Text(a.T("history.recent")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.Column().Style(
					s.Width(s.Fill),
					s.Background(theme.ColorSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(8),
					s.Gap(0),
				).Children(func() {
					limit := len(records)
					if limit > 50 {
						limit = 50
					}
					for i := 0; i < limit; i++ {
						rec := records[i]
						bBot := 1.0
						if i == limit-1 {
							bBot = 0
						}
						resLabel := a.T("history.loss")
						resCol := colLoss
						if rec.Won {
							resLabel = a.T("history.win")
							resCol = colWin
						}
						orderLabel := a.T("history.second")
						if rec.WentFirst {
							orderLabel = a.T("history.first")
						}
						hasReplay := false
						if rec.ReplayPath != "" {
							if _, err := os.Stat(rec.ReplayPath); err == nil {
								hasReplay = true
							}
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(theme.Sp2, theme.Sp3),
							s.BorderWidth(0, 0, float32(bBot), 0),
							s.BorderColor(theme.ColorBorder),
							s.Align(s.Center),
							s.Wrap(compact),
							s.Gap(theme.Sp3),
						).Children(func() {
							ui.Box().Style(
								s.Width(52), s.Padding(2, 6), s.Radius(4),
								s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(resCol),
								s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
							).Children(func() {
								ui.Text(resLabel).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(resCol))
							})
							ui.Column().Style(s.Grow(1), s.MinWidth(120), s.Gap(2)).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
									ui.Text(fmt.Sprintf("%s  vs  %s", rec.DeckName, rec.Opponent)).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk), s.SingleLine(true))
									if arch := strings.TrimSpace(rec.OpponentArchetype); arch != "" && arch != "Unknown" {
										ui.Box().Style(s.Padding(1, 6), s.Radius(4), s.Background(theme.AccentSubtle), s.Shrink(0)).Children(func() {
											ui.Text(arch).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
										})
									}
								})
								coinTag := ""
								if rec.CoinKnown {
									if rec.WonCoin {
										coinTag = " · Coin W"
									} else {
										coinTag = " · Coin L"
									}
								}
								meta := fmt.Sprintf("%s · %s%s · %d%s · LP %d / %d · %s",
									strings.ToUpper(rec.Mode), orderLabel, coinTag, rec.Turns, a.T("history.turns"),
									rec.FinalLP0, rec.FinalLP1, rec.Timestamp.Format("2006-01-02 15:04"))
								ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
							})
							if hasReplay {
								rpPath := rec.ReplayPath
								ui.Button(a.T("replays.watch")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS), s.Shrink(0)).OnClick(func() {
									a.LaunchDuel(DuelLaunchConfig{
										Mode:       "replay",
										Title:      "Replay · " + rec.DeckName,
										ReplayPath: rpPath,
									})
								})
							}
						})
					}
				})
			})
		})
	})
}

func renderStatTile(label, value, sub string, accent s.Color) {
	ui.Column().Style(
		s.Grow(1),
		s.MinWidth(150),
		s.Background(theme.NeosGlass),
		s.BorderWidth(1),
		s.BorderColor(theme.NeosRim),
		s.Radius(11),
		s.Padding(theme.Sp3),
		s.Gap(4),
		s.Shadow(theme.SoftCardShadow),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: accent.Alpha(0.10), To: s.Transparent, Angle: 135}, 11)
		p.Line(r.X+10, r.Y+1, r.X+r.W-10, r.Y+1, 1.2, theme.NeosRimTop.Alpha(0.6))
	}).Children(func() {
		ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
		ui.Text(value).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(accent))
		ui.Text(sub).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
	})
}

func (a *App) updateReplayLinks(oldPath, newPath string) error {
	records := data.LoadMatchHistory(a.Root)
	changed := false
	for i := range records {
		if strings.EqualFold(records[i].ReplayPath, oldPath) {
			records[i].ReplayPath = newPath
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := data.SaveMatchHistory(a.Root, records); err != nil {
		return err
	}
	a.MatchHistory.Set(records)
	return nil
}

func (a *App) renderReplayRenameModal() {
	ui.Dynamic(func() {
		if !a.ReplayRenameOpen.Get() {
			return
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
				s.Width(s.Fill),
				s.MaxWidth(380),
				s.Background(theme.NeosFieldGlass),
				s.BorderWidth(1),
				s.BorderColor(theme.NeosRim),
				s.Radius(12),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
				s.Shadow(theme.ModalCardShadow),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X+14, r.Y+1, r.X+r.W-14, r.Y+1, 1.2, theme.NeosRimTop)
			}).Children(func() {
				ui.Text(a.T("replays.rename_title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.TextInput(a.ReplayRenameName).Placeholder(a.T("replays.rename_hint")).Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("common.cancel")).OnClick(func() { a.ReplayRenameOpen.Set(false) })
					ui.PrimaryButton(a.T("common.rename")).OnClick(func() {
						oldPath := a.SelectedReplay.Get()
						newPath, err := duel.RenameReplay(oldPath, a.ReplayRenameName.Get())
						if err != nil {
							a.ShowToast("Rename failed: " + err.Error())
							return
						}
						if rm := a.ReplayMeta.Get(); rm != nil {
							rm.Rename(oldPath, newPath)
							_ = data.SaveReplayMeta(a.Root, rm)
							a.ReplayMeta.Set(rm)
						}
						a.ReplayRenameOpen.Set(false)
						a.Replays.Set(duel.ListReplays(a.Root))
						a.SelectedReplay.Set(newPath)
						if err := a.updateReplayLinks(oldPath, newPath); err != nil {
							a.ShowToast(a.Tf("common.save_failed", err.Error()))
							return
						}
						a.ShowToast(a.T("replays.renamed"))
					})
				})
			})
		})
	})
}

func (a *App) renderVideoExportModal() {
	ui.Dynamic(func() {
		if !a.VideoExportOpen.Get() {
			return
		}
		sel := a.SelectedReplay.Get()
		enc := duel.DetectVideoEncoders(a.Root)
		exporting := a.VideoExporting.Get()
		progTxt := a.VideoProgress.Get()
		progPct := a.VideoProgressPct.Get()
		codec := a.VideoCodec.Get()

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(theme.ScrimOverlay),
			s.Padding(theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(480),
				s.Background(theme.NeosFieldGlass),
				s.BorderWidth(1),
				s.BorderColor(theme.NeosRim),
				s.Radius(14),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
				s.Shadow(theme.ModalCardShadow),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{From: theme.NeosSignal.Alpha(0.09), To: s.Transparent, Angle: 135}, 14)
				p.Line(r.X+16, r.Y+1, r.X+r.W-16, r.Y+1, 1.3, theme.NeosRimTop)
			}).Children(func() {
				ui.Text(a.T("video.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
				ui.Text(filepath.Base(sel)).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.SingleLine(true))

				// Container: MP4 / MKV
				renderOptionRow(a.T("video.container"), a.VideoContainer, []optChip{
					{"mp4", "MP4"},
					{"mkv", "MKV"},
				})

				// Codec: x264 / HEVC / SVT-AV1-Essential
				renderOptionRow(a.T("video.codec"), a.VideoCodec, []optChip{
					{"x264", "x264"},
					{"hevc", "HEVC (x265)"},
					{"svt-av1-essential", "SVT-AV1-Essential"},
				})

				// Resolution: 720p / 1080p
				renderOptionRow(a.T("video.resolution"), a.VideoRes, []optChip{
					{"720p", "1280×720"},
					{"1080p", "1920×1080"},
				})

				// FPS: 30 / 60
				renderOptionRow(a.T("video.fps"), a.VideoFPS, []optChip{
					{"30", "30 FPS"},
					{"60", "60 FPS"},
				})

				// Quality: Fast / Balanced / High
				renderOptionRow(a.T("video.quality"), a.VideoQuality, []optChip{
					{"fast", a.T("video.fast")},
					{"balanced", a.T("video.balanced")},
					{"high", a.T("video.high")},
				})

				// Encoder detection banner
				if !enc.HasFFmpeg {
					ui.Text(a.T("video.missing_ffmpeg")).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#E06666")))
				} else if codec == "svt-av1-essential" {
					if enc.HasSVTAV1Essential {
						if enc.SVTAV1IsEssential {
							ui.Text(a.T("video.svt_native")).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
						} else {
							ui.Text("SVT-AV1 detected").Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
						}
					} else {
						ui.Text(a.T("video.svt_fallback")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorAccent))
					}
				}

				// Progress bar
				if exporting || progTxt != "" {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(progTxt).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.ColorInk))
						pct := progPct
						if pct < 0 {
							pct = 0
						}
						if pct > 100 {
							pct = 100
						}
						ui.Row().Style(s.Width(s.Fill), s.Height(6), s.Background(theme.ColorCanvas), s.Radius(3), s.Overflow(s.Clip)).Children(func() {
							if pct > 0 {
								ui.Box().Style(s.Grow(float32(pct)), s.Height(6), s.Background(theme.ColorAccent))
							}
							if pct < 100 {
								ui.Box().Style(s.Grow(float32(100-pct)), s.Height(6))
							}
						})
					})
				}

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button(a.T("common.close")).OnClick(func() {
						if !a.VideoExporting.Get() {
							a.VideoExportOpen.Set(false)
						}
					})
					if !exporting {
						ui.PrimaryButton(a.T("video.start")).OnClick(func() {
							if !enc.HasFFmpeg {
								a.ShowToast(a.T("video.missing_ffmpeg"))
								return
							}
							w, h := 1280, 720
							if a.VideoRes.Get() == "1080p" {
								w, h = 1920, 1080
							}
							fps := 30
							if a.VideoFPS.Get() == "60" {
								fps = 60
							}
							opts := duel.VideoExportOptions{
								ReplayPath: sel,
								Container:  duel.VideoContainer(a.VideoContainer.Get()),
								Codec:      duel.VideoCodec(a.VideoCodec.Get()),
								Width:      w,
								Height:     h,
								FPS:        fps,
								Quality:    duel.VideoQuality(a.VideoQuality.Get()),
								ArtStyle:   data.ParseCardArtStyle(a.SetCardArtStyle.Get()),
								OnProgress: func(done, total int, stage string) {
									pct := 0.0
									if total > 0 {
										pct = float64(done) * 100.0 / float64(total)
									}
									a.uiDo(func() {
										a.VideoProgress.Set(fmt.Sprintf("%s · %d/%d frames (%.0f%%)", stage, done, total, pct))
										a.VideoProgressPct.Set(pct)
									})
								},
							}
							a.VideoExporting.Set(true)
							a.VideoProgress.Set(a.T("video.exporting"))
							a.VideoProgressPct.Set(2)
							go func() {
								outPath, err := duel.ExportReplayToVideo(context.Background(), a.Root, a.GetDB(), opts)
								a.uiDo(func() {
									a.VideoExporting.Set(false)
									if err != nil {
										a.VideoProgress.Set("Error: " + err.Error())
										a.ShowToast("Export failed: " + err.Error())
										return
									}
									a.VideoProgressPct.Set(100)
									a.VideoProgress.Set(a.T("video.done") + ": " + outPath)
									a.ShowToast(a.T("video.done") + " → " + filepath.Base(outPath))
								})
							}()
						})
					}
				})
			})
		})
	})
}

type optChip struct {
	id    string
	label string
}

func renderOptionRow(label string, sig *ui.Signal[string], opts []optChip) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
		ui.Text(label).Style(s.Width(96), s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted), s.Shrink(0))
		ui.Row().Style(s.Grow(1), s.Wrap(true), s.Gap(theme.Sp1)).Children(func() {
			cur := sig.Get()
			for _, o := range opts {
				item := o
				active := cur == item.id
				bg := theme.ColorCanvas
				border := theme.ColorBorder
				fg := theme.ColorInk
				if active {
					bg = theme.AccentSubtle
					border = theme.ColorAccent
					fg = theme.ColorAccent
				}
				ui.Box().Style(
					s.Padding(theme.Sp1, theme.Sp2),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(5),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					sig.Set(item.id)
				}).Children(func() {
					ui.Text(item.label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
				})
			}
		})
	})
}

func (a *App) replayLocalAliases() []string {
	var out []string
	if a != nil && a.SetNickname != nil {
		if nick := strings.TrimSpace(a.SetNickname.Get()); nick != "" {
			out = append(out, nick)
		}
	}
	// Streaming Mode privacy alias and common default local alias.
	out = append(out, "Playmaker", "Player")
	return out
}
