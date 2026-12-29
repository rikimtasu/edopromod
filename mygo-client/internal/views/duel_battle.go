package views

import (
	"fmt"
	"math"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type battlePath struct {
	from, control, to ui.Point
	unit              float32
}

const battleContact = 0.32

func battleTrajectory(r ui.Rect, ev duel.VisualEvent, anchor func(int, uint32, int) (float32, float32)) battlePath {
	sx, sy := anchor(ev.FromCon, ev.FromLoc, ev.FromSeq)
	loc, seq := ev.ToLoc, ev.ToSeq
	if loc == 0 {
		// A direct attack lands on the defending side, inside the play area.
		// Using the projected back row keeps it clear of the hands and toolbar.
		loc, seq = duel.LocSZone, 2
	}
	tx, ty := anchor(ev.ToCon, loc, seq)
	unit := battleScale(r)
	dx, dy := tx-sx, ty-sy
	return battlePath{
		from: ui.Point{X: sx, Y: sy}, to: ui.Point{X: tx, Y: ty}, unit: unit,
		control: ui.Point{
			X: (sx+tx)/2 - clampFloat(dy*.24, -68*unit, 68*unit),
			Y: (sy+ty)/2 + clampFloat(dx*.24, -68*unit, 68*unit),
		},
	}
}

func battleScale(r ui.Rect) float32 {
	return clampFloat(min32(r.W/950, r.H/825), 0.48, 1.55)
}

// The field card is already gone when the destroy message arrives. Reassemble
// its image at the old anchor, then separate the pieces with a short fall.
func paintCardFragments(p *ui.Painter, bm *ui.Bitmap, cx, cy, unit, t float32) {
	iw, ih := bm.Size()
	const cols, rows = 3, 4
	w, h := float32(iw)/cols, float32(ih)/rows
	drift := t * (2 - t)
	alpha := clamp01((0.94 - t) / 0.50)
	if alpha <= 0 {
		return
	}
	for i := 0; i < cols*rows; i++ {
		x, y := float32(i%cols), float32(i/cols)
		src := ui.Rect{X: x * w, Y: y * h, W: w, H: h}
		vx, vy := float32(math.Sin(float64(i)*7.13)), float32(math.Cos(float64(i)*3.33))
		px := cx + unit*((x-1)*(20+drift*28)+vx*drift*23)
		py := cy + unit*((y-1.5)*(22+drift*20)+vy*drift*14+t*t*76)
		scale := unit * (1 - t*t)
		dst := ui.Rect{X: px - 10*scale, Y: py - 11*scale, W: 20 * scale, H: 22 * scale}
		p.Transform(rotateAround(px, py, vx*t*3), func() {
			p.ImageRegion(bm, src, dst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, alpha)})
			p.Border(dst, theme.MillenniumGoldBright.Alpha(0.78*alpha), 1, 1)
		})
	}
}

