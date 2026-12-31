package views

import (
	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type fieldOption[T comparable] struct {
	value T
	label string
}

func fieldChoices[T comparable](current *ui.Signal[T], save func(), options ...fieldOption[T]) {
	ui.Dynamic(func() {
		active := current.Get()
		ui.Row().Style(s.Gap(3), s.Wrap(true)).Children(func() {
			for _, opt := range options {
				button := ui.Button[string]
				if opt.value == active {
					button = ui.PrimaryButton[string]
				}
				button(opt.label).Style(s.Padding(5, 8), s.FontSize(11.5)).OnClick(func() {
					if opt.value != active {
						current.Set(opt.value)
						save()
					}
				})
			}
		})
	})
}

func (a *App) renderFieldAppearance(row func(string, func())) {
	row(a.T("duel.playmat_tint"), func() {
		fieldChoices(a.SetPlaymatTint, a.saveSettings,
			fieldOption[string]{data.MatTintOff, a.T("common.off")},
			fieldOption[string]{data.MatTintTeal, a.T("duel.tint_teal")},
			fieldOption[string]{data.MatTintIndigo, a.T("duel.tint_indigo")},
			fieldOption[string]{data.MatTintRose, a.T("duel.tint_rose")})
	})
	row(a.T("duel.field_dimming"), func() {
		fieldChoices(a.SetFieldDimming, a.saveSettings,
			fieldOption[int]{0, "0%"}, fieldOption[int]{25, "25%"},
			fieldOption[int]{50, "50%"}, fieldOption[int]{75, "75%"})
	})
	row(a.T("duel.zone_outline"), func() {
		fieldChoices(a.SetZoneOutline, a.saveSettings,
			fieldOption[string]{data.OutlineSoft, a.T("duel.outline_soft")},
			fieldOption[string]{data.OutlineDefault, a.T("common.default")},
			fieldOption[string]{data.OutlineBold, a.T("duel.outline_bold")})
	})
}

func (a *App) playmatTint() s.Color {
	if a.SetPlaymatTint != nil {
		switch a.SetPlaymatTint.Get() {
		case data.MatTintTeal:
			return s.RGBA(8, 135, 119, 0.42)
		case data.MatTintIndigo:
			return s.RGBA(77, 70, 181, 0.42)
		case data.MatTintRose:
			return s.RGBA(156, 54, 91, 0.42)
		}
	}
	return s.Transparent
}

// Only style idle borders. Game state, selection and drag cues take precedence.
func (a *App) zoneOutline(color s.Color, width float32) (s.Color, float32) {
	if a.SetZoneOutline != nil {
		switch a.SetZoneOutline.Get() {
		case data.OutlineSoft:
			return color.Alpha(0.5), 1
		case data.OutlineBold:
			return color.Mix(theme.ColorInk, 0.56), 2
		}
	}
	return color, width
}
