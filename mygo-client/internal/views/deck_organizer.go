package views

import (
	"fmt"
	"path/filepath"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) openDeckOrganizer() {
	cur := a.SelectedDeck.Get()
	if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
		cur = d.Name
	}
	if cur != "" {
		a.DeckOrgEditDeck.Set(cur)
	}
	a.DeckOrgOpen.Set(true)
}

func (a *App) saveDeckOrganizer(org *data.DeckOrganizer) {
	_ = data.SaveDeckOrganizer(a.Root, org)
	a.DeckOrganizer.Set(org)
}

// renderDeckMetaStrip renders a compact folder/tag/pin bar for the active deck inside the Deck Editor toolbar.
func (a *App) renderDeckMetaStrip() {
	ui.Dynamic(func() {
		org := a.DeckOrganizer.Get()
		if org == nil {
			return
		}
		deckName := a.SelectedDeck.Get()
		if d := a.CurrentDeck.Get(); d != nil && d.Name != "" {
			deckName = d.Name
		}
		if deckName == "" {
			return
		}
		meta := org.GetMeta(deckName)

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
			// Pin toggle chip
			pinIcon := "☆"
			pinFG := theme.InkMuted
			pinBC := theme.ColorBorder
			pinBG := theme.ColorCanvas
			if meta.Pinned {
				pinIcon = "★"
				pinFG = theme.ColorAccent
				pinBC = theme.ColorAccent
				pinBG = theme.AccentSubtle
			}
			ui.Box().Style(
				s.Padding(2, 6),
				s.Radius(4),
				s.Background(pinBG),
				s.BorderWidth(1),
				s.BorderColor(pinBC),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				org.TogglePin(deckName)
				a.saveDeckOrganizer(org)
			}).Children(func() {
				ui.Text(pinIcon).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(pinFG))
			})

			// Folder pill
			folderLabel := a.T("org.unfiled")
			folderFG := theme.InkMuted
			folderBC := theme.ColorBorder
			if meta.Folder != "" {
				folderLabel = meta.Folder
				folderFG = s.Hex("#5B9BD5")
				folderBC = s.Hex("#5B9BD5")
			}
			ui.Box().Style(
				s.Padding(2, 7),
				s.Radius(4),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(folderBC),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				a.openDeckOrganizer()
			}).Children(func() {
				ui.Text(a.T("org.folder_prefix")+" "+folderLabel).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(folderFG))
			})

			// Tag pills
			for _, t := range meta.Tags {
				tag := t
				ui.Box().Style(
					s.Padding(2, 7),
					s.Radius(4),
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(s.Hex("#3FA982")),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					a.openDeckOrganizer()
				}).Children(func() {
					ui.Text("#"+tag).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
				})
			}

			// Key card chip (when set for this deck)
			if meta.KeyCard != 0 {
				keyID := meta.KeyCard
				keyName := fmt.Sprintf("#%d", keyID)
				if db := a.GetDB(); db != nil {
					if c := db.Cards[keyID]; c != nil && c.Name != "" {
						keyName = c.Name
					}
				}
				ui.Box().Style(
					s.Padding(2, 7),
					s.Radius(4),
					s.Background(theme.AccentSubtle),
					s.BorderWidth(1),
					s.BorderColor(theme.AccentBorder),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if db := a.GetDB(); db != nil {
						if c := db.Cards[keyID]; c != nil {
							a.InspectedCard.Set(c)
						}
					}
				}).Children(func() {
					ui.Text("◆ "+keyName).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.ColorAccent), s.MaxWidth(180), s.SingleLine(true))
				})
			}

			// Per-Deck Turn Order Default ("Ask" -> "Go 1st" -> "Go 2nd")
			goPref := data.NormalizeGoFirstPref(meta.GoFirstPref)
			goLbl := "Going: " + data.GoFirstPrefLabel(goPref)
			goFG := theme.InkMuted
			goBC := theme.ColorBorder
			goBG := theme.ColorCanvas
			if goPref == "first" {
				goFG = theme.StatusEmerald
				goBC = theme.StatusEmerald
				goBG = theme.StatusEmerald.Alpha(0.12)
			} else if goPref == "second" {
				goFG = s.Hex("#F59E0B")
				goBC = s.Hex("#F59E0B")
				goBG = s.Hex("#F59E0B").Alpha(0.12)
			}
			ui.Box().Style(
				s.Padding(2, 7),
				s.Radius(4),
				s.Background(goBG),
				s.BorderWidth(1),
				s.BorderColor(goBC),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				next := org.CycleGoFirstPref(deckName)
				a.saveDeckOrganizer(org)
				a.ShowToast("Deck default turn order: " + data.GoFirstPrefLabel(next))
			}).Children(func() {
				ui.Text(goLbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(goFG))
			})

			// Custom Boss BGM chip (when configured for this deck)
			if meta.BossCardCode != 0 && meta.BossBGMPath != "" {
				bossName := fmt.Sprintf("#%d", meta.BossCardCode)
				if db := a.GetDB(); db != nil {
					if c := db.Cards[meta.BossCardCode]; c != nil && c.Name != "" {
						bossName = c.Name
					}
				}
				trackName := strings.TrimSuffix(filepath.Base(meta.BossBGMPath), filepath.Ext(meta.BossBGMPath))
				ui.Box().Style(
					s.Padding(2, 7),
					s.Radius(4),
					s.Background(s.RGBA(124, 58, 237, 0.14)),
					s.BorderWidth(1),
					s.BorderColor(theme.DuelViolet),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					a.cycleDeckBossBGM(deckName, meta.BossCardCode)
				}).Children(func() {
					ui.Text("♪ "+bossName+" → "+trackName).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.DuelViolet), s.MaxWidth(210), s.SingleLine(true))
				})
			}

			// Quick "+ Organize" chip
			ui.Box().Style(
				s.Padding(2, 7),
				s.Radius(4),
				s.Background(theme.ColorCanvas),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorBorder),
				s.Cursor(s.CursorPointer),
			).OnClick(func() {
				a.openDeckOrganizer()
			}).Children(func() {
				ui.Text("+ "+a.T("org.edit_tags")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary))
			})
		})
	})
}

