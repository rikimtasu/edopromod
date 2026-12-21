package views

import (
	"fmt"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderDeckTrackerTab renders the live Remaining-Deck & Opponent-Seen Tracker inside the Duel side rail.
func (dc *DuelController) renderDeckTrackerTab(st *duel.DuelState) {
	var startMain []uint32
	if dc.Session != nil && dc.Session.ActiveDeck != nil {
		startMain = dc.Session.ActiveDeck.Main
	}
	db := dc.App.GetDB()
	snap := duel.ComputeDeckTracker(st, startMain, db)

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.MinHeight(0)).Children(func() {
		// Sub-tab switcher: My Deck (N) | Opp Seen (M)
		curSub := dc.TrackerTab.Get()
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Shrink(0)).Children(func() {
			for _, sub := range []struct {
				id, label string
			}{
				{"my", fmt.Sprintf("My Deck (%d)", snap.RemainingTotal)},
				{"opp", fmt.Sprintf("Opp Seen (%d)", snap.OpponentTotal)},
			} {
				item := sub
				active := curSub == item.id
				bg := theme.ColorCanvas
				border := theme.ColorBorder
				fg := theme.InkMuted
				if active {
					bg = theme.AccentSubtle
					border = theme.ColorAccent
					fg = theme.ColorAccent
				}
				ui.Box().Style(
					s.Grow(1),
					s.Padding(3, 6),
					s.Background(bg),
					s.BorderWidth(1),
					s.BorderColor(border),
					s.Radius(4),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					dc.TrackerTab.Set(item.id)
				}).Children(func() {
					ui.Text(item.label).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
				})
			}
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				if curSub == "opp" {
					if len(snap.OpponentCards) == 0 {
						ui.Text("No opponent cards seen yet.").Style(s.FontSize(11), s.TextColor(theme.TextDim))
						return
					}
					for _, row := range snap.OpponentCards {
						item := row
						ui.Row().Style(
							s.Width(s.Fill),
							s.Padding(4, 6),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(4),
							s.Align(s.Center),
							s.Gap(6),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: item.CardID})
						}).Children(func() {
							ui.Text(fmt.Sprintf("x%d", item.Seen)).Style(s.Width(20), s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E07A5F")), s.Shrink(0))
							ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.TextColor(theme.ColorInk), s.SingleLine(true))
							ui.Text(item.Zone).Style(s.FontSize(9.5), s.TextColor(theme.InkMuted), s.Shrink(0))
						})
					}
					return
				}

				// My Remaining Main Deck
				if len(snap.MyCards) == 0 {
					ui.Text("Active deck list unavailable for tracking.").Style(s.FontSize(11), s.TextColor(theme.TextDim))
					return
				}
				for _, row := range snap.MyCards {
					item := row
					nameCol := theme.ColorInk
					countCol := theme.ColorAccent
					bg := theme.ColorCanvas
					if item.Depleted {
						nameCol = theme.TextDim
						countCol = theme.TextDim
						bg = theme.ColorCanvas.Alpha(0.45)
					}
					usedCnt := st.UsedThisTurn[item.CardID]
					muted := st.MutedPromptCodes[item.CardID]
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(4, 6),
						s.Background(bg),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(4),
						s.Align(s.Center),
						s.Gap(5),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						dc.SelectedCard.Set(&duel.FieldCard{Code: item.CardID})
					}).Children(func() {
						ui.Text(fmt.Sprintf("%d/%d", item.Remaining, item.StartCopies)).Style(s.Width(24), s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(countCol), s.Shrink(0))
						ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10.5), s.TextColor(nameCol), s.SingleLine(true))
						if usedCnt > 0 {
							ui.Text(fmt.Sprintf("U%d", usedCnt)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E5BC61")), s.Shrink(0))
						}
						muteCol := theme.TextDim
						if muted {
							muteCol = s.Hex("#E06666")
						}
						ui.Box().Style(
							s.Padding(1, 4),
							s.BorderWidth(1),
							s.BorderColor(muteCol.Alpha(0.6)),
							s.Radius(3),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if st.MutedPromptCodes == nil {
								st.MutedPromptCodes = make(map[uint32]bool)
							}
							if st.MutedPromptCodes[item.CardID] {
								delete(st.MutedPromptCodes, item.CardID)
							} else {
								st.MutedPromptCodes[item.CardID] = true
							}
							dc.bump()
						}).Children(func() {
							ui.Text("M").Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(muteCol))
						})
						if !item.Depleted {
							ui.Text(fmt.Sprintf("%4.1f%%", item.DrawProb*100)).Style(s.Width(38), s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(psctEffColor), s.Shrink(0))
						} else {
							ui.Text("—").Style(s.Width(38), s.FontSize(10), s.TextColor(theme.TextDim), s.Shrink(0))
						}
					})
				}
			})
		})
	})
}
