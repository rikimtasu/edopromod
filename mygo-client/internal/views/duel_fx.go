package views

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/i18n"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Analytical spring and cubic-bezier presets modeled after perceptual spring dynamics
// (SwiftUI / Shadowverse: Worlds Beyond / Master Duel game-feel curves).
var (
	springSlam   = ui.SpringOptions{Duration: 540 * time.Millisecond, Bounce: 0.22}
	springBanner = ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.14}
	springPop    = ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.30}
	easeSnappy   = ui.CubicBezier(0.16, 1.0, 0.3, 1.0)
	easeAccel    = ui.CubicBezier(0.65, 0.0, 0.35, 1.0)
)

// PreviewTargetArrow describes a live targeting arrow shown while selecting/hovering targets.
type PreviewTargetArrow struct {
	From    *duel.ZoneRef
	To      duel.ZoneRef
	Label   string
	Primary bool // true for actively hovered / selected target
}

// DuelFX renders 60fps spring-physics GPU animations over the Duel Arena
// strictly using the 5-color flat token system (zero gradients) and the 5-step type scale.
type DuelFX struct {
	mu              sync.Mutex
	art             *data.ArtCache
	langFn          func() string
	paceScaleFn     func() float64
	suppressHeavyFn func() bool
	events          []fxEvent
	lastBurstAt     time.Time
	dispLP          [2]float64
	velLP           [2]float64
	targetLP        [2]int
	lpInitialized   bool
	lastFrame       time.Time
	fixedNow        time.Time
}

type fxEvent struct {
	ev       duel.VisualEvent
	start    time.Time
	duration time.Duration
	isBoss   bool
	accent   s.Color
	tag      string
	kindTag  string // "fusion", "synchro", "xyz", "link", "ritual", "special", "flip", "normal"
}

func NewDuelFX(art *data.ArtCache) *DuelFX {
	return &DuelFX{art: art}
}

// SetLangProvider sets an optional callback returning the active UI language label/code.
func (fx *DuelFX) SetLangProvider(fn func() string) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.langFn = fn
}

// SetPaceProvider sets an optional callback returning the active duel pace scale (1.0 = normal).
func (fx *DuelFX) SetPaceProvider(fn func() float64) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.paceScaleFn = fn
}

// SetSuppressHeavyProvider sets an optional callback returning whether Zero-Clutter Speed Mode is active.
func (fx *DuelFX) SetSuppressHeavyProvider(fn func() bool) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.suppressHeavyFn = fn
}

func (fx *DuelFX) suppressHeavy() bool {
	if fx.suppressHeavyFn != nil {
		return fx.suppressHeavyFn()
	}
	return false
}

func (fx *DuelFX) currentPaceScale() float64 {
	if fx.paceScaleFn != nil {
		v := fx.paceScaleFn()
		if v > 0 {
			return v
		}
	}
	return 1.0
}

func (fx *DuelFX) currentLang() string {
	if fx.langFn != nil {
		return fx.langFn()
	}
	return i18n.LocaleEN
}

func (fx *DuelFX) Clear() {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.events = nil
	fx.lpInitialized = false
	fx.velLP = [2]float64{}
}

func (fx *DuelFX) SetFixedNow(t time.Time) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.fixedNow = t
}

func (fx *DuelFX) Push(ev duel.VisualEvent) {
	now := time.Now()
	fx.mu.Lock()
	startAt := now
	// Stagger burst events emitted in the same millisecond by ocgcore so combo steps play out
	// in a readable, unhurried sequence instead of flashing on top of each other.
	if ev.Kind != duel.VisualTurn && ev.Kind != duel.VisualPhase && ev.Kind != duel.VisualWin {
		if !fx.lastBurstAt.IsZero() && fx.lastBurstAt.After(now.Add(-150*time.Millisecond)) {
			nextStart := fx.lastBurstAt.Add(180 * time.Millisecond)
			maxLead := now.Add(900 * time.Millisecond)
			if nextStart.After(maxLead) {
				nextStart = maxLead
			}
			if nextStart.After(startAt) {
				startAt = nextStart
			}
		}
		fx.lastBurstAt = startAt
	}
	fx.mu.Unlock()
	fx.PushAt(ev, startAt)
}

func (fx *DuelFX) PushAt(ev duel.VisualEvent, now time.Time) {
	fx.mu.Lock()
	defer fx.mu.Unlock()

	dur := 1150 * time.Millisecond
	accent := theme.ColorAccent
	tag := ""
	kindTag := "normal"
	isBoss := false
	lang := fx.currentLang()

	switch ev.Kind {
	case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
		accent, tag, kindTag, isBoss = summonMeta(ev, lang)
		if isBoss {
			dur = 2100 * time.Millisecond
		} else {
			dur = 1450 * time.Millisecond
		}
	case duel.VisualAttack:
		dur = 1380 * time.Millisecond
		if ev.FromCon == 1 {
			accent = theme.ColorInk
		}
	case duel.VisualChain:
		dur = 1550 * time.Millisecond
		accent = theme.ColorAccent
	case duel.VisualTarget:
		dur = 1950 * time.Millisecond
		if ev.FromCon == 1 {
			accent = theme.DuelCrimson
		} else {
			accent = theme.ColorAccent
		}
	case duel.VisualDraw:
		dur = 920 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualMove:
		dur = 1150 * time.Millisecond
		accent = theme.ColorAccent
	case duel.VisualDestroy:
		dur = 1250 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualDamage:
		dur = 1500 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualRecover:
		dur = 1500 * time.Millisecond
		accent = theme.ColorAccent
	case duel.VisualTurn:
		dur = 1400 * time.Millisecond
		if ev.ToCon == 1 {
			accent = theme.ColorInk
		}
	case duel.VisualPhase:
		dur = 1050 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualWin:
		dur = 2400 * time.Millisecond
		if ev.ToCon != 0 {
			accent = theme.ColorInk
		}
	}

	if ev.Kind == duel.VisualTurn || ev.Kind == duel.VisualPhase {
		out := fx.events[:0]
		for _, old := range fx.events {
			if old.ev.Kind != ev.Kind {
				out = append(out, old)
			}
		}
		fx.events = out
	}

	// Scale VFX lifetime gently with the active duel pace so animations stay visible
	// throughout each paced action step without dragging in Fast mode.
	pace := fx.currentPaceScale()
	if pace < 0.65 {
		pace = 0.65
	} else if pace > 1.35 {
		pace = 1.35
	}
	dur = time.Duration(float64(dur) * pace)

	fx.events = append(fx.events, fxEvent{
		ev:       ev,
		start:    now,
		duration: dur,
		isBoss:   isBoss,
		accent:   accent,
		tag:      tag,
		kindTag:  kindTag,
	})
	if len(fx.events) > 24 {
		fx.events = fx.events[len(fx.events)-24:]
	}
}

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

// DisplayLP smoothly rolls displayed Life Points using a critically-damped spring integrator.
func (fx *DuelFX) DisplayLP(target [2]int, now time.Time) ([2]int, bool) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	if !fx.lpInitialized {
		fx.dispLP = [2]float64{float64(target[0]), float64(target[1])}
		fx.velLP = [2]float64{}
		fx.targetLP = target
		fx.lpInitialized = true
		fx.lastFrame = now
		return target, false
	}
	dt := now.Sub(fx.lastFrame).Seconds()
	if dt < 0 {
		dt = 0
	}
	if dt > 0.08 {
		dt = 0.016
	}
	fx.lastFrame = now
	fx.targetLP = target

	// Critically-damped spring (omega = 15 rad/s) gives fast snap without ugly overshoot.
	const omega = 15.0
	rolling := false
	var out [2]int
	for i := 0; i < 2; i++ {
		diff := fx.dispLP[i] - float64(target[i])
		if math.Abs(diff) < 1.0 && math.Abs(fx.velLP[i]) < 8.0 {
			fx.dispLP[i] = float64(target[i])
			fx.velLP[i] = 0
		} else {
			exp := math.Exp(-omega * dt)
			c1 := diff
			c2 := fx.velLP[i] + omega*diff
			fx.dispLP[i] = float64(target[i]) + (c1+c2*dt)*exp
			fx.velLP[i] = (c2 - omega*(c1+c2*dt)) * exp
			rolling = true
		}
		out[i] = int(math.Round(fx.dispLP[i]))
	}
	return out, rolling
}

