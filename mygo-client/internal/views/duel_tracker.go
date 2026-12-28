package views

import (
	"fmt"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// renderDeckTrackerTab renders the expanded live 记牌器 HUD inside the Duel side rail:
// live Main/Extra remaining counts, category draw odds, OCG OPT/Lock badges,
// Per-Card Self-Chain Blacklist (SC) & Mute (M) toggles, and Opponent-Seen zone breakdowns.
func (dc *DuelController) renderDeckTrackerTab(st *duel.DuelState) {
	var startMain, startExtra []uint32
	if dc.Session != nil && dc.Session.ActiveDeck != nil {
		startMain = dc.Session.ActiveDeck.Main
		startExtra = dc.Session.ActiveDeck.Extra
	}
	db := dc.App.GetDB()
	snap := duel.ComputeDeckTrackerFull(st, startMain, startExtra, db)

	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(6), s.MinHeight(0)).Children(func() {
		// Active Turn Locks & OPT summary strip (when any lock is active)
		if len(snap.ActiveLocks) > 0 {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Wrap(true),
				s.Gap(4),
				s.Padding(4, 6),
				s.Background(s.Hex("#3B242A")),
				s.BorderWidth(1),
				s.BorderColor(s.Hex("#BF616A")),
				s.Radius(4),
				s.Shrink(0),
			).Children(func() {
				for _, lk := range snap.ActiveLocks {
					who := "YOU"
					col := s.Hex("#EBCB8B")
					if lk.Player != 0 {
						who = "OPP"
						col = s.Hex("#E06666")
					}
					ui.Box().Style(
						s.Padding(1, 5),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(col.Alpha(0.7)),
						s.Radius(3),
					).Children(func() {
						ui.Text(fmt.Sprintf("%s · %s", who, lk.Label)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(col))
					})
				}
			})
		}

		// Live Next-Draw Category Odds strip (Monster / Spell / Trap / HT)
		if snap.RemainingTotal > 0 {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(3, 6),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Radius(4),
				s.Justify(s.SpaceBetween),
				s.Align(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Text(fmt.Sprintf("M %.0f%%", snap.MonsterProb*100)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#D98C3F")))
				ui.Text(fmt.Sprintf("S %.0f%%", snap.SpellProb*100)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#3FA982")))
				ui.Text(fmt.Sprintf("T %.0f%%", snap.TrapProb*100)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#C85A8E")))
				ui.Text(fmt.Sprintf("HT %.0f%%", snap.HandTrapProb*100)).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#88C0D0")))
			})
		}

		// 3-tab switcher: My Deck (N) | Extra (E) | Opp Seen (M)
		curSub := dc.TrackerTab.Get()
		ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Shrink(0)).Children(func() {
			for _, sub := range []struct {
				id, label string
			}{
				{"my", fmt.Sprintf("Deck (%d)", snap.RemainingTotal)},
				{"extra", fmt.Sprintf("ED (%d)", snap.ExtraRemaining)},
				{"opp", fmt.Sprintf("Opp (%d)", snap.OpponentTotal)},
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
					s.Padding(3, 4),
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
					ui.Text(item.label).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(fg), s.SingleLine(true))
				})
			}
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				if curSub == "opp" {
					// Opponent live zone summary bar
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(3, 6),
						s.Background(theme.ColorSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(4),
						s.Justify(s.SpaceBetween),
					).Children(func() {
						ui.Text(fmt.Sprintf("H:%d", snap.OppHandCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
						ui.Text(fmt.Sprintf("D:%d", snap.OppDeckCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
						ui.Text(fmt.Sprintf("ED:%d", snap.OppExtraCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
						ui.Text(fmt.Sprintf("GY:%d", snap.OppGYCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
						ui.Text(fmt.Sprintf("RM:%d", snap.OppBanishedCount)).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
					})
					if len(snap.OpponentCards) == 0 {
						ui.Text(dc.App.T("duel.tracker_no_opp")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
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
							s.Gap(5),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dc.SelectedCard.Set(&duel.FieldCard{Code: item.CardID})
						}).Children(func() {
							ui.Text(fmt.Sprintf("x%d", item.Seen)).Style(s.Width(18), s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E07A5F")), s.Shrink(0))
							ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(theme.ColorInk), s.SingleLine(true))
							if item.OPTKind != "" {
								optCol := theme.InkMuted
								if item.UsedThisTurn > 0 {
									optCol = s.Hex("#EBCB8B")
								}
								ui.Text(item.OPTKind).Style(s.FontSize(8.5), s.FontWeight(s.Bold), s.TextColor(optCol), s.Shrink(0))
							}
							zoneTxt := item.ZoneBreakdown
							if zoneTxt == "" {
								zoneTxt = item.Zone
							}
							ui.Text(zoneTxt).Style(s.FontSize(9), s.TextColor(theme.InkMuted), s.Shrink(0))
						})
					}
					return
				}

				if curSub == "extra" {
					if len(snap.ExtraCards) == 0 {
						ui.Text(dc.App.T("duel.tracker_no_extra")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
						return
					}
					for _, row := range snap.ExtraCards {
						dc.renderTrackerCardRow(st, row, false)
					}
					return
				}

				// My Remaining Main Deck
				if len(snap.MyCards) == 0 {
					ui.Text(dc.App.T("duel.tracker_unavailable")).Style(s.FontSize(11), s.TextColor(theme.TextDim))
					return
				}
				for _, row := range snap.MyCards {
					dc.renderTrackerCardRow(st, row, true)
				}
			})
		})
	})
}

func (dc *DuelController) renderTrackerCardRow(st *duel.DuelState, item duel.TrackedDeckCard, showProb bool) {
	nameCol := theme.ColorInk
	countCol := theme.ColorAccent
	bg := theme.ColorCanvas
	if item.Depleted {
		nameCol = theme.TextDim
		countCol = theme.TextDim
		bg = theme.ColorCanvas.Alpha(0.45)
	}
	usedCnt := item.UsedThisTurn
	muted := st.MutedPromptCodes[item.CardID]
	selfChainBlocked := st.SelfChainBlacklist[item.CardID]

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(4, 6),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(4),
		s.Align(s.Center),
		s.Gap(4),
		s.Cursor(s.CursorPointer),
	).OnClick(func() {
		dc.SelectedCard.Set(&duel.FieldCard{Code: item.CardID})
	}).Children(func() {
		ui.Text(fmt.Sprintf("%d/%d", item.Remaining, item.StartCopies)).Style(s.Width(22), s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(countCol), s.Shrink(0))
		ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(nameCol), s.SingleLine(true))
		// OCG OPT Badge (HOPT / SOPT / OPD) + Used indicator
		if item.OPTKind != "" || usedCnt > 0 {
			lbl := item.OPTKind
			col := theme.InkMuted
			if usedCnt > 0 {
				if lbl != "" {
					lbl = fmt.Sprintf("%s✓", lbl)
				} else {
					lbl = fmt.Sprintf("U%d", usedCnt)
				}
				col = s.Hex("#EBCB8B")
			}
			ui.Box().Style(
				s.Padding(1, 3),
				s.BorderWidth(1),
				s.BorderColor(col.Alpha(0.6)),
				s.Radius(3),
				s.Shrink(0),
			).Children(func() {
				ui.Text(lbl).Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(col))
			})
		}
		// Self-Chain Blacklist toggle ("SC")
		scCol := theme.TextDim
		if selfChainBlocked {
			scCol = theme.CatPeach
		}
		ui.Box().Tooltip("Self-Chain Blacklist: auto-pass chaining this card to your own effects").Style(
			s.Padding(1, 3),
			s.BorderWidth(1),
			s.BorderColor(scCol.Alpha(0.6)),
			s.Radius(3),
			s.Cursor(s.CursorPointer),
			s.Shrink(0),
		).OnClick(func() {
			dc.toggleSelfChainBlacklist(st, item.CardID)
		}).Children(func() {
			ui.Text("SC").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(scCol))
		})
		// Per-turn prompt mute toggle ("M")
		muteCol := theme.TextDim
		if muted {
			muteCol = theme.DuelCrimson
		}
		ui.Box().Tooltip("Mute Card: auto-decline optional prompts for this card for the rest of this turn").Style(
			s.Padding(1, 3),
			s.BorderWidth(1),
			s.BorderColor(muteCol.Alpha(0.6)),
			s.Radius(3),
			s.Cursor(s.CursorPointer),
			s.Shrink(0),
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
			ui.Text("M").Style(s.FontSize(8), s.FontWeight(s.Bold), s.TextColor(muteCol))
		})
		if showProb {
			if !item.Depleted {
				ui.Text(fmt.Sprintf("%4.1f%%", item.DrawProb*100)).Style(s.Width(36), s.FontSize(9.5), s.FontWeight(s.Semibold), s.Font(theme.UIFontMono), s.TextColor(psctEffColor), s.Shrink(0))
			} else {
				ui.Text("—").Style(s.Width(36), s.FontSize(9.5), s.TextColor(theme.TextDim), s.Shrink(0))
			}
		}
	})
}

func (dc *DuelController) toggleSelfChainBlacklist(st *duel.DuelState, code uint32) {
	if st == nil || code == 0 {
		return
	}
	if st.SelfChainBlacklist == nil {
		st.SelfChainBlacklist = make(map[uint32]bool)
	}
	if st.SelfChainBlacklist[code] {
		delete(st.SelfChainBlacklist, code)
	} else {
		st.SelfChainBlacklist[code] = true
	}
	if dc.App != nil && dc.App.SetSelfChainBlacklist != nil {
		codes := make([]uint32, 0, len(st.SelfChainBlacklist))
		for c, on := range st.SelfChainBlacklist {
			if on {
				codes = append(codes, c)
			}
		}
		dc.App.SetSelfChainBlacklist.Set(codes)
		if dc.App.Config != nil {
			dc.App.Config.SelfChainBlacklist = codes
			_ = dc.App.Config.Save()
		}
	}
	dc.bump()
}
