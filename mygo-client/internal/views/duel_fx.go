package views

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// DuelFX renders Shadowverse: Worlds Beyond-inspired 60fps GPU animations over the Duel Arena.
// When idle (no active events and rolling LP converged), AnimationFrame is not requested so idle GPU usage is 0%.
type DuelFX struct {
	mu          sync.Mutex
	art         *data.ArtCache
	events      []fxEvent
	dispLP      [2]float64
	targetLP    [2]int
	lpInitialized bool
	lastFrame   time.Time
	fixedNow    time.Time // non-zero only in deterministic visual tests
}

type fxEvent struct {
	ev       duel.VisualEvent
	start    time.Time
	duration time.Duration
	isBoss   bool
	accent   s.Color
	tag      string
}

func NewDuelFX(art *data.ArtCache) *DuelFX {
	return &DuelFX{art: art}
}

// Clear removes all active animations (e.g. on starting a new duel).
func (fx *DuelFX) Clear() {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.events = nil
	fx.lpInitialized = false
}

// SetFixedNow pins the animation clock for deterministic visual tests; pass time.Time{} to resume live time.
func (fx *DuelFX) SetFixedNow(t time.Time) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.fixedNow = t
}

// Push enqueues a new GPU animation effect.
func (fx *DuelFX) Push(ev duel.VisualEvent) {
	fx.PushAt(ev, time.Now())
}

// PushAt enqueues a new GPU animation effect at a specific timestamp (used by tests & live play).
func (fx *DuelFX) PushAt(ev duel.VisualEvent, now time.Time) {
	fx.mu.Lock()
	defer fx.mu.Unlock()

	dur := 650 * time.Millisecond
	accent := theme.MillenniumGoldBright
	tag := ""
	isBoss := false

	switch ev.Kind {
	case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
		accent, tag, isBoss = summonAccent(ev)
		if isBoss {
			dur = 1280 * time.Millisecond
		} else {
			dur = 880 * time.Millisecond
		}
	case duel.VisualAttack:
		dur = 780 * time.Millisecond
		if ev.FromCon == 0 {
			accent = theme.MillenniumGoldBright
		} else {
			accent = theme.DuelCrimson
		}
	case duel.VisualChain:
		dur = 960 * time.Millisecond
		accent = theme.DuelViolet
	case duel.VisualDraw:
		dur = 460 * time.Millisecond
		accent = theme.DuelCyan
	case duel.VisualMove:
		dur = 440 * time.Millisecond
		if ev.ToLoc == duel.LocRemoved {
			accent = theme.DuelViolet
		} else {
			accent = theme.MillenniumGold
		}
	case duel.VisualDestroy:
		dur = 700 * time.Millisecond
		accent = theme.DuelCrimson
	case duel.VisualDamage:
		dur = 940 * time.Millisecond
		accent = theme.DuelCrimson
	case duel.VisualRecover:
		dur = 940 * time.Millisecond
		accent = theme.DuelEmerald
	case duel.VisualTurn:
		dur = 820 * time.Millisecond
		if ev.ToCon == 0 {
			accent = theme.MillenniumGoldBright
		} else {
			accent = theme.DuelCrimson
		}
	case duel.VisualPhase:
		dur = 640 * time.Millisecond
		if strings.Contains(strings.ToUpper(ev.Title), "BATTLE") {
			accent = theme.DuelCrimson
		} else {
			accent = theme.DuelCyan
		}
	case duel.VisualWin:
		dur = 1600 * time.Millisecond
		if ev.ToCon == 0 {
			accent = theme.MillenniumGoldBright
		} else {
			accent = theme.DuelCrimson
		}
	}

	// Replace older banner of same kind so rapid phase skips stay crisp
	if ev.Kind == duel.VisualTurn || ev.Kind == duel.VisualPhase {
		out := fx.events[:0]
		for _, old := range fx.events {
			if old.ev.Kind != ev.Kind {
				out = append(out, old)
			}
		}
		fx.events = out
	}

	fx.events = append(fx.events, fxEvent{
		ev:       ev,
		start:    now,
		duration: dur,
		isBoss:   isBoss,
		accent:   accent,
		tag:      tag,
	})
	if len(fx.events) > 24 {
		fx.events = fx.events[len(fx.events)-24:]
	}
}

// ActiveCount returns the number of currently playing visual effects.
func (fx *DuelFX) ActiveCount(now time.Time) int {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	n := 0
	for _, item := range fx.events {
		if now.Sub(item.start) <= item.duration {
			n++
		}
	}
	return n
}