func (fx *DuelFX) Paint(p *ui.Painter, r ui.Rect) {
	fx.PaintOverlay(p, r, nil, nil, nil, nil)
}

// PaintOverlay renders active GPU VFX plus persistent live chain-target arrows, drag-aiming arrows,
// and live target-selection preview arrows.
func (fx *DuelFX) PaintOverlay(p *ui.Painter, r ui.Rect, st *duel.DuelState, dragFrom *duel.ZoneRef, dragTo *duel.ZoneRef, previewTargets []PreviewTargetArrow) {
	fx.PaintOverlayWithAnchors(p, r, st, dragFrom, dragTo, previewTargets, nil)
}

// PaintOverlayWithAnchors draws the usual arena effects, using the supplied
// window-space zone centers where available and the legacy estimates as fallback.
func (fx *DuelFX) PaintOverlayWithAnchors(p *ui.Painter, r ui.Rect, st *duel.DuelState, dragFrom *duel.ZoneRef, dragTo *duel.ZoneRef, previewTargets []PreviewTargetArrow, anchors map[duel.ZoneRef]ui.Point) {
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
	hasScheduled := false
	for _, it := range fx.events {
		elapsed := now.Sub(it.start)
		if elapsed < 0 {
			active = append(active, it)
			hasScheduled = true
			continue
		}
		if elapsed <= it.duration {
			active = append(active, it)
			snapshot = append(snapshot, it)
		}
	}
	fx.events = active
	fx.mu.Unlock()

	hasChainArrows := false
	hasChainFlow := false
	if st != nil {
		activeLinks := 0
		for _, cl := range st.ChainStack {
			if !cl.Solved && cl.Loc != 0 {
				activeLinks++
				if len(cl.Targets) > 0 {
					hasChainArrows = true
				}
			}
		}
		hasChainFlow = activeLinks >= 2
	}
	hasDragArrow := dragFrom != nil && dragTo != nil
	hasPreview := len(previewTargets) > 0

	if len(snapshot) == 0 && !hasChainArrows && !hasChainFlow && !hasDragArrow && !hasPreview {
		if hasScheduled && fx.fixedNow.IsZero() {
			p.AnimationFrame()
		}
		return
	}

	reduce := p.ReduceMotion()
	anchor := func(con int, loc uint32, seq int) (float32, float32) {
		ref := zoneAnchorRef(con, loc, seq)
		if point, ok := anchors[ref]; ok {
			return point.X, point.Y
		}
		return zoneAnchor(r, con, loc, seq)
	}

	// Exponentially damped spring camera impulse (replaces raw sine jitter).
	var shakeX, shakeY float32
	if !reduce {
		for _, it := range snapshot {
			elapsed := now.Sub(it.start)
			t := clamp01(float32(elapsed.Seconds() / it.duration.Seconds()))
			switch {
			case it.isBoss && t >= 0.24 && t <= 0.48:
				dt := float64(t-0.24) * it.duration.Seconds()
				env := math.Exp(-14.0 * dt)
				shakeX += float32(env * math.Sin(dt*58.0) * 9.0)
				shakeY += float32(env * math.Cos(dt*74.0) * 6.5)
			case it.ev.Kind == duel.VisualAttack && t >= 0.36 && t <= 0.58:
				dt := float64(t-0.36) * it.duration.Seconds()
				env := math.Exp(-16.0 * dt)
				shakeX += float32(env * math.Sin(dt*66.0) * 7.0)
				shakeY += float32(env * math.Cos(dt*82.0) * 4.5)
			case it.ev.Kind == duel.VisualDamage && t <= 0.34:
				isLethal := st != nil && it.ev.ToCon >= 0 && it.ev.ToCon < 2 && st.LP[it.ev.ToCon] <= 0
				if isLethal {
					dt := elapsed.Seconds()
					env := math.Exp(-12.0 * dt)
					shakeX += float32(env * math.Sin(dt*68.0) * 11.5)
					shakeY += float32(env * math.Cos(dt*84.0) * 7.5)
				} else if it.ev.Amount >= 2000 && t <= 0.28 {
					dt := elapsed.Seconds()
					env := math.Exp(-18.0 * dt)
					shakeX += float32(env * math.Sin(dt*72.0) * 5.0)
				}
			}
		}
	}

	pulsePhase := float32(math.Mod(float64(now.UnixNano())/750_000_000.0, 1.0))

	drawAll := func() {
		// Animated chain-link-to-chain-link flow arcs (CL1 -> CL2 -> CL3) across the board
		if hasChainFlow {
			var prev *duel.ChainLink
			for i := range st.ChainStack {
				cl := &st.ChainStack[i]
				if cl.Solved || cl.Loc == 0 {
					continue
				}
				if prev != nil {
					sx, sy := anchor(prev.Con, prev.Loc, prev.Seq)
					tx, ty := anchor(cl.Con, cl.Loc, cl.Seq)
					col := theme.DuelCyan
					if cl.Negated {
						col = theme.DuelCrimson
					} else if cl.Solving {
						col = theme.MillenniumGoldBright
					}
					mx, my := arrowArcControl(sx, sy, tx, ty, -38)
					paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, 1.0, 2.8, 12, col, theme.ColorInk, 0.72, false)
					if !reduce {
						paintAnimatedArrowPulse(p, sx, sy, mx, my, tx, ty, pulsePhase, col, 0.85, 4.5)
					}
					bx, by := quadBezier(sx, sy, mx, my, tx, ty, 0.5)
					badge := fmt.Sprintf("CL%d -> CL%d", prev.LinkNo, cl.LinkNo)
					if cl.Negated {
						badge = fmt.Sprintf("CL%d NEGATED", cl.LinkNo)
					}
					paintArrowMidBadge(p, bx, by, badge, col, 0.88)
				}
				prev = cl
			}
		}

		// Persistent animated targeting arrows for active chain links (with traveling pulses, midpoint CL# pill, and target reticle)
		if hasChainArrows {
			for _, cl := range st.ChainStack {
				if cl.Solved || cl.Loc == 0 || len(cl.Targets) == 0 {
					continue
				}
				col := theme.MillenniumGoldBright
				if cl.Negated {
					col = theme.DuelCrimson
				} else if cl.Con == 1 {
					col = theme.DuelCrimson
				}
				w := float32(3.8)
				alpha := float32(0.86)
				speedMult := float32(1.0)
				if cl.Solving {
					w = 5.0
					alpha = 0.98
					speedMult = 1.6
				}
				sx, sy := anchor(cl.Con, cl.Loc, cl.Seq)
				for _, tg := range cl.Targets {
					tx, ty := anchor(tg.Con, tg.Loc, tg.Seq)
					mx, my := arrowArcControl(sx, sy, tx, ty, 44)
					paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, 1.0, w, 15, col, theme.ColorInk, alpha, true)
					if !reduce {
						ph := float32(math.Mod(float64(pulsePhase*speedMult), 1.0))
						paintAnimatedArrowPulse(p, sx, sy, mx, my, tx, ty, ph, col, alpha, w*1.45)
					}
					bx, by := quadBezier(sx, sy, mx, my, tx, ty, 0.5)
					midLbl := fmt.Sprintf("CL%d", cl.LinkNo)
					if cl.Negated {
						midLbl = fmt.Sprintf("CL%d X", cl.LinkNo)
					}
					paintArrowMidBadge(p, bx, by, midLbl, col, alpha)
					paintTargetReticleBadge(p, tx, ty, fmt.Sprintf("CL%d TARGET", cl.LinkNo), col, alpha)
				}
			}
		}

		// Live target-selection preview arrows (when hovering or picking a target card in a prompt)
		if hasPreview {
			for _, pt := range previewTargets {
				tx, ty := anchor(pt.To.Con, pt.To.Loc, pt.To.Seq)
				col := theme.DuelCyan
				if pt.To.Con == 1 {
					col = theme.DuelCrimson
				}
				if pt.Primary {
					col = theme.MillenniumGoldBright
				}
				alpha := float32(0.86)
				width := float32(4.2)
				if pt.Primary {
					alpha = 0.98
					width = 5.2
				}
				if pt.From != nil && pt.From.Loc != 0 {
					sx, sy := anchor(pt.From.Con, pt.From.Loc, pt.From.Seq)
					mx, my := arrowArcControl(sx, sy, tx, ty, 52)
					paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, 1.0, width, 16, col, theme.ColorInk, alpha, true)
					if !reduce {
						paintAnimatedArrowPulse(p, sx, sy, mx, my, tx, ty, pulsePhase, col, alpha, width*1.35)
					}
				}
				lbl := pt.Label
				if lbl == "" {
					lbl = "TARGET"
				}
				paintTargetReticleBadge(p, tx, ty, lbl, col, alpha)
			}
		}

		// Live drag-to-field aiming arrow + Balatro-style tilted card preview with rotation-matched shadow
		if hasDragArrow {
			sx, sy := anchor(dragFrom.Con, dragFrom.Loc, dragFrom.Seq)
			tx, ty := anchor(dragTo.Con, dragTo.Loc, dragTo.Seq)
			col := theme.DuelEmerald
			if dragTo.Con == 1 {
				col = theme.DuelCrimson
			}
			mx, my := arrowArcControl(sx, sy, tx, ty, 44)
			paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, 1.0, 4.0, 14, col, theme.ColorInk, 0.92, true)
			if !reduce && !fx.suppressHeavy() {
				// Subtle rotation-matched floating target card silhouette tilted by horizontal drag delta
				tiltRad := float64(dragTiltDegrees(tx-sx)) * math.Pi / 180.0
				cosT, sinT := float32(math.Cos(tiltRad)), float32(math.Sin(tiltRad))
				px, py := quadBezier(sx, sy, mx, my, tx, ty, 0.72)
				ghostW, ghostH := float32(46), float32(66)
				rotMat := func(ox, oy float32) ui.Matrix {
					return ui.Matrix{
						A: cosT, B: sinT,
						C: -sinT, D: cosT,
						X: ox - cosT*ox + sinT*oy,
						Y: oy - sinT*ox - cosT*oy,
					}
				}
				// Rotation-matched floating drop shadow
				p.Transform(rotMat(px+6, py+12), func() {
					p.Fill(ui.Rect{X: px + 6 - ghostW*0.5, Y: py + 12 - ghostH*0.5, W: ghostW, H: ghostH}, s.RGBA(0, 0, 0, 0.42), 5)
				})
				// Tilted elevated card frame
				p.Transform(rotMat(px, py), func() {
					gr := ui.Rect{X: px - ghostW*0.5, Y: py - ghostH*0.5, W: ghostW, H: ghostH}
					p.Fill(gr, s.RGBA(14, 19, 30, 0.78), 5)
					p.Border(gr, col.Alpha(0.92), 2.0, 5)
				})
			}
		}

		for _, it := range snapshot {
			elapsed := now.Sub(it.start)
			t := clamp01(float32(elapsed.Seconds() / it.duration.Seconds()))
			switch it.ev.Kind {
			case duel.VisualDraw, duel.VisualMove:
				fx.paintFlightTrail(p, r, it, t, reduce, anchor)
			case duel.VisualDestroy:
				fx.paintDestroyShatter(p, r, it, t, reduce, anchor)
			case duel.VisualChain:
				fx.paintChainVortex(p, r, it, t, elapsed, reduce, anchor)
			case duel.VisualTarget:
				fx.paintTargetArrow(p, r, it, t, reduce, anchor)
			case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
				fx.paintSummonImpact(p, r, it, t, elapsed, reduce, anchor)
			case duel.VisualAttack:
				fx.paintAttackSlash(p, r, it, t, reduce, anchor)
			case duel.VisualDamage, duel.VisualRecover:
				isLethal := it.ev.Kind == duel.VisualDamage && st != nil && it.ev.ToCon >= 0 && it.ev.ToCon < 2 && st.LP[it.ev.ToCon] <= 0
				fx.paintLPBurst(p, r, it, t, elapsed, reduce, isLethal)
			case duel.VisualTurn, duel.VisualPhase, duel.VisualWin:
				fx.paintSlashBanner(p, r, it, t, elapsed, reduce)
			}
		}
	}

	if shakeX != 0 || shakeY != 0 {
		p.Transform(ui.Matrix{A: 1, D: 1, X: shakeX, Y: shakeY}, drawAll)
	} else {
		drawAll()
	}

	fx.mu.Lock()
	stillLive := (len(fx.events) > 0 || (!reduce && (hasChainArrows || hasChainFlow || hasPreview))) && fx.fixedNow.IsZero()
	fx.mu.Unlock()
	if stillLive {
		p.AnimationFrame()
	}
}

