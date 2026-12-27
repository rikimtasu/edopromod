package views

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type rulingFetchState struct {
	data    *data.CardRulings
	loading bool
	errMsg  string
}

type interactionFetchState struct {
	data    *data.InteractionRulings
	loading bool
	errMsg  string
}

func rulingCacheKey(passcode uint32, lang string) string {
	return fmt.Sprintf("%d:%s", passcode, strings.ToLower(strings.TrimSpace(lang)))
}

func interactionCacheKey(idA, idB uint32, lang string) string {
	if idA > idB {
		idA, idB = idB, idA
	}
	return fmt.Sprintf("%d+%d:%s", idA, idB, strings.ToLower(strings.TrimSpace(lang)))
}

func (a *App) bumpRulingState() {
	if a == nil || a.RulingStateRev == nil {
		return
	}
	bump := func() {
		a.RulingStateRev.Set(a.RulingStateRev.Peek() + 1)
	}
	if a.Dispatch != nil {
		a.Dispatch(bump)
		return
	}
	bump()
}

func (a *App) getOrFetchCardRulings(card *data.Card, lang string, force bool) rulingFetchState {
	if a == nil || a.Rulings == nil || card == nil {
		return rulingFetchState{}
	}
	key := rulingCacheKey(card.ID, lang)
	a.rulingMu.Lock()
	if a.rulingStates == nil {
		a.rulingStates = make(map[string]*rulingFetchState)
	}
	st, ok := a.rulingStates[key]
	if ok && !force {
		cp := *st
		a.rulingMu.Unlock()
		return cp
	}
	if ok && st.loading {
		cp := *st
		a.rulingMu.Unlock()
		return cp
	}
	st = &rulingFetchState{loading: true}
	a.rulingStates[key] = st
	a.rulingMu.Unlock()

	db := a.GetDB()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := a.Rulings.FetchCardRulings(ctx, db, card, lang, 6)
		a.rulingMu.Lock()
		next := &rulingFetchState{data: res, loading: false}
		if err != nil {
			next.errMsg = err.Error()
		}
		a.rulingStates[key] = next
		a.rulingMu.Unlock()
		a.bumpRulingState()
	}()
	return rulingFetchState{loading: true}
}

func (a *App) getOrFetchInteractionRulings(cardA, cardB *data.Card, lang string, force bool) interactionFetchState {
	if a == nil || a.Rulings == nil || cardA == nil || cardB == nil {
		return interactionFetchState{}
	}
	key := interactionCacheKey(cardA.ID, cardB.ID, lang)
	a.rulingMu.Lock()
	if a.interactionStates == nil {
		a.interactionStates = make(map[string]*interactionFetchState)
	}
	st, ok := a.interactionStates[key]
	if ok && !force {
		cp := *st
		a.rulingMu.Unlock()
		return cp
	}
	if ok && st.loading {
		cp := *st
		a.rulingMu.Unlock()
		return cp
	}
	st = &interactionFetchState{loading: true}
	a.interactionStates[key] = st
	a.rulingMu.Unlock()

	db := a.GetDB()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		res, err := a.Rulings.FetchInteractionRulings(ctx, db, cardA, cardB, lang, 6)
		a.rulingMu.Lock()
		next := &interactionFetchState{data: res, loading: false}
		if err != nil {
			next.errMsg = err.Error()
		}
		a.interactionStates[key] = next
		a.rulingMu.Unlock()
		a.bumpRulingState()
	}()
	return interactionFetchState{loading: true}
}

func (a *App) swapCardArtInDeck(targetCard *data.Card) {
	if a == nil || targetCard == nil {
		return
	}
	d := a.CurrentDeck.Get()
	db := a.GetDB()
	if d == nil || db == nil {
		return
	}
	alts := db.AlternateArts(targetCard)
	if len(alts) <= 1 {
		return
	}
	// Check whether any other alternate artwork print is currently in the deck.
	hasOther := false
	for _, alt := range alts {
		if alt.ID == targetCard.ID {
			continue
		}
		if countCardInSlice(d.Main, alt.ID)+countCardInSlice(d.Extra, alt.ID)+countCardInSlice(d.Side, alt.ID) > 0 {
			hasOther = true
			break
		}
	}
	if !hasOther {
		return
	}
	a.pushDeckUndo()
	replaced := 0
	for _, alt := range alts {
		if alt.ID == targetCard.ID {
			continue
		}
		replaced += d.ReplaceCardID(alt.ID, targetCard.ID)
	}
	if replaced > 0 {
		a.DeckDirty.Set(true)
		a.DeckVersion.Set(a.DeckVersion.Get() + 1)
		a.Audio.PlaySFX(audio.SFXSet)
		a.ShowToast(fmt.Sprintf("Swapped %d copy(s) to art #%d", replaced, targetCard.ID))
	}
}

