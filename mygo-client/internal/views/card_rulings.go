package views

import (
	"fmt"

	"edopromod/mygo-client/internal/audio"
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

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
					altID := altCard.ID
					ui.Image(func() ui.ImageSource {
						_ = a.Art.Version.Get()
						return a.Art.Get(altID)
					}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(2))
				})
			}
		})
	})
}
