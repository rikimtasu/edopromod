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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(0)).Children(func() {
		// Top toolbar
		ui.Row().Style(
			s.Width(s.Fill),
			s.Background(theme.BgGlass),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(s.RGBA(229, 188, 97, 0.20)),
			s.Padding(10, 16),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(8),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.PrimaryButton("Watch Replay").OnClick(func() {
					sel := a.SelectedReplay.Get()
					if sel == "" {
						a.ShowToast("Select a replay first")
						return
					}
					a.LaunchDuel(DuelLaunchConfig{
						Mode:       "replay",
						Title:      "Replay · " + strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel)),
						ReplayPath: sel,
					})
				})
				ui.Button("Rename").OnClick(func() {
					sel := a.SelectedReplay.Get()
					if sel == "" {
						return
					}
					base := strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel))
					a.ReplayRenameName.Set(base)
					a.ReplayRenameOpen.Set(true)
				})
				ui.Button("Export Decks").OnClick(func() {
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
				ui.Button("Delete").OnClick(func() {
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
			ui.Button("Refresh").OnClick(func() { a.RefreshReplays() })
		})

		// Replay list
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				list := a.Replays.Get()
				sel := a.SelectedReplay.Get()
				if len(list) == 0 {
					ui.Box().Style(s.Padding(28)).Children(func() {
						ui.Text("No replays in replay/").Style(s.FontSize(13), s.TextColor(theme.TextMuted))
					})
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
					for _, item := range list {
						rp := item
						active := rp.Path == sel
						bg := s.RGBA(12, 16, 28, 0.72)
						borderL := s.RGBA(0, 0, 0, 0)
						nameC := theme.TextPrimary
						if active {
							bg = s.RGBA(229, 188, 97, 0.14)
							borderL = theme.MillenniumGold
							nameC = theme.MillenniumGoldBright
						}
						ui.Row().Style(
							s.Width(s.Fill),
							s.Background(bg),
							s.BorderWidth(0, 0, 1, 0),
							s.BorderColor(s.RGBA(37, 47, 69, 0.65)),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.RGBA(229, 188, 97, 0.10))),
						).OnClick(func() {
							a.SelectedReplay.Set(rp.Path)
						}).Children(func() {
							ui.Box().Style(s.Width(3), s.Height(46), s.Background(borderL), s.Shrink(0))
							ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(10, 16), s.Align(s.Center), s.Gap(16)).Children(func() {
								ui.Text(rp.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(nameC), s.SingleLine(true))
								fmtColor := theme.MillenniumGold
								if rp.Format != "yrpX" {
									fmtColor = theme.TextDim
								}
								ui.Text("."+rp.Format).Style(s.Width(54), s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fmtColor))
								ui.Text(fmt.Sprintf("%.1f KB", float64(rp.Size)/1024.0)).Style(s.Width(80), s.FontSize(12), s.TextColor(theme.TextMuted))
								ui.Text(rp.ModTime.Format("2006-01-02 15:04")).Style(s.Width(130), s.FontSize(12), s.TextColor(theme.TextDim))
								ui.Button("Watch").Style(s.Width(74)).OnClick(func() {
									a.SelectedReplay.Set(rp.Path)
									a.LaunchDuel(DuelLaunchConfig{
										Mode:       "replay",
										Title:      "Replay · " + rp.Name,
										ReplayPath: rp.Path,
									})
								})
							})
						})
					}
				})
			})
		})
	})
}

func (a *App) renderReplayRenameModal() {
	ui.Dialog(a.ReplayRenameOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(360),
			s.Background(theme.BgSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(8),
			s.Padding(16),
			s.Gap(12),
		)
		ui.Text("Rename Replay").Style(s.FontSize(14.5), s.FontWeight(s.Bold), s.TextColor(theme.MillenniumGoldBright))
		ui.TextInput(a.ReplayRenameName).Placeholder("Replay name").Style(s.Width(s.Fill))
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.ReplayRenameOpen.Set(false) })
			ui.PrimaryButton("Rename").OnClick(func() {
				newPath, err := duel.RenameReplay(a.SelectedReplay.Get(), a.ReplayRenameName.Get())
				if err != nil {
					a.ShowToast(err.Error())
					return
				}
				a.SelectedReplay.Set(newPath)
				a.ReplayRenameOpen.Set(false)
				a.RefreshReplays()
				a.ShowToast("Replay renamed")
			})
		})
	})
}
