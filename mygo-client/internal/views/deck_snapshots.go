package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openDeckSnapshots() {
	deckName := a.SelectedDeck.Get()
	if cur := a.CurrentDeck.Get(); cur != nil && cur.Name != "" {
		deckName = cur.Name
	}
	list := data.ListDeckSnapshots(a.Root, deckName)
	a.DeckSnapshots.Set(list)
	if len(list) > 0 {
		a.SelectedSnapPath.Set(list[0].Path)
	} else {
		a.SelectedSnapPath.Set("")
	}
	a.SnapLabelInput.Set("")
	a.SnapshotsOpen.Set(true)
}

func (a *App) refreshDeckSnapshots(deckName string) {
	list := data.ListDeckSnapshots(a.Root, deckName)
	a.DeckSnapshots.Set(list)
	curSel := a.SelectedSnapPath.Get()
	found := false
	for _, sn := range list {
		if sn.Path == curSel {
			found = true
			break
		}
	}
	if !found {
		if len(list) > 0 {
			a.SelectedSnapPath.Set(list[0].Path)
		} else {
			a.SelectedSnapPath.Set("")
		}
	}
}

func (a *App) restoreDeckSnapshot(snap data.DeckSnapshot) {
	loaded, err := data.LoadDeck(snap.Path)
	if err != nil {
		a.ShowToast("Restore failed: " + err.Error())
		return
	}
	cur := a.CurrentDeck.Get()
	if cur == nil {
		cur = &data.Deck{Name: a.SelectedDeck.Get()}
		a.CurrentDeck.Set(cur)
	}
	a.pushDeckUndo()
	cur.Main = append([]uint32(nil), loaded.Main...)
	cur.Extra = append([]uint32(nil), loaded.Extra...)
	cur.Side = append([]uint32(nil), loaded.Side...)
	a.DeckDirty.Set(true)
	a.DeckVersion.Set(a.DeckVersion.Get() + 1)
	a.Audio.PlaySFX(audio.SFXShuffle)
	a.SnapshotsOpen.Set(false)
	lbl := snap.CreatedAt.Format("2006-01-02 15:04")
	if snap.Label != "" {
		lbl = snap.Label
	}
	a.ShowToast(a.Tf("snap.restored_toast", lbl))
}

func (a *App) renderDeckSnapshotsModal() {
	ui.Dynamic(func() {
		if !a.SnapshotsOpen.Get() {
			return
		}
		_ = a.DeckVersion.Get()
		_ = a.Art.Version.Get()
		cur := a.CurrentDeck.Get()
		deckName := a.SelectedDeck.Get()
		if cur != nil && cur.Name != "" {
			deckName = cur.Name
		}
		snaps := a.DeckSnapshots.Get()
		selPath := a.SelectedSnapPath.Get()
		compact := a.isCompact()

		var selSnap *data.DeckSnapshot
		for i := range snaps {
			if snaps[i].Path == selPath {
				selSnap = &snaps[i]
				break
			}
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
				s.MaxWidth(760),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp4),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(a.T("snap.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Text(fmt.Sprintf("%s · %d %s", deckName, len(snaps), a.T("snap.count_unit"))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.TextInput(a.SnapLabelInput).Placeholder(a.T("snap.label_hint")).Style(s.Width(180))
						ui.PrimaryButton("+ " + a.T("snap.create")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
							if cur == nil {
								return
							}
							lbl := strings.TrimSpace(a.SnapLabelInput.Get())
							if _, created, err := data.CreateDeckSnapshot(a.Root, cur, lbl, true); err == nil && created {
								a.SnapLabelInput.Set("")
								a.refreshDeckSnapshots(deckName)
								a.Audio.PlaySFX(audio.SFXActivate)
								a.ShowToast(a.T("snap.created_toast"))
							}
						})
						ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
							a.SnapshotsOpen.Set(false)
						})
					})
				})

				// Body: Left snapshot list + Right live diff vs current deck
				bodyLayout := ui.Row
				if compact {
					bodyLayout = ui.Column
				}
				bodyLayout().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(theme.Sp3)).Children(func() {
					// Left pane: Snapshot list
					listStyle := []s.Attr{
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(theme.Sp2),
					}
					if compact {
						listStyle = append(listStyle, s.Width(s.Fill), s.MaxHeight(200))
					} else {
						listStyle = append(listStyle, s.Width(280), s.Shrink(0), s.Height(s.Fill))
					}

					ui.ScrollView().Style(listStyle...).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							if len(snaps) == 0 {
								ui.Text(a.T("snap.empty")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.Padding(theme.Sp3))
								return
							}
							for _, sn := range snaps {
								item := sn
								active := item.Path == selPath
								bg := theme.ColorSurface
								bc := theme.ColorBorder
								if active {
									bg = theme.AccentSubtle
									bc = theme.ColorAccent
								}
								ui.Column().Style(
									s.Width(s.Fill),
									s.Padding(8, 10),
									s.Radius(6),
									s.Background(bg),
									s.BorderWidth(1),
									s.BorderColor(bc),
									s.Gap(4),
									s.Cursor(s.CursorPointer),
								).OnClick(func() {
									a.SelectedSnapPath.Set(item.Path)
								}).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
										title := item.CreatedAt.Format("2006-01-02 15:04:05")
										ui.Text(title).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
										ui.Box().Style(s.Padding(0, 4), s.Cursor(s.CursorPointer)).OnClick(func() {
											if err := data.DeleteDeckSnapshot(item.Path); err == nil {
												a.refreshDeckSnapshots(deckName)
											}
										}).Children(func() {
											ui.Text("×").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E06666")))
										})
									})
									if item.Label != "" {
										ui.Box().Style(
											s.Padding(1, 6),
											s.Radius(4),
											s.Background(theme.ColorCanvas),
											s.BorderWidth(1),
											s.BorderColor(s.Hex("#5B9BD5")),
										).Children(func() {
											ui.Text(item.Label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#5B9BD5")))
										})
									}
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										ui.Text(fmt.Sprintf("M:%d · E:%d · S:%d", item.MainCount, item.ExtraCount, item.SideCount)).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
										ui.Button(a.T("snap.restore")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.restoreDeckSnapshot(item)
										})
									})
								})
							}
						})
					})

					// Right pane: Live Diff between selected snapshot and current deck
					ui.Column().Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(theme.Sp3),
						s.Gap(theme.Sp2),
					).Children(func() {
						if selSnap == nil {
							ui.Text(a.T("snap.select_hint")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
							return
						}
						snapDeck, err := data.LoadDeck(selSnap.Path)
						if err != nil {
							ui.Text("Failed to load snapshot: " + err.Error()).Style(s.FontSize(theme.TypeSM), s.TextColor(s.Hex("#E06666")))
							return
						}
						diff := data.CompareDecks(cur, snapDeck, a.GetDB())
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
							ui.Text(a.T("snap.diff_header")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							ui.Text(fmt.Sprintf("%d %s", diff.TotalChanges, a.T("diff.changes"))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
						})
						ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
								if diff.TotalChanges == 0 {
									ui.Text(a.T("diff.identical")).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#3FA982")))
									return
								}
								a.renderDiffSection(a.T("deck.main"), diff.Main)
								a.renderDiffSection(a.T("deck.extra"), diff.Extra)
								a.renderDiffSection(a.T("deck.side"), diff.Side)
							})
						})
					})
				})
			})
		})
	})
}
