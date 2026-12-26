package views

import (
	"math"
	"time"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Normalized against the event lifetime, so the face, label and field artwork
// stay in sync when the duel speed changes.
const (
	summonHold        = 0.38
	summonLanding     = 0.61
	summonEnd         = 0.68
	moveLandingStart  = 0.78
	moveLandingEnd    = 0.92
	posChangeFadeIn   = 0.84
	posChangeFadeDone = 0.94
)

func isSummon(k duel.VisualEventKind) bool {
	return k == duel.VisualSummon || k == duel.VisualSpSummon || k == duel.VisualFlipSummon
}

func fieldCardSize(slotW, slotH float32, defense bool) (float32, float32) {
	if defense {
		slotW, slotH = slotH, slotW
	}
	const ratio = 59.0 / 86.0
	h := min32(slotH-4, (slotW-4)/ratio)
	return h * ratio, h
}

func (fx *DuelFX) hasSummon(con, seq int, code uint32) bool {
	if code == 0 {
		return false
	}
	fx.mu.Lock()
	defer fx.mu.Unlock()
	for _, it := range fx.events {
		if isSummon(it.ev.Kind) && it.ev.ToCon == con && it.ev.ToSeq == seq && it.ev.Code == code {
			return true
		}
	}
	return false
}

// hasSlotTransition reports whether a field slot currently has an active
// summon reveal, incoming card flight (VisualMove), or in-place flip/rotation
// (VisualPosChange) so the static board card can yield cleanly until handoff.
func (fx *DuelFX) hasSlotTransition(con int, loc uint32, seq int, code uint32) bool {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	now := fx.fixedNow
	for _, it := range fx.events {
		if !now.IsZero() && !it.cutoff.IsZero() && !now.Before(it.cutoff) {
			continue
		}
		switch it.ev.Kind {
		case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
			if loc == duel.LocMZone && code != 0 && it.ev.ToCon == con && it.ev.ToSeq == seq && it.ev.Code == code {
				return true
			}
		case duel.VisualMove, duel.VisualPosChange:
			if (loc == duel.LocMZone || loc == duel.LocSZone) && it.ev.ToCon == con && it.ev.ToLoc == loc && it.ev.ToSeq == seq {
				return true
			}
		}
	}
	return false
}

func (fx *DuelFX) summonOpacity(p *ui.Painter, con, seq int, code uint32) float32 {
	if p.ReduceMotion() || fx.suppressHeavy() {
		return 1
	}
	fx.mu.Lock()
	defer fx.mu.Unlock()
	now := fx.fixedNow
	if now.IsZero() {
		now = p.Now()
	}
	return fx.summonOpacityLocked(p, now, con, seq, code)
}

func (fx *DuelFX) summonOpacityLocked(p *ui.Painter, now time.Time, con, seq int, code uint32) float32 {
	// Only the current center preview owns a slot. If a chain or another
	// summon takes over mid-flight, immediately restore the previous card.
	for i := len(fx.events) - 1; i >= 0; i-- {
		it := fx.events[i]
		if now.Before(it.start) || (!isSummon(it.ev.Kind) && it.ev.Kind != duel.VisualChain) {
			continue
		}
		if it.ev.Kind == duel.VisualChain || it.ev.ToCon != con || it.ev.ToSeq != seq || it.ev.Code != code {
			break
		}
		t := float32(now.Sub(it.start)) / float32(it.duration)
		if t >= summonEnd {
			break
		}
		if fx.fixedNow.IsZero() {
			p.AnimationFrame()
		}
		return clamp01((t - summonLanding) / (summonEnd - summonLanding))
	}
	return 1
}

// slotOpacity hides or cross-fades the stationary field card while an overlay
// summon, incoming VisualMove flight, or VisualPosChange flip/rotation owns
// that zone, preventing cards from teleporting or duplicating mid-animation.
func (fx *DuelFX) slotOpacity(p *ui.Painter, con int, loc uint32, seq int, code uint32) float32 {
	if p.ReduceMotion() {
		return 1
	}
	fx.mu.Lock()
	defer fx.mu.Unlock()
	now := fx.fixedNow
	if now.IsZero() {
		now = p.Now()
	}
	opacity := float32(1)
	if loc == duel.LocMZone && code != 0 && !fx.suppressHeavy() {
		opacity = min32(opacity, fx.summonOpacityLocked(p, now, con, seq, code))
	}
	if loc != duel.LocMZone && loc != duel.LocSZone {
		return opacity
	}
	for i := len(fx.events) - 1; i >= 0; i-- {
		it := fx.events[i]
		if now.Before(it.start) || (!it.cutoff.IsZero() && !now.Before(it.cutoff)) {
			continue
		}
		if it.ev.ToCon != con || it.ev.ToLoc != loc || it.ev.ToSeq != seq {
			continue
		}
		switch it.ev.Kind {
		case duel.VisualPosChange:
			t := float32(now.Sub(it.start)) / float32(it.duration)
			if t < posChangeFadeDone {
				if fx.fixedNow.IsZero() {
					p.AnimationFrame()
				}
				opacity = min32(opacity, clamp01((t-posChangeFadeIn)/(posChangeFadeDone-posChangeFadeIn)))
			}
		case duel.VisualMove:
			t := float32(now.Sub(it.start)) / float32(it.duration)
			if t < moveLandingEnd {
				if fx.fixedNow.IsZero() {
					p.AnimationFrame()
				}
				opacity = min32(opacity, clamp01((t-moveLandingStart)/(moveLandingEnd-moveLandingStart)))
			}
		}
	}
	return opacity
}

// Measure the same element the player sees. Near and far rows have different
// apparent sizes under perspective, and a defending card fills the other axis.
func summonSize(zone ui.Element, defense bool) (w, h float32) {
	r := zone.LayoutBounds()
	if r.W <= 4 || r.H <= 4 {
		return 0, 0
	}
	w, h = fieldCardSize(r.W, r.H, defense)
	x, y := r.W/2, r.H/2
	left, _ := zone.LocalToWindow(0, y)
	right, _ := zone.LocalToWindow(r.W, y)
	_, top := zone.LocalToWindow(x, 0)
	_, bottom := zone.LocalToWindow(x, r.H)
	sx, sy := (right-left)/r.W, (bottom-top)/r.H
	if defense {
		sx, sy = sy, sx
	}
	return w * sx, h * sy
}

func (fx *DuelFX) paintCenterCard(p *ui.Painter, r ui.Rect, st *duel.DuelState, it fxEvent, elapsed time.Duration, anchor func(int, uint32, int) (float32, float32), zones map[duel.ZoneRef]ui.Element) {
	t := float32(elapsed) / float32(it.duration)
	if t >= summonEnd || fx.art == nil || it.ev.Code == 0 {
		return
	}
	bm := fx.art.Get(it.ev.Code)
	if bm == nil {
		return
	}
	chain := it.ev.Kind == duel.VisualChain
	accent := it.accent
	if chain && it.ev.ToCon == 1 {
		accent = theme.DuelCrimson
	}
	alpha := clamp01(t/0.075) * clamp01((summonEnd-t)/(summonEnd-summonLanding))
	u := clamp01((t - summonHold) / (summonLanding - summonHold))
	travel := u * u * (3 - 2*u)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	baseH := min32(r.H*0.40, r.W*0.84)
	// On portrait screens the hand sits just below the projected table.
	// Keep the reveal centered and leave a line for its caption above the hand.
	if !chain && r.W < r.H {
		baseH = min32(baseH, r.H*0.33)
	}
	h := baseH * (0.84 + 0.16*easeSnappy(clamp01(t/0.22)))
	w := h * (59.0 / 86.0)
	rotation := float32(0)
	if chain {
		w *= 1 - 0.08*travel
		h *= 1 - 0.08*travel
	} else {
		con, loc, seq := it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq
		tx, ty := anchor(con, loc, seq)
		defense := false
		if st != nil && con >= 0 && con < 2 && loc == duel.LocMZone && seq >= 0 && seq < len(st.MZone[con]) {
			fc := st.MZone[con][seq]
			defense = fc != nil && fc.Code == it.ev.Code && fc.IsDefense()
		}
		endH := min32(r.W/10, r.H/8.6)
		endW := endH * (59.0 / 86.0)
		if zone, ok := zones[zoneAnchorRef(con, loc, seq)]; ok {
			if zw, zh := summonSize(zone, defense); zw > 0 && zh > 0 {
				endW, endH = zw, zh
			}
		}
		if defense {
			rotation = -math.Pi / 2 * travel
		}
		if t < 0.50 {
			fade := clamp01(t/0.09) * clamp01((0.50-t)/0.13)
			p.Fill(r, s.RGBA(3, 7, 16, 0.36*fade), 0)
			paintSummonAura(p, ui.Point{X: cx, Y: cy}, baseH, it, t, fade)
			paintSummonCaption(p, r, it, baseH, clamp01((t-0.04)/0.07)*clamp01((0.43-t)/0.08))
		}
		cx += (tx - cx) * travel
		cy += (ty-cy)*travel - baseH*0.08*4*travel*(1-travel)
		w += (endW - w) * travel
		h += (endH - h) * travel
		if it.ev.Kind == duel.VisualFlipSummon && t < 0.18 {
			flip := float32(math.Cos(math.Pi * float64(t/0.18)))
			if flip > 0 {
				bm = fx.art.CardBack()
			}
			w *= max32(0.035, float32(math.Abs(float64(flip))))
		}
	}
	box := ui.Rect{X: cx - w/2, Y: cy - h/2, W: w, H: h}
	paint := func() {
		p.Fill(ui.Rect{X: box.X - 4, Y: box.Y - 4, W: w + 8, H: h + 8}, accent.Alpha(0.21*alpha), 9)
		p.Fill(box, theme.ColorCanvas.Alpha(0.86*alpha), 6)
		p.Clip(box, 5, func() {
			paintFadingCard(p, bm, box, alpha)
			if t >= 0.09 && t < 0.33 {
				x := box.X + w*((t-0.09)/0.24*1.7-0.17)
				var shine ui.Path
				shine.MoveTo(x, box.Y).LineTo(x+w*0.14, box.Y).LineTo(x-w*0.36, box.Y+h).LineTo(x-w*0.50, box.Y+h).Close()
				p.FillPath(&shine, theme.ColorInk.Alpha(0.15*alpha))
			}
		})
		p.Border(box, accent.Alpha(alpha), 2, 5)
	}
	if rotation != 0 {
		p.Transform(rotateAround(cx, cy, rotation), paint)
	} else {
		paint()
	}
}

func paintSummonCaption(p *ui.Painter, r ui.Rect, it fxEvent, h, alpha float32) {
	if alpha <= 0 {
		return
	}
	unit := clampFloat(h/310, 0.82, 1.3)
	label := p.ShapeText(it.tag, s.Of(s.FontSize(12*unit), s.FontWeight(s.Bold), s.LetterSpacing(1.4)), 0)
	name := p.ShapeText(it.ev.CardName, s.Of(s.FontSize(15*unit), s.FontWeight(s.Bold), s.SingleLine(true)), min32(r.W-60, 400*unit))
	w := max32(max32(label.Width, name.Width)+34, h*0.76)
	box := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H+h)/2 + 10, W: w, H: label.Height + name.Height + 14}
	p.Fill(box, s.RGBA(5, 10, 22, 0.94*alpha), 7)
	p.Border(box, it.accent.Alpha(0.65*alpha), 1, 7)
	p.Text(label, box.X+(w-label.Width)/2, box.Y+6, it.accent.Alpha(alpha))
	p.Text(name, box.X+(w-name.Width)/2, box.Y+label.Height+8, theme.ColorInk.Alpha(alpha))
}