// DisplayLP smoothly interpolates LP toward targetLP for Shadowverse-style rolling life bars.
func (fx *DuelFX) DisplayLP(target [2]int, now time.Time) ([2]int, bool) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	if !fx.lpInitialized {
		fx.dispLP = [2]float64{float64(target[0]), float64(target[1])}
		fx.targetLP = target
		fx.lpInitialized = true
		fx.lastFrame = now
		return target, false
	}
	dt := now.Sub(fx.lastFrame).Seconds()
	if dt < 0 {
		dt = 0
	}
	if dt > 0.1 {
		dt = 0.016
	}
	fx.lastFrame = now
	fx.targetLP = target

	rolling := false
	var out [2]int
	for i := 0; i < 2; i++ {
		diff := float64(target[i]) - fx.dispLP[i]
		if math.Abs(diff) < 1.5 {
			fx.dispLP[i] = float64(target[i])
		} else {
			step := diff * math.Min(1.0, dt*10.5)
			if math.Abs(step) < 12 && math.Abs(diff) > 12 {
				if diff > 0 {
					step = 12
				} else {
					step = -12
				}
			}
			fx.dispLP[i] += step
			rolling = true
		}
		out[i] = int(math.Round(fx.dispLP[i]))
	}
	return out, rolling
}

// Paint renders all active Shadowverse: Worlds Beyond GPU VFX inside the arena rect r.
func (fx *DuelFX) Paint(p *ui.Painter, r ui.Rect) {
	fx.mu.Lock()
	now := fx.fixedNow
	if now.IsZero() {
		now = p.Now()
		if now.IsZero() {
			now = time.Now()
		}
	}
	active := fx.events[:0]
	snapshot := make([]fxEvent, 0, len(fx.events))
	for _, it := range fx.events {
		if now.Sub(it.start) <= it.duration {
			active = append(active, it)
			snapshot = append(snapshot, it)
		}
	}
	fx.events = active
	fx.mu.Unlock()

	if len(snapshot) == 0 {
		return
	}

	reduce := p.ReduceMotion()

	// Subtle impact screen-shake offset when a boss slam or heavy attack lands
	var shakeX, shakeY float32
	if !reduce {
		for _, it := range snapshot {
			t := clamp01(float32(now.Sub(it.start).Seconds() / it.duration.Seconds()))
			if (it.isBoss && t >= 0.22 && t <= 0.42) || (it.ev.Kind == duel.VisualAttack && t >= 0.34 && t <= 0.52) {
				amp := float32(6.0)
				if it.isBoss {
					amp = 8.5
				}
				decay := float32(1.0)
				if it.ev.Kind == duel.VisualAttack {
					decay = 1.0 - (t-0.34)/0.18
				} else {
					decay = 1.0 - (t-0.22)/0.20
				}
				phase := float64(t * 70)
				shakeX += float32(math.Sin(phase*1.7)) * amp * clamp01(decay)
				shakeY += float32(math.Cos(phase*2.3)) * amp * 0.65 * clamp01(decay)
			}
		}
	}

	drawAll := func() {
		for _, it := range snapshot {
			t := clamp01(float32(now.Sub(it.start).Seconds() / it.duration.Seconds()))
			switch it.ev.Kind {
			case duel.VisualDraw, duel.VisualMove:
				fx.paintFlightTrail(p, r, it, t, reduce)
			case duel.VisualDestroy:
				fx.paintDestroyShatter(p, r, it, t, reduce)
			case duel.VisualChain:
				fx.paintChainVortex(p, r, it, t, reduce)
			case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
				fx.paintSummonImpact(p, r, it, t, reduce)
			case duel.VisualAttack:
				fx.paintAttackSlash(p, r, it, t, reduce)
			case duel.VisualDamage, duel.VisualRecover:
				fx.paintLPBurst(p, r, it, t, reduce)
			case duel.VisualTurn, duel.VisualPhase, duel.VisualWin:
				fx.paintSlashBanner(p, r, it, t, reduce)
			}
		}
	}

	if shakeX != 0 || shakeY != 0 {
		p.Transform(ui.Matrix{A: 1, D: 1, X: shakeX, Y: shakeY}, drawAll)
	} else {
		drawAll()
	}

	// Continue 60fps+ animation frames only while live effects remain
	fx.mu.Lock()
	stillLive := len(fx.events) > 0 && fx.fixedNow.IsZero()
	fx.mu.Unlock()
	if stillLive {
		p.AnimationFrame()
	}
}

