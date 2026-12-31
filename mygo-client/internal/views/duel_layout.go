package views

import (
	"math"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) duelLayout() string {
	if a.SetDuelLayout == nil {
		return data.LayoutArena
	}
	return a.SetDuelLayout.Get()
}

func (dc *DuelController) duelRenderLayout() string {
	return dc.App.duelLayout()
}

func (a *App) renderDuelLayoutPicker() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Shrink(0)).Children(func() {
		ui.Text(a.T("duel.field_layout")).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.ColorInk))
		ui.Dynamic(func() {
			current := a.duelLayout()
			ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
				for _, item := range []struct {
					id, label string
					angled    bool
				}{
					{data.LayoutArena, "Arena", true},
					{data.LayoutMinimalist, a.T("duel.minimalist"), false},
					{data.LayoutOmega, "YGO Omega", false},
					{data.LayoutClassic, "Classic", true},
				} {
					button := ui.Button[string]
					if item.id == current {
						button = ui.PrimaryButton[string]
					}
					button(item.label).Style(s.Grow(1), s.Padding(6, 6), s.FontSize(11.5)).OnClick(func() {
						if item.id != current {
							a.SetDuelLayout.Set(item.id)
							// Start with the familiar camera. The separate 2D/3D switch
							// can still override it, including across restarts.
							a.SetField3D.Set(item.angled)
							a.SetTopdownField.Set(!item.angled)
							a.saveSettings()
						}
					})
				}
			})
		})
	})
}

// Dimensions are unscaled. Derive the table width from the actual seven columns
// so the shared zones, phase controls and hand anchors stay on the same grid.
type duelGrid struct {
	slot, pile, row, gap      float32
	width, height             float32
	perspective, tilt, offset float32
	compact                   bool
}

func gridForLayout(layout string, compact, field3D bool) duelGrid {
	g := duelGrid{slot: 108, pile: 92, row: 94, gap: 6, height: 524, perspective: 860, tilt: 23, offset: -16}
	switch layout {
	case data.LayoutArena:
		g.slot, g.pile, g.tilt, g.offset = 94, 76, 12, -8
	case data.LayoutMinimalist:
		// Spend the space between rows on card art, keeping the same seven columns.
		g.slot, g.pile, g.row, g.gap, g.height, g.tilt = 100, 80, 100, 3, 536, 12
	case data.LayoutOmega:
		g.slot, g.pile = 94, 82
	case data.LayoutClassic:
		g.slot, g.pile, g.tilt = 102, 84, 30
	}
	g.width = 5*g.slot + 2*g.pile + 6*g.gap + 52
	if !field3D {
		g.offset = -6
	}
	if compact {
		g = duelGrid{slot: 50, pile: 44, row: 62, gap: 3, width: 376, height: 356, perspective: 560, tilt: 22, offset: -4, compact: true}
		if layout == data.LayoutMinimalist {
			g.row, g.gap = 65, 2
		}
	}
	if !field3D {
		g.tilt = 0
	}
	return g
}

func (g duelGrid) scale(width, height float32) float32 {
	pad, budget := float32(32), float32(824)
	if g.compact {
		pad, budget = 12, 570
	}
	near := 1 - (g.height/2)*float32(math.Sin(float64(g.tilt)*math.Pi/180))/g.perspective
	return clampFloat(min32((width-pad)*near/g.width, height/budget), 0.5, 1.5)
}

func (dc *DuelController) duelRailWidth() float32 {
	w := float32(348)
	switch dc.duelRenderLayout() {
	case data.LayoutClassic, data.LayoutMinimalist:
		w = 288
	case data.LayoutOmega:
		w = 308
	}
	return w * dc.duelScale()
}

func paintLayoutBackground(p *ui.Painter, r ui.Rect, layout string) {
	var glow s.Color
	switch layout {
	case data.LayoutMinimalist:
		p.Fill(r, s.Hex("#14181C"), 0)
		return
	case data.LayoutOmega:
		glow = s.Hex("#164555")
	case data.LayoutClassic:
		glow = s.Hex("#69351B")
	default:
		paintArenaSky(p, r)
		return
	}
	p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.48}, Stops: []ui.GradientStop{
		{Color: glow.Alpha(0.86), At: 0}, {Color: glow.Alpha(0.45), At: 0.52}, {Color: s.RGBA(4, 5, 15, 0.90), At: 1},
	}}, 0)
}

func fieldAccent(layout string, con int) s.Color {
	switch layout {
	case data.LayoutMinimalist:
		if con == 1 {
			return s.Hex("#E4C6B5")
		}
		return s.Hex("#A2DECE")
	case data.LayoutOmega:
		if con == 1 {
			return s.Hex("#F484C6")
		}
		return s.Hex("#5BE6EF")
	case data.LayoutClassic:
		if con == 1 {
			return s.Hex("#FA887D")
		}
		return s.Hex("#75AEFF")
	}
	return theme.ColorAccent
}

