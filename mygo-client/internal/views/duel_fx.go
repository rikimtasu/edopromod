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

// DuelFX renders transient events and interactive targeting over the duel field.
type DuelFX struct {
	mu              sync.Mutex
	art             *data.ArtCache
	langFn          func() string
	paceScaleFn     func() float64
	suppressHeavyFn func() bool
	noAnimFn        func() bool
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
	cutoff   time.Time // an attack can be redirected or negated mid-animation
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

// SetNoAnimationsProvider sets an optional callback returning whether No Animations mode is active.
func (fx *DuelFX) SetNoAnimationsProvider(fn func() bool) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.noAnimFn = fn
}

func (fx *DuelFX) noAnimations() bool {
	if fx.noAnimFn != nil {
		return fx.noAnimFn()
	}
	return false
}

func (fx *DuelFX) suppressHeavy() bool {
	if fx.noAnimations() {
		return true
	}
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
	fx.lastBurstAt = time.Time{}
	fx.lpInitialized = false
	fx.velLP = [2]float64{}
}

func (fx *DuelFX) SetFixedNow(t time.Time) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.fixedNow = t
}

func (fx *DuelFX) Push(ev duel.VisualEvent) {
	if fx.noAnimations() {
		return
	}
	now := time.Now()
	fx.mu.Lock()
	defer fx.mu.Unlock()
	startAt := now
	// Stagger burst events emitted in the same millisecond by ocgcore so combo steps play out
	// in a readable, unhurried sequence instead of flashing on top of each other.
	if !isDuelNotice(ev.Kind) {
		if !fx.lastBurstAt.IsZero() && fx.lastBurstAt.After(now.Add(-180*time.Millisecond)) {
			nextStart := fx.lastBurstAt.Add(220 * time.Millisecond)
			maxLead := now.Add(1100 * time.Millisecond)
			if nextStart.After(maxLead) {
				nextStart = maxLead
			}
			if nextStart.After(startAt) {
				startAt = nextStart
			}
		}
		// Some cores send battle and damage together. The hit should register
		// before the number appears, even on a slow playback setting.
		if ev.Kind == duel.VisualDamage || ev.Kind == duel.VisualDestroy {
			for i := len(fx.events) - 1; i >= 0; i-- {
				prev := fx.events[i]
				if prev.ev.Kind != duel.VisualBattle {
					continue
				}
				impact := prev.start.Add(time.Duration(float64(prev.duration) * battleContact))
				if startAt.Before(impact) {
					startAt = impact
				}
				break
			}
		}
		fx.lastBurstAt = startAt
	}
	fx.pushLocked(ev, startAt)
}

func isDuelNotice(kind duel.VisualEventKind) bool {
	return kind == duel.VisualTurn || kind == duel.VisualPhase || kind == duel.VisualWin || kind == duel.VisualAttackDisabled
}

func (fx *DuelFX) PushAt(ev duel.VisualEvent, now time.Time) {
	if fx.noAnimations() {
		return
	}
	fx.mu.Lock()
	defer fx.mu.Unlock()
	fx.pushLocked(ev, now)
}