// paintSummonImpact draws Shadowverse: Worlds Beyond's signature 3D perspective card slam,
// concentric energy shockwave rings, starburst needles, rising embers, and metallic summon tag.
func (fx *DuelFX) paintSummonImpact(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	cx, cy := zoneAnchor(r, it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	accent := it.accent

	// 1. Expanding dual shockwave rings + ambient starburst after impact (t >= 0.22)
	if t >= 0.20 {
		bt := clamp01((t - 0.20) / 0.80)
		ease := easeOutCubic(bt)
		fade := clamp01(1.0 - bt*bt)

		maxRad := float32(150)
		if it.isBoss {
			maxRad = 240
		}
		rad := 24 + ease*maxRad

		// Soft radial glow aura at the impact epicenter
		glowR := ui.Rect{X: cx - rad*1.15, Y: cy - rad*1.15, W: rad * 2.3, H: rad * 2.3}
		p.FillRadialGradient(glowR, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Radius: 0.5,
			Stops: []ui.GradientStop{
				{At: 0, Color: accent.Alpha(0.55 * fade)},
				{At: 0.48, Color: accent.Alpha(0.20 * fade)},
				{At: 1, Color: accent.Alpha(0)},
			},
		}, rad)

		// Outer crisp shockwave ring
		ring := circlePath(cx, cy, rad)
		p.StrokePath(ring, 3.5*(1-bt*0.5), accent.Alpha(0.92*fade))

		// Secondary inner shockwave ring (slightly delayed)
		if bt > 0.08 {
			bt2 := clamp01((bt - 0.08) / 0.92)
			rad2 := 16 + easeOutCubic(bt2)*maxRad*0.74
			ring2 := circlePath(cx, cy, rad2)
			p.StrokePath(ring2, 2.0, s.RGBA(255, 250, 232, 0.78*(1-bt2)))
		}

		if !reduce {
			// Starburst light needles
			rayCount := 12
			if it.isBoss {
				rayCount = 18
			}
			for i := 0; i < rayCount; i++ {
				ang := float64(i)*(2*math.Pi/float64(rayCount)) + float64(bt)*0.18
				inner := 22 + ease*maxRad*0.42
				outer := inner + (32+float32(i%3)*22)*(1-bt*0.45)
				if it.isBoss {
					outer += 24 * (1 - bt*0.3)
				}
				x0 := cx + float32(math.Cos(ang))*inner
				y0 := cy + float32(math.Sin(ang))*inner
				x1 := cx + float32(math.Cos(ang))*outer
				y1 := cy + float32(math.Sin(ang))*outer
				w := float32(2.2)
				if i%2 == 0 {
					w = 3.2
				}
				p.Line(x0, y0, x1, y1, w, accent.Alpha(0.82*fade))
			}

			// Rising diamond embers around the summon zone
			emberCount := 10
			if it.isBoss {
				emberCount = 16
			}
			for i := 0; i < emberCount; i++ {
				seed := float64(i)*1.93 + 0.4
				dx := float32(math.Sin(seed*3.1)) * (44 + ease*85)
				dy := float32(math.Cos(seed*2.2))*24 - ease*(65+float32(i%4)*26)
				sz := (3.2 + float32(i%3)*1.8) * (1 - bt*0.55)
				paintDiamond(p, cx+dx, cy+dy, sz, accent.Alpha(0.88*fade))
			}
		}

		// Boss full-arena golden prism edge flash
		if it.isBoss && bt < 0.35 && !reduce {
			fl := 1.0 - bt/0.35
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: (cx - r.X) / max32(r.W, 1), Y: (cy - r.Y) / max32(r.H, 1)},
				Radius: 0.65,
				Stops: []ui.GradientStop{
					{At: 0, Color: s.RGBA(255, 248, 224, 0.34*fl)},
					{At: 0.45, Color: accent.Alpha(0.16 * fl)},
					{At: 1, Color: accent.Alpha(0)},
				},
			}, 0)
		}
	}

	// 2. 3D perspective card slam-in (t: 0.0 -> 0.72)
	if t < 0.76 && fx.art != nil && it.ev.Code != 0 {
		bm := fx.art.Get(it.ev.Code)
		if bm != nil {
			var scale, alpha, tiltY, liftY float32
			if t < 0.26 {
				u := easeOutCubic(t / 0.26)
				scale = 2.25 - 1.25*u
				if it.isBoss {
					scale = 2.65 - 1.45*u
				}
				alpha = clamp01(t / 0.10)
				tiltY = (1 - u) * 0.0014
				liftY = -(1 - u) * 52
			} else if t < 0.36 {
				// Crisp overshoot settle bounce
				u := (t - 0.26) / 0.10
				baseScale := float32(1.0)
				if it.isBoss {
					baseScale = 1.20
				}
				scale = baseScale + float32(math.Sin(float64(u)*math.Pi))*0.09
				alpha = 1.0
			} else {
				u := (t - 0.36) / 0.40
				baseScale := float32(1.0)
				if it.isBoss {
					baseScale = 1.20
				}
				scale = baseScale - u*0.12
				alpha = clamp01(1.0 - u)
			}

			cw := float32(74) * scale
			ch := float32(106) * scale
			box := ui.Rect{X: cx - cw*0.5, Y: cy - ch*0.5 + liftY, W: cw, H: ch}

			drawCard := func() {
				// Outer glow frame behind the slamming card
				p.Shadow(box, 6, 0, 0, 22, 4, accent.Alpha(0.72*alpha))
				p.Fill(ui.Rect{X: box.X - 2.5, Y: box.Y - 2.5, W: box.W + 5, H: box.H + 5}, accent.Alpha(0.92*alpha), 6)
				p.Clip(box, 4, func() {
					p.Image(bm, box, ui.Cover)
					// Diagonal specular light sweep across card face right at impact
					if t >= 0.22 && t <= 0.56 {
						su := (t - 0.22) / 0.34
						sx := box.X - box.W*0.4 + su*box.W*1.8
						p.Line(sx, box.Y-10, sx-box.W*0.45, box.Y+box.H+10, 16, s.RGBA(255, 252, 236, 0.55*(1-su)))
					}
				})
			}

			if !reduce && tiltY != 0 {
				m := perspectiveAround(cx, cy, tiltY)
				p.Transform(m, drawCard)
			} else {
				drawCard()
			}
		}
	}

	// 3. Metallic Shadowverse Summon Ribbon Tag beneath impact (Boss & Special Summons)
	if (it.isBoss || it.ev.Kind == duel.VisualSpSummon) && t >= 0.16 && t <= 0.94 {
		uIn := clamp01((t - 0.16) / 0.14)
		uOut := clamp01((0.94 - t) / 0.20)
		alpha := math.Min(float64(uIn), float64(uOut))
		a := float32(alpha)

		tagW := float32(236)
		tagH := float32(40)
		tx := clampFloat(cx-tagW*0.5, r.X+16, r.X+r.W-tagW-16)
		ty := clampFloat(cy+68, r.Y+52, r.Y+r.H-128)
		slide := (1 - easeOutCubic(uIn)) * 28

		ribbon := ui.Rect{X: tx + slide, Y: ty, W: tagW, H: tagH}
		p.FillGradient(ribbon, ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{At: 0, Color: s.RGBA(10, 14, 24, 0.0)},
				{At: 0.14, Color: s.RGBA(12, 17, 30, 0.92 * a)},
				{At: 0.86, Color: s.RGBA(12, 17, 30, 0.92 * a)},
				{At: 1, Color: s.RGBA(10, 14, 24, 0.0)},
			},
		}, 4)
		p.Line(ribbon.X+18, ribbon.Y+1, ribbon.X+ribbon.W-18, ribbon.Y+1, 1.5, accent.Alpha(0.95*a))
		p.Line(ribbon.X+28, ribbon.Y+ribbon.H-1, ribbon.X+ribbon.W-28, ribbon.Y+ribbon.H-1, 1.0, accent.Alpha(0.55*a))

		lTag := p.ShapeText(it.tag, s.Of(s.FontSize(9.5), s.FontWeight(s.Bold), s.LetterSpacing(2.0)), 0)
		p.Text(lTag, ribbon.X+(ribbon.W-lTag.Width)*0.5, ribbon.Y+5, accent.Alpha(a))

		name := it.ev.CardName
		if len(name) > 26 {
			name = name[:25] + "…"
		}
		lName := p.ShapeText(name, s.Of(s.FontSize(12.5), s.FontWeight(s.Bold)), 0)
		p.Text(lName, ribbon.X+(ribbon.W-lName.Width)*0.5, ribbon.Y+19, theme.TextPrimary.Alpha(a))
	}
}