type duelPhaseButton struct {
	lbl        string
	match, can bool
	click      func()
}

// The presets share the same legal phase actions. Use the empty columns on the
// center line, leaving both extra monster zones free for targeting and drops.
func (dc *DuelController) renderLayoutPhases(st *duel.DuelState, layout string, g duelGrid, sc float32, phases []duelPhaseButton) {
	turn := dc.App.Tf("duel.turn_fmt", max(1, st.Turn))
	accent := fieldAccent(layout, st.TurnPlayer)
	chip := func(ph duelPhaseButton, w, h, rad float32) {
		fg, bg, border := theme.TextSecondary, s.RGBA(7, 11, 23, 0.94), accent.Alpha(0.34)
		if ph.match {
			fg, bg, border = s.Hex("#091323"), accent, accent
		} else if ph.can {
			fg, bg, border = theme.ColorInk, s.Hex("#205997"), s.Hex("#70B6FF")
		}
		if layout == data.LayoutOmega && (ph.match || ph.can) {
			fg, bg, border = accent, s.RGBA(5, 18, 30, 0.94), accent
			if ph.can {
				fg, border = theme.ColorInk, theme.DuelCyan
			}
		}
		if layout == data.LayoutMinimalist && !ph.match {
			bg = s.Hex("#1B2126")
			if ph.can {
				fg, border = accent, accent
				bg = bg.Mix(accent, 0.12)
			}
		}
		el := ui.Box().Style(s.Width(w), s.Height(h), s.Radius(rad), s.Align(s.Center), s.Justify(s.Center), s.Background(bg), s.BorderWidth(1.3), s.BorderColor(border))
		if layout == data.LayoutOmega {
			el = el.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Border(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W - 8, H: r.H - 8}, border.Alpha(0.45), 1, rad-4)
			})
		}
		if ph.can && ph.click != nil {
			el = el.Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Hex("#347CBA")), s.BorderColor(theme.ColorInk))).OnClick(ph.click)
		}
		el.Children(func() {
			ui.Text(ph.lbl).Style(s.FontSize(clampFloat(w*0.36, 11, 16)), s.FontWeight(s.Bold), s.TextColor(fg))
			if (layout == data.LayoutOmega || layout == data.LayoutMinimalist) && ph.match {
				turnColor := theme.TextSecondary
				if layout == data.LayoutMinimalist {
					turnColor = fg
				}
				ui.Text(turn).Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(turnColor))
			}
		})
	}
	sub, _ := st.BattleSubPhaseLabel()
	step := (g.slot + g.gap) * sc
	ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Direction(s.Stacked), s.Justify(s.Center), s.Align(s.Center), s.Y((g.offset-2)*sc)).Children(func() {
		if layout == data.LayoutOmega || layout == data.LayoutMinimalist {
			// During battle the left action advances to Main 2.
			left := phases[3]
			if st.IsBattlePhase() || phases[4].can {
				left = phases[4]
			}
			left.match = false
			right := phases[5]
			right.match = false
			d := min32(step*0.74, 88)
			h, radius := d, d/2
			if layout == data.LayoutMinimalist {
				h, radius = 38, 6
			}
			for i, ph := range []duelPhaseButton{left, {lbl: st.PhaseLabel(), match: true}, right} {
				ui.Box().Style(s.X(float32(i-1) * 2 * step)).Children(func() { chip(ph, d, h, radius) })
			}
		} else {
			for i := 0; i < 3; i++ {
				ui.Row().Style(s.X(float32(i-1)*2*step), s.Gap(3)).Children(func() {
					w := min32(44, step*0.42)
					chip(phases[2*i], w, 28, 2)
					chip(phases[2*i+1], w, 28, 2)
				})
			}
		}
		if sub != "" {
			ui.Text(sub).Style(s.Y(min32(48, step*0.42)), s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(accent))
		}
	})
}

// Draw only behind the cards. Custom playmats and field spell art can still
// occupy the full surface, and selectable/targeted slots keep their own cues.
func paintLayoutMat(p *ui.Painter, r ui.Rect, layout string) {
	if layout == data.LayoutMinimalist {
		p.Fill(r, s.RGBA(36, 42, 48, 0.66), 10)
	} else if layout == data.LayoutClassic {
		for con := range 2 {
			y := r.Y + r.H*0.025
			if con == 0 {
				y = r.Y + r.H*0.60
			}
			band := ui.Rect{X: r.X + r.W*0.146, Y: y, W: r.W * 0.708, H: r.H * 0.375}
			p.Fill(band, s.RGBA(5, 8, 15, 0.78), 2)
			p.Border(band, fieldAccent(layout, con).Alpha(0.76), 2, 2)
		}
	} else if layout == data.LayoutOmega {
		p.FillGradient(r, ui.LinearGradient{From: s.RGBA(43, 15, 48, 0.56), To: s.RGBA(4, 39, 48, 0.65), Angle: 180}, 18)
	}
}