func (fx *DuelFX) pushLocked(ev duel.VisualEvent, now time.Time) {
	dur := 1150 * time.Millisecond
	accent := theme.ColorAccent
	tag := ""
	kindTag := "normal"
	isBoss := false
	lang := fx.currentLang()

	switch ev.Kind {
	case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
		accent, tag, kindTag, isBoss = summonMeta(ev, lang)
		if kindTag == "maximum" {
			dur = 1850 * time.Millisecond
		} else if isBoss {
			dur = 1600 * time.Millisecond
		} else {
			dur = 1250 * time.Millisecond
		}
	case duel.VisualAttack, duel.VisualBattle:
		dur = 1250 * time.Millisecond
		if ev.Kind == duel.VisualBattle {
			dur = 1150 * time.Millisecond
		}
		accent = s.Hex("#FFBD54")
		if ev.FromCon == 1 {
			accent = s.Hex("#FF526E")
		}
	case duel.VisualAttackDisabled:
		dur = 1100 * time.Millisecond
		accent = theme.DuelCrimson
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
		dur = drawFlight + time.Duration(clampDrawCount(ev)-1)*drawDelay
		accent = theme.DuelCyan
	case duel.VisualMove:
		dur = 610 * time.Millisecond
		accent = theme.ColorAccent
	case duel.VisualPosChange:
		dur = 520 * time.Millisecond
		accent = theme.DuelCyan
		if ev.ToCon == 1 {
			accent = theme.DuelCrimson
		}
	case duel.VisualDestroy:
		dur = 960 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualDamage, duel.VisualRecover:
		dur = 1350 * time.Millisecond
	case duel.VisualTurn:
		dur = 1100 * time.Millisecond
		if ev.ToCon == 1 {
			accent = theme.DuelCrimson
		}
	case duel.VisualPhase:
		dur = 850 * time.Millisecond
		accent = theme.ColorInk
	case duel.VisualWin:
		dur = 2400 * time.Millisecond
		if ev.ToCon != 0 {
			accent = theme.ColorInk
		}
	}

	// Retire the old target on redirection or negation. Combat takes over
	// from the declaration when it actually starts, including during replays.
	out := fx.events[:0]
	for _, old := range fx.events {
		if isDuelNotice(ev.Kind) && isDuelNotice(old.ev.Kind) {
			continue
		}
		endAim := (ev.Kind == duel.VisualAttack || ev.Kind == duel.VisualAttackDisabled || ev.Kind == duel.VisualBattle) && old.ev.Kind == duel.VisualAttack
		// MSG_MOVE can precede MSG_SUMMONING by a fraction of a second.
		// Stop the travelling copy as soon as the centered reveal takes over.
		endMove := isSummon(ev.Kind) && old.ev.Kind == duel.VisualMove && old.ev.ToCon == ev.ToCon && old.ev.ToLoc == ev.ToLoc && old.ev.ToSeq == ev.ToSeq && old.ev.Code == ev.Code
		// Replace an older flip/position change on the same slot if another change or summon arrives.
		endPosChange := (ev.Kind == duel.VisualPosChange || isSummon(ev.Kind)) && old.ev.Kind == duel.VisualPosChange && old.ev.ToCon == ev.ToCon && old.ev.ToLoc == ev.ToLoc && old.ev.ToSeq == ev.ToSeq
		if endAim || endMove || endPosChange {
			if !now.After(old.start) {
				continue
			}
			if old.cutoff.IsZero() || now.Before(old.cutoff) {
				old.cutoff = now
			}
		}
		out = append(out, old)
	}
	fx.events = out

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
		if now.Sub(item.start) <= item.duration && (item.cutoff.IsZero() || now.Before(item.cutoff)) {
			n++
		}
	}
	return n
}

// DisplayLP smoothly rolls displayed Life Points using a critically-damped spring integrator.
func (fx *DuelFX) DisplayLP(target [2]int, now time.Time) ([2]int, bool) {
	fx.mu.Lock()
	defer fx.mu.Unlock()
	if fx.noAnimations() {
		fx.dispLP = [2]float64{float64(target[0]), float64(target[1])}
		fx.velLP = [2]float64{}
		fx.targetLP = target
		fx.lpInitialized = true
		fx.lastFrame = now
		return target, false
	}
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
	fx.paintOverlay(p, r, st, dragFrom, dragTo, previewTargets, anchors, nil)
}

