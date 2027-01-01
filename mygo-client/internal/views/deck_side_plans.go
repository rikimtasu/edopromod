package views

import (
	"fmt"
	"slices"
	"strings"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openSidePlansModal() {
	a.SidePlanDraftName.Set("")
	a.SidePlanDraftGoFirst.Set(true)
	a.SidePlanDraftOut.Set(nil)
	a.SidePlanDraftIn.Set(nil)
	a.SidePlansOpen.Set(true)
}

func (a *App) renderSidePlansModal() {
	ui.Dialog(a.SidePlansOpen, func(panel ui.Element) {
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
			_ = a.SidePlansRev.Get()
			_ = a.DeckVersion.Get()
			d := a.CurrentDeck.Get()
			db := a.GetDB()
			deckName := ""
			if d != nil {
				deckName = d.Name
			}

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text(a.T("side.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
					ui.Text(a.Tf("side.subtitle_fmt", deckName)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					if d != nil && len(d.Side) > 0 {
						ui.PrimaryButton(a.T("side.auto_gen")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
							autoPlans := data.AutoGenerateSidePlans(d, db, data.LoadDeckRoles(a.Root, deckName))
							if len(autoPlans) == 0 {
								a.ShowToast("Need cards in both Main and Side Deck")
								return
							}
							st := data.LoadSidePlans(a.Root)
							// Refresh generated plans without touching the player's notes or plans.
							for _, old := range slices.Clone(st.PlansForDeck(deckName)) {
								if strings.HasPrefix(old.ID, "auto_vs_") || old.ID == "auto_go_first" || old.ID == "auto_go_second" {
									st.DeletePlan(deckName, old.ID)
								}
							}
							for _, pl := range autoPlans {
								st.UpsertPlan(deckName, pl)
							}
							if err := data.SaveSidePlans(a.Root, st); err != nil {
								a.ShowToast("Could not save side plans: " + err.Error())
								return
							}
							a.SidePlansRev.Set(a.SidePlansRev.Get() + 1)
							a.ShowToast(fmt.Sprintf("Generated %d Side Plan(s)", len(autoPlans)))
						})
					}
					ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeXS)).OnClick(func() {
						a.SidePlansOpen.Set(false)
					})
				})
			})

			if d == nil {
				ui.Text(a.T("side.load_first")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted))
				return
			}

			cardName := func(code uint32) string {
				if db != nil {
					if c := db.Cards[code]; c != nil && c.Name != "" {
						return c.Name
					}
				}
				return fmt.Sprintf("#%d", code)
			}

			store := data.LoadSidePlans(a.Root)
			plans := store.PlansForDeck(deckName)

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp3)).Children(func() {
					// Saved Plans List
					if len(plans) == 0 {
						ui.Text(a.T("side.empty")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
					} else {
						for _, pl := range plans {
							plan := pl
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
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.Text(plan.Name).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
										orderLbl := "Go 1st"
										orderCol := theme.StatusEmerald
										if !plan.GoFirst {
											orderLbl = "Go 2nd"
											orderCol = theme.CatPeach
										}
										ui.Box().Style(s.Padding(1, 6), s.Radius(4), s.Background(orderCol.Alpha(0.16))).Children(func() {
											ui.Text(orderLbl).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(orderCol))
										})
										ui.Text(fmt.Sprintf("%d-for-%d swap", len(plan.SideOut), len(plan.SideIn))).Style(s.FontSize(10), s.TextColor(theme.InkMuted))
									})
									ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
										ui.PrimaryButton(a.T("side.apply_swap")).Style(s.Padding(3, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.pushDeckUndo()
											n, err := data.ApplySidePlan(d, db, plan)
											if err != nil {
												a.ShowToast("Side swap failed: " + err.Error())
												return
											}
											a.DeckDirty.Set(true)
											a.DeckVersion.Set(a.DeckVersion.Get() + 1)
											a.Audio.PlaySFX(audio.SFXShuffle)
											a.ShowToast(fmt.Sprintf("Applied %s (%d cards swapped)", plan.Name, n))
										})
										ui.Button(a.T("common.delete")).Style(s.Padding(3, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
											store.DeletePlan(deckName, plan.ID)
											_ = data.SaveSidePlans(a.Root, store)
											a.SidePlansRev.Set(a.SidePlansRev.Get() + 1)
										})
									})
								})
								outNames := make([]string, 0, len(plan.SideOut))
								for _, c := range plan.SideOut {
									outNames = append(outNames, cardName(c))
								}
								inNames := make([]string, 0, len(plan.SideIn))
								for _, c := range plan.SideIn {
									inNames = append(inNames, cardName(c))
								}
								ui.Text("OUT: "+strings.Join(outNames, ", ")).Style(s.FontSize(10.5), s.TextColor(s.Hex("#E06666")))
								ui.Text("IN:  "+strings.Join(inNames, ", ")).Style(s.FontSize(10.5), s.TextColor(theme.StatusEmerald))
								if plan.Notes != "" {
									ui.Text(plan.Notes).Style(s.FontSize(10.5), s.TextColor(theme.InkMuted))
								}
							})
						}
					}

					// Create New Matchup Plan Builder
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(theme.Sp3),
						s.Gap(8),
					).Children(func() {
						ui.Text(a.T("side.new_plan")).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
							ui.TextInput(a.SidePlanDraftName).Placeholder(a.T("side.name_hint")).Style(s.Grow(1), s.MinWidth(180))
							go1 := a.SidePlanDraftGoFirst.Get()
							lbl := "Go 1st"
							if !go1 {
								lbl = "Go 2nd"
							}
							ui.Button(lbl).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
								a.SidePlanDraftGoFirst.Set(!go1)
							})
							outList := a.SidePlanDraftOut.Get()
							inList := a.SidePlanDraftIn.Get()
							ui.PrimaryButton(a.Tf("side.save_plan_fmt", len(outList), len(inList))).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
								if len(outList) == 0 || len(outList) != len(inList) {
									a.ShowToast("Select an equal number of Side-Out and Side-In cards first")
									return
								}
								name := strings.TrimSpace(a.SidePlanDraftName.Get())
								if name == "" {
									name = "Matchup Plan"
								}
								store.UpsertPlan(deckName, data.SideMatchupPlan{
									Name:    name,
									GoFirst: a.SidePlanDraftGoFirst.Get(),
									SideOut: append([]uint32(nil), outList...),
									SideIn:  append([]uint32(nil), inList...),
								})
								if err := data.SaveSidePlans(a.Root, store); err != nil {
									a.ShowToast("Save failed: " + err.Error())
									return
								}
								a.SidePlanDraftName.Set("")
								a.SidePlanDraftOut.Set(nil)
								a.SidePlanDraftIn.Set(nil)
								a.SidePlansRev.Set(a.SidePlansRev.Get() + 1)
								a.ShowToast("Saved side plan: " + name)
							})
						})

						// Unique Main/Extra cards -> click to add to Side Out
						outList := a.SidePlanDraftOut.Get()
						inList := a.SidePlanDraftIn.Get()
						ui.Text(fmt.Sprintf("Click Main/Extra cards to Side OUT (%d selected):", len(outList))).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#E06666")))
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
							seen := map[uint32]bool{}
							for _, code := range append(append([]uint32(nil), d.Main...), d.Extra...) {
								if seen[code] {
									continue
								}
								seen[code] = true
								c := code
								cnt := 0
								for _, oc := range outList {
									if oc == c {
										cnt++
									}
								}
								bg := theme.ColorSurface
								bc := theme.ColorBorder
								if cnt > 0 {
									bg = s.Hex("#3B1F24")
									bc = s.Hex("#E06666")
								}
								lbl := cardName(c)
								if cnt > 0 {
									lbl = fmt.Sprintf("-%dx %s", cnt, lbl)
								}
								ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(bg), s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer)).OnClick(func() {
									cur := append([]uint32(nil), a.SidePlanDraftOut.Get()...)
									cur = append(cur, c)
									a.SidePlanDraftOut.Set(cur)
								}).Children(func() {
									ui.Text(lbl).Style(s.FontSize(10), s.TextColor(theme.ColorInk))
								})
							}
						})

						// Unique Side cards -> click to add to Side In
						ui.Text(fmt.Sprintf("Click Side Deck cards to Side IN (%d selected):", len(inList))).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.StatusEmerald))
						if len(d.Side) == 0 {
							ui.Text("(Add cards to your Side Deck first)").Style(s.FontSize(10), s.TextColor(theme.InkMuted))
						} else {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
								seen := map[uint32]bool{}
								for _, code := range d.Side {
									if seen[code] {
										continue
									}
									seen[code] = true
									c := code
									cnt := 0
									for _, ic := range inList {
										if ic == c {
											cnt++
										}
									}
									bg := theme.ColorSurface
									bc := theme.ColorBorder
									if cnt > 0 {
										bg = s.Hex("#1E3A30")
										bc = theme.StatusEmerald
									}
									lbl := cardName(c)
									if cnt > 0 {
										lbl = fmt.Sprintf("+%dx %s", cnt, lbl)
									}
									ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(bg), s.BorderWidth(1), s.BorderColor(bc), s.Cursor(s.CursorPointer)).OnClick(func() {
										cur := append([]uint32(nil), a.SidePlanDraftIn.Get()...)
										cur = append(cur, c)
										a.SidePlanDraftIn.Set(cur)
									}).Children(func() {
										ui.Text(lbl).Style(s.FontSize(10), s.TextColor(theme.ColorInk))
									})
								}
							})
						}
						if len(outList) > 0 || len(inList) > 0 {
							ui.Button(a.T("side.clear_sel")).Style(s.Padding(2, 8), s.FontSize(10)).OnClick(func() {
								a.SidePlanDraftOut.Set(nil)
								a.SidePlanDraftIn.Set(nil)
							})
						}
					})
				})
			})
		})
	})
}
