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
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(24),
	).Children(func() {
		ui.Column().Style(
			s.Width(540),
			s.Background(theme.BgGlassDeep),
			s.BorderWidth(1),
			s.BorderColor(theme.BorderGold),
			s.Radius(10),
			s.Padding(24),
			s.Gap(14),
		).Children(func() {
			formRow("Your Deck", func() {
				ui.Dynamic(func() {
					names := a.DeckNames.Get()
					if len(names) == 0 {
						names = []string{"(No decks)"}
					}
					ui.Select(a.SoloPlayerDeck, names).Style(s.Width(320))
				})
			})
			formRow("Bot Source", func() {
				ui.Select(a.SoloBotMode, []string{"Deck File", "AI Auto-Build"}).Style(s.Width(320))
			})
			ui.Dynamic(func() {
				if a.SoloBotMode.Get() == "AI Auto-Build" {
					formRow("Bot Archetype", func() {
						ui.Combobox(a.SoloBotArchetype, a.DeckAIArchetype.Get()).Placeholder("Archetype...").Style(s.Width(320))
					})
				} else {
					formRow("Bot Deck", func() {
						names := a.DeckNames.Get()
						if len(names) == 0 {
							names = []string{"(No decks)"}
						}
						ui.Select(a.SoloBotDeck, names).Style(s.Width(320))
					})
				}
			})
			formRow("Format & Order", func() {
				ui.Row().Style(s.Width(320), s.Gap(8)).Children(func() {
					ui.Select(a.SoloFormat, []string{"ocg", "tcg", "md"}).Style(s.Grow(1), s.MinWidth(0))
					ui.Select(a.SoloTurnOrder, []string{"Go First", "Go Second", "Random"}).Style(s.Grow(1), s.MinWidth(0))
				})
			})
			formRow("Starting LP", func() {
				ui.Select(a.SoloStartLP, []string{"8000", "4000", "16000"}).Style(s.Width(320))
			})

			ui.Box().Style(s.Height(4))

			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("Start Duel").Style(s.Padding(9, 24), s.FontWeight(s.Semibold)).OnClick(func() {
					a.startSoloDuel()
				})
			})

			ui.Dynamic(func() {
				if msg := a.SoloStatus.Get(); msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(theme.Red))
				}
			})
		})
	})
}

func formRow(label string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(theme.BorderSubtle),
		s.Padding(0, 0, 12, 0),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(theme.TextSecondary))
		control()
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