func (fx *DuelFX) paintOverlay(p *ui.Painter, r ui.Rect, st *duel.DuelState, dragFrom *duel.ZoneRef, dragTo *duel.ZoneRef, previewTargets []PreviewTargetArrow, anchors map[duel.ZoneRef]ui.Point, zones map[duel.ZoneRef]ui.Element) {
	fx.mu.Lock()
	now := fx.fixedNow
	liveClock := now.IsZero()
	if liveClock {
		now = p.Now()
		if now.IsZero() {
			now = time.Now()
		}
	}
	noAnim := fx.noAnimations()
	active := fx.events[:0]
	snapshot := make([]fxEvent, 0, len(fx.events))
	hasScheduled := false
	if noAnim {
		fx.events = fx.events[:0]
	} else {
		for _, it := range fx.events {
			elapsed := now.Sub(it.start)
			if elapsed < 0 {
				active = append(active, it)
				hasScheduled = true
				continue
			}
			if elapsed <= it.duration && (it.cutoff.IsZero() || now.Before(it.cutoff)) {
				active = append(active, it)
				snapshot = append(snapshot, it)
			}
		}
		fx.events = active
	}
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
		if hasScheduled && liveClock {
			p.AnimationFrame()
		}
		return
	}

	reduce := p.ReduceMotion() || fx.suppressHeavy()
	anchor := func(con int, loc uint32, seq int) (float32, float32) {
		ref := zoneAnchorRef(con, loc, seq)
		if point, ok := anchors[ref]; ok {
			return point.X, point.Y
		}
		return zoneAnchor(r, con, loc, seq)
	}

	pulsePhase := float32(math.Mod(float64(now.UnixNano())/750_000_000.0, 1.0))

	{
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

		var preview *fxEvent
		var lpReadout [2]*fxEvent
		for i := range snapshot {
			it := snapshot[i]
			elapsed := now.Sub(it.start)
			t := clamp01(float32(elapsed.Seconds() / it.duration.Seconds()))
			switch it.ev.Kind {
			case duel.VisualDraw, duel.VisualMove:
				count := clampDrawCount(it.ev)
				for n := 0; n < count; n++ {
					// Normalize the stagger within the pace-scaled event duration.
					step := float32(drawDelay) / float32(drawFlight)
					u := t*(1+float32(count-1)*step) - float32(n)*step
					if u < 0 || u >= 1 {
						continue
					}
					card := it
					if n < count-1 {
						card.ev.ToSeq -= count - 1 - n
						card.ev.Code = 0
					}
					fx.paintFlightTrail(p, r, card, u, reduce, anchor, zones)
				}
			case duel.VisualPosChange:
				fx.paintPosChange(p, r, it, t, reduce, anchor, zones)
			case duel.VisualDestroy:
				fx.paintDestroyShatter(p, r, it, t, reduce, anchor)
			case duel.VisualChain:
				preview = &snapshot[i]
				fx.paintChainVortex(p, r, it, t, elapsed, reduce, anchor)
			case duel.VisualTarget:
				fx.paintTargetArrow(p, r, it, t, reduce, anchor)
			case duel.VisualSummon, duel.VisualSpSummon, duel.VisualFlipSummon:
				preview = &snapshot[i]
				if t >= summonHold && !reduce && it.ev.Code != 0 {
					x, y := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
					paintSummonLanding(p, r, ui.Point{X: x, Y: y}, it, t)
				}
			case duel.VisualAttack, duel.VisualBattle:
				paintBattle(p, r, it, t, reduce, anchor)
			case duel.VisualDamage, duel.VisualRecover:
				if it.ev.ToCon >= 0 && it.ev.ToCon < len(lpReadout) {
					lpReadout[it.ev.ToCon] = &snapshot[i]
				}
			case duel.VisualTurn, duel.VisualPhase, duel.VisualWin, duel.VisualAttackDisabled:
				fx.paintSlashBanner(p, r, it, t, elapsed, reduce)
			}
		}
		// Show the latest amount on each side without dropping queued hits.
		for con, it := range lpReadout {
			if it == nil {
				continue
			}
			lethal := it.ev.Kind == duel.VisualDamage && st != nil && st.LP[con] <= 0
			t := clamp01(float32(now.Sub(it.start)) / float32(it.duration))
			paintLPBurst(p, r, *it, t, reduce, lethal, anchor)
		}
		if preview != nil && !reduce && (st == nil || st.Winner < 0) {
			fx.paintCenterCard(p, r, st, *preview, now.Sub(preview.start), anchor, zones)
		}
	}

	fx.mu.Lock()
	stillLive := (len(fx.events) > 0 || (!reduce && (hasChainArrows || hasChainFlow || hasPreview))) && fx.fixedNow.IsZero()
	fx.mu.Unlock()
	if stillLive {
		p.AnimationFrame()
	}
}

const (
	drawFlight = 560 * time.Millisecond
	drawDelay  = 65 * time.Millisecond
)