// paintAttackSlash draws a curved Shadowverse lunge trajectory followed by a razor diagonal energy slash & hit sparks.
func (fx *DuelFX) paintAttackSlash(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	sx, sy := zoneAnchor(r, it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	var tx, ty float32
	if it.ev.ToLoc == 0 {
		// Direct attack targets opponent LP gauge center!
		tx = r.X + r.W*0.5
		if it.ev.ToCon == 1 {
			ty = r.Y + 26
		} else {
			ty = r.Y + r.H - 46
		}
	} else {
		tx, ty = zoneAnchor(r, it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	}

	accent := it.accent
	mx := (sx+tx)*0.5 + (sy-ty)*0.16
	my := (sy+ty)*0.5 - (tx-sx)*0.10

	// 1. Curved luminous attack trail (t: 0.0 -> 0.58)
	if t < 0.62 {
		head := clamp01(easeOutCubic(t / 0.36))
		tail := clamp01((t - 0.14) / 0.44)
		if head > tail {
			var path ui.Path
			path.MoveTo(sx, sy).QuadTo(mx, my, tx, ty).Trim(tail, head)
			fade := clamp01(1.0 - max32(0, t-0.36)/0.26)
			p.StrokePath(&path, 14.0, accent.Alpha(0.28*fade))
			p.StrokePath(&path, 6.0, accent.Alpha(0.85*fade))
			p.StrokePath(&path, 2.4, s.RGBA(255, 252, 240, 0.96*fade))

			// Glowing comet spearhead at current tip
			px, py := quadBezier(sx, sy, mx, my, tx, ty, head)
			paintDiamond(p, px, py, 9.5*fade, s.RGBA(255, 252, 236, 0.95*fade))
		}
	}

	// 2. Impact diagonal blade slash + diamond sparks (t: 0.32 -> 1.0)
	if t >= 0.32 {
		bt := clamp01((t - 0.32) / 0.68)
		fade := clamp01(1.0 - bt*bt)
		slashGrow := easeOutCubic(clamp01(bt / 0.24))

		// Impact radial flash
		rad := 24 + easeOutCubic(bt)*105
		p.FillRadialGradient(ui.Rect{X: tx - rad, Y: ty - rad, W: rad * 2, H: rad * 2}, ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: 0.5},
			Radius: 0.5,
			Stops: []ui.GradientStop{
				{At: 0, Color: s.RGBA(255, 250, 230, 0.72*fade)},
				{At: 0.4, Color: accent.Alpha(0.35 * fade)},
				{At: 1, Color: accent.Alpha(0)},
			},
		}, rad)

		// Razor diagonal sword arc across the target
		span := float32(74) * slashGrow
		var slash ui.Path
		slash.MoveTo(tx-span, ty+span*0.65).
			QuadTo(tx-10, ty-14, tx+span, ty-span*0.65)
		p.StrokePath(&slash, 12.0*(1-bt*0.5), accent.Alpha(0.42*fade))
		p.StrokePath(&slash, 5.0*(1-bt*0.4), accent.Alpha(0.95*fade))
		p.StrokePath(&slash, 2.2, s.RGBA(255, 255, 248, 0.98*fade))

		// Counter-slash cross glint
		var cross ui.Path
		cross.MoveTo(tx-span*0.55, ty-span*0.45).LineTo(tx+span*0.55, ty+span*0.45)
		p.StrokePath(&cross, 2.5, s.RGBA(255, 245, 210, 0.80*fade))

		// High-velocity impact sparks
		if !reduce {
			for i := 0; i < 14; i++ {
				ang := float64(i)*0.45 + 0.2
				dist := (18 + float32(i%4)*16) + easeOutCubic(bt)*95
				px := tx + float32(math.Cos(ang))*dist
				py := ty + float32(math.Sin(ang))*dist
				sz := (3.5 + float32(i%3)*1.8) * (1 - bt*0.6)
				paintDiamond(p, px, py, sz, accent.Alpha(0.92*fade))
			}
		}
	}
}

