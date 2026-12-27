package views

import (
	"fmt"
	"strings"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenCardArtLightbox opens the global large card / full-art viewer modal for the given card code.
func (a *App) OpenCardArtLightbox(code uint32) {
	if a == nil || code == 0 {
		return
	}
	// The viewer always opens on the printed card, independent of thumbnail settings.
	a.ArtLightboxFullArt.Set(false)
	a.ArtLightboxZoom.Set(false)
	a.ArtLightboxCode.Set(code)
	if a.ArtLightboxOpen != nil {
		a.ArtLightboxOpen.Set(true)
	}
}

// CloseCardArtLightbox dismisses the card art viewer modal.
func (a *App) CloseCardArtLightbox() {
	if a == nil {
		return
	}
	if a.ArtLightboxOpen != nil {
		a.ArtLightboxOpen.Set(false)
	}
	a.ArtLightboxCode.Set(0)
}

// cardArtFit returns the unified Fit for card hero/inspector boxes:
// borderless Full Artwork mode uses Cover to fill the card slot cleanly,
// while framed card styles use Contain so borders and ATK/DEF are never cropped.
func (a *App) cardArtFit() ui.Fit {
	if a != nil && a.Art != nil && a.Art.EffectiveStyle() == data.ArtStyleArtwork {
		return ui.Cover
	}
	return ui.Contain
}

// applyCardArtStyle updates the global unified CardArtStyle, refreshes all card caches,
// and persists the choice to system.conf.
func (a *App) applyCardArtStyle(style data.CardArtStyle) {
	if a == nil {
		return
	}
	style = data.ParseCardArtStyle(string(style))
	lang := a.Config.Language
	if a.SetLanguage != nil {
		if l := a.SetLanguage.Get(); l != "" {
			lang = l
		}
	}
	a.Config.CardArtStyle = style
	a.Config.PreferOCGArt = data.ResolveCardArtStyle(style, lang) == data.ArtStyleOCG
	if a.SetCardArtStyle != nil {
		a.SetCardArtStyle.Set(data.CardArtStyleLabel(style))
	}
	if a.SetPreferOCG != nil {
		a.SetPreferOCG.Set(a.Config.PreferOCGArt)
	}
	if a.Art != nil {
		a.Art.SetArtStyle(style, lang)
	}
	_ = a.Config.Save()
	lbl := data.CardArtStyleLabel(style)
	if style == data.ArtStyleAuto {
		lbl = fmt.Sprintf("%s → %s", lbl, data.CardArtStyleLabel(data.ResolveCardArtStyle(style, lang)))
	}
	a.ShowToast("Card Art: " + lbl)
}

func (a *App) cycleCardArtStyle() {
	if a == nil || a.Art == nil {
		return
	}
	styles := data.AllCardArtStyles()
	cur := a.Art.ArtStyle()
	next := styles[0]
	for i, st := range styles {
		if st == cur {
			next = styles[(i+1)%len(styles)]
			break
		}
	}
	a.applyCardArtStyle(next)
}

// renderClockPill renders a quiet tabular monospace clock readout in the top bar.
func (a *App) renderClockPill() {
	ui.Dynamic(func() {
		nowStr := a.ClockText.Get()
		if nowStr == "" {
			return
		}
		ui.Box().Style(
			s.Padding(2, 6),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Shrink(0),
		).Children(func() {
			ui.Text(nowStr).Style(
				s.Font(theme.UIFontMono),
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.TextColor(theme.InkMuted),
				s.SingleLine(true),
			)
		})
	})
}

// renderCardArtLightbox renders a global click-to-enlarge modal in the top-most Dialog layer
// so it always appears in front of pile browsers (Extra/GY/Banished) and other dialogs.
func (a *App) renderCardArtLightbox() {
	ui.Dialog(a.ArtLightboxOpen, func(panel ui.Element) {
		panel.Style(
			s.Background(theme.ColorSurface),
			s.BorderWidth(1.5),
			s.BorderColor(theme.ColorAccent),
			s.Radius(12),
			s.Padding(theme.Sp3),
			s.Gap(theme.Sp2),
			s.Align(s.Center),
			s.MaxWidth(1140),
			s.MaxHeight(880),
			s.MinWidth(0),
			s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.72)}),
		)
		ui.Dynamic(func() {
			code := a.ArtLightboxCode.Get()
			if code == 0 {
				return
			}
			_ = a.DBReady.Get()
			fullArt := a.ArtLightboxFullArt.Get()
			zoomed := a.ArtLightboxZoom.Get()
			size := ui.Current().Size().Get()
			compact := a.isCompact()
			lang := a.SetLanguage.Get()

			title := fmt.Sprintf("Card #%d", code)
			cardText := ""
			frameCol := theme.ColorAccent
			var card *data.Card
			if db := a.GetDB(); db != nil {
				if c := db.Cards[code]; c != nil {
					card = c
					if name := c.DisplayName(lang); name != "" {
						title = name
					}
					if desc := strings.TrimSpace(c.DisplayDesc(lang)); desc != "" {
						cardText = desc
					}
					frameCol = cardFrameAccent(c.Type)
				}
			}

			// Account for the dialog margins, toolbar and hint before sizing the image.
			// Contain keeps every edge visible even for prints with unusual proportions.
			width := min(1100, size.Width-80)
			availableH := min(780, size.Height-148)
			bodyH := min(580, availableH*0.9)
			if zoomed {
				bodyH = availableH
			}
			aspect := float32(59.0 / 86.0)
			if fullArt {
				aspect = 1
			}
			imageH := bodyH
			imageW := min(width-276, imageH*aspect)
			direction := s.Horizontal
			if compact {
				direction = s.Vertical
				bodyH = min(760, size.Height-124)
				imageH = min(bodyH*0.56, width/aspect)
				imageW = min(width, imageH*aspect)
			} else {
				width = min(width, imageW+480)
			}

			renderSideTextPanel := func() {
				ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.AlignSelf(s.Stretch),
					s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(theme.ColorBorder), s.Radius(8)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(theme.Sp4), s.Gap(theme.Sp3)).Children(func() {
						ui.Text(title).Style(s.FontSize(theme.TypeLG), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
						if card != nil {
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(5)).Children(func() {
								renderSmallPill(card.PrimaryKind(), frameCol, frameCol.Alpha(0.14), frameCol.Alpha(0.5))
								if card.IsMonster() {
									if attr := card.AttributeName(); attr != "" {
										renderSmallPill(attr, theme.ColorInk, theme.ColorSurface, theme.ColorBorder)
									}
									if race := card.RaceName(); race != "" {
										renderSmallPill(race, theme.InkSecondary, theme.ColorSurface, theme.ColorBorder)
									}
								}
								if !a.SetHidePasscodes.Get() {
									renderSmallPill(fmt.Sprintf("#%d", code), theme.InkMuted, theme.ColorSurface, theme.ColorBorder)
								}
							})
							if card.IsMonster() {
								ui.Text(card.StatSummary()).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
							}
						}

						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.ColorBorder), s.Shrink(0))

						if cardText == "" {
							ui.Text(a.T("card.no_text")).Style(s.FontSize(theme.TypeSM), s.TextColor(theme.InkSecondary))
						} else {
							ui.Text(cardText).Style(s.Width(s.Fill), s.FontSize(theme.TypeMD), s.LineHeight(1.35), s.TextColor(theme.ColorInk))
						}
						if card != nil {
							ui.Dynamic(func() {
								_ = a.Art.Version.Get()
								a.renderAlternateArtsStrip(card, true)
							})
						}
					})
				})
			}

			ui.Column().Style(s.Width(width), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp1), s.Shrink(0)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
						renderLightboxTab := func(lbl string, active bool, onClick func()) {
							bg := theme.ColorCanvas
							fg := theme.InkSecondary
							bc := theme.ColorBorder
							if active {
								bg = theme.AccentSubtle
								fg = theme.ColorAccent
								bc = theme.ColorAccent
							}
							ui.ButtonBase().Label(lbl).Style(
								s.Padding(7, 8),
								s.Radius(6),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Cursor(s.CursorPointer),
							).OnClick(onClick).Children(func() {
								ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(fg))
							})
						}
						renderLightboxTab(a.T("card.full_card"), !fullArt, func() { a.ArtLightboxFullArt.Set(false) })
						renderLightboxTab(a.T("card.full_art"), fullArt, func() { a.ArtLightboxFullArt.Set(true) })
						if !compact {
							zoomLbl := a.T("card.zoom") + " +"
							if zoomed {
								zoomLbl = a.T("card.zoom") + " -"
							}
							renderLightboxTab(zoomLbl, zoomed, func() { a.ArtLightboxZoom.Set(!zoomed) })
						}
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp1)).Children(func() {
						if !compact {
							ui.Dynamic(func() {
								ui.Button(a.T("settings.card_art_style")).Tooltip(a.SetCardArtStyle.Get()).Style(s.FontSize(theme.TypeXS)).OnClick(a.cycleCardArtStyle)
							})
						} else if width >= 284 {
							a.renderUtilityIcon(theme.IconSliders, a.T("settings.card_art_style"), theme.InkSecondary, a.cycleCardArtStyle)
						}
						ui.Button(a.T("common.close")).Style(s.Padding(7, 8), s.FontSize(theme.TypeXS)).OnClick(a.CloseCardArtLightbox).KeyShortcuts(0, ui.KeyEscape)
					})
				})

				ui.Box().Style(s.Direction(direction), s.Width(s.Fill), s.Height(bodyH), s.Align(s.Center), s.Gap(theme.Sp3)).Children(func() {
					ui.Box().Style(s.Width(imageW), s.Height(imageH), s.Shrink(0), s.Background(theme.ColorCanvas),
						s.BorderWidth(1), s.BorderColor(frameCol.Alpha(0.55)), s.Radius(8), s.Padding(4), s.Cursor(s.CursorPointer),
					).OnClick(func() { a.ArtLightboxFullArt.Set(!fullArt) }).Children(func() {
						ui.Dynamic(func() {
							_ = a.Art.Version.Get()
							var bm *ui.Bitmap
							if fullArt {
								bm = a.Art.GetFullArt(code)
							} else {
								bm = a.Art.GetFullCard(code)
							}
							ui.Image(bm).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
						})
					})
					renderSideTextPanel()
				})
				if !compact {
					ui.Text(a.T("card.lightbox_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkSecondary), s.Shrink(0))
				}
			})
		})
	})
}