func (fx *DuelFX) paintChainVortex(p *ui.Painter, r ui.Rect, it fxEvent, t float32, elapsed time.Duration, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	cx, cy := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	sp := float32(springPop.Progress(elapsed))
	fade := clamp01(1.0 - max32(0, t-0.66)/0.34)
	linkNo := max(1, it.ev.LinkNo)
	chainCol := theme.ColorAccent
	if linkNo >= 4 {
		chainCol = theme.DuelCrimson
	} else if linkNo >= 2 {
		chainCol = theme.MillenniumGold
	}
	rad := float32(42) + sp*24 + float32(min(linkNo-1, 4))*6
	rot := float64(0)
	if !reduce {
		rot = float64(t) * (4.6 + float64(min(linkNo-1, 5))*0.9)
	}

	// Escalating Master Duel-style Chain Link spiral rings + counter-rotating hexagons
	p.StrokePath(circlePath(cx, cy, rad), 2.6, chainCol.Alpha(0.94*fade))
	if linkNo >= 2 {
		p.StrokePath(circlePath(cx, cy, rad*1.16), 1.6, theme.ColorInk.Alpha(0.58*fade))
	}
	p.StrokePath(polygonPath(cx, cy, rad*0.80, 6, rot), 1.8, theme.ColorInk.Alpha(0.78*fade))
	p.StrokePath(polygonPath(cx, cy, rad*0.60, 6, -rot*0.75), 1.2, chainCol.Alpha(0.68*fade))

	badge := fmt.Sprintf("CL %d", linkNo)
	l := p.ShapeText(badge, s.Of(s.FontSize(theme.TypeMD), s.FontWeight(s.Bold), s.LetterSpacing(1.2)), 0)
	popScale := float32(0.85) + 0.15*sp
	if reduce {
		popScale = 1.0
	}
	bw := (l.Width + 16) * popScale
	bh := (l.Height + 8) * popScale
	br := ui.Rect{X: cx - bw*0.5, Y: cy - bh*0.5, W: bw, H: bh}
	p.Fill(br, theme.ColorSurface.Alpha(0.96*fade), 6)
	p.Border(br, chainCol.Alpha(fade), 1.5, 6)
	p.Text(l, cx-l.Width*0.5, cy-l.Height*0.5, chainCol.Alpha(fade))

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
				if fx.art != nil {
					// Leave the center preview unobstructed, including its card name.
					barY = r.Y + r.H/2 + min32(r.H*0.20, r.W*0.42) + 30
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
						w, h := bm.Size()
						p.ImageRegion(bm, ui.Rect{Y: float32(h-w) / 2, W: float32(w), H: float32(w)}, artR, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, cutAlpha)})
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

func paintFadingCard(p *ui.Painter, bm *ui.Bitmap, box ui.Rect, alpha float32) {
	if alpha > 0 {
		p.ImageRegion(bm, ui.Rect{}, box, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, clamp01(alpha))})
	}
}

// Limit a large draw to a short deal, without adding events or delaying play.
func clampDrawCount(ev duel.VisualEvent) int {
	if ev.Kind != duel.VisualDraw {
		return 1
	}
	return max(1, min(5, ev.Amount, ev.ToSeq+1))
}