func (fx *DuelFX) paintSummonImpact(p *ui.Painter, r ui.Rect, it fxEvent, t float32, elapsed time.Duration, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	cx, cy := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	accent := it.accent

	// 1. Pre-impact summon-type choreography (0.00 -> 0.24)
	if !reduce && t < 0.30 {
		preT := clamp01(t / 0.24)
		preFade := clamp01(1.0 - max32(0, t-0.22)/0.08)
		switch it.kindTag {
		case "fusion":
			// Twin counter-orbiting rings spiraling inward
			orbit := (1.0 - easeSnappy(preT)) * 56
			ang := float64(preT) * math.Pi * 2.4
			x1 := cx + float32(math.Cos(ang))*orbit
			y1 := cy + float32(math.Sin(ang))*orbit
			x2 := cx - float32(math.Cos(ang))*orbit
			y2 := cy - float32(math.Sin(ang))*orbit
			p.StrokePath(circlePath(x1, y1, 22), 2.2, accent.Alpha(0.85*preFade))
			p.StrokePath(circlePath(x2, y2, 22), 2.2, theme.ColorInk.Alpha(0.80*preFade))
		case "synchro":
			// Expanding tuning rings
			for i := 0; i < 3; i++ {
				rad := 18 + easeSnappy(preT)*float32(34+i*24)
				p.StrokePath(circlePath(cx, cy, rad), 1.8, theme.ColorInk.Alpha(0.75*preFade))
			}
		case "xyz":
			// Imploding dark vortex rings collapsing into zone center
			for i := 0; i < 2; i++ {
				rad := (1.0-easeSnappy(preT))*float32(95+i*30) + 12
				p.StrokePath(polygonPath(cx, cy, rad, 6, float64(preT)*3.5+float64(i)), 2.2, accent.Alpha(0.82*preFade))
			}
		case "link":
			// Hexagonal circuit nodes pulsing outward
			hexRad := 24 + easeSnappy(preT)*52
			p.StrokePath(polygonPath(cx, cy, hexRad, 6, math.Pi/6), 2.0, accent.Alpha(0.88*preFade))
			for i := 0; i < 6; i++ {
				ang := math.Pi/6 + float64(i)*(math.Pi/3)
				nx := cx + float32(math.Cos(ang))*hexRad
				ny := cy + float32(math.Sin(ang))*hexRad
				p.Fill(ui.Rect{X: nx - 3, Y: ny - 3, W: 6, H: 6}, accent.Alpha(0.95*preFade), 3)
			}
		case "ritual":
			// Ceremonial rotating octagon
			rad := 26 + easeSnappy(preT)*48
			p.StrokePath(polygonPath(cx, cy, rad, 8, float64(preT)*1.8), 2.0, theme.ColorInk.Alpha(0.82*preFade))
		case "pendulum":
			// Twin Blue (left) & Red (right) Pendulum Scale arcs converging into a vertical emerald beam
			spread := (1.0 - easeSnappy(preT)) * 78
			blueScale := s.Hex("#38BDF8")
			redScale := s.Hex("#F87171")
			beamCol := s.Hex("#34D399")
			p.StrokePath(circlePath(cx-spread, cy, 24), 2.4, blueScale.Alpha(0.90*preFade))
			p.StrokePath(circlePath(cx+spread, cy, 24), 2.4, redScale.Alpha(0.90*preFade))
			beamW := float32(6) + easeSnappy(preT)*28
			p.Fill(ui.Rect{X: cx - beamW*0.5, Y: cy - 92, W: beamW, H: 184}, beamCol.Alpha(0.32*preFade), 4)
			p.Line(cx-spread, cy, cx, cy-46, 2.0, blueScale.Alpha(0.85*preFade))
			p.Line(cx+spread, cy, cx, cy-46, 2.0, redScale.Alpha(0.85*preFade))
		}
	}

	// 2. Impact Hitstop Flash (0.21 -> 0.27) + Shockwave Rings & Rays (0.22 -> 1.00)
	if t >= 0.21 && t <= 0.27 && !reduce {
		hitU := 1.0 - float32(math.Abs(float64(t-0.24))/0.03)
		flashR := float32(46)
		if it.isBoss {
			flashR = 68
		}
		p.StrokePath(circlePath(cx, cy, flashR), 4.0, theme.ColorInk.Alpha(0.90*clamp01(hitU)))
	}

	if t >= 0.22 {
		bt := clamp01((t - 0.22) / 0.78)
		ease := easeSnappy(bt)
		fade := clamp01(1.0 - bt*bt)

		maxRad := float32(148)
		if it.isBoss {
			maxRad = 224
		}
		rad := 22 + ease*maxRad

		// Primary & secondary crisp shockwave rings
		p.StrokePath(circlePath(cx, cy, rad), 3.2*(1-bt*0.55), accent.Alpha(0.92*fade))

		if bt > 0.07 {
			bt2 := clamp01((bt - 0.07) / 0.93)
			rad2 := 14 + easeSnappy(bt2)*maxRad*0.74
			p.StrokePath(circlePath(cx, cy, rad2), 1.8, theme.ColorInk.Alpha(0.76*(1-bt2)))
		}

		if !reduce {
			rayCount := 12
			if it.isBoss {
				rayCount = 16
			}
			for i := 0; i < rayCount; i++ {
				ang := float64(i)*(2*math.Pi/float64(rayCount)) + float64(bt)*0.16
				inner := 20 + ease*maxRad*0.44
				outer := inner + (32+float32(i%3)*22)*(1-bt*0.5)
				x0 := cx + float32(math.Cos(ang))*inner
				y0 := cy + float32(math.Sin(ang))*inner
				x1 := cx + float32(math.Cos(ang))*outer
				y1 := cy + float32(math.Sin(ang))*outer
				p.Line(x0, y0, x1, y1, 2.2*(1-bt*0.4), accent.Alpha(0.86*fade))
			}

			emberCount := 10
			if it.isBoss {
				emberCount = 16
			}
			for i := 0; i < emberCount; i++ {
				seed := float64(i)*1.93 + 0.4
				dx := float32(math.Sin(seed*3.1)) * (42 + ease*88)
				dy := float32(math.Cos(seed*2.2))*24 - ease*(66+float32(i%4)*26)
				sz := (3.2 + float32(i%3)*1.7) * (1 - bt*0.55)
				paintDiamond(p, cx+dx, cy+dy, sz, accent.Alpha(0.90*fade))
			}
		}
	}

	// 3. Spring-physics 3D perspective card slam-in
	if t < 0.78 && fx.art != nil && it.ev.Code != 0 {
		bm := fx.art.Get(it.ev.Code)
		if bm != nil {
			baseScale := float32(1.0)
			startScale := float32(2.05)
			if it.isBoss {
				baseScale = 1.16
				startScale = 2.45
			}
			var scale, alpha, tiltY, liftY float32
			if t < 0.44 {
				// Analytical spring settle from elevated airborne scale -> crisp bounce settle
				sp := float32(springSlam.Progress(elapsed))
				scale = startScale + (baseScale-startScale)*sp
				alpha = clamp01(t / 0.08)
				tiltY = clamp01(1-sp) * 0.0015
				liftY = -(1 - sp) * 52
			} else {
				u := clamp01((t - 0.44) / 0.34)
				scale = baseScale - easeAccel(u)*0.12
				alpha = clamp01(1.0 - u)
			}

			cw := float32(72) * scale
			ch := float32(104) * scale
			box := ui.Rect{X: cx - cw*0.5, Y: cy - ch*0.5 + liftY, W: cw, H: ch}

			drawCard := func() {
				// Crisp shadow plate offset while airborne
				if liftY < -2 {
					shadowOff := -liftY * 0.35
					p.Fill(ui.Rect{X: box.X + 4, Y: box.Y + shadowOff, W: box.W, H: box.H}, theme.ColorCanvas.Alpha(0.55*alpha), 5)
				}
				p.Fill(ui.Rect{X: box.X - 2, Y: box.Y - 2, W: box.W + 4, H: box.H + 4}, accent.Alpha(0.94*alpha), 5)
				p.Clip(box, 4, func() {
					p.Image(bm, box, ui.Cover)
					if t >= 0.24 && t <= 0.58 {
						su := easeSnappy((t - 0.24) / 0.34)
						sx := box.X - box.W*0.4 + su*box.W*1.85
						p.Line(sx, box.Y-10, sx-box.W*0.45, box.Y+box.H+10, 14, theme.ColorInk.Alpha(0.48*(1-su)))
					}
				})
			}

			if !reduce && tiltY != 0 {
				p.Transform(perspectiveAround(cx, cy, tiltY), drawCard)
			} else {
				drawCard()
			}
		}
	}

	// 4. Spring-entered flat summon ribbon tag
	if (it.isBoss || it.ev.Kind == duel.VisualSpSummon) && t >= 0.16 && t <= 0.94 {
		ribbonElapsed := elapsed - time.Duration(float64(it.duration)*0.16)
		spIn := float32(springBanner.Progress(ribbonElapsed))
		uOut := clamp01((0.94 - t) / 0.18)
		a := clamp01(float32(math.Min(float64(clamp01(spIn)), float64(uOut))))

		tagW := float32(244)
		tagH := float32(44)
		tx := clampFloat(cx-tagW*0.5, r.X+16, r.X+r.W-tagW-16)
		ty := clampFloat(cy+68, r.Y+52, r.Y+r.H-128)
		slide := (1 - spIn) * 28
		if reduce {
			slide = 0
		}

		ribbon := ui.Rect{X: tx + slide, Y: ty, W: tagW, H: tagH}
		p.Fill(ribbon, theme.ColorSurface.Alpha(0.96*a), 6)
		p.Border(ribbon, accent.Alpha(a), 1, 6)

		lTag := p.ShapeText(it.tag, s.Of(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.LetterSpacing(1.5)), 0)
		p.Text(lTag, ribbon.X+(ribbon.W-lTag.Width)*0.5, ribbon.Y+5, accent.Alpha(a))

		name := it.ev.CardName
		if len([]rune(name)) > 24 {
			name = string([]rune(name)[:23]) + "…"
		}
		lName := p.ShapeText(name, s.Of(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold)), 0)
		p.Text(lName, ribbon.X+(ribbon.W-lName.Width)*0.5, ribbon.Y+21, theme.ColorInk.Alpha(a))
	}
}

