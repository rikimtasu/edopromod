package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openDeckNotes() {
	deckName := a.SelectedDeck.Get()
	if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
		deckName = d.Name
	}
	if strings.TrimSpace(deckName) == "" {
		deckName = "Unnamed Deck"
	}
	n := data.GetDeckNotes(a.Root, deckName)
	a.NotesDeckName.Set(deckName)
	a.NotesGeneral.Set(n.GeneralNotes)
	a.NotesMatchups.Set(n.Matchups)
	a.NoteNewOpp.Set("")
	a.NoteNewFirst.Set("")
	a.NoteNewSecond.Set("")
	a.NoteNewSideIn.Set("")
	a.NoteNewSideOut.Set("")
	a.NotesOpen.Set(true)
}

func (a *App) renderDeckNotesModal() {
	ui.Dynamic(func() {
		if !a.NotesOpen.Get() {
			return
		}
		deckName := a.NotesDeckName.Get()
		matchups := a.NotesMatchups.Get()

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
				s.MaxWidth(640),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp5),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(a.T("notes.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Text(deckName).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
					})
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
						a.NotesOpen.Set(false)
					})
				})

				ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
						// 1. General Strategy / Combo Notes
						ui.Text(a.T("notes.general")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.NotesGeneral).Placeholder(a.T("notes.general_hint")).Style(s.Grow(1))
							ui.PrimaryButton(a.T("common.save")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
								err := data.SaveDeckNotes(a.Root, data.DeckNotes{
									DeckName:     deckName,
									GeneralNotes: a.NotesGeneral.Get(),
									Matchups:     a.NotesMatchups.Get(),
								})
								if err != nil {
									a.ShowToast("Save failed: " + err.Error())
									return
								}
								a.ShowToast(a.T("notes.saved"))
							})
						})

						// 2. Matchup & Side-Deck Guide List
						ui.Text(fmt.Sprintf("%s (%d)", a.T("notes.matchups"), len(matchups))).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						if len(matchups) == 0 {
							ui.Text(a.T("notes.no_matchups")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
						} else {
							for _, item := range matchups {
								mu := item
								ui.Column().Style(
									s.Width(s.Fill),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.ColorBorder),
									s.Radius(6),
									s.Padding(theme.Sp3),
									s.Gap(4),
								).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										ui.Text("vs " + mu.Opponent).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
										muID := mu.ID
										ui.Button(a.T("common.delete")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
											updated, err := data.DeleteMatchupNote(a.Root, deckName, muID)
											if err == nil {
												a.NotesMatchups.Set(updated.Matchups)
											}
										})
									})
									if strings.TrimSpace(mu.Going1st) != "" {
										ui.Text(a.T("notes.going_first")+": "+mu.Going1st).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk))
									}
									if strings.TrimSpace(mu.Going2nd) != "" {
										ui.Text(a.T("notes.going_second")+": "+mu.Going2nd).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.ColorInk))
									}
									if strings.TrimSpace(mu.SideIn) != "" {
										ui.Text("+ "+a.T("notes.side_in")+": "+mu.SideIn).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
									}
									if strings.TrimSpace(mu.SideOut) != "" {
										ui.Text("- "+a.T("notes.side_out")+": "+mu.SideOut).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#E06666")))
									}
								})
							}
						}

						// 3. Add New Matchup Entry Form
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(theme.Sp3),
							s.Gap(theme.Sp2),
						).Children(func() {
							ui.Text(a.T("notes.add_matchup")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							ui.TextInput(a.NoteNewOpp).Placeholder(a.T("notes.opp_hint")).Style(s.Width(s.Fill))
							ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								ui.TextInput(a.NoteNewFirst).Placeholder(a.T("notes.first_hint")).Style(s.Grow(1))
								ui.TextInput(a.NoteNewSecond).Placeholder(a.T("notes.second_hint")).Style(s.Grow(1))
							})
							ui.Row().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
								ui.TextInput(a.NoteNewSideIn).Placeholder(a.T("notes.side_in_hint")).Style(s.Grow(1))
								ui.TextInput(a.NoteNewSideOut).Placeholder(a.T("notes.side_out_hint")).Style(s.Grow(1))
							})
							ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
								ui.PrimaryButton(a.T("notes.add_btn")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
									opp := strings.TrimSpace(a.NoteNewOpp.Get())
									if opp == "" {
										a.ShowToast(a.T("notes.opp_required"))
										return
									}
									// Persist general notes first so nothing is lost
									_ = data.SaveDeckNotes(a.Root, data.DeckNotes{
										DeckName:     deckName,
										GeneralNotes: a.NotesGeneral.Get(),
										Matchups:     a.NotesMatchups.Get(),
									})
									updated, err := data.AddMatchupNote(a.Root, deckName, data.MatchupNote{
										Opponent: opp,
										Going1st: strings.TrimSpace(a.NoteNewFirst.Get()),
										Going2nd: strings.TrimSpace(a.NoteNewSecond.Get()),
										SideIn:   strings.TrimSpace(a.NoteNewSideIn.Get()),
										SideOut:  strings.TrimSpace(a.NoteNewSideOut.Get()),
									})
									if err != nil {
										a.ShowToast("Add failed: " + err.Error())
										return
									}
									a.NotesMatchups.Set(updated.Matchups)
									a.NoteNewOpp.Set("")
									a.NoteNewFirst.Set("")
									a.NoteNewSecond.Set("")
									a.NoteNewSideIn.Set("")
									a.NoteNewSideOut.Set("")
									a.ShowToast(a.T("notes.saved"))
								})
							})
						})
					})
				})
			})
		})
	})
}
