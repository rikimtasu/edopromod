package views

import (
	"fmt"
	"path/filepath"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderReplays() {
	ui.Dynamic(func() {
		compact := a.isCompact()
		padH := theme.Sp4
		if compact {
			padH = theme.Sp3
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
			// Single-purpose toolbar (no duplicate Watch CTA — Watch lives cleanly on each row)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Shrink(0),
				s.Background(theme.ColorSurface),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.ColorBorder),
				s.Padding(theme.Sp2, padH),
				s.Wrap(true),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(theme.Sp2),
			).Children(func() {
				ui.Row().Style(s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Button("Rename").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						sel := a.SelectedReplay.Get()
						if sel == "" {
							a.ShowToast("Select a replay first")
							return
						}
						base := strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel))
						a.ReplayRenameName.Set(base)
						a.ReplayRenameOpen.Set(true)
					})
					ui.Button("Export Decks").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						sel := a.SelectedReplay.Get()
						if sel == "" {
							a.ShowToast("Select a replay first")
							return
						}
						rf, err := duel.LoadReplay(sel)
						if err != nil {
							a.ShowToast("Load failed: " + err.Error())
							return
						}
						if len(rf.Decks) == 0 {
							a.ShowToast("This replay does not contain embedded deck lists")
							return
						}
						exported := 0
						var firstName string
						for i, rd := range rf.Decks {
							if len(rd.Main) == 0 && len(rd.Extra) == 0 {
								continue
							}
							pName := fmt.Sprintf("P%d", i+1)
							if i < len(rf.Players) && rf.Players[i] != "" {
								pName = rf.Players[i]
							}
							dName := data.SanitizeDeckName(fmt.Sprintf("%s_%s", rf.Name, pName))
							dk := &data.Deck{
								Name:  dName,
								Path:  filepath.Join(data.DeckDir(a.Root), dName+".ydk"),
								Main:  rd.Main,
								Extra: rd.Extra,
							}
							if err := data.SaveDeckWithOptions(dk, a.GetDB(), a.SetAddCardNames.Get()); err == nil {
								exported++
								if firstName == "" {
									firstName = dName
								}
							}
						}
						if exported > 0 {
							a.RefreshDeckList(firstName)
							a.ShowToast(fmt.Sprintf("Exported %d deck(s) into deck/", exported))
						}
					})
					ui.Button("Delete").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						sel := a.SelectedReplay.Get()
						if sel == "" {
							return
						}
						if err := duel.DeleteReplay(sel); err != nil {
							a.ShowToast("Delete failed: " + err.Error())
							return
						}
						a.SelectedReplay.Set("")
						a.RefreshReplays()
						a.ShowToast("Deleted replay")
					})
				})
				ui.Button("Refresh").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() { a.RefreshReplays() })
			})

			// Replay list
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Dynamic(func() {
					list := a.Replays.Get()
					sel := a.SelectedReplay.Get()
					if len(list) == 0 {
						ui.Box().Style(s.Padding(theme.Sp5)).Children(func() {
							ui.Text("No replays in replay/").Style(s.FontSize(theme.TypeMD), s.TextColor(theme.InkMuted))
						})
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
						for _, item := range list {
							rp := item
							active := rp.Path == sel
							bg := theme.ColorCanvas
							borderL := theme.ColorCanvas
							nameC := theme.ColorInk
							if active {
								bg = theme.AccentSubtle
								borderL = theme.ColorAccent
								nameC = theme.ColorAccent
							}
							ui.Row().Style(
								s.Width(s.Fill),
								s.Background(bg),
								s.BorderWidth(0, 0, 1, 0),
								s.BorderColor(theme.ColorBorder),
								s.Align(s.Center),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.ColorSurface)),
							).OnClick(func() {
								a.SelectedReplay.Set(rp.Path)
							}).Children(func() {
								ui.Box().Style(s.Width(3), s.Height(56), s.Background(borderL), s.Shrink(0))
								if compact {
									ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp2, theme.Sp3), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(theme.Sp1)).Children(func() {
											ui.Text(rp.Name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
											meta := fmt.Sprintf(".%s · %.1f KB · %s", rp.Format, float64(rp.Size)/1024.0, rp.ModTime.Format("2006-01-02"))
											ui.Text(meta).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
										})
										ui.PrimaryButton("Watch").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(func() {
											a.SelectedReplay.Set(rp.Path)
											a.LaunchDuel(DuelLaunchConfig{
												Mode:       "replay",
												Title:      "Replay · " + rp.Name,
												ReplayPath: rp.Path,
											})
										})
									})
								} else {
									ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(theme.Sp3, theme.Sp4), s.Align(s.Center), s.Gap(theme.Sp4)).Children(func() {
										ui.Text(rp.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
										fmtColor := theme.ColorAccent
										if rp.Format != "yrpX" {
											fmtColor = theme.InkMuted
										}
										ui.Text("."+rp.Format).Style(s.Width(56), s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(fmtColor), s.Shrink(0))
										ui.Text(fmt.Sprintf("%.1f KB", float64(rp.Size)/1024.0)).Style(s.Width(72), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.Text(rp.ModTime.Format("2006-01-02 15:04")).Style(s.Width(132), s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.Shrink(0))
										ui.PrimaryButton("Watch").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM), s.Shrink(0)).OnClick(func() {
											a.SelectedReplay.Set(rp.Path)
											a.LaunchDuel(DuelLaunchConfig{
												Mode:       "replay",
												Title:      "Replay · " + rp.Name,
												ReplayPath: rp.Path,
											})
										})
									})
								}
							})
						}
					})
				})
			})
		})
	})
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
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(8),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				ui.Text("Rename Replay").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
				ui.TextInput(a.ReplayRenameName).Placeholder("New replay name...").Style(s.Width(s.Fill))
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(theme.Sp2)).Children(func() {
					ui.Button("Cancel").OnClick(func() { a.ReplayRenameOpen.Set(false) })
					ui.PrimaryButton("Rename").OnClick(func() {
						oldPath := a.SelectedReplay.Get()
						newPath, err := duel.RenameReplay(oldPath, a.ReplayRenameName.Get())
						if err != nil {
							a.ShowToast("Rename failed: " + err.Error())
							return
						}
						a.SelectedReplay.Set(newPath)
						a.ReplayRenameOpen.Set(false)
						a.RefreshReplays()
						a.ShowToast("Renamed replay")
					})
				})
			})
		})
	})
}