// paintChainVortex draws a spinning mystic violet-gold conic sigil & animated Chain Link emblem.
func (fx *DuelFX) paintChainVortex(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	cx, cy := zoneAnchor(r, it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	uIn := easeOutCubic(clamp01(t / 0.20))
	fade := clamp01(1.0 - max32(0, t-0.65)/0.35)
	rad := float32(46) + uIn*26
	rot := float32(0)
	if !reduce {
		rot = t * 240
	}

	// Spinning conic aura halo
	haloBox := ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}
	ring := circlePath(cx, cy, rad)
	p.StrokePathConicGradient(ring, 5.0, ui.ConicGradient{
		Center: ui.Point{X: 0.5, Y: 0.5},
		Angle:  rot,
		Stops: []ui.GradientStop{
			{At: 0, Color: theme.MillenniumGoldBright.Alpha(0.95 * fade)},
			{At: 0.35, Color: theme.DuelViolet.Alpha(0.85 * fade)},
			{At: 0.70, Color: theme.DuelCyan.Alpha(0.75 * fade)},
			{At: 1, Color: theme.MillenniumGoldBright.Alpha(0.95 * fade)},
		},
	})
	p.FillRadialGradient(haloBox, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.5},
		Radius: 0.5,
		Stops: []ui.GradientStop{
			{At: 0, Color: theme.DuelViolet.Alpha(0.32 * fade)},
			{At: 1, Color: theme.DuelViolet.Alpha(0)},
		},
	}, rad)

	// Rotating hexagonal rune polygon
	hex := polygonPath(cx, cy, rad*0.78, 6, float64(rot)*math.Pi/180)
	p.StrokePath(hex, 1.8, theme.MillenniumGold.Alpha(0.82*fade))

	// Floating Chain Link badge ("CL 1")
	badge := fmt.Sprintf("CL %d", max(1, it.ev.LinkNo))
	l := p.ShapeText(badge, s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.LetterSpacing(1.2)), 0)
	bw := l.Width + 18
	bh := l.Height + 8
	br := ui.Rect{X: cx - bw*0.5, Y: cy - bh*0.5, W: bw, H: bh}
	p.Fill(br, s.RGBA(18, 14, 34, 0.94*fade), 6)
	p.Border(br, theme.MillenniumGoldBright.Alpha(0.95*fade), 1.5, 6)
	p.Text(l, br.X+9, br.Y+4, theme.MillenniumGoldBright.Alpha(fade))
}