func (fx *DuelFX) paintFlightTrail(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32), zones map[duel.ZoneRef]ui.Element) {
	sx, sy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	tx, ty := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)

	unit := clampFloat(min32(r.W/940, r.H/800), 0.56, 1.4)
	if reduce {
		p.StrokePath(circlePath(tx, ty, 30*unit), 2, it.accent.Alpha(1-t))
		return
	}
	// Card and tapering wake share the exact same trajectory. Reserve arrows for
	// attacks and targeting so a move never reads as a new target selection.
	dx, dy := tx-sx, ty-sy
	arc := min32(74*unit, min32(sy, ty)-r.Y-24*unit)
	path := func(u float32) (float32, float32) {
		return cubicBezier(sx, sy, sx+dx*0.28, sy+dy*0.18-arc, sx+dx*0.74, sy+dy*0.82-arc, tx, ty, u)
	}
	u := clamp01(t / 0.82)
	head := u * u * (3 - 2*u)
	px, py := path(head)
	lift := float32(math.Sin(float64(head) * math.Pi))
	fade := clamp01(t/0.07) * clamp01((0.98-t)/0.14)
	lastX, lastY := px, py
	for i := 1; i <= 9; i++ {
		v := float32(i) / 10
		x, y := path(max32(0, head-v*0.42))
		var trail ui.Path
		trail.MoveTo(lastX, lastY).LineTo(x, y)
		p.StrokePath(&trail, (1-v)*7*unit, it.accent.Alpha((1-v)*lift*0.7))
		lastX, lastY = x, y
	}
	if t > 0.68 {
		land := (t - 0.68) / 0.32
		p.StrokePath(circlePath(tx, ty, (19+23*land)*unit), 2*unit, it.accent.Alpha(0.8*(1-land)))
	}

	fromDef := it.ev.FromLoc == duel.LocMZone && (it.ev.FromPos&duel.PosDefense != 0)
	toDef := it.ev.ToLoc == duel.LocMZone && (it.ev.ToPos&duel.PosDefense != 0)
	defaultH := 68 * unit
	defaultW := defaultH * (59.0 / 86.0)
	startW, startH := defaultW, defaultH
	endW, endH := defaultW, defaultH
	if zones != nil {
		if zone, ok := zones[zoneAnchorRef(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)]; ok {
			if zw, zh := summonSize(zone, fromDef); zw > 0 && zh > 0 {
				startW, startH = zw, zh
			}
		}
		if zone, ok := zones[zoneAnchorRef(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)]; ok {
			if zw, zh := summonSize(zone, toDef); zw > 0 && zh > 0 {
				endW, endH = zw, zh
			}
		}
	}
	liftScale := 1 + 0.16*lift
	cw := (startW + (endW-startW)*head) * liftScale
	ch := (startH + (endH-startH)*head) * liftScale

	back := it.ev.Code == 0
	if !back && it.ev.Kind == duel.VisualDraw {
		// Reveal known draws edge-on at the top of the arc.
		flip := float32(math.Cos(math.Pi * float64(clamp01((u-0.26)/0.42))))
		back = flip > 0
		cw *= max32(0.04, float32(math.Abs(float64(flip))))
	} else if it.ev.Kind == duel.VisualMove {
		fromDown := it.ev.FromPos&duel.PosFaceDown != 0
		if it.ev.FromPos == 0 {
			fromDown = it.ev.FromLoc == duel.LocDeck || it.ev.FromLoc == duel.LocExtra || (it.ev.FromLoc == duel.LocHand && it.ev.FromCon == 1)
		}
		toDown := it.ev.ToPos&duel.PosFaceDown != 0
		if it.ev.ToPos == 0 {
			toDown = it.ev.Code == 0
		}
		if it.ev.Code != 0 && fromDown != toDown {
			flip := float32(math.Cos(math.Pi * float64(clamp01((u-0.22)/0.44))))
			if flip >= 0 {
				back = fromDown
			} else {
				back = toDown
			}
			cw *= max32(0.04, float32(math.Abs(float64(flip))))
		} else {
			back = toDown || it.ev.Code == 0
		}
	}
	cardBox := ui.Rect{X: px - cw*0.5, Y: py - ch*0.5, W: cw, H: ch}
	startRot := float32(0)
	if fromDef {
		startRot = -math.Pi / 2
	}
	endRot := float32(0)
	if toDef {
		endRot = -math.Pi / 2
	}
	rot := startRot + (endRot-startRot)*head + clampFloat(dx/(900*unit), -0.25, 0.25)*lift
	p.Transform(rotateAround(px, py, rot), func() {
		if lift > 0.05 {
			shY := lift * 14
			p.Fill(ui.Rect{X: cardBox.X + 3, Y: cardBox.Y + shY, W: cardBox.W, H: cardBox.H}, theme.ColorCanvas.Alpha(0.45*fade), 4)
		}
		p.Fill(cardBox, theme.ColorSurface.Alpha(0.95*fade), 4)
		if fx.art != nil {
			bm := fx.art.CardBackForPlayer(it.ev.ToCon)
			if !back {
				bm = fx.art.Get(it.ev.Code)
			}
			if bm != nil {
				p.Clip(cardBox, 3, func() {
					paintFadingCard(p, bm, cardBox, fade)
				})
			}
		}
		p.Border(cardBox, it.accent.Alpha(fade), 1.5, 4)
	})
}