func (a *App) cycleDeckBossBGM(deckName string, cardID uint32) {
	if deckName == "" || cardID == 0 {
		return
	}
	org := a.DeckOrganizer.Get()
	if org == nil {
		org = data.NewDeckOrganizer()
	}
	if a.Audio == nil {
		a.ShowToast("Audio engine not available")
		return
	}
	tracks := a.Audio.ListAllBGMTracks()
	if len(tracks) == 0 {
		a.ShowToast("No BGM tracks found — add tracks in Jukebox first")
		return
	}
	meta := org.GetMeta(deckName)
	nextIdx := 0
	if meta.BossCardCode == cardID && meta.BossBGMPath != "" {
		found := -1
		for i, tr := range tracks {
			if tr.Path == meta.BossBGMPath {
				found = i
				break
			}
		}
		if found >= 0 && found+1 < len(tracks) {
			nextIdx = found + 1
		} else if found == len(tracks)-1 {
			// Clear Boss BGM after cycling past the last track
			org.SetBossBGM(deckName, 0, "")
			a.saveDeckOrganizer(org)
			a.ShowToast("Cleared custom Boss BGM for " + deckName)
			return
		}
	}
	chosen := tracks[nextIdx]
	org.SetBossBGM(deckName, cardID, chosen.Path)
	a.saveDeckOrganizer(org)
	cardName := fmt.Sprintf("#%d", cardID)
	if db := a.GetDB(); db != nil {
		if c := db.Cards[cardID]; c != nil && c.Name != "" {
			cardName = c.Name
		}
	}
	a.ShowToast(fmt.Sprintf("Boss BGM: %s → %s (click again to cycle)", cardName, chosen.Title))
}

