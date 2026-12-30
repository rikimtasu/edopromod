package views

import (
	"fmt"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Each tile shows the orientation and side the card will have after selection.
func (dc *DuelController) renderPositionChoices(pr duel.Prompt) {
	sz := ui.Current().Size().Get()
	w := min32(168, (sz.Width-80)/2)
	h := min32(w-24, 136)
	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(min32(410, sz.Height-144))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Justify(s.Center)).Children(func() {
			posIdx := 0
			for _, opt := range []struct {
				pos  uint32
				name string
			}{
				{duel.PosFaceUpAttack, dc.App.T("duel.pos_atk")},
				{duel.PosFaceDownAttack, dc.App.T("duel.pos_fd_atk")},
				{duel.PosFaceUpDefense, dc.App.T("duel.pos_def")},
				{duel.PosFaceDownDefense, dc.App.T("duel.pos_set")},
			} {
				if uint32(pr.PosMask)&opt.pos == 0 {
					continue
				}
				posIdx++
				keyNum := posIdx
				bm := dc.App.Art.CardBack()
				if opt.pos&duel.PosFaceUp != 0 && pr.EffectCode != 0 {
					bm = dc.App.Art.Get(pr.EffectCode)
				}
				rotation, accent := float32(0), theme.ColorAccentBright
				if opt.pos == duel.PosFaceUpDefense || opt.pos == duel.PosFaceDownDefense {
					rotation, accent = -90, theme.DuelCyan
				}
				ui.Column().Style(s.Width(w), s.Align(s.Center), s.Gap(8), s.Padding(10, 5), s.Background(theme.ColorCanvas), s.BorderWidth(1), s.BorderColor(accent.Alpha(0.48)), s.Radius(10), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.ColorSurfaceHover), s.BorderColor(accent))).OnClick(func() {
					dc.Session.SendInt(int32(opt.pos))
				}).Children(func() {
					ui.Box().Style(s.Direction(s.Stacked)).Children(func() {
						ui.Image(bm).Fit(ui.Contain).Style(s.Width(h*59/86), s.Height(h), s.Rotate(rotation), s.Radius(4))
						ui.Box().Style(s.Position(s.Absolute), s.Top(3), s.Left(3)).Children(func() {
							renderKeycapBadge(fmt.Sprintf("%d", keyNum), accent)
						})
					})
					ui.Text(opt.name).Style(s.FontSize(12), s.TextColor(accent), s.FontWeight(s.Bold), s.TextAlign(s.Center))
				})
			}
		})
	})
}

// Keep the choice independent of the board preset, including on compact screens.
func (a *App) renderHandArrangement() {
	a.duelChoicePair(a.SetFanHands, a.T("duel.hand_straight"), a.T("duel.hand_fan"))
}

func (a *App) duelChoicePair(value *ui.Signal[bool], off, on string) {
	ui.Dynamic(func() {
		active := value.Get()
		ui.Row().Style(s.Background(theme.ColorCanvas), s.Radius(7), s.Padding(3), s.Gap(3)).Children(func() {
			for i, label := range []string{off, on} {
				choice := i == 1
				button := ui.Button[string]
				if choice == active {
					button = ui.PrimaryButton[string]
				}
				button(label).Style(s.MinWidth(66), s.Padding(5, 10), s.FontSize(12), s.Radius(5)).OnClick(func() {
					if active != choice {
						value.Set(choice)
						a.saveSettings()
					}
				})
			}
		})
	})
}

func styleDuelDialog(panel ui.Element, width float32) {
	sz := ui.Current().Size().Get()
	pad := float32(20)
	if sz.Width < 500 {
		pad = 13
	}
	panel.Style(
		s.Width(min32(width, sz.Width-24)), s.MaxWidth(width), s.MaxHeight(sz.Height-24),
		s.Background(theme.NeosFieldGlass), s.BorderWidth(1), s.BorderColor(theme.NeosRim),
		s.Radius(14), s.Padding(pad), s.Gap(14),
		s.Shadow(theme.ModalCardShadow),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{From: theme.NeosSignal.Alpha(0.08), To: s.Transparent, Angle: 135}, 14)
		p.Line(r.X+16, r.Y+1, r.X+r.W-16, r.Y+1, 1.3, theme.NeosRimTop)
	})
}

func duelDialogHeading(icon *ui.SVG, title string, accent s.Color) {
	ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(9), s.Background(accent.Alpha(0.12))).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(accent))
		})
		ui.Text(title).Style(s.MinWidth(0), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk))
	})
}

func (dc *DuelController) renderOnlineCPUSettings() {
	sess := dc.Session
	if sess == nil || sess.Mode != "online" || sess.State == nil || dc.isSpectating() || sess.State.RevealAll {
		return
	}
	a := dc.App
	cfg := a.Config
	level := ui.NewSignal(cfg.OnlineCPULevel)
	style := ui.NewSignal(cfg.OnlineCPUStyle)
	matchSection(a.T("duel.cpu_auto"), func() {
		matchSettingRow(a.T("duel.cpu_level"), func() {
			ui.Select(level, data.CPULevels).Style(s.Width(164))
		})
		matchSettingRow(a.T("solo.cpu_style"), func() {
			ui.Select(style, data.CPUStyles).Style(s.Width(164))
		})
		ui.Text(a.T("duel.cpu_hint")).Style(s.FontSize(11.5), s.TextColor(theme.TextSecondary))
	})
	ui.Effect(func() {
		l, st := level.Get(), style.Get()
		if cfg.OnlineCPULevel == l && cfg.OnlineCPUStyle == st {
			return
		}
		cfg.OnlineCPULevel, cfg.OnlineCPUStyle = l, st
		sess.SetOnlineCPU(l, st)
		if err := cfg.Save(); err != nil {
			a.ShowToast(a.Tf("common.save_failed", err.Error()))
		}
	})
}

func matchSettingRow(label string, right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(right)
	})
}

func matchSection(title string, content func()) {
	gap, pad := float32(9), float32(12)
	if ui.Current().Size().Get().Height <= 760 {
		gap, pad = 5, 9
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(gap), s.Padding(pad), s.Background(theme.ColorCanvas.Alpha(0.58)), s.Radius(10), s.BorderWidth(1), s.BorderColor(theme.BorderSubtle)).Children(func() {
		ui.Text(title).Style(s.FontSize(10.5), s.LetterSpacing(1.3), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccentBright))
		content()
	})
}

func (a *App) matchToggle(label string, value *ui.Signal[bool], invert bool) {
	matchSettingRow(label, func() {
		ui.Dynamic(func() {
			on := value.Get() != invert
			text, fg, bg := a.T("common.off"), theme.TextSecondary, theme.ColorSurfaceRaised
			if on {
				text, fg, bg = a.T("common.on"), theme.DuelEmerald, theme.DuelEmerald.Alpha(0.13)
			}
			ui.Button(text).Style(s.Width(62), s.Padding(5, 8), s.FontSize(12), s.Radius(7), s.Background(bg), s.TextColor(fg), s.BorderColor(fg.Alpha(0.35)), s.Hover(s.BorderColor(fg))).OnClick(func() {
				value.Set(!value.Get())
				a.saveSettings()
			})
		})
	})
}