func (fx *DuelFX) paintAttackSlash(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	sx, sy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	var tx, ty float32
	if it.ev.ToLoc == 0 {
		tx = r.X + r.W*0.5
		if it.ev.ToCon == 1 {
			ty = r.Y + 26
		} else {
			ty = r.Y + r.H - 46
		}
	} else {
		tx, ty = anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	}

	accent := it.accent
	mx := (sx+tx)*0.5 + (sy-ty)*0.18
	my := (sy+ty)*0.5 - (tx-sx)*0.12

	// Anticipation windup ring at attacker before lunge (0.00 -> 0.14)
	if t < 0.16 && !reduce {
		wu := clamp01(t / 0.14)
		rad := 34 - easeSnappy(wu)*14
		p.StrokePath(circlePath(sx, sy, rad), 2.0, accent.Alpha(0.75*wu))
	}

	// Explosive lunge trail (0.10 -> 0.64)
	if t >= 0.08 && t < 0.64 {
		lt := clamp01((t - 0.08) / 0.28)
		head := easeSnappy(lt)
		tail := clamp01((t - 0.20) / 0.42)
		if head > tail {
			fade := clamp01(1.0 - max32(0, t-0.38)/0.26)
			paintCurvedArrow(p, sx, sy, mx, my, tx, ty, tail, head, 5.8, 16, accent, theme.ColorInk, fade, false)
		}
	}

	// Impact Hitstop Flash + Curved Sword Slash + Directional Sparks (0.34 -> 1.00)
	if t >= 0.34 {
		bt := clamp01((t - 0.34) / 0.66)
		fade := clamp01(1.0 - bt*bt)
		slashGrow := easeSnappy(clamp01(bt / 0.20))

		// Brief hitstop flash ring at exact contact
		if bt < 0.10 && !reduce {
			p.StrokePath(circlePath(tx, ty, 38), 4.0, theme.ColorInk.Alpha(0.92*(1-bt/0.10)))
		}

		// Crisp expanding hit ring
		rad := 16 + easeSnappy(bt)*82
		p.StrokePath(circlePath(tx, ty, rad), 2.2, accent.Alpha(0.68*fade))

		// Dual-stroke razor diagonal sword arc across the target
		span := float32(78) * slashGrow
		var slash ui.Path
		slash.MoveTo(tx-span, ty+span*0.65).QuadTo(tx-12, ty-16, tx+span, ty-span*0.65)
		p.StrokePath(&slash, 5.5*(1-bt*0.42), accent.Alpha(0.96*fade))
		p.StrokePath(&slash, 2.2, theme.ColorInk.Alpha(0.98*fade))

		var cross ui.Path
		cross.MoveTo(tx-span*0.54, ty-span*0.44).LineTo(tx+span*0.54, ty+span*0.44)
		p.StrokePath(&cross, 2.0, theme.ColorInk.Alpha(0.82*fade))

		if !reduce {
			for i := 0; i < 14; i++ {
				ang := float64(i)*0.45 + 0.18
				dist := (14 + float32(i%4)*14) + easeSnappy(bt)*94
				px := tx + float32(math.Cos(ang))*dist
				py := ty + float32(math.Sin(ang))*dist
				tailDist := max32(6, dist-14*(1-bt))
				lx := tx + float32(math.Cos(ang))*tailDist
				ly := ty + float32(math.Sin(ang))*tailDist
				p.Line(lx, ly, px, py, 2.0*(1-bt*0.5), accent.Alpha(0.92*fade))
			}
		}
	}
}