func (a *App) renderDeckOrganizerModal() {
	ui.Dynamic(func() {
		if !a.DeckOrgOpen.Get() {
			return
		}
		org := a.DeckOrganizer.Get()
		if org == nil {
			org = data.NewDeckOrganizer()
		}
		allDecks := a.DeckNames.Get()
		activeFolder := a.DeckOrgFolder.Get()
		activeTag := a.DeckOrgTag.Get()
		query := a.DeckOrgQuery.Get()
		pinnedOnly := a.DeckOrgPinnedOnly.Get()
		editDeck := a.DeckOrgEditDeck.Get()
		compact := a.isCompact()

		filtered := org.FilterDecks(allDecks, activeFolder, activeTag, query, pinnedOnly)
		if editDeck == "" && len(filtered) > 0 {
			editDeck = filtered[0]
		}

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
				s.MaxWidth(760),
				s.MaxHeight(680),
				s.Background(theme.ColorSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.ColorAccent),
				s.Radius(10),
				s.Padding(theme.Sp4),
				s.Gap(theme.Sp3),
			).Children(func() {
				// Header row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Wrap(true), s.Gap(theme.Sp2)).Children(func() {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(a.T("org.title")).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						ui.Text(fmt.Sprintf(a.T("org.deck_count"), len(filtered), len(allDecks))).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.TextInput(a.DeckOrgQuery).Placeholder(a.T("org.search_hint")).Style(s.Width(200))
						pinBG := theme.ColorCanvas
						pinFG := theme.InkSecondary
						pinBC := theme.ColorBorder
						if pinnedOnly {
							pinBG = theme.AccentSubtle
							pinFG = theme.ColorAccent
							pinBC = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(theme.Sp1, theme.Sp2),
							s.Radius(6),
							s.Background(pinBG),
							s.BorderWidth(1),
							s.BorderColor(pinBC),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.DeckOrgPinnedOnly.Set(!pinnedOnly)
						}).Children(func() {
							ui.Text("★ "+a.T("org.pinned")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(pinFG))
						})
						ui.Button(a.T("common.close")).Style(s.Padding(theme.Sp1, theme.Sp3), s.FontSize(theme.TypeSM)).OnClick(func() {
							a.DeckOrgOpen.Set(false)
						})
					})
				})

				// Main body: Folders/Tags sidebar + Deck list & editor
				bodyLayout := ui.Row
				if compact {
					bodyLayout = ui.Column
				}
				bodyLayout().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(theme.Sp3)).Children(func() {
					// Left Sidebar: Folders & Tags
					sideStyle := []s.Attr{
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(8),
						s.Padding(theme.Sp2),
						s.Gap(theme.Sp2),
					}
					if compact {
						sideStyle = append(sideStyle, s.Width(s.Fill), s.MaxHeight(180))
					} else {
						sideStyle = append(sideStyle, s.Width(220), s.Shrink(0), s.Height(s.Fill))
					}

					ui.Column().Style(sideStyle...).Children(func() {
						ui.Text(a.T("org.folders")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))

						ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								renderFolderRow := func(id, label string, count int, deletable bool) {
									selected := activeFolder == id
									bg := theme.ColorSurface
									fg := theme.ColorInk
									bc := theme.ColorBorder
									if selected {
										bg = theme.AccentSubtle
										fg = theme.ColorAccent
										bc = theme.ColorAccent
									}
									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(5, 8),
										s.Radius(6),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(bc),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Cursor(s.CursorPointer),
									).OnClick(func() {
										a.DeckOrgFolder.Set(id)
									}).Children(func() {
										ui.Text(label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg), s.Grow(1))
										ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
											ui.Text(fmt.Sprintf("%d", count)).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
											if deletable {
												ui.Box().Style(s.Padding(0, 4), s.Cursor(s.CursorPointer)).OnClick(func() {
													org.DeleteFolder(id)
													if a.DeckOrgFolder.Get() == id {
														a.DeckOrgFolder.Set(data.FolderAll)
													}
													a.saveDeckOrganizer(org)
												}).Children(func() {
													ui.Text("×").Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(s.Hex("#E06666")))
												})
											}
										})
									})
								}

								renderFolderRow(data.FolderAll, a.T("org.all_decks"), org.CountInFolder(allDecks, data.FolderAll), false)
								renderFolderRow(data.FolderUnfiled, a.T("org.unfiled"), org.CountInFolder(allDecks, data.FolderUnfiled), false)
								for _, f := range org.AllFolders() {
									renderFolderRow(f, f, org.CountInFolder(allDecks, f), true)
								}
							})
						})

						// Add new folder
						ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
							ui.TextInput(a.DeckOrgNewFolder).Placeholder(a.T("org.new_folder_hint")).Style(s.Grow(1), s.MinWidth(0))
							ui.Button("+").Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
								nf := strings.TrimSpace(a.DeckOrgNewFolder.Get())
								if nf == "" {
									return
								}
								if org.AddFolder(nf) {
									a.DeckOrgNewFolder.Set("")
									a.saveDeckOrganizer(org)
								}
							})
						})

						// Tag Filter Chips
						allTags := org.AllTags()
						if len(allTags) > 0 {
							ui.Text(a.T("org.filter_tags")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
								renderTagChip := func(id, label string) {
									sel := activeTag == id
									bg := theme.ColorSurface
									fg := theme.InkSecondary
									bc := theme.ColorBorder
									if sel {
										bg = s.Hex("#1E3A30")
										fg = s.Hex("#3FA982")
										bc = s.Hex("#3FA982")
									}
									ui.Box().Style(
										s.Padding(2, 6),
										s.Radius(4),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(bc),
										s.Cursor(s.CursorPointer),
									).OnClick(func() {
										a.DeckOrgTag.Set(id)
									}).Children(func() {
										ui.Text(label).Style(s.FontSize(theme.TypeXS), s.TextColor(fg))
									})
								}
								renderTagChip(data.FolderAll, a.T("org.all_tags"))
								for _, t := range allTags {
									renderTagChip(t, "#"+t)
								}
							})
						}
					})

					// Right Pane: Deck List + Selected Deck Folder/Tag Editor
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(theme.Sp2)).Children(func() {
						// Filtered deck list
						ui.ScrollView().Style(
							s.Grow(1),
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(8),
							s.Padding(theme.Sp2),
						).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								if len(filtered) == 0 {
									ui.Text(a.T("org.no_match")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkMuted), s.Padding(theme.Sp3))
									return
								}
								activeLoaded := a.SelectedDeck.Get()
								for _, dn := range filtered {
									name := dn
									meta := org.GetMeta(name)
									isEditing := editDeck == name
									isLoaded := activeLoaded == name

									bg := theme.ColorSurface
									bc := theme.ColorBorder
									if isEditing {
										bg = theme.AccentSubtle
										bc = theme.ColorAccent
									}

									ui.Row().Style(
										s.Width(s.Fill),
										s.Padding(6, 10),
										s.Radius(6),
										s.Background(bg),
										s.BorderWidth(1),
										s.BorderColor(bc),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(theme.Sp2),
										s.Cursor(s.CursorPointer),
									).OnClick(func() {
										a.DeckOrgEditDeck.Set(name)
									}).Children(func() {
										ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
											// Pin star
											star := "☆"
											starCol := theme.InkMuted
											if meta.Pinned {
												star = "★"
												starCol = theme.ColorAccent
											}
											ui.Box().Style(s.Cursor(s.CursorPointer)).OnClick(func() {
												org.TogglePin(name)
												a.saveDeckOrganizer(org)
											}).Children(func() {
												ui.Text(star).Style(s.FontSize(theme.TypeSM), s.TextColor(starCol))
											})

											nameCol := theme.ColorInk
											if isLoaded {
												nameCol = theme.ColorAccent
											}
											ui.Text(name).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.TextColor(nameCol))

											if meta.Folder != "" {
												ui.Box().Style(
													s.Padding(1, 6),
													s.Radius(4),
													s.Background(theme.ColorCanvas),
													s.BorderWidth(1),
													s.BorderColor(s.Hex("#5B9BD5")),
												).Children(func() {
													ui.Text(meta.Folder).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#5B9BD5")))
												})
											}
											for _, t := range meta.Tags {
												ui.Box().Style(
													s.Padding(1, 5),
													s.Radius(4),
													s.Background(theme.ColorCanvas),
													s.BorderWidth(1),
													s.BorderColor(s.Hex("#3FA982")),
												).Children(func() {
													ui.Text("#"+t).Style(s.FontSize(theme.TypeXS), s.TextColor(s.Hex("#3FA982")))
												})
											}
										})

										ui.Button(a.T("org.load")).Style(s.Padding(3, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
											a.SelectedDeck.Set(name)
											a.loadDeckByName(name)
											a.DeckOrgOpen.Set(false)
										})
									})
								}
							})
						})

						// Selected Deck Metadata Editor Panel
						if editDeck != "" {
							editMeta := org.GetMeta(editDeck)
							ui.Column().Style(
								s.Width(s.Fill),
								s.Shrink(0),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1),
								s.BorderColor(theme.ColorBorder),
								s.Radius(8),
								s.Padding(theme.Sp3),
								s.Gap(theme.Sp2),
							).Children(func() {
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
									ui.Text(a.T("org.editing")+": "+editDeck).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
									ui.PrimaryButton(a.T("org.load")).Style(s.Padding(3, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
										a.SelectedDeck.Set(editDeck)
										a.loadDeckByName(editDeck)
										a.DeckOrgOpen.Set(false)
									})
								})

								// Folder assignment chips
								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Text(a.T("org.folder_prefix")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
									renderAssignFolder := func(fVal, fLabel string) {
										sel := strings.EqualFold(editMeta.Folder, fVal)
										bg := theme.ColorSurface
										fg := theme.InkSecondary
										bc := theme.ColorBorder
										if sel {
											bg = s.Hex("#1E2D3D")
											fg = s.Hex("#5B9BD5")
											bc = s.Hex("#5B9BD5")
										}
										ui.Box().Style(
											s.Padding(2, 7),
											s.Radius(4),
											s.Background(bg),
											s.BorderWidth(1),
											s.BorderColor(bc),
											s.Cursor(s.CursorPointer),
										).OnClick(func() {
											org.SetFolder(editDeck, fVal)
											a.saveDeckOrganizer(org)
										}).Children(func() {
											ui.Text(fLabel).Style(s.FontSize(theme.TypeXS), s.TextColor(fg))
										})
									}
									renderAssignFolder("", a.T("org.unfiled"))
									for _, f := range org.AllFolders() {
										renderAssignFolder(f, f)
									}
								})

								// Tag toggle chips (preset + custom tags)
								tagOptions := append([]string{}, data.DefaultPresetTags...)
								seenTag := map[string]bool{}
								for _, t := range tagOptions {
									seenTag[strings.ToLower(t)] = true
								}
								for _, t := range org.AllTags() {
									if !seenTag[strings.ToLower(t)] {
										seenTag[strings.ToLower(t)] = true
										tagOptions = append(tagOptions, t)
									}
								}
								hasTag := func(tag string) bool {
									for _, t := range editMeta.Tags {
										if strings.EqualFold(t, tag) {
											return true
										}
									}
									return false
								}

								ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(4)).Children(func() {
									ui.Text(a.T("org.tags_prefix")).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(theme.InkMuted))
									for _, t := range tagOptions {
										tag := t
										active := hasTag(tag)
										bg := theme.ColorSurface
										fg := theme.InkSecondary
										bc := theme.ColorBorder
										if active {
											bg = s.Hex("#1E3A30")
											fg = s.Hex("#3FA982")
											bc = s.Hex("#3FA982")
										}
										ui.Box().Style(
											s.Padding(2, 7),
											s.Radius(4),
											s.Background(bg),
											s.BorderWidth(1),
											s.BorderColor(bc),
											s.Cursor(s.CursorPointer),
										).OnClick(func() {
											org.ToggleTag(editDeck, tag)
											a.saveDeckOrganizer(org)
										}).Children(func() {
											ui.Text("#"+tag).Style(s.FontSize(theme.TypeXS), s.TextColor(fg))
										})
									}
								})

								// Custom tag input
								ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.TextInput(a.DeckOrgNewTag).Placeholder(a.T("org.new_tag_hint")).Style(s.Grow(1))
									ui.Button("+ "+a.T("org.add_tag")).Style(s.Padding(theme.Sp1, theme.Sp2), s.FontSize(theme.TypeXS)).OnClick(func() {
										nt := strings.TrimSpace(a.DeckOrgNewTag.Get())
										if nt == "" {
											return
										}
										org.ToggleTag(editDeck, nt)
										a.DeckOrgNewTag.Set("")
										a.saveDeckOrganizer(org)
									})
								})
							})
						}
					})
				})
			})
		})
	})
}
