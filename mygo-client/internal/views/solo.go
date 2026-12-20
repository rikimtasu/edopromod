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
			s.MaxWidth(960),
			s.Padding(26, 30),
			s.Gap(18),
		).Children(func() {
			// Header
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					pill("NATIVE SOLO ENGINE", theme.BgCanvas, theme.AccentFrost)
					pill("OCGCORE + EDOPBOT", theme.AccentMint, theme.BgElevated)
				})
				ui.Text("Solo / Bot Duel Studio").Style(
					s.FontSize(24),
					s.FontWeight(s.Bold),
					s.TextColor(theme.TextPrimary),
				)
				ui.Text("Practice combos, test hands, or play full MR5 duels against EdopBot running live on your machine.").Style(
					s.FontSize(13),
					s.TextColor(theme.TextMuted),
				)
			})

			// 2-Column Matchup Setup
			ui.Box().Style(
				s.Width(s.Fill),
				s.Columns(s.Repeat(2, s.Fr(1))),
				s.Gap(16),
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
						ui.Text("You (Player 1)").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.AccentFrost))
						pill(a.SetNickname.Get(), theme.TextPrimary, theme.BgElevated)
					})
					ui.Divider()
					fieldLabel("Your Deck")
					ui.Dynamic(func() {
						names := a.DeckNames.Get()
						if len(names) == 0 {
							names = []string{"(No decks)"}
						}
						ui.Select(a.SoloPlayerDeck, names).Style(s.Width(s.Fill))
					})
					fieldLabel("Turn Order")
					ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random (RPS)"}).Style(s.Width(s.Fill))
					fieldLabel("Starting LP")
					ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Width(s.Fill))
				})

				// Bot Opponent Side
				ui.Column().Style(
					s.Background(theme.BgSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.BorderSubtle),
					s.Radius(12),
					s.Padding(18, 20),
					s.Gap(12),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("EDOPBot (AI Opponent)").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.Purple))
						if a.DeckOpt.EdopBotExe != "" {
							pill("Bot Ready", theme.Green, theme.BgElevated)
						} else {
							pill("Sidecar Missing", theme.Red, theme.BgElevated)
						}
					})
					ui.Divider()
					fieldLabel("Bot Deck Source")
					ui.Select(a.SoloBotMode, []string{"Deck File", "AI Auto-Build"}).Style(s.Width(s.Fill))

					ui.Dynamic(func() {
						if a.SoloBotMode.Get() == "AI Auto-Build" {
							fieldLabel("Bot Archetype (Searchable)")
							arches := a.DeckAIArchetype.Get()
							ui.Combobox(a.SoloBotArchetype, arches).Placeholder("Type any archetype...").Style(s.Width(s.Fill))
						} else {
							fieldLabel("Bot Deck (.ydk)")
							names := a.DeckNames.Get()
							if len(names) == 0 {
								names = []string{"(No decks)"}
							}
							ui.Select(a.SoloBotDeck, names).Style(s.Width(s.Fill))
						}
					})

					fieldLabel("Rules / Format")
					ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md"}).Style(s.Width(s.Fill))
				})
			})

			// Launch Bar
			ui.Row().Style(
				s.Width(s.Fill),
				s.Background(theme.BgSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.BorderDefault),
				s.Radius(12),
				s.Padding(16, 20),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Local Native Duel").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
					ui.Dynamic(func() {
						ui.Text(a.SoloStatus.Get()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
					})
				})

				ui.PrimaryButton("Start Solo Duel").Style(
					s.Padding(11, 24),
					s.FontSize(14),
					s.FontWeight(s.Bold),
				).OnClick(func() {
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
					case "Random (RPS)":
						goMode = "rps"
					}
					a.LaunchDuel(DuelLaunchConfig{
						Mode:         "solo",
						Title:        "Solo Duel · " + pDeckName + " vs EDOPBot",
						PlayerName:   a.SetNickname.Get(),
						PlayerDeck:   pDeck,
						BotMode:      botMode,
						BotDeckPath:  botPath,
						BotArchetype: botArch,
						Format:       a.SoloFormat.Get(),
						StartLP:      lp,
						GoFirstMode:  goMode,
					})
				})
			})
		})
	})
}

func fieldLabel(text string) {
	ui.Text(text).Style(
		s.FontSize(11.5),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextSecondary),
	)
}