func (fx *DuelFX) paintChainVortex(p *ui.Painter, r ui.Rect, it fxEvent, t float32, elapsed time.Duration, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	cx, cy := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	sp := float32(springPop.Progress(elapsed))
	fade := clamp01(1.0 - max32(0, t-0.66)/0.34)
	rad := float32(42) + sp*24
	rot := float64(0)
	if !reduce {
		rot = float64(t) * 4.6
	}

	// Flat geometric outer ring + counter-rotating hexagons
	p.StrokePath(circlePath(cx, cy, rad), 2.6, theme.ColorAccent.Alpha(0.94*fade))
	p.StrokePath(polygonPath(cx, cy, rad*0.80, 6, rot), 1.8, theme.ColorInk.Alpha(0.78*fade))
	p.StrokePath(polygonPath(cx, cy, rad*0.60, 6, -rot*0.75), 1.2, theme.ColorAccent.Alpha(0.68*fade))

	badge := fmt.Sprintf("CL %d", max(1, it.ev.LinkNo))
	l := p.ShapeText(badge, s.Of(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.LetterSpacing(1.2)), 0)
	popScale := float32(0.85) + 0.15*sp
	if reduce {
		popScale = 1.0
	}
	bw := (l.Width + 16) * popScale
	bh := (l.Height + 8) * popScale
	br := ui.Rect{X: cx - bw*0.5, Y: cy - bh*0.5, W: bw, H: bh}
	p.Fill(br, theme.ColorSurface.Alpha(0.96*fade), 6)
	p.Border(br, theme.ColorAccent.Alpha(fade), 1.5, 6)
	p.Text(l, cx-l.Width*0.5, cy-l.Height*0.5, theme.ColorAccent.Alpha(fade))

	// Fast ~0.48s Handtrap / Staple Micro-Cut-In flash (non-blocking, skipped in Speed Mode / ReduceMotion)
	if !reduce && !fx.suppressHeavy() && elapsed <= 500*time.Millisecond {
		if label, col, ok := handtrapCutInMeta(it.ev.Code); ok {
			cutT := clamp01(float32(elapsed.Seconds() / 0.48))
			cutAlpha := clamp01(cutT/0.16) * clamp01((1.0-cutT)/0.28)
			if cutAlpha > 0.02 {
				slide := (1.0 - easeSnappy(clamp01(cutT/0.30))) * 44
				barY := r.Y + r.H*0.33
				if it.ev.ToCon == 0 {
					barY = r.Y + r.H*0.62
				}
				barX := r.X + r.W*0.5 - 126 + slide
				barW, barH := float32(252), float32(42)
				barRect := ui.Rect{X: barX, Y: barY - barH*0.5, W: barW, H: barH}
				p.Fill(barRect, s.RGBA(12, 16, 26, 0.92*cutAlpha), 8)
				p.Border(barRect, col.Alpha(0.96*cutAlpha), 2.0, 8)
				// Left accent speed-stripe
				p.Fill(ui.Rect{X: barX, Y: barRect.Y, W: 6, H: barH}, col.Alpha(cutAlpha), 3)
				textX := barX + 16
				if fx.art != nil && it.ev.Code != 0 {
					if bm := fx.art.Get(it.ev.Code); bm != nil {
						artR := ui.Rect{X: barX + 12, Y: barRect.Y + 4, W: 34, H: 34}
						p.Image(bm, artR, ui.Cover)
						p.Border(artR, col.Alpha(0.85*cutAlpha), 1.5, 4)
						textX = barX + 54
					}
				}
				htTxt := p.ShapeText(label, s.Of(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.LetterSpacing(1.1)), 0)
				p.Text(htTxt, textX, barY-htTxt.Height*0.5, col.Alpha(cutAlpha))
			}
		}
	}
}

func (fx *DuelFX) paintTargetArrow(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	sx, sy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	tx, ty := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	dist := float32(math.Hypot(float64(tx-sx), float64(ty-sy)))
	fade := clamp01(1.0 - max32(0, t-0.76)/0.24)
	if dist < 14 {
		// Self-targeting effect: crisp pulsing reticle ring on the card itself
		rad := float32(28) + easeSnappy(clamp01(t/0.35))*18
		p.StrokePath(circlePath(tx, ty, rad), 3.0, it.accent.Alpha(0.92*fade))
		p.StrokePath(circlePath(tx, ty, rad*0.72), 1.6, theme.ColorInk.Alpha(0.85*fade))
		return
	}

	head := float32(1.0)
	if !reduce {
		head = easeSnappy(clamp01(t / 0.28))
	}
	mx, my := arrowArcControl(sx, sy, tx, ty, 42)
	paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, head, 4.4, 15, it.accent, theme.ColorInk, fade, head >= 0.92)

	// Optional CL badge near arrow midpoint for chain-link targets
	if it.ev.LinkNo > 0 && head > 0.55 {
		bx, by := quadBezier(sx, sy, mx, my, tx, ty, 0.5)
		badge := fmt.Sprintf("CL%d", it.ev.LinkNo)
		l := p.ShapeText(badge, s.Of(s.FontSize(theme.TypeXS), s.FontWeight(s.Bold)), 0)
		br := ui.Rect{X: bx - l.Width*0.5 - 5, Y: by - l.Height*0.5 - 2, W: l.Width + 10, H: l.Height + 4}
		p.Fill(br, theme.ColorSurface.Alpha(0.95*fade), 4)
		p.Border(br, it.accent.Alpha(fade), 1.2, 4)
		p.Text(l, bx-l.Width*0.5, by-l.Height*0.5, it.accent.Alpha(fade))
	}
}

func (fx *DuelFX) paintFlightTrail(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	sx, sy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	tx, ty := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)

	// Cubic Bezier control points creating an organic elevated arc
	dx := tx - sx
	dy := ty - sy
	c1x := sx + dx*0.28
	c1y := sy + dy*0.18 - 64
	c2x := sx + dx*0.74
	c2y := sy + dy*0.82 - 44

	head := easeSnappy(t)
	fade := clamp01(1.0 - max32(0, t-0.72)/0.28)

	// Clear directional arrow from source zone pointing straight to destination zone
	mx, my := arrowArcControl(sx, sy, tx, ty, 44)
	arrowHeadT := easeSnappy(clamp01(t / 0.55))
	if reduce {
		arrowHeadT = 1.0
	}
	paintCurvedArrow(p, sx, sy, mx, my, tx, ty, 0.0, arrowHeadT, 3.6, 13, it.accent, theme.ColorInk, 0.88*fade, arrowHeadT >= 0.90)

	px, py := cubicBezier(sx, sy, c1x, c1y, c2x, c2y, tx, ty, head)
	// Airborne lift scale peaks at mid-arc
	lift := float32(math.Sin(float64(head) * math.Pi))
	scale := 1.0 + lift*0.26
	if reduce {
		scale = 1.0
	}
	cw := float32(34) * scale
	ch := float32(50) * scale
	cardBox := ui.Rect{X: px - cw*0.5, Y: py - ch*0.5, W: cw, H: ch}

	// Compute velocity tangent for subtle natural banking rotation
	var rot float64
	if !reduce {
		vx, vy := cubicBezierDeriv(sx, sy, c1x, c1y, c2x, c2y, tx, ty, head)
		rot = clampAngle(math.Atan2(float64(vx), -float64(vy))*0.28, -0.35, 0.35)
	}

	drawFlyingCard := func() {
		// Shadow projected onto the mat below the airborne card
		if !reduce && lift > 0.05 {
			shY := lift * 14
			p.Fill(ui.Rect{X: cardBox.X + 3, Y: cardBox.Y + shY, W: cardBox.W, H: cardBox.H}, theme.ColorCanvas.Alpha(0.45*fade), 4)
		}
		p.Fill(cardBox, theme.ColorSurface.Alpha(0.95*fade), 4)
		if fx.art != nil && it.ev.Code != 0 {
			if bm := fx.art.Get(it.ev.Code); bm != nil {
				p.Clip(cardBox, 3, func() {
					p.Image(bm, cardBox, ui.Cover)
				})
			}
		}
		p.Border(cardBox, it.accent.Alpha(fade), 1.5, 4)
	}

	if !reduce && math.Abs(rot) > 0.005 {
		p.Transform(rotateAround(px, py, float32(rot)), drawFlyingCard)
	} else {
		drawFlyingCard()
	}
}

