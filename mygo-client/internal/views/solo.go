package views

import (
	"path/filepath"
	"strconv"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderSolo() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(920),
			s.Padding(24, 28),
			s.Gap(18),
		).Children(func() {
			// Clean Header + Primary Launch Action
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.Text("Solo Duel").Style(
					s.FontSize(22),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
				ui.PrimaryButton("Start Duel").Style(
					s.Padding(9, 22),
					s.FontSize(13.5),
					s.FontWeight(s.Bold),
				).OnClick(func() {
					a.startSoloDuel()
				})
			})

			// 2-Column Matchup Cards
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(2, s.Fr(1))),
				s.Gap(14),
			).Children(func() {
				// Player Side
				ui.Column().Style(
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(12),
					s.Padding(18, 20),
					s.Gap(12),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(a.SetNickname.Get()).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
						pill("P1", theme.AccentFrost, theme.BgElevated)
					})
					ui.Divider()
					fieldLabel("Deck")
					ui.Dynamic(func() {
						names := a.DeckNames.Get()
						if len(names) == 0 {
							names = []string{"(No decks)"}
						}
						ui.Select(a.SoloPlayerDeck, names).Style(s.Width(s.Fill))
					})
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(6)).Children(func() {
							fieldLabel("Order")
							ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random"}).Style(s.Width(s.Fill))
						})
						ui.Column().Style(s.Gap(6)).Children(func() {
							fieldLabel("LP")
							ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Width(s.Fill))
						})
					})
				})

				// Bot Side
				ui.Column().Style(
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(12),
					s.Padding(18, 20),
					s.Gap(12),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("EDOPBot").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.Purple))
						if a.DeckOpt.EdopBotExe != "" {
							pill("Ready", theme.Green, theme.BgElevated)
						} else {
							pill("Missing", theme.Red, theme.BgElevated)
						}
					})
					ui.Divider()
					ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10)).Children(func() {
						ui.Column().Style(s.Gap(6)).Children(func() {
							fieldLabel("Source")
							ui.Select(a.SoloBotMode, []string{"Deck File", "AI Auto-Build"}).Style(s.Width(s.Fill))
						})
						ui.Column().Style(s.Gap(6)).Children(func() {
							fieldLabel("Format")
							ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md"}).Style(s.Width(s.Fill))
						})
					})

					ui.Dynamic(func() {
						if a.SoloBotMode.Get() == "AI Auto-Build" {
							fieldLabel("Archetype")
							ui.Combobox(a.SoloBotArchetype, a.DeckAIArchetype.Get()).Placeholder("Archetype...").Style(s.Width(s.Fill))
						} else {
							fieldLabel("Deck")
							names := a.DeckNames.Get()
							if len(names) == 0 {
								names = []string{"(No decks)"}
							}
							ui.Select(a.SoloBotDeck, names).Style(s.Width(s.Fill))
						}
					})
				})
			})

			// Error-only status banner
			ui.Dynamic(func() {
				msg := a.SoloStatus.Get()
				if msg == "" {
					return
				}
				ui.Box().Style(
					s.Width(s.Fill),
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderDefault),
					s.Radius(10),
					s.Padding(12, 16),
				).Children(func() {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(theme.TextSecondary))
				})
			})
		})
	})
}

func (a *App) startSoloDuel() {
	pDeckName := a.SoloPlayerDeck.Get()
	pDeck, err := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk"))
	if err != nil {
		pDeck = a.CurrentDeck.Get()
	}
	lp, _ := strconv.Atoi(a.SoloStartLP.Get())
	if lp <= 0 {
		lp = 8000
	}
	botMode := "deck"
	botPath := filepath.Join(data.DeckDir(a.Root), a.SoloBotDeck.Get()+".ydk")
	botArch := ""
	if a.SoloBotMode.Get() == "AI Auto-Build" {
		botMode = "autobuild"
		botArch = a.SoloBotArchetype.Get()
	}
	goMode := "first"
	switch a.SoloTurnOrder.Get() {
	case "Go Second":
		goMode = "second"
	case "Random":
		goMode = "rps"
	}
	a.LaunchDuel(DuelLaunchConfig{
		Mode:         "solo",
		Title:        pDeckName + " vs EDOPBot",
		PlayerName:   a.SetNickname.Get(),
		PlayerDeck:   pDeck,
		BotMode:      botMode,
		BotDeckPath:  botPath,
		BotArchetype: botArch,
		Format:       a.SoloFormat.Get(),
		StartLP:      lp,
		GoFirstMode:  goMode,
	})
}

func fieldLabel(text string) {
	ui.Text(text).Style(
		s.FontSize(11.5),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
	)
}
