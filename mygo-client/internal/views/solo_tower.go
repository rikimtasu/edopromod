package views

import (
	"fmt"
	"path/filepath"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderPvETower() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			isZH := i18n.NormalizeCode(a.SetUILang.Get()) == "zh"
			compact := a.isCompact()
			pad := theme.Sp4
			if compact {
				pad = theme.Sp3
			}
			progPtr := a.TowerProgress.Get()
			var prog data.PvETowerProgress
			if progPtr != nil {
				prog = *progPtr
			}
			floors := data.DefaultPvETowerFloors()
			clearedCount := 0
			for _, f := range floors {
				if prog.ClearedFloors[f.Floor] {
					clearedCount++
				}
			}

			ui.Box().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(pad)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3), s.MaxWidth(1080)).Children(func() {
					// Tower Header Banner
					ui.Row().Style(
						s.Width(s.Fill),
						ui.GradientFill(&theme.HeroCardGradient),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(12),
						s.Padding(theme.Sp4, theme.Sp5),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Wrap(true),
						s.Gap(theme.Sp3),
						s.Shadow(theme.SoftCardShadow),
					).Children(func() {
						ui.Column().Style(s.Gap(4)).Children(func() {
							towerTitle := "PvE Tower"
							if isZH {
								towerTitle = "PvE 主题爬塔"
							}
							ui.Text(towerTitle).Style(s.FontSize(theme.TypeXL), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							ui.Text(fmt.Sprintf("Cleared %d / %d floors · Highest Floor: %d · Total Wins: %d", clearedCount, len(floors), prog.HighestCleared, prog.TotalWins)).Style(
								s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary),
							)
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
							deckName := a.SoloPlayerDeck.Get()
							if deckName == "" {
								deckName = a.SelectedDeck.Get()
							}
							if deckName == "" {
								deckName = "(Default Deck)"
							}
							ui.Box().Style(
								s.Padding(4, 10),
								s.Radius(6),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1),
								s.BorderColor(theme.ColorBorder),
							).Children(func() {
								ui.Text("Deck: "+deckName).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
							})
							ui.Button("Reset Progress").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
								if err := data.ResetPvETowerProgress(a.Root); err == nil {
									p := data.LoadPvETowerProgress(a.Root)
									a.TowerProgress.Set(&p)
									a.ShowToast("PvE Tower progress reset")
								}
							})
						})
					})

					// Floor Cards Grid
					cols := 2
					if compact {
						cols = 1
					}
					ui.Box().Style(
						s.Width(s.Fill),
						s.Columns(s.Repeat(cols, s.Fr(1))),
						s.Gap(theme.Sp3),
					).Children(func() {
						for _, fl := range floors {
							floor := fl
							cleared := prog.ClearedFloors[floor.Floor]
							unlocked := floor.Floor == 1 || prog.ClearedFloors[floor.Floor-1] || cleared

							borderCol := theme.ColorBorder
							badgeCol := theme.InkMuted
							badgeBg := theme.ColorCanvas
							statusLbl := "Locked"
							if cleared {
								borderCol = theme.StatusEmerald
								badgeCol = theme.StatusEmerald
								badgeBg = theme.StatusEmerald.Alpha(0.14)
								statusLbl = "Cleared ✓"
							} else if unlocked {
								borderCol = theme.ColorAccent
								badgeCol = theme.ColorAccent
								badgeBg = theme.AccentSubtle
								statusLbl = "Unlocked"
							}

							ui.Column().Style(
								s.Width(s.Fill),
								s.Background(theme.ColorSurface),
								s.BorderWidth(1),
								s.BorderColor(borderCol),
								s.Radius(8),
								s.Padding(theme.Sp3),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
										ui.Box().Style(
											s.Padding(2, 7),
											s.Radius(4),
											s.Background(badgeBg),
										).Children(func() {
											ui.Text(fmt.Sprintf("F%d", floor.Floor)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(badgeCol))
										})
										floorTitle := floor.Title
										if isZH && floor.TitleCN != "" {
											floorTitle = floor.TitleCN
										}
										ui.Text(floorTitle).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
									})
									ui.Text(statusLbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(badgeCol))
								})

								floorSub := floor.Theme
								if isZH && floor.TitleCN != "" {
									floorSub = floor.Title + " · " + floor.Theme
								}
								ui.Text(floorSub).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
								ui.Text(floor.Description).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))

								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2)).Children(func() {
									modeTag := floor.Tier
									if floor.CasualTrim {
										modeTag += " · Trimmed Staples"
									}
									ui.Text(fmt.Sprintf("%s · %dms", modeTag, floor.ThinkMs)).Style(
										s.FontSize(10.5), s.TextColor(theme.InkMuted),
									)
									if unlocked {
										btnLbl := "Challenge"
										if cleared {
											btnLbl = "Rematch"
										}
										ui.PrimaryButton(btnLbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.launchPvETowerFloor(floor)
										})
									} else {
										ui.Button("Locked").Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.ShowToast(fmt.Sprintf("Clear Floor %d first to unlock Floor %d", floor.Floor-1, floor.Floor))
										})
									}
								})
							})
						}
					})
				})
			})
		})
	})
}

func (a *App) launchPvETowerFloor(floor data.PvETowerFloor) {
	pDeckName := a.SoloPlayerDeck.Get()
	if pDeckName == "" {
		pDeckName = a.SelectedDeck.Get()
	}
	var pDeck *data.Deck
	if pDeckName != "" {
		if d, err := data.LoadDeck(filepath.Join(data.DeckDir(a.Root), pDeckName+".ydk")); err == nil {
			pDeck = d
		}
	}
	if pDeck == nil {
		if cur := a.CurrentDeck.Get(); cur != nil && len(cur.Main) > 0 {
			pDeck = cur
			pDeckName = cur.Name
		}
	}
	if pDeck == nil {
		a.ShowToast("Select a player deck first in Bot Duel or Deck Studio")
		return
	}

	coreKind := duel.CoreEDOPro
	if strings.HasPrefix(a.SoloCore.Get(), "Fluorohydride") {
		coreKind = duel.CoreYGOPro
	}

	goMode := "first"
	if floor.GoSecond {
		goMode = "first" // player goes first while boss plays going-2nd OTK
	}
	a.LaunchDuel(DuelLaunchConfig{
		Mode:         "solo",
		Title:        fmt.Sprintf("Tower F%d · %s", floor.Floor, floor.Title),
		PlayerName:   a.SetNickname.Get(),
		PlayerDeck:   pDeck,
		BotMode:      "archetype",
		BotArchetype: floor.Archetype,
		BotEngine:    "edopbot",
		BotThinkMs:   floor.ThinkMs,
		Format:       a.SoloFormat.Get(),
		StartLP:      8000,
		GoFirstMode:  goMode,
		NoShuffle:    a.SetNoShuffle.Get(),
		Core:         coreKind,
		CasualAI:     floor.CasualTrim,
		TowerFloor:   floor.Floor,
	})
}
