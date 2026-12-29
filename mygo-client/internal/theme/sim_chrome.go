package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Metallic & machined-surface Oklab gradients (allocated once at package level for pointer identity).
var (
	MetallicGoldBorder = ui.LinearGradient{
		From:  s.Hex("#F5DC98"),
		To:    s.Hex("#8E6420"),
		Angle: 135,
		Oklab: true,
	}
	MetallicCyanBorder = ui.LinearGradient{
		From:  s.Hex("#7BE6FF"),
		To:    s.Hex("#1E638C"),
		Angle: 135,
		Oklab: true,
	}
	MetallicSteelBorder = ui.LinearGradient{
		From:  s.Hex("#4B5D7A"),
		To:    s.Hex("#1D2536"),
		Angle: 145,
		Oklab: true,
	}
	MetallicCrimsonBorder = ui.LinearGradient{
		From:  s.Hex("#F47488"),
		To:    s.Hex("#7F2234"),
		Angle: 135,
		Oklab: true,
	}
	SimPanelGradient = ui.LinearGradient{
		From:  s.Hex("#151C2B"),
		To:    s.Hex("#0D121E"),
		Angle: 180,
		Oklab: true,
	}
	SimTrayGradient = ui.LinearGradient{
		From:  s.Hex("#090C14"),
		To:    s.Hex("#0F1522"),
		Angle: 180,
		Oklab: true,
	}
	SimGoldBannerGradient = ui.LinearGradient{
		From:  s.Hex("#282014"),
		To:    s.Hex("#0F1420"),
		Angle: 132,
		Oklab: true,
	}
	SimCyanBannerGradient = ui.LinearGradient{
		From:  s.Hex("#102436"),
		To:    s.Hex("#0D1320"),
		Angle: 132,
		Oklab: true,
	}
	SimHeaderBarGradient = ui.LinearGradient{
		From:  s.Hex("#121826"),
		To:    s.Hex("#0A0E17"),
		Angle: 180,
		Oklab: true,
	}
	SimLPPlayerGradient = ui.LinearGradient{
		From:  s.Hex("#112136"),
		To:    s.Hex("#09111E"),
		Angle: 165,
		Oklab: true,
	}
	SimLPOppGradient = ui.LinearGradient{
		From:  s.Hex("#291320"),
		To:    s.Hex("#110B15"),
		Angle: 165,
		Oklab: true,
	}
)

// ChamferRectPath builds an 8-vertex 45-degree chamfered rectangle path.
func ChamferRectPath(r ui.Rect, cut float32) *ui.Path {
	return AsymChamferPath(r, cut, cut, cut, cut)
}

// AsymChamferPath builds a chamfered rectangle with independent corner cuts (tl, tr, br, bl).
func AsymChamferPath(r ui.Rect, tl, tr, br, bl float32) *ui.Path {
	maxCut := r.W * 0.42
	if r.H*0.42 < maxCut {
		maxCut = r.H * 0.42
	}
	clamp := func(v float32) float32 {
		if v < 0 {
			return 0
		}
		if v > maxCut {
			return maxCut
		}
		return v
	}
	tl, tr, br, bl = clamp(tl), clamp(tr), clamp(br), clamp(bl)
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	var p ui.Path
	p.MoveTo(x0+tl, y0)
	p.LineTo(x1-tr, y0)
	if tr > 0 {
		p.LineTo(x1, y0+tr)
	}
	p.LineTo(x1, y1-br)
	if br > 0 {
		p.LineTo(x1-br, y1)
	}
	p.LineTo(x0+bl, y1)
	if bl > 0 {
		p.LineTo(x0, y1-bl)
	}
	p.LineTo(x0, y0+tl)
	p.Close()
	return &p
}

// PaintCornerBrackets draws crisp metallic L-brackets at all four corners of r.
func PaintCornerBrackets(p *ui.Painter, r ui.Rect, arm, width float32, col s.Color) {
	if r.W < 10 || r.H < 10 {
		return
	}
	if arm > r.W*0.35 {
		arm = r.W * 0.35
	}
	if arm > r.H*0.35 {
		arm = r.H * 0.35
	}
	x0, y0, x1, y1 := r.X+1, r.Y+1, r.X+r.W-1, r.Y+r.H-1
	// Top-left
	p.Line(x0, y0, x0+arm, y0, width, col)
	p.Line(x0, y0, x0, y0+arm, width, col)
	// Top-right
	p.Line(x1-arm, y0, x1, y0, width, col)
	p.Line(x1, y0, x1, y0+arm, width, col)
	// Bottom-left
	p.Line(x0, y1, x0+arm, y1, width, col)
	p.Line(x0, y1-arm, x0, y1, width, col)
	// Bottom-right
	p.Line(x1-arm, y1, x1, y1, width, col)
	p.Line(x1, y1-arm, x1, y1, width, col)
}

