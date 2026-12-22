package views

import (
	"fmt"

	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenCardArtLightbox opens the global large card / full-art viewer modal for the given card code.
func (a *App) OpenCardArtLightbox(code uint32) {
	if a == nil || code == 0 {
		return
	}
	a.ArtLightboxFullArt.Set(false)
	a.ArtLightboxZoom.Set(false)
	a.ArtLightboxCode.Set(code)
}

// CloseCardArtLightbox dismisses the card art viewer modal.
func (a *App) CloseCardArtLightbox() {
	if a == nil {
		return
	}
	a.ArtLightboxCode.Set(0)
}

// renderClockPill renders the live local clock pill in the top bar and duel HUD.
func (a *App) renderClockPill() {
	ui.Dynamic(func() {
		nowStr := a.ClockText.Get()
		if nowStr == "" {
			return
		}
		ui.Box().Style(
			s.Padding(4, 9),
			s.Radius(6),
			s.Background(theme.ColorCanvas),
			s.BorderWidth(1),
			s.BorderColor(theme.ColorBorder),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Shrink(0),
		).Children(func() {
			ui.Text(nowStr).Style(
				s.FontSize(theme.TypeXS),
				s.FontWeight(s.Bold),
				s.TextColor(theme.InkSecondary),
				s.SingleLine(true),
			)
		})
	})
}

// renderCardArtLightbox renders a global click-to-enlarge modal with Full Card and Full Art modes.
func (a *App) renderCardArtLightbox() {
	ui.Dynamic(func() {
		code := a.ArtLightboxCode.Get()
		if code == 0 {
			return
		}
		_ = a.Art.Version.Get()
		fullArt := a.ArtLightboxFullArt.Get()
		zoomed := a.ArtLightboxZoom.Get()
		compact := a.isCompact()

		title := fmt.Sprintf("Card #%d", code)
		subtitle := ""
		frameCol := theme.ColorAccent
		if db := a.GetDB(); db != nil {
			if c := db.Cards[code]; c != nil {
				if c.Name != "" {
					title = c.Name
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

		var imgW, imgH float32
		if fullArt {
			imgW, imgH = 480, 480
			if zoomed {
				imgW, imgH = 620, 620
			}
			if compact {
				imgW, imgH = 310, 310
			}
		} else {
			imgW, imgH = 390, 568
			if zoomed {
				imgW, imgH = 480, 700
			}
			if compact {
				imgW, imgH = 290, 422
			}
		}

		ui.Box().Style(
			s.Position(s.Absolute),
			s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(s.RGBA(6, 8, 14, 0.84)),
			s.Padding(theme.Sp3),
			s.Align(s.Center),
			s.Justify(s.Center),
		).OnClick(func() {
			a.CloseCardArtLightbox()
		}).Children(func() {
			ui.Column().Style(
				s.Background(theme.ColorSurface),
				s.BorderWidth(1.5),
				s.BorderColor(frameCol.Alpha(0.85)),
				s.Radius(12),
				s.Padding(theme.Sp3),
				s.Gap(theme.Sp2),
				s.Align(s.Center),
				s.MaxWidth(700),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.72)}),
				s.Enter(s.Opacity(0), s.Scale(0.94)),
				s.Exit(s.Opacity(0), s.Scale(0.96)),
				ui.Animate(&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}),
			).OnClick(func() {
				// Absorb clicks inside the modal panel so scrim click does not close it.
			}).Children(func() {
				// Header bar: Card title + Full Card / Full Art mode pills + Zoom + Close
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.Sp2), s.Wrap(true)).Children(func() {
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

				// Large Artwork Display (click image to toggle Full Card <-> Full Art)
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

				ui.Text("Click artwork to toggle Full Card / Full Art · Esc or click outside to close").Style(
					s.FontSize(10.5), s.TextColor(theme.InkMuted),
				)
			})
		})
	})
}