func (fx *DuelFX) paintDestroyShatter(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	cx, cy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	ease := easeSnappy(t)
	fade := clamp01(1.0 - t*t)

	// Initial fracture cross + expanding shock ring
	if t < 0.22 && !reduce {
		fu := 1.0 - t/0.22
		p.Line(cx-26, cy-32, cx+26, cy+32, 2.5, theme.ColorInk.Alpha(0.90*fu))
		p.Line(cx+22, cy-28, cx-22, cy+28, 2.0, theme.ColorAccent.Alpha(0.85*fu))
	}
	p.StrokePath(circlePath(cx, cy, 14+ease*78), 2.2*(1-t*0.5), theme.ColorAccent.Alpha(0.78*fade))
	if reduce {
		return
	}

	// Faceted rotating triangular shards with ballistic gravity arc
	for i := 0; i < 14; i++ {
		ang := float64(i)*(2*math.Pi/14.0) + 0.25 + float64(i%3)*0.11
		dist := 10 + ease*(64+float32(i%4)*20)
		px := cx + float32(math.Cos(ang))*dist
		py := cy + float32(math.Sin(ang))*dist + t*t*34
		sz := (5.5 + float32(i%3)*2.2) * (1 - t*0.55)
		spin := float64(t)*(4.5+float64(i%4)*1.8) + float64(i)
		c := theme.ColorInk
		if i%2 == 0 {
			c = theme.ColorAccent
		}
		p.FillPath(polygonPath(px, py, sz, 3, spin), c.Alpha(0.92*fade))
	}
}

func (fx *DuelFX) paintLPBurst(p *ui.Painter, r ui.Rect, it fxEvent, t float32, elapsed time.Duration, reduce bool, isLethal bool) {
	isHeal := it.ev.Kind == duel.VisualRecover
	col := theme.ColorInk
	sign := "-"
	if isHeal {
		col = theme.ColorAccent
		sign = "+"
	} else if isLethal {
		col = theme.MillenniumGoldBright
	}

	sp := float32(springPop.Progress(elapsed))
	alpha := clamp01(t/0.10) * clamp01((1.0-t)/0.28)
	rise := easeSnappy(t) * 58
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.66 - rise
	if it.ev.ToCon == 1 {
		cy = r.Y + r.H*0.24 - rise
	}

	// Final Blow Lethal Shockwave (or Heavy Hit Impact Ring for >= 2500 damage)
	if !isHeal && !reduce && !fx.suppressHeavy() {
		impactY := r.Y + r.H*0.66
		if it.ev.ToCon == 1 {
			impactY = r.Y + r.H*0.24
		}
		if isLethal {
			shockFade := clamp01(1.0 - t*t)
			rad1 := 28 + easeSnappy(t)*210
			rad2 := 16 + easeSnappy(clamp01((t-0.06)/0.94))*155
			p.StrokePath(circlePath(cx, impactY, rad1), 4.2*(1-t*0.5), theme.DuelCrimson.Alpha(0.95*shockFade))
			p.StrokePath(circlePath(cx, impactY, rad2), 2.8*(1-t*0.4), theme.MillenniumGoldBright.Alpha(0.92*shockFade))
			for i := 0; i < 16; i++ {
				ang := float64(i) * (2 * math.Pi / 16.0)
				inner := 24 + easeSnappy(t)*74
				outer := inner + (42+float32(i%3)*24)*(1-t*0.45)
				p.Line(
					cx+float32(math.Cos(ang))*inner,
					impactY+float32(math.Sin(ang))*inner,
					cx+float32(math.Cos(ang))*outer,
					impactY+float32(math.Sin(ang))*outer,
					2.6*(1-t*0.4),
					theme.MillenniumGoldBright.Alpha(0.88*shockFade),
				)
			}
		} else if it.ev.Amount >= 2500 {
			ringFade := clamp01(1.0 - t*t)
			rad := 22 + easeSnappy(t)*115
			p.StrokePath(circlePath(cx, impactY, rad), 2.6*(1-t*0.5), theme.DuelCrimson.Alpha(0.76*ringFade))
		}
	}

	// Spring pop scale overshoots slightly on impact then settles cleanly to 1.0
	scale := float32(0.55) + 0.45*sp
	if isLethal {
		scale = float32(0.70) + 0.55*sp
	}
	if reduce {
		scale = 1.0
	}

	txt := fmt.Sprintf("%s%d", sign, it.ev.Amount)
	l := p.ShapeText(txt, s.Of(s.FontSize(theme.TypeXL), s.FontWeight(s.Bold), s.LetterSpacing(1.0)), 0)
	drawNum := func() {
		if isLethal {
			fb := p.ShapeText("FINAL BLOW", s.Of(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.LetterSpacing(1.8)), 0)
			fbX := cx - fb.Width*0.5
			fbY := cy - fb.Height - 6
			p.Fill(ui.Rect{X: fbX - 8, Y: fbY - 3, W: fb.Width + 16, H: fb.Height + 6}, theme.DuelCrimson.Alpha(0.92*alpha), 5)
			p.Text(fb, fbX, fbY, theme.MillenniumGoldBright.Alpha(alpha))
		}
		tx := cx - l.Width*0.5
		p.Text(l, tx+2, cy+2, theme.ColorCanvas.Alpha(0.92*alpha))
		p.Text(l, tx, cy, col.Alpha(alpha))
	}
	if !reduce && math.Abs(float64(scale-1.0)) > 0.01 {
		p.Transform(scaleAround(cx, cy+l.Height*0.5, scale), drawNum)
	} else {
		drawNum()
	}
}

func (fx *DuelFX) paintSlashBanner(p *ui.Painter, r ui.Rect, it fxEvent, t float32, elapsed time.Duration, reduce bool) {
	spIn := float32(springBanner.Progress(elapsed))
	uIn := clamp01(spIn)
	uOut := clamp01((1.0 - t) / 0.22)
	alpha := uIn * uOut
	if alpha <= 0.01 {
		return
	}

	cy := r.Y + r.H*0.465
	bh := float32(58)
	if it.ev.Kind == duel.VisualWin {
		bh = 78
	} else if it.ev.Kind == duel.VisualPhase {
		bh = 44
	}

	// Flat solid angled banner polygon with spring settle
	var ribbon ui.Path
	skew := float32(24)
	inset := (1 - spIn) * 86
	if reduce {
		inset = 0
	}
	x0 := r.X + inset
	x1 := r.X + r.W - inset
	y0 := cy - bh*0.5
	y1 := cy + bh*0.5
	ribbon.MoveTo(x0+skew, y0).LineTo(x1, y0).LineTo(x1-skew, y1).LineTo(x0, y1).Close()

	p.FillPath(&ribbon, theme.ColorSurface.Alpha(0.95*alpha))
	p.Line(x0+skew, y0, x1, y0, 2.0, it.accent.Alpha(alpha))
	p.Line(x0, y1, x1-skew, y1, 1.5, it.accent.Alpha(0.75*alpha))

	fontSize := theme.TypeLG
	if it.ev.Kind == duel.VisualWin {
		fontSize = theme.TypeXL
	}
	slideX := (1 - spIn) * 28
	if reduce {
		slideX = 0
	}

	title := strings.ToUpper(it.ev.Title)
	lt := p.ShapeText(title, s.Of(s.FontSize(fontSize), s.FontWeight(s.Bold), s.LetterSpacing(2.4)), 0)
	tx := r.X + (r.W-lt.Width)*0.5 + slideX
	ty := cy - lt.Height*0.5
	if it.ev.SubTitle != "" && it.ev.Kind != duel.VisualPhase {
		ty -= 7
	}
	p.Text(lt, tx, ty, it.accent.Alpha(alpha))

	if it.ev.SubTitle != "" && it.ev.Kind != duel.VisualPhase {
		ls := p.ShapeText(it.ev.SubTitle, s.Of(s.FontSize(theme.TypeSM), s.FontWeight(s.Semibold), s.LetterSpacing(1.0)), 0)
		p.Text(ls, r.X+(r.W-ls.Width)*0.5-slideX*0.5, ty+lt.Height+2, theme.InkSecondary.Alpha(alpha))
	}
}