func formatFAQGroupTitle(effectKey string) string {
	n, err := strconv.Atoi(effectKey)
	if err != nil || n <= 0 {
		return "General Rulings"
	}
	circled := []rune("①②③④⑤⑥⑦⑧⑨⑩⑪⑫⑬⑭⑮⑯")
	if n >= 1 && n <= len(circled) {
		return fmt.Sprintf("Effect %c", circled[n-1])
	}
	return fmt.Sprintf("Effect #%d", n)
}

// renderAlternateArtsStrip displays clickable thumbnails of every alternate artwork print
// sharing the card's canonical identity, plus an in-deck art-swap button in Deck Studio.
func (a *App) renderAlternateArtsStrip(card *data.Card, inLightbox bool) {
	if a == nil || card == nil {
		return
	}
	db := a.GetDB()
	if db == nil {
		return
	}
	alts := db.AlternateArts(card)
	if len(alts) <= 1 {
		return
	}

	// In Deck Studio, detect whether the active deck holds another print we can swap in 1 click.
	otherDeckCopies := 0
	if !inLightbox {
		if d := a.CurrentDeck.Get(); d != nil {
			for _, alt := range alts {
				if alt.ID == card.ID {
					continue
				}
				otherDeckCopies += countCardInSlice(d.Main, alt.ID) + countCardInSlice(d.Extra, alt.ID) + countCardInSlice(d.Side, alt.ID)
			}
		}
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(6, 8),
		s.Gap(5),
		s.Shrink(0),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text(fmt.Sprintf("%s (%d)", a.T("card.alt_arts"), len(alts))).Style(
				s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary),
			)
			if !inLightbox && otherDeckCopies > 0 {
				ui.Button(fmt.Sprintf("%s (×%d)", a.T("card.swap_art"), otherDeckCopies)).Style(
					s.Padding(2, 7), s.FontSize(10),
				).OnClick(func() {
					a.swapCardArtInDeck(card)
				})
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5), s.Align(s.Center)).Children(func() {
			for idx, alt := range alts {
				altCard := alt
				isSelected := altCard.ID == card.ID
				borderCol := theme.ColorBorder
				bgCol := theme.ColorSurface
				if isSelected {
					borderCol = theme.ColorAccent
					bgCol = theme.AccentSubtle
				}
				ui.Box().Style(
					s.Width(36),
					s.Height(52),
					s.Radius(4),
					s.Padding(2),
					s.Background(bgCol),
					s.BorderWidth(1.5),
					s.BorderColor(borderCol),
					s.Cursor(s.CursorPointer),
					s.Hover(s.BorderColor(theme.ColorAccentBright)),
					s.Shrink(0),
				).OnClick(func() {
					if inLightbox {
						a.ArtLightboxCode.Set(altCard.ID)
					} else {
						a.InspectedCard.Set(altCard)
					}
				}).Children(func() {
					_ = idx
					ui.Image(a.Art.Get(altCard.ID)).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(2))
				})
			}
		})
	})
}