// paintPosChange renders an EDOPro-style in-place card flip and/or ATK<->DEF
// 90-degree rotation with a subtle vertical lift and specular reveal glint.
func (fx *DuelFX) paintPosChange(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32), zones map[duel.ZoneRef]ui.Element) {
	cx, cy := anchor(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)
	unit := clampFloat(min32(r.W/940, r.H/800), 0.56, 1.4)
	if reduce {
		p.StrokePath(circlePath(cx, cy, (22+18*t)*unit), 2, it.accent.Alpha(1-t))
		return
	}

	fromDown := it.ev.FromPos&duel.PosFaceDown != 0
	toDown := it.ev.ToPos&duel.PosFaceDown != 0
	flipsFace := fromDown != toDown
	fromDef := it.ev.ToLoc == duel.LocMZone && (it.ev.FromPos&duel.PosDefense != 0)
	toDef := it.ev.ToLoc == duel.LocMZone && (it.ev.ToPos&duel.PosDefense != 0)

	u := clamp01(t / 0.84)
	ease := u * u * (3 - 2*u)
	lift := float32(math.Sin(float64(ease) * math.Pi))
	fade := clamp01((0.96 - t) / 0.12)
	if fade <= 0 {
		return
	}

	defaultH := min32(r.W/10, r.H/8.6)
	defaultW := defaultH * (59.0 / 86.0)
	startW, startH := defaultW, defaultH
	endW, endH := defaultW, defaultH
	if zones != nil {
		if zone, ok := zones[zoneAnchorRef(it.ev.ToCon, it.ev.ToLoc, it.ev.ToSeq)]; ok {
			if zw, zh := summonSize(zone, fromDef); zw > 0 && zh > 0 {
				startW, startH = zw, zh
			}
			if zw, zh := summonSize(zone, toDef); zw > 0 && zh > 0 {
				endW, endH = zw, zh
			}
		}
	}
	liftScale := 1 + 0.14*lift
	w := (startW + (endW-startW)*ease) * liftScale
	h := (startH + (endH-startH)*ease) * liftScale

	showBack := toDown
	if flipsFace {
		flipCos := float32(math.Cos(math.Pi * float64(ease)))
		if flipCos >= 0 {
			showBack = fromDown
		} else {
			showBack = toDown
		}
		w *= max32(0.04, float32(math.Abs(float64(flipCos))))
	}
	if !showBack && it.ev.Code == 0 {
		showBack = true
	}

	startRot := float32(0)
	if fromDef {
		startRot = -math.Pi / 2
	}
	endRot := float32(0)
	if toDef {
		endRot = -math.Pi / 2
	}
	rot := startRot + (endRot-startRot)*ease

	if flipsFace && !toDown && ease > 0.45 {
		ringU := clamp01((ease - 0.45) / 0.55)
		p.StrokePath(circlePath(cx, cy, (20+28*ringU)*unit), 2.2*unit, it.accent.Alpha(0.75*(1-ringU)*fade))
	}

	box := ui.Rect{X: cx - w*0.5, Y: cy - h*0.5 - lift*8*unit, W: w, H: h}
	p.Transform(rotateAround(cx, cy-lift*8*unit, rot), func() {
		shOff := (4 + 10*lift) * unit
		p.Fill(ui.Rect{X: box.X + 3*lift*unit, Y: box.Y + shOff, W: box.W, H: box.H}, theme.ColorCanvas.Alpha(0.5*fade), 4)
		p.Fill(box, theme.ColorSurface.Alpha(0.95*fade), 4)
		if fx.art != nil {
			bm := fx.art.CardBackForPlayer(it.ev.ToCon)
			if !showBack {
				bm = fx.art.Get(it.ev.Code)
			}
			if bm != nil {
				p.Clip(box, 3, func() {
					paintFadingCard(p, bm, box, fade)
					if flipsFace && !toDown && ease >= 0.50 && ease < 0.88 {
						glint := (ease - 0.50) / 0.38
						x := box.X + box.W*(glint*1.6-0.2)
						var shine ui.Path
						shine.MoveTo(x, box.Y).LineTo(x+box.W*0.18, box.Y).LineTo(x-box.W*0.28, box.Y+box.H).LineTo(x-box.W*0.46, box.Y+box.H).Close()
						p.FillPath(&shine, theme.ColorInk.Alpha(0.22*(1-glint)*fade))
					}
				})
			}
		}
		p.Border(box, it.accent.Alpha(0.85*fade), 1.6, 4)
	})
}