func paintTargetReticleBadge(p *ui.Painter, tx, ty float32, label string, col s.Color, alpha float32) {
	p.StrokePath(circlePath(tx, ty, 28), 3.0, col.Alpha(0.92*alpha))
	p.StrokePath(circlePath(tx, ty, 19), 1.6, theme.ColorInk.Alpha(0.85*alpha))
	// Crosshair ticks
	p.Line(tx-34, ty, tx-22, ty, 2.2, col.Alpha(0.95*alpha))
	p.Line(tx+22, ty, tx+34, ty, 2.2, col.Alpha(0.95*alpha))
	p.Line(tx, ty-34, tx, ty-22, 2.2, col.Alpha(0.95*alpha))
	p.Line(tx, ty+22, tx, ty+34, 2.2, col.Alpha(0.95*alpha))
	if label != "" {
		l := p.ShapeText(label, s.Of(s.FontSize(10.5), s.FontWeight(s.Bold)), 0)
		br := ui.Rect{X: tx - l.Width*0.5 - 7, Y: ty - 46 - l.Height*0.5, W: l.Width + 14, H: l.Height + 6}
		p.Fill(br, s.RGBA(12, 16, 26, 0.94*alpha), 5)
		p.Border(br, col.Alpha(alpha), 1.5, 5)
		p.Text(l, tx-l.Width*0.5, br.Y+3, col.Alpha(alpha))
	}
}