func paintLPBurst(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce, lethal bool, anchor func(int, uint32, int) (float32, float32)) {
	unit := battleScale(r)
	col, sign := s.Hex("#FF7183"), "−"
	if it.ev.Kind == duel.VisualRecover {
		col, sign = theme.DuelEmerald, "+"
	} else if lethal {
		col = theme.MillenniumGoldBright
	}
	alpha := clamp01(t/0.16) * clamp01((1-t)/0.24)
	cx, cy := anchor(it.ev.ToCon, duel.LocSZone, 2)
	if !reduce {
		cy += unit * (42 - 28*easeSnappy(t) - 22*t)
	}
	cy = clampFloat(cy, r.Y+44, r.Y+r.H-36)
	font := clampFloat(32*unit, 20, 44)
	if lethal {
		font *= 1.15
	}
	value := p.ShapeText(fmt.Sprintf("%s%d", sign, it.ev.Amount), s.Of(s.Font(theme.UIFontMono), s.FontSize(font), s.FontWeight(s.Bold)), 0)
	label := "LP"
	if lethal {
		label = "FINAL BLOW"
	}
	caption := p.ShapeText(label, s.Of(s.FontSize(max32(10, font*0.38)), s.FontWeight(s.Bold), s.LetterSpacing(1)), 0)
	width := value.Width + caption.Width + 30
	height := value.Height + 4
	draw := func() {
		x, y := cx-width/2, cy-height/2
		plate := ui.Rect{X: x, Y: y, W: width, H: height}
		p.Fill(plate, s.RGBA(6, 10, 20, 0.92*alpha), 7)
		p.Border(plate, col.Alpha(0.70*alpha), 1.4, 7)
		p.Text(value, x+11, cy-value.Height/2, col.Alpha(alpha))
		p.Text(caption, x+value.Width+19, cy-caption.Height/2, theme.ColorInk.Alpha(alpha))
	}
	if reduce {
		draw()
		return
	}
	if lethal {
		flash := clamp01((0.35 - t) / 0.35)
		if flash > 0 {
			p.Fill(r, col.Alpha(0.16*flash), 0)
		}
		battleGlow(p, ui.Point{X: cx, Y: cy}, 130*unit, col, 0.56*alpha)
		// Master Duel-style radial shatter rays on final blow
		for i := 0; i < 10; i++ {
			ang := float64(i)*math.Pi/5 + 0.18
			inner := (24 + 40*t) * unit
			outer := (72 + 120*easeSnappy(clamp01(t/0.45))) * unit
			var rayPath ui.Path
			rayPath.MoveTo(cx+float32(math.Cos(ang))*inner, cy+float32(math.Sin(ang))*inner).
				LineTo(cx+float32(math.Cos(ang))*outer, cy+float32(math.Sin(ang))*outer)
			p.StrokePath(&rayPath, 2.2, col.Alpha(0.75*alpha))
		}
	}
	scale := 0.84 + 0.16*easeSnappy(clamp01(t/0.32)) + 0.10*float32(math.Sin(math.Pi*float64(clamp01(t/0.24))))
	p.Transform(scaleAround(cx, cy, scale), draw)
}

func (b battlePath) point(u float32) ui.Point {
	x, y := quadBezier(b.from.X, b.from.Y, b.control.X, b.control.Y, b.to.X, b.to.Y, u)
	return ui.Point{X: x, Y: y}
}

// Unit tangent and normal keep the chevrons, blade and sparks aligned even
// when the opponent attacks diagonally or the table perspective changes.
func (b battlePath) tangent(u float32) (float32, float32) {
	x, y := quadBezierDeriv(b.from.X, b.from.Y, b.control.X, b.control.Y, b.to.X, b.to.Y, u)
	d := max32(1, float32(math.Hypot(float64(x), float64(y))))
	return x / d, y / d
}

func battleGlow(p *ui.Painter, c ui.Point, radius float32, col s.Color, alpha float32) {
	if alpha < 0.01 || radius < 1 {
		return
	}
	p.FillRadialGradient(ui.Rect{X: c.X - radius, Y: c.Y - radius, W: radius * 2, H: radius * 2}, ui.RadialGradient{
		Radius: radius, Stops: []ui.GradientStop{
			{Color: col.Alpha(alpha), At: 0}, {Color: col.Alpha(alpha * 0.38), At: 0.42}, {Color: col.Alpha(0), At: 1},
		},
	}, radius)
}

