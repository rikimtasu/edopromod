package views

import (
	"fmt"
	"strings"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// saveCurrentDuelAsComboGuide captures the current duel/Pass-Only Wall combo sequence
// and attaches it to the active deck's Combo Guides list.
func (dc *DuelController) saveCurrentDuelAsComboGuide() {
	if dc == nil || dc.Session == nil || dc.Session.State == nil || dc.App == nil {
		return
	}
	sess := dc.Session
	st := sess.State
	deckName := ""
	if dc.LastConfig.PlayerDeck != nil && dc.LastConfig.PlayerDeck.Name != "" {
		deckName = dc.LastConfig.PlayerDeck.Name
	} else if d := dc.App.CurrentDeck.Get(); d != nil && d.Name != "" {
		deckName = d.Name
	}
	if deckName == "" {
		deckName = "General"
	}

	pkts, _ := sess.ReplayPacketsSnapshot()
	turns := duel.BuildReplayComboRoadmap(pkts, st.DB)
	var steps []data.ComboGuideStep
	for _, tr := range turns {
		for _, step := range tr.Steps {
			steps = append(steps, data.ComboGuideStep{
				Turn:      step.Turn,
				Player:    step.Player,
				Phase:     step.Phase,
				Kind:      step.Kind,
				CardCode:  step.CardCode,
				CardName:  step.CardName,
				ChainLink: step.ChainLink,
				Amount:    step.Amount,
			})
		}
	}

	// Capture current player field monsters & S/T as Endboard snapshot.
	var endboard []uint32
	for _, m := range st.MZone[0] {
		if m != nil && m.Code != 0 {
			endboard = append(endboard, m.Code)
		}
	}
	for _, sz := range st.SZone[0] {
		if sz != nil && sz.Code != 0 {
			endboard = append(endboard, sz.Code)
		}
	}
	startHand := append([]uint32(nil), dc.LastConfig.PlayerStartingHand...)
	if len(startHand) == 0 {
		for _, hc := range st.Hand[0] {
			if hc != nil && hc.Code != 0 {
				startHand = append(startHand, hc.Code)
			}
		}
	}

	title := fmt.Sprintf("Turn %d Combo (%d steps) · %s", st.Turn, len(steps), time.Now().Format("15:04"))
	store := data.LoadComboGuides(dc.App.Root)
	store.AddGuide(data.DeckComboGuide{
		DeckName:     deckName,
		Title:        title,
		StartingHand: startHand,
		Endboard:     endboard,
		Steps:        steps,
	})
	if err := data.SaveComboGuides(dc.App.Root, store); err != nil {
		dc.App.ShowToast("Save Combo Guide failed: " + err.Error())
		return
	}
	dc.App.ComboGuidesRev.Set(dc.App.ComboGuidesRev.Get() + 1)
	dc.App.ShowToast("Saved Combo Guide to " + deckName)
}

func (a *App) renderComboGuidesModal() {
	ui.Dialog(a.ComboGuidesOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(680),
			s.MaxHeight(640),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.AccentBorder),
			s.Radius(8),
			s.Padding(18),
			s.Gap(12),
		)

		ui.Dynamic(func() {
			_ = a.ComboGuidesRev.Get()
			d := a.CurrentDeck.Get()
			db := a.GetDB()
			deckName := ""
			if d != nil {
				deckName = d.Name
			}

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("Deck Combo Guides").Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text("Record lines in Pass-Only Wall or Hand Test using 'Save Combo'").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					if d != nil {
						ui.PrimaryButton("Open Pass-Only Wall").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
							a.ComboGuidesOpen.Set(false)
							a.LaunchDuel(DuelLaunchConfig{
								Mode:         "solo",
								Title:        d.Name + " · Pass-Only Wall",
								PlayerName:   a.SetNickname.Get(),
								PlayerDeck:   d,
								BotMode:      "deck",
								BotEngine:    "builtin",
								Format:       a.SoloFormat.Get(),
								StartLP:      8000,
								GoFirstMode:  "first",
								NoShuffle:    a.SetNoShuffle.Get(),
								PassOnlyWall: true,
							})
						})
					}
					ui.Button("Close").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.ComboGuidesOpen.Set(false)
					})
				})
			})

			cardName := func(code uint32) string {
				if db != nil {
					if c := db.Cards[code]; c != nil && c.Name != "" {
						return c.Name
					}
				}
				return fmt.Sprintf("#%d", code)
			}

			store := data.LoadComboGuides(a.Root)
			guides := store.GuidesForDeck(deckName)
			if len(guides) == 0 {
				ui.Text("No combo guides recorded for this deck yet. Click 'Open Pass-Only Wall', play out a combo, and press 'Save Combo' in the duel bar.").Style(
					s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted),
				)
				return
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
					for _, gd := range guides {
						guide := gd
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(theme.Sp3),
							s.Gap(6),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
								ui.Column().Style(s.Gap(2)).Children(func() {
									ui.Text(guide.Title).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
									ui.Text(guide.CreatedAt).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
								})
								ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
									if d != nil {
										ui.PrimaryButton("Practice Line").Style(s.Padding(3, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.ComboGuidesOpen.Set(false)
											a.LaunchDuel(DuelLaunchConfig{
												Mode:               "solo",
												Title:              d.Name + " · " + guide.Title,
												PlayerName:         a.SetNickname.Get(),
												PlayerDeck:         d,
												BotMode:            "deck",
												BotEngine:          "builtin",
												Format:             a.SoloFormat.Get(),
												StartLP:            8000,
												GoFirstMode:        "first",
												NoShuffle:          a.SetNoShuffle.Get(),
												PlayerStartingHand: filterHandForDeck(d, guide.StartingHand),
												PassOnlyWall:       true,
											})
										})
									}
									ui.Button("Delete").Style(s.Padding(3, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
										store.DeleteGuide(deckName, guide.ID)
										_ = data.SaveComboGuides(a.Root, store)
										a.ComboGuidesRev.Set(a.ComboGuidesRev.Get() + 1)
									})
								})
							})

							if len(guide.Endboard) > 0 {
								names := make([]string, 0, len(guide.Endboard))
								for _, c := range guide.Endboard {
									names = append(names, cardName(c))
								}
								ui.Text("Endboard: "+strings.Join(names, " · ")).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.StatusEmerald))
							}

							if len(guide.Steps) > 0 {
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
									for _, st := range guide.Steps {
										tagCol := theme.ColorAccent
										switch st.Kind {
										case "spsummon", "summon":
											tagCol = theme.CatBlue
										case "activate":
											tagCol = theme.CatMauve
										case "damage":
											tagCol = theme.CatRed
										}
										lbl := st.CardName
										if lbl == "" && st.Amount > 0 {
											lbl = fmt.Sprintf("-%d LP", st.Amount)
										}
										if st.Kind != "" {
											lbl = fmt.Sprintf("[%s] %s", strings.ToUpper(st.Kind), lbl)
										}
										ui.Box().Style(
											s.Padding(2, 6), s.Radius(4),
											s.Background(theme.ColorSurface),
											s.BorderWidth(1), s.BorderColor(tagCol.Alpha(0.6)),
										).Children(func() {
											ui.Text(lbl).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(tagCol))
										})
									}
								})
							}
						})
					}
				})
			})
		})
	})
}
