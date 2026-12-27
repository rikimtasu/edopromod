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
	a.ArtLightboxFullArt.Set(a.Art != nil && a.Art.EffectiveStyle() == data.ArtStyleArtwork)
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
			s.MaxHeight(780),
			s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.72)}),
		)
		ui.Dynamic(func() {
			code := a.ArtLightboxCode.Get()
			if code == 0 {
				return
			}
			_ = a.Art.Version.Get()
			fullArt := a.ArtLightboxFullArt.Get()
			zoomed := a.ArtLightboxZoom.Get()
			compact := a.isCompact()
			lang := a.SetLanguage.Get()

			title := fmt.Sprintf("Card #%d", code)
			subtitle := ""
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
					if c.IsMonster() {
						subtitle = fmt.Sprintf("%s · %s · %s", c.AttributeName(), c.RaceName(), c.StatSummary())
					} else {
						subtitle = c.PrimaryKind()
					}
				}
			}

			bm := a.Art.Get(code)
			if fullArt {
				bm = a.Art.GetFullArt(code)
			}

			// Compute exact aspect-preserving dimensions from the bitmap's native pixel size
			// so Full Art (1:1 or wide) and Full Card (~59:86) never stretch or distort when enlarged.
			var maxW, maxH float32
			if fullArt {
				maxW, maxH = 460, 460
				if zoomed {
					maxW, maxH = 580, 580
				}
				if compact {
					maxW, maxH = 300, 300
				}
			} else {
				maxW, maxH = 380, 540
				if zoomed {
					maxW, maxH = 460, 650
				}
				if compact {
					maxW, maxH = 260, 380
				}
			}
			imgW, imgH := maxW, maxH
			if bm != nil {
				if bw, bh := bm.Size(); bw > 0 && bh > 0 {
					aspect := float32(bw) / float32(bh)
					if maxW/maxH > aspect {
						imgH = maxH
						imgW = maxH * aspect
					} else {
						imgW = maxW
						imgH = maxW / aspect
					}
				}
			}

			renderSideTextPanel := func() {
				panelStyle := []s.Attr{
					s.Background(theme.ColorCanvas),
					s.BorderWidth(1),
					s.BorderColor(theme.ColorBorder),
					s.Radius(8),
					s.Padding(12, 14),
					s.Gap(8),
					s.Overflow(s.Clip),
				}
				if compact {
					panelStyle = append(panelStyle, s.Width(s.Fill), s.MaxHeight(200))
				} else {
					panelStyle = append(panelStyle, s.Width(350), s.Height(imgH+14), s.Shrink(0))
				}

				ui.Column().Style(panelStyle...).Children(func() {
					// Card Name & Type Pills
					ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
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
								if card.LScale() > 0 || card.RScale() > 0 {
									renderSmallPill(fmt.Sprintf("Scale %d/%d", card.LScale(), card.RScale()), theme.ColorAccent, theme.AccentSubtle, theme.AccentBorder)
								}
							}
							if !a.SetHidePasscodes.Get() {
								renderSmallPill(fmt.Sprintf("#%d", code), theme.InkMuted, theme.ColorSurface, theme.ColorBorder)
							}
						})
						if card.IsMonster() {
							ui.Text(card.StatSummary()).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
						}
					}

					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.ColorBorder), s.Shrink(0))

					// Scrollable Full Card Text
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(0, 4, 4, 0)).Children(func() {
							if cardText == "" {
								ui.Text("No card text available.").Style(s.FontSize(12), s.TextColor(theme.InkMuted))
							} else {
								ui.Text(cardText).Style(s.FontSize(12.5), s.TextColor(theme.ColorInk))
							}
						})
					})
				})
			}

			ui.Column().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
				// Header bar: Card title + Full Card / Full Art mode pills + Zoom + Close
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2), s.Wrap(true), s.Shrink(0)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(140), s.Gap(2)).Children(func() {
						ui.Text(title).Style(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk), s.SingleLine(true))
						if subtitle != "" {
							ui.Text(subtitle).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted), s.SingleLine(true))
						}
					})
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
							ui.Box().Style(
								s.Padding(4, 10),
								s.Radius(6),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(bc),
								s.Cursor(s.CursorPointer),
							).OnClick(onClick).Children(func() {
								ui.Text(lbl).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(fg))
							})
						}
						renderLightboxTab("Full Card", !fullArt, func() { a.ArtLightboxFullArt.Set(false) })
						renderLightboxTab("Full Art", fullArt, func() { a.ArtLightboxFullArt.Set(true) })
						if a.Art != nil {
							curStyle := a.Art.ArtStyle()
							effStyle := a.Art.EffectiveStyle()
							styleTag := data.CardArtStyleLabel(curStyle)
							if curStyle == data.ArtStyleAuto {
								styleTag = "Auto: " + data.CardArtStyleLabel(effStyle)
							}
							renderLightboxTab("Art: "+styleTag, false, func() {
								a.cycleCardArtStyle()
							})
						}
						zoomLbl := "Zoom +"
						if zoomed {
							zoomLbl = "Zoom -"
						}
						if !compact {
							renderLightboxTab(zoomLbl, zoomed, func() { a.ArtLightboxZoom.Set(!zoomed) })
						}
						ui.Button(a.T("common.close")).Style(s.Padding(4, 10), s.FontSize(theme.TypeXS)).OnClick(func() {
							a.CloseCardArtLightbox()
						}).KeyShortcuts(0, ui.KeyEscape)
					})
				})

				// Main Content: Artwork on Left + Scrollable Card Text on Right (stacked on mobile)
				if compact {
					ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
						ui.Box().Style(
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(frameCol.Alpha(0.55)),
							s.Radius(8),
							s.Padding(6),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.ArtLightboxFullArt.Set(!fullArt)
						}).Children(func() {
							ui.Image(bm).Fit(ui.Contain).Style(s.Width(imgW), s.Height(imgH), s.Radius(6))
						})
						renderSideTextPanel()
					})
				} else {
					ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Sp3)).Children(func() {
						ui.Box().Style(
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(frameCol.Alpha(0.55)),
							s.Radius(8),
							s.Padding(6),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Shrink(0),
						).OnClick(func() {
							a.ArtLightboxFullArt.Set(!fullArt)
						}).Children(func() {
							ui.Image(bm).Fit(ui.Contain).Style(s.Width(imgW), s.Height(imgH), s.Radius(6))
						})
						renderSideTextPanel()
					})
				}

				// Alternate artworks switcher strip when multiple prints exist
				if card != nil {
					a.renderAlternateArtsStrip(card, true)
				}

				ui.Text("Click artwork to toggle Full Card / Full Art · Esc or click outside to close").Style(
					s.FontSize(10.5), s.TextColor(theme.InkMuted), s.Shrink(0),
				)
			})
		})
	})
}