// The arcs orbit behind the reveal. Their silhouettes differ by summon type;
// they collapse before the card touches down so the destination stays visible.
func paintSummonAura(p *ui.Painter, c ui.Point, h float32, it fxEvent, t, fade float32) {
	if !it.isBoss && it.ev.Kind != duel.VisualSpSummon {
		battleGlow(p, c, h*0.76, it.accent, 0.56*fade)
		return
	}
	radius := h * (0.43 + 0.16*easeSnappy(clamp01(t/0.28)))
	col, second := it.accent, s.Hex("#ECF5FF")
	if it.kindTag == "fusion" {
		second = s.Hex("#FF82BC")
	}
	if it.kindTag == "pendulum" {
		col, second = s.Hex("#54D5FF"), s.Hex("#FF657B")
	}
	battleGlow(p, c, radius*1.45, it.accent, 0.75*fade)
	if it.kindTag == "link" || it.kindTag == "ritual" {
		sides := 6
		if it.kindTag == "ritual" {
			sides = 8
		}
		p.StrokePath(polygonPath(c.X, c.Y, radius*1.05, sides, float64(t)*1.8), 2, col.Alpha(0.78*fade))
		p.StrokePath(polygonPath(c.X, c.Y, radius*0.98, sides, -float64(t)*1.8), 1, second.Alpha(0.55*fade))
	}
	for i := 0; i < 2; i++ {
		direction := float64(1 - 2*i)
		color := col
		if i == 1 {
			color = second
		}
		angle := direction*float64(t)*6 + float64(i)*math.Pi
		ry := radius * 0.74
		if it.kindTag == "synchro" {
			ry = radius * 0.38
		}
		if it.kindTag == "xyz" {
			ry = radius * 0.88
		}
		var arc ui.Path
		for j := 0; j <= 48; j++ {
			a := angle + direction*float64(j)*math.Pi/30
			sin, cos := math.Sincos(a)
			x := float32(cos) * radius
			y := float32(sin)*ry + float32(direction)*x*0.38
			if j == 0 {
				arc.MoveTo(c.X+x, c.Y+y)
			} else {
				arc.LineTo(c.X+x, c.Y+y)
			}
			if j%12 == 0 {
				paintDiamond(p, c.X+x, c.Y+y, h*0.014, color.Alpha(fade))
			}
		}
		p.StrokePath(&arc, 6, color.Alpha(fade*0.13))
		p.StrokePath(&arc, 1.6, color.Alpha(fade*0.82))
	}
}