func zoneAnchor(r ui.Rect, con int, loc uint32, seq int) (float32, float32) {
	cx := r.X + r.W*0.5
	// Project normalized table coordinates (col in [-3..3], row in [-2..2]) with the same
	// 3D perspective taper used by renderArenaPlaymat so arrows land dead-center on 3D zones!
	scale := clampFloat(min32(r.W/1140.0, r.H/830.0), 0.72, 1.38)
	if r.W < 640 {
		scale = clampFloat(r.W/420.0, 0.65, 1.0)
	}
	baseStep := float32(114) * scale
	rowY := func(row int) (float32, float32) {
		// row: -2=Opp Back, -1=Opp Mon, 0=EMZ/Center, +1=Player Mon, +2=Player Back
		switch row {
		case -2:
			return r.Y + r.H*0.235, 0.82
		case -1:
			return r.Y + r.H*0.345, 0.90
		case 0:
			return r.Y + r.H*0.465, 0.99
		case 1:
			return r.Y + r.H*0.590, 1.08
		default: // +2
			return r.Y + r.H*0.725, 1.18
		}
	}
	atCell := func(col float32, row int) (float32, float32) {
		y, perspX := rowY(row)
		return cx + col*baseStep*perspX, y
	}

	loc = loc &^ duel.LocOverlay
	switch loc {
	case duel.LocMZone:
		// Left EMZ = Player M5 / Opponent M6 (col -1, directly between Opp M3 and Player M1)
		// Right EMZ = Player M6 / Opponent M5 (col +1, directly between Opp M1 and Player M3)
		if seq == 5 {
			if con == 1 {
				return atCell(1, 0)
			}
			return atCell(-1, 0)
		}
		if seq == 6 {
			if con == 1 {
				return atCell(-1, 0)
			}
			return atCell(1, 0)
		}
		idx := seq
		if idx < 0 {
			idx = 0
		}
		if idx > 4 {
			idx = 4
		}
		if con == 0 {
			return atCell(float32(idx-2), 1)
		}
		return atCell(float32((4-idx)-2), -1)
	case duel.LocSZone:
		if seq == 5 {
			if con == 0 {
				return atCell(-3, 1) // Player Field (Row 4, Left)
			}
			return atCell(3, -1) // Opp Field (Row 2, Right)
		}
		idx := seq
		if seq == 6 {
			idx = 0 // Left (Blue) Pendulum Scale
		} else if seq == 7 {
			idx = 4 // Right (Red) Pendulum Scale
		}
		if idx < 0 {
			idx = 0
		}
		if idx > 4 {
			idx = 4
		}
		if con == 0 {
			return atCell(float32(idx-2), 2)
		}
		return atCell(float32((4-idx)-2), -2)
	case duel.LocDeck:
		if con == 0 {
			return atCell(3, 2) // Player Deck (Row 5, Right)
		}
		return atCell(-3, -2) // Opp Deck (Row 1, Left)
	case duel.LocExtra:
		if con == 0 {
			return atCell(-3, 2) // Player Extra (Row 5, Left)
		}
		return atCell(3, -2) // Opp Extra (Row 1, Right)
	case duel.LocGrave:
		if con == 0 {
			return atCell(3, 1) // Player GY (Row 4, Right)
		}
		return atCell(-3, -1) // Opp GY (Row 2, Left)
	case duel.LocRemoved:
		if con == 0 {
			return atCell(3, 0) // Player Banished (Row 3, Right)
		}
		return atCell(-3, 0) // Opp Banished (Row 3, Left)
	case duel.LocHand:
		handSpread := float32(seq-2) * 72 * scale
		maxSpread := 240 * scale
		if handSpread < -maxSpread {
			handSpread = -maxSpread
		}
		if handSpread > maxSpread {
			handSpread = maxSpread
		}
		if con == 0 {
			return cx + handSpread, r.Y + r.H - 68*scale
		}
		return cx - handSpread*0.5, r.Y + 38
	}
	return cx, r.Y + r.H*0.465
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func summonMeta(ev duel.VisualEvent, lang string) (s.Color, string, string, bool) {
	t := ev.CardType
	isBoss := ev.ATK >= 2500
	switch {
	case t&data.TypeFusion != 0:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_fusion"), "fusion", true
	case t&data.TypeSynchro != 0:
		return theme.ColorInk, i18n.T(lang, "duel.summon_synchro"), "synchro", true
	case t&data.TypeXyz != 0:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_xyz"), "xyz", true
	case t&data.TypeLink != 0:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_link"), "link", true
	case t&data.TypeRitual != 0:
		return theme.ColorInk, i18n.T(lang, "duel.summon_ritual"), "ritual", true
	case t&data.TypePendulum != 0 && ev.Kind == duel.VisualSpSummon:
		return s.Hex("#34D399"), i18n.T(lang, "duel.summon_pendulum"), "pendulum", isBoss
	case ev.Kind == duel.VisualSpSummon:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_special"), "special", isBoss
	case ev.Kind == duel.VisualFlipSummon:
		return theme.ColorInk, i18n.T(lang, "duel.summon_flip"), "flip", isBoss
	default:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_normal"), "normal", isBoss
	}
}

// handtrapCutInMeta identifies iconic competitive handtraps and staples for fast ~0.48s chain micro-cut-ins.
func handtrapCutInMeta(code uint32) (string, s.Color, bool) {
	switch code {
	case 14558127:
		return "ASH BLOSSOM", s.Hex("#F472B6"), true
	case 23434538:
		return "MAXX \"C\"", s.Hex("#FACC15"), true
	case 27204311:
		return "NIBIRU", s.Hex("#FB923C"), true
	case 10045474:
		return "IMPERMANENCE", s.Hex("#C084FC"), true
	case 97268402:
		return "EFFECT VEILER", s.Hex("#60A5FA"), true
	case 94145021:
		return "DROLL & LOCK", s.Hex("#34D399"), true
	case 42141493:
		return "FUWALOS", s.Hex("#38BDF8"), true
	case 90448279:
		return "AA-ZEUS", s.Hex("#FDE047"), true
	case 24224830:
		return "CALLED BY", s.Hex("#A78BFA"), true
	case 65681983:
		return "CROSSOUT", s.Hex("#818CF8"), true
	default:
		return "", s.Color{}, false
	}
}

// dragTiltDegrees converts horizontal drag delta/velocity into a clamped Balatro-style card tilt angle.
func dragTiltDegrees(dx float32) float32 {
	deg := dx * 0.045
	if deg < -14 {
		return -14
	}
	if deg > 14 {
		return 14
	}
	return deg
}

// lpBumpScale returns a subtle value-change scale bump (1.00..1.16) while LP is rolling.
func lpBumpScale(delta int) float32 {
	if delta < 0 {
		delta = -delta
	}
	if delta <= 15 {
		return 1.0
	}
	bump := float32(delta) / 2200.0
	if bump > 0.16 {
		bump = 0.16
	}
	return 1.0 + bump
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

func rotateAround(cx, cy, rad float32) ui.Matrix {
	c := float32(math.Cos(float64(rad)))
	sn := float32(math.Sin(float64(rad)))
	toOrigin := ui.Matrix{A: 1, D: 1, X: -cx, Y: -cy}
	rot := ui.Matrix{A: c, B: sn, C: -sn, D: c}
	back := ui.Matrix{A: 1, D: 1, X: cx, Y: cy}
	return toOrigin.Then(rot).Then(back)
}

func scaleAround(cx, cy, sc float32) ui.Matrix {
	toOrigin := ui.Matrix{A: 1, D: 1, X: -cx, Y: -cy}
	scale := ui.Matrix{A: sc, D: sc}
	back := ui.Matrix{A: 1, D: 1, X: cx, Y: cy}
	return toOrigin.Then(scale).Then(back)
}

func quadBezier(x0, y0, cx, cy, x1, y1, t float32) (float32, float32) {
	u := 1 - t
	return u*u*x0 + 2*u*t*cx + t*t*x1, u*u*y0 + 2*u*t*cy + t*t*y1
}

func quadBezierDeriv(x0, y0, cx, cy, x1, y1, t float32) (float32, float32) {
	u := 1 - t
	return 2*u*(cx-x0) + 2*t*(x1-cx), 2*u*(cy-y0) + 2*t*(y1-cy)
}

func arrowArcControl(sx, sy, tx, ty, lift float32) (float32, float32) {
	dx := tx - sx
	dy := ty - sy
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1 {
		return sx, sy - lift
	}
	// Perpendicular normal bowing cleanly upward/outward so horizontal and vertical arrows both curve nicely
	nx := -dy / dist
	ny := dx / dist
	if ny > 0 {
		nx = -nx
		ny = -ny
	}
	bend := clampFloat(dist*0.18, 16, lift)
	return (sx+tx)*0.5 + nx*bend, (sy+ty)*0.5 + ny*bend
}

// paintCurvedArrow draws a dual-stroke curved directional arrow with a sharp filled arrowhead
// and optional origin/target reticle markers.
func paintCurvedArrow(
	p *ui.Painter,
	sx, sy, cx, cy, tx, ty float32,
	tailT, headT, width, headSize float32,
	mainCol, coreCol s.Color,
	alpha float32,
	showEndpoints bool,
) {
	if alpha <= 0.01 || headT <= tailT+0.01 {
		return
	}
	dist := float32(math.Hypot(float64(tx-sx), float64(ty-sy)))
	if dist < 12 {
		return
	}

	// Sample the curved shaft up to slightly before the arrowhead base so the tip stays razor sharp.
	var shaft ui.Path
	const segs = 20
	for i := 0; i <= segs; i++ {
		u := tailT + (headT-tailT)*float32(i)/segs
		bx, by := quadBezier(sx, sy, cx, cy, tx, ty, u)
		if i == 0 {
			shaft.MoveTo(bx, by)
		} else {
			shaft.LineTo(bx, by)
		}
	}
	p.StrokePath(&shaft, width+2.2, theme.ColorCanvas.Alpha(0.65*alpha))
	p.StrokePath(&shaft, width, mainCol.Alpha(0.92*alpha))
	p.StrokePath(&shaft, max32(1.2, width*0.36), coreCol.Alpha(0.90*alpha))

	// Sharp chevron arrowhead at headT
	tipX, tipY := quadBezier(sx, sy, cx, cy, tx, ty, headT)
	vx, vy := quadBezierDeriv(sx, sy, cx, cy, tx, ty, headT)
	vLen := float32(math.Hypot(float64(vx), float64(vy)))
	if vLen > 0.001 {
		ux, uy := vx/vLen, vy/vLen
		px, py := -uy, ux // perpendicular
		baseX := tipX - ux*headSize
		baseY := tipY - uy*headSize
		notchX := tipX - ux*(headSize*0.72)
		notchY := tipY - uy*(headSize*0.72)
		wing := headSize * 0.54

		var head ui.Path
		head.MoveTo(tipX, tipY).
			LineTo(baseX+px*wing, baseY+py*wing).
			LineTo(notchX, notchY).
			LineTo(baseX-px*wing, baseY-py*wing).
			Close()
		p.FillPath(&head, mainCol.Alpha(0.98*alpha))
		p.StrokePath(&head, 1.1, coreCol.Alpha(0.90*alpha))
	}

	if showEndpoints {
		p.Fill(ui.Rect{X: sx - 4, Y: sy - 4, W: 8, H: 8}, mainCol.Alpha(0.90*alpha), 4)
		p.StrokePath(circlePath(tx, ty, 18), 2.0, mainCol.Alpha(0.85*alpha))
	}
}

// paintAnimatedArrowPulse draws two traveling luminous energy beads moving from origin to target along a quadratic Bezier.
func paintAnimatedArrowPulse(p *ui.Painter, sx, sy, cx, cy, tx, ty, phase float32, col s.Color, alpha, radius float32) {
	if alpha <= 0.01 || radius <= 0.5 {
		return
	}
	dist := float32(math.Hypot(float64(tx-sx), float64(ty-sy)))
	if dist < 18 {
		return
	}
	for _, offset := range []float32{0.0, 0.5} {
		u := float32(math.Mod(float64(phase+offset), 1.0))
		if u < 0.05 || u > 0.94 {
			continue
		}
		bx, by := quadBezier(sx, sy, cx, cy, tx, ty, u)
		p.Fill(ui.Rect{X: bx - radius*1.4, Y: by - radius*1.4, W: radius * 2.8, H: radius * 2.8}, col.Alpha(0.32*alpha), radius*1.4)
		p.Fill(ui.Rect{X: bx - radius, Y: by - radius, W: radius * 2.0, H: radius * 2.0}, theme.ColorInk.Alpha(0.95*alpha), radius)
	}
}

// paintArrowMidBadge draws a compact pill label (e.g. CL1, CL1 -> CL2) centered on a curved arrow midpoint.
func paintArrowMidBadge(p *ui.Painter, cx, cy float32, label string, col s.Color, alpha float32) {
	if label == "" || alpha <= 0.01 {
		return
	}
	l := p.ShapeText(label, s.Of(s.FontSize(9.5), s.FontWeight(s.Bold)), 0)
	box := ui.Rect{X: cx - l.Width*0.5 - 6, Y: cy - l.Height*0.5 - 3, W: l.Width + 12, H: l.Height + 6}
	p.Fill(box, theme.ColorCanvas.Alpha(0.92*alpha), 5)
	p.Border(box, col.Alpha(0.92*alpha), 1.2, 5)
	p.Text(l, cx-l.Width*0.5, box.Y+3, col.Alpha(0.98*alpha))
}

func cubicBezier(x0, y0, x1, y1, x2, y2, x3, y3, t float32) (float32, float32) {
	u := 1 - t
	u2 := u * u
	t2 := t * t
	x := u2*u*x0 + 3*u2*t*x1 + 3*u*t2*x2 + t2*t*x3
	y := u2*u*y0 + 3*u2*t*y1 + 3*u*t2*y2 + t2*t*y3
	return x, y
}

func cubicBezierDeriv(x0, y0, x1, y1, x2, y2, x3, y3, t float32) (float32, float32) {
	u := 1 - t
	vx := 3*u*u*(x1-x0) + 6*u*t*(x2-x1) + 3*t*t*(x3-x2)
	vy := 3*u*u*(y1-y0) + 6*u*t*(y2-y1) + 3*t*t*(y3-y2)
	return vx, vy
}

func clampAngle(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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
