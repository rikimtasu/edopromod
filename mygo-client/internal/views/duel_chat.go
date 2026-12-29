package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The waiting room and the duel share the same chat history and draft.
func (dc *DuelController) renderChat(st *duel.DuelState, title string) {
	if dc.Session.Mode != "online" {
		title = "Local notes"
	}
	ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.Align(s.Center), s.Gap(6)).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
		ui.Spacer()
		if len(st.Chat) > 0 {
			ui.Text(fmt.Sprint(len(st.Chat))).Style(s.FontSize(11), s.TextColor(theme.InkSecondary))
		}
	})
	if len(st.Chat) == 0 {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(dc.App.T("lobby.no_messages")).Style(s.FontSize(12), s.TextColor(theme.InkSecondary))
		})
	} else {
		// Key by position in this snapshot: identical consecutive messages
		// from the same player are separate rows.
		lines := append([]duel.ChatMessage(nil), st.Chat...)
		indices := make([]int, len(lines))
		for i := range indices {
			indices[i] = i
		}
		ui.List(newSliceSignal(indices), func(i int) int { return i }, func(i int, _ ui.ListRow) {
			m := lines[i]
			col := s.Hex("#89C5FF")
			sender := m.Sender
			if m.Sender == st.PlayerNames[0] {
				col = s.Hex("#70DBB0")
				sender = dc.App.DisplayPlayerName(m.Sender, true)
			} else if m.Sender == "System" || m.Sender == "EDOPro" {
				col = theme.ColorAccentBright
			} else if m.Sender != "" {
				sender = dc.App.DisplayPlayerName(m.Sender, false)
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(4, 6), s.Radius(5), s.Background(theme.ColorSurface)).Children(func() {
				ui.Text(sender).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(col), s.SingleLine(true))
				ui.Text(m.Text).Style(s.FontSize(13), s.LineHeight(1.28), s.TextColor(theme.ColorInk))
				if m.Failed {
					ui.Text(dc.App.T("duel.chat_not_sent")).Style(s.FontSize(11), s.TextColor(theme.DuelCrimson))
				}
			})
		}).EstimatedRowHeight(46).FollowEnd().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	}
	send := func() {
		text := strings.TrimSpace(dc.ChatInput.Get())
		if text == "" || dc.Session == nil {
			return
		}
		if err := dc.Session.SendChat(text); err != nil {
			dc.App.ShowToast(err.Error())
			return
		}
		dc.ChatInput.Set("")
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Shrink(0), s.Align(s.Center)).Children(func() {
		ui.TextInput(dc.ChatInput).Placeholder(dc.App.T("duel.chat_hint")).OnSubmit(send).Style(s.Grow(1), s.MinWidth(0))
		ui.PrimaryButton(dc.App.T("common.send")).Style(s.Padding(7, 12), s.FontSize(12), s.Shrink(0)).OnClick(send)
	})
}
