package views

import (
	"fmt"
	"path/filepath"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) renderPvETower() {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			langCode := i18n.NormalizeCode(a.SetUILang.Get())
			isZH := langCode == "zh"
			isJA := langCode == "ja"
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
							ui.Text(a.T("solo.tower_title")).Style(s.FontSize(theme.TypeXL), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
							ui.Text(a.Tf("solo.tower_progress", clearedCount, len(floors), prog.HighestCleared, prog.TotalWins)).Style(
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
								ui.Text(a.Tf("solo.tower_deck_fmt", deckName)).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))
							})
							ui.Button(a.T("solo.tower_reset")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
								if err := data.ResetPvETowerProgress(a.Root); err == nil {
									p := data.LoadPvETowerProgress(a.Root)
									a.TowerProgress.Set(&p)
									a.ShowToast(a.T("solo.tower_reset_toast"))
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
							statusLbl := a.T("solo.tower_locked")
							if cleared {
								borderCol = theme.StatusEmerald
								badgeCol = theme.StatusEmerald
								badgeBg = theme.StatusEmerald.Alpha(0.14)
								statusLbl = a.T("solo.tower_cleared")
							} else if unlocked {
								borderCol = theme.ColorAccent
								badgeCol = theme.ColorAccent
								badgeBg = theme.AccentSubtle
								statusLbl = a.T("solo.tower_unlocked")
							}

							tierCol := theme.StatusEmerald
							tierLbl := a.T("solo.tower_tier_casual")
							switch floor.Tier {
							case "Standard":
								tierCol = theme.DuelCyan
								tierLbl = a.T("solo.tower_tier_standard")
							case "Strong":
								tierCol = theme.MillenniumGoldBright
								tierLbl = a.T("solo.tower_tier_strong")
							case "Boss":
								tierCol = theme.DuelCrimson
								tierLbl = a.T("solo.tower_tier_boss")
							}

							orderLbl := a.T("solo.tower_order_first")
							if floor.GoSecond {
								orderLbl = a.T("solo.tower_order_breaker")
							} else if floor.EffectiveGoFirstMode() == "rps" {
								orderLbl = a.T("solo.tower_order_rps")
							} else if floor.EffectiveGoFirstMode() == "second" {
								orderLbl = a.T("solo.tower_order_boss_first")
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
										} else if isJA && floor.TitleJA != "" {
											floorTitle = floor.TitleJA
										}
										ui.Text(floorTitle).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
									})
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										if best := prog.BestTurns[floor.Floor]; best > 0 {
											ui.Text(a.Tf("solo.tower_best_turns", best)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.StatusEmerald))
										}
										ui.Text(statusLbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(badgeCol))
									})
								})

								floorSub := floor.Theme
								if floor.StyleTag != "" {
									floorSub += " · " + floor.StyleTag
								}
								if isZH && floor.TitleCN != "" {
									floorSub = floor.Title + " · " + floorSub
								} else if isJA && floor.TitleJA != "" {
									floorSub = floor.Title + " · " + floorSub
								}
								ui.Text(floorSub).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent))

								floorDesc := floor.Description
								if isZH && floor.DescriptionCN != "" {
									floorDesc = floor.DescriptionCN
								} else if isJA && floor.DescriptionJA != "" {
									floorDesc = floor.DescriptionJA
								}
								ui.Text(floorDesc).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))

								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Wrap(true), s.Gap(5)).Children(func() {
										ui.Box().Style(
											s.Padding(1, 6),
											s.Radius(4),
											s.Background(tierCol.Alpha(0.14)),
										).Children(func() {
											ui.Text(tierLbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(tierCol))
										})
										meta := fmt.Sprintf("%s · %dms", orderLbl, floor.ThinkMs)
										if floor.CasualTrim {
											meta = a.T("solo.tower_trimmed") + " · " + meta
										}
										ui.Text(meta).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
									})
									if unlocked {
										btnLbl := a.T("solo.tower_challenge")
										if cleared {
											btnLbl = a.T("solo.tower_rematch")
										}
										ui.PrimaryButton(btnLbl).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.launchPvETowerFloor(floor)
										})
									} else {
										ui.Button(a.T("solo.tower_locked")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.ShowToast(a.Tf("solo.tower_unlock_hint", floor.Floor-1, floor.Floor))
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
		}
	}
	if pDeck == nil {
		a.ShowToast("Select a player deck first in Bot Duel or Deck Studio")
		return
	}

	coreKind := a.soloCoreKind()
	towerFmt := a.SoloFormat.Get()
	if towerFmt == "goat" || towerFmt == "edison" || towerFmt == "rush" || towerFmt == "" {
		towerFmt = "ocg"
	}
	db := a.GetDBForProfile(coreKind.DBProfile())
	if db == nil {
		db = a.GetDB()
	}
	if err := data.ValidateDeckFormatMatch("Player", pDeck, db, towerFmt); err != nil {
		a.ShowToast(err.Error())
		return
	}

	a.LaunchDuel(DuelLaunchConfig{
		Mode:         "solo",
		Title:        fmt.Sprintf("Tower F%d · %s", floor.Floor, floor.Title),
		PlayerName:   a.SetNickname.Get(),
		PlayerDeck:   pDeck,
		BotMode:      "autobuild",
		BotArchetype: floor.Archetype,
		BotEngine:    "edopbot",
		BotThinkMs:   floor.ThinkMs,
		Format:       towerFmt,
		StartLP:      8000,
		GoFirstMode:  floor.EffectiveGoFirstMode(),
		NoShuffle:    a.SetNoShuffle.Get(),
		Core:         coreKind,
		CasualAI:     floor.CasualTrim,
		TowerFloor:   floor.Floor,
	})
}