// Draw a tapered ribbon with a sharp tip. The renderer's Line primitive is
// axis-aligned, so oblique strokes and particles use paths throughout.
func (b battlePath) ribbon(p *ui.Painter, tail, head, width, offset float32, col s.Color) {
	if head-tail < 0.002 {
		return
	}
	var path ui.Path
	const segments = 16
	for i := 0; i <= segments*2; i++ {
		v := float32(min(i, segments*2-i)) / segments
		u := tail + (head-tail)*v
		pt := b.point(u)
		dx, dy := b.tangent(u)
		w := width * v * min32(1, (1-v)*6)
		if i > segments {
			w = -w
		}
		x, y := pt.X-dy*(w+offset), pt.Y+dx*(w+offset)
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	p.FillPath(path.Close(), col)
}

func paintBattle(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	b := battleTrajectory(r, it.ev, anchor)
	col, unit := it.accent, b.unit
	if it.ev.Kind == duel.VisualAttack && it.ev.ToLoc == 0 {
		// Don't put monster targeting brackets around an unrelated spell card.
		a := clamp01(t/0.10) * clamp01((1-t)/0.22)
		l := p.ShapeText("DIRECT ATTACK", s.Of(s.FontSize(clampFloat(15*unit, 11, 18)), s.FontWeight(s.Bold), s.LetterSpacing(1.2)), 0)
		box := ui.Rect{X: b.to.X - l.Width/2 - 12, Y: b.to.Y - l.Height/2 - 6, W: l.Width + 24, H: l.Height + 12}
		p.Fill(box, s.RGBA(7, 12, 22, 0.94*a), 6)
		p.Border(box, col.Alpha(a), 1.5, 6)
		p.Text(l, box.X+12, box.Y+6, col.Alpha(a))
	}
	if reduce {
		alpha := clamp01((1 - t) / 0.25)
		if it.ev.Kind == duel.VisualAttack {
			paintCurvedArrow(p, b.from.X, b.from.Y, b.control.X, b.control.Y, b.to.X, b.to.Y, 0.12, 0.9, 3*unit, 13*unit, col, theme.ColorInk, alpha, false)
		} else {
			p.StrokePath(circlePath(b.to.X, b.to.Y, 32*unit), 2, col.Alpha(alpha))
		}
		return
	}
	if it.ev.Kind == duel.VisualAttack {
		// Lock on without suggesting that damage has already been dealt.
		alpha := clamp01(t/0.12) * clamp01((1-t)/0.24)
		head := 0.9 * easeSnappy(clamp01(t/0.48))
		battleGlow(p, b.from, 64*unit, col, 0.40*alpha)
		b.ribbon(p, 0.04, head, 6*unit, 0, col.Alpha(0.36*alpha))
		b.ribbon(p, 0.04, head, 1.8*unit, 0, col.Alpha(0.94*alpha))
		for i := 0; i < 4; i++ {
			phase := float32(math.Mod(float64(t)*1.15+float64(i)/4, 1))
			u := 0.10 + phase*0.78
			if u > head {
				continue
			}
			pt := b.point(u)
			dx, dy := b.tangent(u)
			size := 10 * unit
			var mark ui.Path
			mark.MoveTo(pt.X-(dx+dy)*size, pt.Y-(dy-dx)*size).LineTo(pt.X, pt.Y).LineTo(pt.X-(dx-dy)*size, pt.Y-(dy+dx)*size)
			a := alpha * clamp01(phase*6) * clamp01((1-phase)*6)
			p.StrokePath(&mark, 6*unit, theme.ColorCanvas.Alpha(0.78*a))
			p.StrokePath(&mark, 3.4*unit, col.Mix(theme.ColorInk, 0.45).Alpha(a))
		}
		if it.ev.ToLoc == 0 {
			return
		}
		lock := easeSnappy(clamp01(t / 0.44))
		for _, sx := range []float32{-1, 1} {
			for _, sy := range []float32{-1, 1} {
				x := b.to.X + sx*unit*(48-16*lock)
				y := b.to.Y + sy*unit*(60-18*lock)
				var corner ui.Path
				corner.MoveTo(x-sx*13*unit, y).LineTo(x, y).LineTo(x, y-sy*13*unit)
				p.StrokePath(&corner, 5*unit, theme.ColorCanvas.Alpha(alpha*0.86))
				p.StrokePath(&corner, 2.6*unit, col.Alpha(alpha))
			}
		}
		return
	}

	// Resolve the strike at ~368 ms on normal speed (1150ms * 0.32), so the lunge
	// reads clearly across the board before the impact slash and LP burst fire.
	strength := clampFloat(float32(it.ev.ATK)/3000, 0, 1)
	if t < battleContact+0.20 {
		u := clamp01(t / battleContact)
		head := u * (0.34 + 0.66*u)
		tail := clamp01((t - 0.11) / (battleContact + 0.11))
		fade := clamp01((battleContact + 0.20 - t) / 0.20)
		w := unit * (13 + 5*strength)
		b.ribbon(p, tail, head, w*1.7, 0, col.Alpha(0.19*fade))
		b.ribbon(p, tail, head, w, 0, col.Alpha(0.86*fade))
		b.ribbon(p, tail, head, w*0.46, 0, s.RGBA(255, 250, 224, 0.98*fade))
		for _, side := range []float32{-1, 1} {
			b.ribbon(p, tail, head*0.9, 2*unit, side*w*1.25, col.Alpha(0.72*fade))
		}
		tip := b.point(head)
		battleGlow(p, tip, 58*unit, col, 0.84*fade)
		battleGlow(p, tip, 19*unit, theme.ColorInk, fade)
	}
	if t < battleContact {
		return
	}
	u := (t - battleContact) / (1 - battleContact)
	dx, dy := b.tangent(1)
	// Cut diagonally across the direction of travel and pull the tail through.
	paintImpact(p, b.to, dx, dy, unit*(0.86+strength*0.2), u, col)
}

func paintImpact(p *ui.Painter, c ui.Point, dx, dy, unit, u float32, col s.Color) {
	fade := (1 - u) * (1 - u)
	light := s.Hex("#FFFAEA")
	battleGlow(p, c, 100*unit, col, 0.83*fade)
	battleGlow(p, c, 42*unit, light, clamp01(1-u*3))
	if u < 0.78 {
		v := u / 0.78
		radius := (10 + 64*v*(2-v)) * unit
		p.StrokePath(circlePath(c.X, c.Y, radius), 3*unit*(1-v)+0.6, col.Alpha(0.72*(1-v)))
	}
	if u < 0.66 {
		v := u / 0.66
		// Two quadratic edges give the slash a curved, pointed silhouette.
		ax, ay := dx*0.78-dy*0.625, dy*0.78+dx*0.625
		length := unit * 105
		lo, hi := -0.88+1.88*v*v, 0.12+0.88*easeSnappy(v)
		for _, edge := range []struct {
			w     float32
			color s.Color
		}{{28, col.Alpha(0.32)}, {14, col}, {6, light}} {
			w := edge.w * unit * (1 - v)
			var blade ui.Path
			blade.MoveTo(c.X+ax*length*lo, c.Y+ay*length*lo).
				QuadTo(c.X-ay*w, c.Y+ax*w, c.X+ax*length*hi, c.Y+ay*length*hi).
				QuadTo(c.X+ay*w*1.6, c.Y-ax*w*1.6, c.X+ax*length*lo, c.Y+ay*length*lo).Close()
			p.FillPath(&blade, edge.color.Alpha(1-v*v))
		}
	}
	for i := 0; i < 16; i++ {
		angle := float64(i) * 2.39996
		sin, cos := math.Sincos(angle)
		x, y := float32(cos), float32(sin)
		v := clamp01(u * (1 + float32(i%4)*0.19))
		if v >= 1 {
			continue
		}
		d := (10 + float32(54+i%5*15)*v*(2-v)) * unit
		px, py := c.X+(x+dx*0.28)*d, c.Y+(y+dy*0.28)*d+v*v*25*unit
		length := unit * (1 - v) * float32(12+i%3*8)
		w := unit * (1 - v) * 2.4
		var spark ui.Path
		spark.MoveTo(px+x*length, py+y*length).LineTo(px-y*w, py+x*w).LineTo(px+y*w, py-x*w).Close()
		p.FillPath(&spark, col.Mix(light, float32(i%3)*0.4).Alpha(1-v*v))
	}
}