func paintSummonLanding(p *ui.Painter, r ui.Rect, c ui.Point, it fxEvent, t float32) {
	unit := battleScale(r)
	accent := it.accent
	if t < summonLanding {
		v := (t - summonHold) / (summonLanding - summonHold)
		battleGlow(p, c, unit*75, accent, v*0.56)
		p.StrokePath(circlePath(c.X, c.Y, (84-48*v)*unit), 2, accent.Alpha(0.72*v))
		return
	}
	u := (t - summonLanding) / (1 - summonLanding)
	fade := (1 - u) * (1 - u)
	rise := u * (2 - u)
	count := 8
	if it.isBoss {
		unit *= 1.09
		count = 14
	}
	battleGlow(p, c, 92*unit, accent, 0.80*fade)
	p.StrokePath(circlePath(c.X, c.Y, (32+rise*54)*unit), unit*(1+2*fade), accent.Alpha(0.85*fade))
	for i := 0; i < count; i++ {
		sin, cos := math.Sincos(float64(i) * 2.39996)
		dx, dy := float32(cos), float32(sin)
		dist := unit * (35 + rise*float32(40+i%4*12))
		x, y := c.X+dx*dist, c.Y+dy*dist*0.72-32*unit*rise
		w, l := unit*2.6*(1-u), unit*float32(12+i%3*7)*fade
		var ray ui.Path
		ray.MoveTo(x+dx*l, y+dy*l).LineTo(x+dy*w, y-dx*w).LineTo(x-dy*w, y+dx*w).Close()
		p.FillPath(&ray, accent.Mix(theme.ColorInk, float32(i%3)*0.4).Alpha(1-u))
	}
}