func (fx *DuelFX) paintDestroyShatter(p *ui.Painter, r ui.Rect, it fxEvent, t float32, reduce bool, anchor func(int, uint32, int) (float32, float32)) {
	cx, cy := anchor(it.ev.FromCon, it.ev.FromLoc, it.ev.FromSeq)
	unit := battleScale(r)
	fade := (1 - t) * (1 - t)
	battleGlow(p, ui.Point{X: cx, Y: cy}, 68*unit, theme.MillenniumGoldBright, fade*0.70)
	if reduce {
		return
	}
	if fx.art != nil {
		bm := fx.art.CardBackForPlayer(it.ev.ToCon)
		if it.ev.Code != 0 {
			bm = fx.art.Get(it.ev.Code)
		}
		if bm != nil {
			paintCardFragments(p, bm, cx, cy, unit, t)
		}
	}
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2.39996
		dist := unit * (10 + t*(2-t)*float32(48+i%5*13))
		px := cx + float32(math.Cos(ang))*dist
		py := cy + float32(math.Sin(ang))*dist + t*t*42*unit
		paintDiamond(p, px, py, unit*(1-t)*float32(2+i%3), theme.MillenniumGoldBright.Alpha(1-t))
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

	// Only the final result takes center stage. Turn and phase notices sit in
	// the headroom above the far hand, leaving phase actions and targets clear.
	win := it.ev.Kind == duel.VisualWin
	cy := r.Y + max32(76, r.H*0.101)
	bh, fontSize := float32(32), float32(14)
	if win {
		cy, bh, fontSize = r.Y+r.H*0.46, 78, theme.TypeXL
	}
	title := strings.ToUpper(it.ev.Title)
	lt := p.ShapeText(title, s.Of(s.FontSize(fontSize), s.FontWeight(s.Bold), s.LetterSpacing(1.8)), 0)
	width := min32(r.W-16, max32(222, lt.Width+84))
	if win {
		width = r.W
	}
	var ribbon ui.Path
	skew := bh * 0.36
	inset := (1 - spIn) * 24
	if reduce {
		inset = 0
	}
	x0 := r.X + (r.W-width)/2 + inset
	x1 := r.X + (r.W+width)/2 - inset
	y0 := cy - bh*0.5
	y1 := cy + bh*0.5
	ribbon.MoveTo(x0+skew, y0).LineTo(x1, y0).LineTo(x1-skew, y1).LineTo(x0, y1).Close()

	p.FillPath(&ribbon, s.RGBA(8, 16, 33, 0.96*alpha))
	p.Line(x0+skew, y0, x1, y0, 2.0, it.accent.Alpha(alpha))
	p.Line(x0, y1, x1-skew, y1, 1.5, it.accent.Alpha(0.75*alpha))

	paintDiamond(p, x0+skew+8, cy, 3.5, it.accent.Alpha(alpha))
	paintDiamond(p, x1-skew-8, cy, 3.5, it.accent.Alpha(alpha))
	slideX := (1 - spIn) * 12
	if reduce {
		slideX = 0
	}

	tx := r.X + (r.W-lt.Width)*0.5 + slideX
	ty := cy - lt.Height*0.5
	if win && it.ev.SubTitle != "" {
		ty -= 7
	}
	p.Text(lt, tx, ty, it.accent.Alpha(alpha))

	if win && it.ev.SubTitle != "" {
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
	case ev.Kind == duel.VisualFlipSummon:
		return theme.ColorInk, i18n.T(lang, "duel.summon_flip"), "flip", isBoss
	case t&data.TypeFusion != 0:
		return s.Hex("#C797FF"), i18n.T(lang, "duel.summon_fusion"), "fusion", true
	case t&data.TypeSynchro != 0:
		return s.Hex("#8AFAD5"), i18n.T(lang, "duel.summon_synchro"), "synchro", true
	case t&data.TypeXyz != 0:
		return s.Hex("#FFD36B"), i18n.T(lang, "duel.summon_xyz"), "xyz", true
	case t&data.TypeLink != 0:
		return s.Hex("#54DAFF"), i18n.T(lang, "duel.summon_link"), "link", true
	case t&data.TypeRitual != 0:
		return s.Hex("#9FAFFF"), i18n.T(lang, "duel.summon_ritual"), "ritual", true
	case t&data.TypeMaximum != 0 && ev.Kind == duel.VisualSpSummon:
		return s.Hex("#FF8A2B"), i18n.T(lang, "duel.summon_maximum"), "maximum", true
	case t&data.TypePendulum != 0 && ev.Kind == duel.VisualSpSummon:
		return s.Hex("#34D399"), i18n.T(lang, "duel.summon_pendulum"), "pendulum", isBoss
	case ev.Kind == duel.VisualSpSummon:
		return theme.ColorAccent, i18n.T(lang, "duel.summon_special"), "special", isBoss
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