// PaintChamferPlate paints a full 8-corner chamfered metallic card-sim plaque.
func PaintChamferPlate(p *ui.Painter, r ui.Rect, cut float32, fill ui.LinearGradient, borderGrad ui.LinearGradient, accent s.Color) {
	if r.W < 8 || r.H < 8 {
		return
	}
	outer := ChamferRectPath(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, cut)
	p.FillPathGradient(outer, fill)
	// Subtle inner dark frame bevel
	inner := ChamferRectPath(ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: r.H - 6}, max(2, cut-2))
	p.StrokePath(inner, 0.9, s.RGBA(255, 255, 255, 0.05))
	// Metallic outer stroke
	p.StrokePathGradient(outer, 1.35, borderGrad)
	// Crisp accent top bar along the flat top edge
	if accent.A > 0 && r.W > cut*2+12 {
		p.Line(r.X+cut+4, r.Y+1.5, r.X+r.W-cut-4, r.Y+1.5, 1.5, accent.Alpha(0.75))
	}
}

// PaintAsymPlaque paints an asymmetric cut-corner duel plaque (sharp top-left/bottom-right, chamfered top-right/bottom-left).
func PaintAsymPlaque(p *ui.Painter, r ui.Rect, cut float32, fill ui.LinearGradient, borderGrad ui.LinearGradient, accent s.Color) {
	if r.W < 8 || r.H < 8 {
		return
	}
	path := AsymChamferPath(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, 2, cut, 2, cut)
	p.FillPathGradient(path, fill)
	// Subtle diagonal machined tech stripes on the right third
	if r.W > 120 {
		sx := r.X + r.W - cut - 36
		for i := 0; i < 3; i++ {
			ox := sx + float32(i)*10
			p.Line(ox, r.Y+3, ox-16, r.Y+r.H-3, 1, accent.Alpha(0.08))
		}
	}
	// Left vertical accent blade
	if accent.A > 0 {
		p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + 2, W: 3, H: max(0, r.H-cut-4)}, accent, 0)
	}
	p.StrokePathGradient(path, 1.25, borderGrad)
}

// PaintSimPanel paints a crisp machined dark card-sim panel with subtle inset bevel and corner ticks.
func PaintSimPanel(p *ui.Painter, r ui.Rect, accent s.Color) {
	if r.W < 8 || r.H < 8 {
		return
	}
	p.FillGradient(r, SimPanelGradient, 4)
	p.InsetShadow(r, 4, 0, 1, 6, 0, s.RGBA(0, 0, 0, 0.45))
	// Subtle top metallic accent edge + corner ticks
	if accent.A > 0 {
		p.Line(r.X+1, r.Y+1, r.X+min(r.W*0.32, 96), r.Y+1, 1.6, accent.Alpha(0.72))
		p.Line(r.X+1, r.Y+1, r.X+1, r.Y+12, 1.6, accent.Alpha(0.72))
	}
}

// PaintDiamondEmblem paints a small crisp rotated diamond ornament centered in r.
func PaintDiamondEmblem(p *ui.Painter, r ui.Rect, col s.Color) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	rad := min(r.W, r.H) * 0.44
	var d ui.Path
	d.MoveTo(cx, cy-rad)
	d.LineTo(cx+rad, cy)
	d.LineTo(cx, cy+rad)
	d.LineTo(cx-rad, cy)
	d.Close()
	p.FillPath(&d, col)
}

// PaintArenaBackdrop paints a subtle dark obsidian tabletop grid + directional ambient light.
func PaintArenaBackdrop(p *ui.Painter, r ui.Rect, accent s.Color) {
	if r.W < 16 || r.H < 16 {
		return
	}
	p.FillGradient(r, SimPanelGradient, 4)
	// Subtle tactical diagonal lattice strictly clipped inside the panel bounds.
	p.Clip(r, 4, func() {
		step := float32(34)
		gridCol := s.RGBA(180, 205, 240, 0.035)
		for x := r.X - r.H; x < r.X+r.W; x += step {
			p.Line(x, r.Y+r.H, x+r.H*0.65, r.Y, 1, gridCol)
		}
		// Ambient directional spotlight from upper-right
		p.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: 0.82, Y: 0.18},
			Stops: []ui.GradientStop{
				{Color: accent.Alpha(0.14), At: 0},
				{Color: accent.Alpha(0.03), At: 0.45},
				{Color: s.Transparent, At: 0.85},
			},
		}, 4)
	})
	PaintCornerBrackets(p, r, 11, 1.4, accent.Alpha(0.55))
}