// renderCardRulingsPanel renders live source-backed Official OCG Rulings, FAQ notes,
// and optional 2-card interaction Q&A intersection (adapted from Duel Compass).
func (a *App) renderCardRulingsPanel(card *data.Card, inDuel bool, boardCards []*data.Card) {
	if a == nil || card == nil {
		return
	}
	if a.RulingStateRev != nil {
		_ = a.RulingStateRev.Get()
	}
	lang := a.SetLanguage.Get()
	if strings.TrimSpace(lang) == "" {
		lang = a.SetUILang.Get()
	}
	db := a.GetDB()
	state := a.getOrFetchCardRulings(card, lang, false)

	var compareCard *data.Card
	if a.RulingCompareCard != nil {
		compareCard = a.RulingCompareCard.Get()
	}
	isPinnedSelf := compareCard != nil && compareCard.CanonicalID() == card.CanonicalID()
	hasCompareTarget := compareCard != nil && compareCard.CanonicalID() != card.CanonicalID()

	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		// Action strip: Official DB link + Compare vs 2nd card + Refresh
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(5)).Children(func() {
			if state.data != nil && state.data.OfficialURL != "" {
				offURL := state.data.OfficialURL
				ui.Button(a.T("card.official_db") + " ↗").Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					if err := data.OpenExternalURL(offURL); err != nil {
						_ = data.WriteClipboard(offURL)
						a.ShowToast("Copied official DB URL")
					}
				})
			}
			if a.RulingCompareCard != nil {
				cmpLabel := a.T("card.compare_ruling")
				if isPinnedSelf {
					cmpLabel = "✓ Pinned (pick 2nd card)"
				} else if hasCompareTarget {
					cmpLabel = "⇄ Pin this card"
				}
				ui.Button(cmpLabel).Style(s.Padding(3, 8), s.FontSize(10.5)).OnClick(func() {
					if isPinnedSelf {
						a.RulingCompareCard.Set(nil)
					} else {
						a.RulingCompareCard.Set(card)
						a.ShowToast("Pinned " + card.Name + " — inspect another card to check interaction Q&As")
					}
				})
			}
			ui.Button("↻").Style(s.Padding(3, 7), s.FontSize(10.5)).OnClick(func() {
				_ = a.getOrFetchCardRulings(card, lang, true)
				if hasCompareTarget {
					_ = a.getOrFetchInteractionRulings(compareCard, card, lang, true)
				}
			})
		})

		// In Duel Inspector: 1-click chips for other face-up cards on the board/chain!
		if inDuel && len(boardCards) > 0 && a.RulingCompareCard != nil {
			var others []*data.Card
			seen := map[uint32]bool{card.CanonicalID(): true}
			for _, bc := range boardCards {
				if bc == nil || seen[bc.CanonicalID()] {
					continue
				}
				seen[bc.CanonicalID()] = true
				others = append(others, bc)
				if len(others) >= 6 {
					break
				}
			}
			if len(others) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					ui.Text("CHECK INTERACTION VS BOARD").Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted))
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
						for _, oc := range others {
							other := oc
							active := compareCard != nil && compareCard.CanonicalID() == other.CanonicalID()
							bg := theme.ColorSurfaceRaised
							fg := theme.InkSecondary
							if active {
								bg = theme.AccentSubtle
								fg = theme.ColorAccentBright
							}
							ui.Box().Style(
								s.Background(bg),
								s.Radius(4),
								s.Padding(2, 6),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								if active {
									a.RulingCompareCard.Set(nil)
								} else {
									a.RulingCompareCard.Set(other)
								}
							}).Children(func() {
								ui.Text(other.DisplayName(lang)).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true))
							})
						}
					})
				})
			}
		}

		// Two-Card Interaction Q&A Intersection section (when a second card is pinned)
		if hasCompareTarget {
			interState := a.getOrFetchInteractionRulings(compareCard, card, lang, false)
			ui.Column().Style(
				s.Width(s.Fill),
				s.Background(theme.AccentSubtle),
				s.BorderWidth(1),
				s.BorderColor(theme.AccentBorder),
				s.Radius(6),
				s.Padding(7, 8),
				s.Gap(5),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
					ui.Text(fmt.Sprintf("INTERACTION: %s × %s", compareCard.DisplayName(lang), card.DisplayName(lang))).Style(
						s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright),
					)
					ui.Text("✕").Style(
						s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(theme.InkMuted), s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.RulingCompareCard.Set(nil)
					})
				})
				if interState.loading {
					ui.Text("Checking official Q&A intersection…").Style(s.FontSize(11), s.TextColor(theme.InkSecondary))
				} else if interState.errMsg != "" {
					ui.Text("Interaction lookup failed: " + interState.errMsg).Style(s.FontSize(11), s.TextColor(psctQuickColor))
				} else if interState.data != nil {
					if len(interState.data.QAs) == 0 {
						ui.Text("No direct official Konami Q&A specifically references both cards together. Review each card's individual FAQ notes below.").Style(
							s.FontSize(11), s.LineHeight(1.32), s.TextColor(theme.InkSecondary),
						)
					} else {
						ui.Text(fmt.Sprintf("%d official interaction Q&A(s) found:", interState.data.IntersectionCount)).Style(
							s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk),
						)
						for _, qa := range interState.data.QAs {
							a.renderSingleRulingQACard(qa, db, inDuel)
						}
					}
				}
			})
		}

		// Main Single-Card Rulings State
		if state.loading {
			ui.Box().Style(
				s.Width(s.Fill), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
				s.Radius(6), s.Padding(10),
			).Children(func() {
				ui.Text("Loading Official OCG Rulings & Q&A from YGOResources…").Style(s.FontSize(11.5), s.TextColor(theme.InkSecondary))
			})
			return
		}
		if state.errMsg != "" {
			ui.Column().Style(
				s.Width(s.Fill), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder),
				s.Radius(6), s.Padding(8), s.Gap(5),
			).Children(func() {
				ui.Text("Could not load live rulings: " + state.errMsg).Style(s.FontSize(11.5), s.TextColor(psctQuickColor))
				ui.Button("Retry").Style(s.Padding(3, 10), s.FontSize(11)).OnClick(func() {
					_ = a.getOrFetchCardRulings(card, lang, true)
				})
			})
			return
		}
		if state.data == nil {
			return
		}
		r := state.data

		// 1. Official FAQ Notes
		if len(r.FAQGroups) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				hdr := "OFFICIAL OCG FAQ NOTES"
				if d := r.FAQDateEN; d != "" {
					hdr += " · " + d
				} else if d := r.FAQDateJA; d != "" {
					hdr += " · " + d
				}
				ui.Text(hdr).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))

				for _, grp := range r.FAQGroups {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Background(theme.ColorCanvas),
						s.BorderWidth(1),
						s.BorderColor(theme.ColorBorder),
						s.Radius(6),
						s.Padding(6, 8),
						s.Gap(4),
					).Children(func() {
						ui.Text(formatFAQGroupTitle(grp.EffectKey)).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(theme.InkSecondary))
						for _, entry := range grp.Entries {
							txt := entry.Display(lang)
							if txt == "" {
								continue
							}
							ui.Text("• " + txt).Style(s.FontSize(12), s.LineHeight(1.36), s.TextColor(theme.ColorInk))
						}
					})
				}
			})
		}

		// 2. Official Konami Q&A entries
		if len(r.QAs) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				ui.Text(fmt.Sprintf("OFFICIAL Q&A (%d shown of %d)", len(r.QAs), r.TotalQACount)).Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent),
				)
				for _, qa := range r.QAs {
					a.renderSingleRulingQACard(qa, db, inDuel)
				}
			})
		} else if len(r.FAQGroups) == 0 {
			ui.Text("No official FAQ notes or Q&As indexed for this card yet.").Style(s.FontSize(11.5), s.TextColor(theme.InkMuted))
		}

		// Explicit source provenance & evidence boundary notice (from Duel Compass)
		ui.Text(fmt.Sprintf("Source: %s (CID #%d · mirror — verify final rulings on Konami Official DB)", r.SourceLabel, r.CID)).Style(
			s.FontSize(9.5), s.LineHeight(1.3), s.TextColor(theme.InkMuted),
		)
	})
}