// paintFlightTrail draws a glowing curved Bezier flight arc for Draws and Card Moves.
func (fx *DuelFX) paintFlightTrail(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	sx, sy := zoneAnchor(r, it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	tx, ty := zoneAnchor(r, it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	mx := (sx+tx)*0.5
	my := (sy+ty)*0.5 - 56

	head := easeOutCubic(t)
	tail := clamp01(head - 0.34)
	fade := clamp01(1.0 - max32(0, t-0.70)/0.30)

	var path ui.Path
	path.MoveTo(sx, sy).QuadTo(mx, my, tx, ty).Trim(tail, head)
	p.StrokePath(&path, 8.0, it.accent.Alpha(0.26*fade))
	p.StrokePath(&path, 3.0, it.accent.Alpha(0.88*fade))

	// Flying mini card glint at tip
	px, py := quadBezier(sx, sy, mx, my, tx, ty, head)
	cardBox := ui.Rect{X: px - 14, Y: py - 20, W: 28, H: 40}
	p.Fill(cardBox, s.RGBA(16, 24, 42, 0.90*fade), 3)
	p.Border(cardBox, it.accent.Alpha(0.95*fade), 1.5, 3)
}

// paintDestroyShatter draws crimson-gold crystalline shatter shards when a card is destroyed.
func (fx *DuelFX) paintDestroyShatter(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	cx, cy := zoneAnchor(r, it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	ease := easeOutCubic(t)
	fade := clamp01(1.0 - t*t)

	rad := 18 + ease*84
	p.FillRadialGradient(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, ui.RadialGradient{
		Center: ui.Point{X: 0.5, Y: 0.5},
		Radius: 0.5,
		Stops: []ui.GradientStop{
			{At: 0, Color: theme.DuelCrimson.Alpha(0.55 * fade)},
			{At: 0.55, Color: theme.MillenniumGold.Alpha(0.18 * fade)},
			{At: 1, Color: theme.DuelCrimson.Alpha(0)},
		},
	}, rad)

	if reduce {
		return
	}
	for i := 0; i < 12; i++ {
		ang := float64(i)*(2*math.Pi/12.0) + 0.3
		dist := 10 + ease*(62+float32(i%3)*24)
		px := cx + float32(math.Cos(ang))*dist
		py := cy + float32(math.Sin(ang))*dist + ease*ease*24 // subtle gravity
		sz := (5.5 + float32(i%3)*2.5) * (1 - t*0.5)
		c := theme.DuelCrimson
		if i%3 == 0 {
			c = theme.MillenniumGoldBright
		}
		paintDiamond(p, px, py, sz, c.Alpha(0.90*fade))
	}
}

// paintLPBurst draws floating Shadowverse-style damage (-2100) / heal (+1000) popups & edge vignette pulse.
func (fx *DuelFX) paintLPBurst(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	isHeal := it.ev.Kind == duel.VisualRecover
	col := theme.DuelCrimson
	sign := "-"
	if isHeal {
		col = theme.DuelEmerald
		sign = "+"
	}

	// Brief edge vignette pulse for player taking damage/healing
	if t < 0.42 && !reduce {
		fl := (1.0 - t/0.42) * 0.24
		bandH := float32(90)
		var vr ui.Rect
		var ang float32
		if it.ev.ToCon == 0 {
			vr = ui.Rect{X: r.X, Y: r.Y + r.H - bandH, W: r.W, H: bandH}
			ang = 0
		} else {
			vr = ui.Rect{X: r.X, Y: r.Y, W: r.W, H: bandH}
			ang = 180
		}
		p.FillGradient(vr, ui.LinearGradient{
			Angle: ang,
			Stops: []ui.GradientStop{
				{At: 0, Color: col.Alpha(fl)},
				{At: 1, Color: col.Alpha(0)},
			},
		}, 0)
	}

	// Rising combat number
	alpha := clamp01(t/0.12) * clamp01((1.0-t)/0.28)
	rise := easeOutCubic(t) * 58
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.66 - rise
	if it.ev.ToCon == 1 {
		cy = r.Y + r.H*0.24 - rise
	}

	txt := fmt.Sprintf("%s%d", sign, it.ev.Amount)
	l := p.ShapeText(txt, s.Of(s.FontSize(28), s.FontWeight(s.Bold), s.LetterSpacing(1.0)), 0)
	tx := cx - l.Width*0.5
	p.Text(l, tx+2, cy+2, s.RGBA(6, 8, 14, 0.90*alpha))
	p.Text(l, tx, cy, col.Alpha(alpha))
}

// paintSlashBanner renders the signature Shadowverse: Worlds Beyond angled obsidian-and-gold
// Turn / Phase / Victory slash ribbon across the center of the arena (100% non-blocking).
func (fx *DuelFX) paintSlashBanner(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool) {
	uIn := easeOutCubic(clamp01(t / 0.18))
	uOut := clamp01((1.0 - t) / 0.22)
	alpha := uIn * uOut
	if alpha <= 0.01 {
		return
	}

	cy := r.Y + r.H*0.465
	bh := float32(58)
	if it.ev.Kind == duel.VisualWin {
		bh = 82
	} else if it.ev.Kind == duel.VisualPhase {
		bh = 46
	}

	// Angled metallic ribbon polygon
	var ribbon ui.Path
	skew := float32(28)
	inset := (1 - uIn) * 90
	x0 := r.X + inset
	x1 := r.X + r.W - inset
	y0 := cy - bh*0.5
	y1 := cy + bh*0.5
	ribbon.MoveTo(x0+skew, y0).LineTo(x1, y0).LineTo(x1-skew, y1).LineTo(x0, y1).Close()

	p.FillPathGradient(&ribbon, ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{At: 0, Color: s.RGBA(8, 11, 20, 0.0)},
			{At: 0.16, Color: s.RGBA(11, 15, 27, 0.90 * alpha)},
			{At: 0.50, Color: s.RGBA(18, 22, 38, 0.94 * alpha)},
			{At: 0.84, Color: s.RGBA(11, 15, 27, 0.90 * alpha)},
			{At: 1, Color: s.RGBA(8, 11, 20, 0.0)},
		},
	})

	// Upper & lower glowing metallic energy blades
	p.Line(x0+skew+24, y0+1, x1-24, y0+1, 2.0, it.accent.Alpha(0.95*alpha))
	p.Line(x0+24, y1-1, x1-skew-24, y1-1, 1.5, it.accent.Alpha(0.75*alpha))

	// Sweeping diagonal light glint across the ribbon
	if !reduce && t > 0.12 && t < 0.72 {
		gu := (t - 0.12) / 0.60
		gx := r.X + gu*(r.W+140) - 70
		p.Line(gx, y0+2, gx-34, y1-2, 22, s.RGBA(255, 250, 228, 0.20*alpha))
	}

	// Crisp bold headline & subtitle
	fontSize := float32(20)
	if it.ev.Kind == duel.VisualWin {
		fontSize = 30
	} else if it.ev.Kind == duel.VisualPhase {
		fontSize = 17
	}
	slideX := (1 - uIn) * 32
	if reduce {
		slideX = 0
	}

	title := strings.ToUpper(it.ev.Title)
	lt := p.ShapeText(title, s.Of(s.FontSize(fontSize), s.FontWeight(s.Bold), s.LetterSpacing(3.2)), 0)
	tx := r.X + (r.W-lt.Width)*0.5 + slideX
	ty := cy - lt.Height*0.5
	if it.ev.SubTitle != "" && it.ev.Kind != duel.VisualPhase {
		ty -= 7
	}
	p.Text(lt, tx+1.5, ty+1.5, s.RGBA(5, 7, 12, 0.90*alpha))
	p.Text(lt, tx, ty, it.accent.Alpha(alpha))

	if it.ev.SubTitle != "" && it.ev.Kind != duel.VisualPhase {
		ls := p.ShapeText(it.ev.SubTitle, s.Of(s.FontSize(11.5), s.FontWeight(s.Semibold), s.LetterSpacing(1.5)), 0)
		p.Text(ls, r.X+(r.W-ls.Width)*0.5-slideX*0.5, ty+lt.Height+2, theme.TextPrimary.Alpha(0.88*alpha))
	}
}

// zoneAnchor computes approximate pixel coordinates inside the playmat rect r for any duel zone.
func zoneAnchor(r ui.Rect, con int, loc uint32, seq int) (float32, float32) {
	cx := r.X + r.W*0.5
	zoneStep := float32(101) // 94px slot + 7px gap
	colOffset := func(idx int) float32 {
		if idx < 0 {
			idx = 0
		}
		if idx > 4 {
			idx = 4
		}
		return float32(idx-2) * zoneStep
	}

	switch loc {
	case duel.LocMZone:
		if seq == 5 {
			return cx - zoneStep, r.Y + r.H*0.465
		}
		if seq == 6 {
			return cx + zoneStep, r.Y + r.H*0.465
		}
		if con == 0 {
			return cx + colOffset(seq), r.Y + r.H*0.585
		}
		return cx + colOffset(4-seq), r.Y + r.H*0.335
	case duel.LocSZone:
		if seq == 5 {
			if con == 0 {
				return cx - 3*zoneStep, r.Y + r.H*0.585
			}
			return cx + 3*zoneStep, r.Y + r.H*0.335
		}
		if con == 0 {
			return cx + colOffset(seq), r.Y + r.H*0.725
		}
		return cx + colOffset(4-seq), r.Y + r.H*0.195
	case duel.LocDeck:
		if con == 0 {
			return cx + 3*zoneStep, r.Y + r.H*0.725
		}
		return cx - 3*zoneStep, r.Y + r.H*0.195
	case duel.LocExtra:
		if con == 0 {
			return cx - 3*zoneStep, r.Y + r.H*0.725
		}
		return cx + 3*zoneStep, r.Y + r.H*0.195
	case duel.LocGrave:
		if con == 0 {
			return cx + 3*zoneStep, r.Y + r.H*0.585
		}
		return cx - 3*zoneStep, r.Y + r.H*0.335
	case duel.LocRemoved:
		if con == 0 {
			return cx + 3.6*zoneStep, r.Y + r.H*0.52
		}
		return cx - 3.6*zoneStep, r.Y + r.H*0.40
	case duel.LocHand:
		if con == 0 {
			return cx, r.Y + r.H - 64
		}
		return cx, r.Y + 42
	}
	return cx, r.Y + r.H*0.465
}

func summonAccent(ev duel.VisualEvent) (s.Color, string, bool) {
	t := ev.CardType
	isBoss := ev.ATK >= 2500
	switch {
	case t&data.TypeFusion != 0:
		return theme.CardFrameColor(data.TypeFusion), "FUSION SUMMON", true
	case t&data.TypeSynchro != 0:
		return theme.CardFrameColor(data.TypeSynchro), "SYNCHRO SUMMON", true
	case t&data.TypeXyz != 0:
		return theme.MillenniumGoldBright, "XYZ SUMMON", true
	case t&data.TypeLink != 0:
		return theme.DuelCyan, "LINK SUMMON", true
	case t&data.TypeRitual != 0:
		return theme.CardFrameColor(data.TypeRitual), "RITUAL SUMMON", true
	case ev.Kind == duel.VisualSpSummon:
		return theme.DuelCyan, "SPECIAL SUMMON", isBoss
	case ev.Kind == duel.VisualFlipSummon:
		return theme.MillenniumGold, "FLIP SUMMON", isBoss
	default:
		return theme.MillenniumGoldBright, "NORMAL SUMMON", isBoss
	}
}

func circlePath(cx, cy, rad float32) *ui.Path {
	var p ui.Path
	const segs = 40
	for i := 0; i <= segs; i++ {
		ang := float64(i) * (2 * math.Pi / segs)
		x := cx + float32(math.Cos(ang))*rad
		y := cy + float32(math.Sin(ang))*rad
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return &p
}

func polygonPath(cx, cy, rad float32, sides int, rotRad float64) *ui.Path {
	var p ui.Path
	for i := 0; i < sides; i++ {
		ang := rotRad + float64(i)*(2*math.Pi/float64(sides))
		x := cx + float32(math.Cos(ang))*rad
		y := cy + float32(math.Sin(ang))*rad
		if i == 0 {
			p.MoveTo(x, y)
		} else {
			p.LineTo(x, y)
		}
	}
	p.Close()
	return &p
}

func paintDiamond(p *ui.Painter, cx, cy, sz float32, col s.Color) {
	if sz <= 0.5 {
		return
	}
	var path ui.Path
	path.MoveTo(cx, cy-sz*1.35).
		LineTo(cx+sz, cy).
		LineTo(cx, cy+sz*1.35).
		LineTo(cx-sz, cy).
		Close()
	p.FillPath(&path, col)
}

func perspectiveAround(cx, cy, tiltY float32) ui.Matrix {
	toOrigin := ui.Matrix{A: 1, D: 1, X: -cx, Y: -cy}
	persp := ui.Matrix{A: 1, D: 1, H: tiltY}
	back := ui.Matrix{A: 1, D: 1, X: cx, Y: cy}
	return toOrigin.Then(persp).Then(back)
}

func quadBezier(x0, y0, cx, cy, x1, y1, t float32) (float32, float32) {
	u := 1 - t
	return u*u*x0 + 2*u*t*cx + t*t*x1, u*u*y0 + 2*u*t*cy + t*t*y1
}

func easeOutCubic(t float32) float32 {
	u := 1 - clamp01(t)
	return 1 - u*u*u
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampFloat(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