func (a *App) renderSingleRulingQACard(qa data.RulingQA, db *data.CardDB, inDuel bool) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Background(theme.ColorCanvas),
		s.BorderWidth(1),
		s.BorderColor(theme.ColorBorder),
		s.Radius(6),
		s.Padding(7, 8),
		s.Gap(4),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(4)).Children(func() {
			meta := fmt.Sprintf("Q&A #%d", qa.ID)
			if qa.Date != "" {
				meta += " · " + qa.Date
			}
			ui.Text(meta).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
			if qa.OfficialURL != "" {
				offURL := qa.OfficialURL
				ui.Text("DB ↗").Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright), s.Cursor(s.CursorPointer),
				).OnClick(func() {
					if err := data.OpenExternalURL(offURL); err != nil {
						_ = data.WriteClipboard(offURL)
						a.ShowToast("Copied Q&A URL")
					}
				})
			}
		})

		if qa.Question != "" {
			ui.Text("Q: " + qa.Question).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.LineHeight(1.34), s.TextColor(theme.ColorInk))
		}
		if qa.Answer != "" {
			ui.Text("A: " + qa.Answer).Style(s.FontSize(11.5), s.LineHeight(1.36), s.TextColor(theme.InkSecondary))
		}

		// Clickable mentioned cards (in Deck Studio, clicking jumps to that card!)
		if !inDuel && db != nil && len(qa.MentionedCards) > 0 {
			var clickable []data.RulingCardRef
			for _, ref := range qa.MentionedCards {
				if ref.Passcode != 0 && db.Cards[ref.Passcode] != nil {
					clickable = append(clickable, ref)
				}
			}
			if len(clickable) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4), s.Padding(2, 0, 0, 0)).Children(func() {
					for _, ref := range clickable {
						passcode := ref.Passcode
						name := ref.Name
						ui.Box().Style(
							s.Background(psctCondColor.Alpha(0.13)),
							s.Radius(4),
							s.Padding(1, 6),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							if c := db.Cards[passcode]; c != nil {
								a.InspectedCard.Set(c)
							}
						}).Children(func() {
							ui.Text(name).Style(s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(psctCondColor))
						})
					}
				})
			}
		}
	})
}
