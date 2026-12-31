package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSummonHandoff(t *testing.T) {
	start := time.Unix(10, 0)
	fx := NewDuelFX(nil)
	ev := duel.VisualEvent{Code: 123, ToCon: 1, ToLoc: duel.LocMZone, ToSeq: 3, Kind: duel.VisualMove}
	fx.PushAt(ev, start.Add(-220*time.Millisecond))
	ev.Kind = duel.VisualSummon
	fx.PushAt(ev, start)
	if fx.ActiveCount(start) != 2 {
		t.Fatal("incoming move should remain visible alongside the summon transition")
	}
	if !fx.hasSummon(1, 3, 123) || fx.hasSummon(0, 3, 123) || fx.hasSummon(1, 2, 123) || fx.hasSummon(1, 3, 0) {
		t.Fatal("summon matched the wrong slot or hidden card")
	}
	read := func(ms int) float32 {
		fx.SetFixedNow(start.Add(time.Duration(ms) * time.Millisecond))
		opacity := float32(-1)
		tr := ui.NewTester(func() {
			ui.Box().Style(s.Width(100), s.Height(100)).Draw(func(p *ui.Painter, _ ui.Rect) { opacity = fx.summonOpacity(p, 1, 3, 123) })
		}, 100, 100)
		defer tr.Close()
		tr.Frame()
		return opacity
	}
	if read(350) != 0 || read(800) <= 0 || read(800) >= 1 || read(1000) != 1 {
		t.Fatal("field card must fade in at landing")
	}
	fx.SetSuppressHeavyProvider(func() bool { return true })
	if read(350) != 1 {
		t.Fatal("reduced effects hid the field card")
	}
	fx.SetSuppressHeavyProvider(nil)
	fx.PushAt(duel.VisualEvent{Kind: duel.VisualChain, Code: 456}, start.Add(300*time.Millisecond))
	if read(350) != 1 {
		t.Fatal("another preview interrupted the summon and left the slot empty")
	}
}

func TestMovementContinuesIntoSummonHandoff(t *testing.T) {
	start := time.Unix(30, 0)
	fx := NewDuelFX(nil)
	move := duel.VisualEvent{
		Kind: duel.VisualMove, Code: 123,
		FromCon: 0, FromLoc: duel.LocHand, FromSeq: 0,
		ToCon: 0, ToLoc: duel.LocMZone, ToSeq: 2, ToPos: duel.PosFaceUpAttack,
	}
	fx.PushAt(move, start)
	summon := move
	summon.Kind = duel.VisualSummon
	fx.PushAt(summon, start.Add(60*time.Millisecond))
	if fx.ActiveCount(start.Add(60*time.Millisecond)) != 2 {
		t.Fatal("incoming flight should continue while the summon handoff starts")
	}
	if got := fx.events[0].duration; got != 480*time.Millisecond {
		t.Fatalf("movement duration = %v, want 480ms", got)
	}
	if got := fx.events[1].duration; got != 1250*time.Millisecond {
		t.Fatalf("summon handoff duration = %v, want 1250ms", got)
	}
}

func TestSummonLandingSizeAndDefenseRotation(t *testing.T) {
	view := func() {
		slot := ui.Box().Style(s.Width(108), s.Height(94))
		ui.Box().Style(s.Width(1), s.Height(1)).Draw(func(_ *ui.Painter, _ ui.Rect) {
			w, h := summonSize(slot, false)
			if h != 90 || w >= h {
				t.Errorf("upright size %vx%v", w, h)
			}
			w, h = summonSize(slot, true)
			if h != 104 || w >= 94 {
				t.Errorf("pre-rotation defense size %vx%v", w, h)
			}
		})
	}
	tr := ui.NewTester(view, 160, 160)
	defer tr.Close()
	tr.Frame()
}

func TestSlotMoveAndPosChangeHandoff(t *testing.T) {
	start := time.Unix(20, 0)
	fx := NewDuelFX(nil)

	readOpacity := func(con int, loc uint32, seq int, code uint32, ms int) float32 {
		fx.SetFixedNow(start.Add(time.Duration(ms) * time.Millisecond))
		opacity := float32(-1)
		tr := ui.NewTester(func() {
			ui.Box().Style(s.Width(100), s.Height(100)).Draw(func(p *ui.Painter, _ ui.Rect) {
				opacity = fx.slotOpacity(p, con, loc, seq, code)
			})
		}, 100, 100)
		defer tr.Close()
		tr.Frame()
		return opacity
	}

	// 1. VisualMove hides the destination card while in flight and fades it in at landing.
	moveEv := duel.VisualEvent{
		Kind:    duel.VisualMove,
		Code:    89631139,
		FromCon: 0, FromLoc: duel.LocHand, FromSeq: 0,
		ToCon: 0, ToLoc: duel.LocMZone, ToSeq: 2, ToPos: duel.PosFaceDownDefense,
	}
	fx.PushAt(moveEv, start)
	if !fx.hasSlotTransition(0, duel.LocMZone, 2, 89631139) || fx.hasSlotTransition(0, duel.LocMZone, 1, 89631139) {
		t.Fatal("VisualMove transition matched the wrong slot")
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 250); op != 0 {
		t.Fatalf("destination slot must stay hidden mid-flight, got opacity=%v", op)
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 430); op <= 0 || op >= 1 {
		t.Fatalf("destination slot must cross-fade during landing, got opacity=%v", op)
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 600); op != 1 {
		t.Fatalf("destination slot must reach full opacity after landing, got opacity=%v", op)
	}

	// 2. VisualPosChange hides the stationary slot during flip/rotation and renders visibly.
	fxPos := NewDuelFX(nil)
	posEv := duel.VisualEvent{
		Kind:    duel.VisualPosChange,
		Code:    89631139,
		FromCon: 0, FromLoc: duel.LocMZone, FromSeq: 2, FromPos: duel.PosFaceDownDefense,
		ToCon: 0, ToLoc: duel.LocMZone, ToSeq: 2, ToPos: duel.PosFaceUpAttack,
	}
	fxPos.PushAt(posEv, start)
	fx = fxPos
	if !fxPos.hasSlotTransition(0, duel.LocMZone, 2, 89631139) {
		t.Fatal("VisualPosChange must claim slot transition")
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 220); op != 0 {
		t.Fatalf("slot must stay hidden mid-flip, got opacity=%v", op)
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 460); op <= 0 || op >= 1 {
		t.Fatalf("slot must cross-fade near end of flip, got opacity=%v", op)
	}
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 510); op != 1 {
		t.Fatalf("slot must reach full opacity after flip, got opacity=%v", op)
	}

	// Verify VisualPosChange paints visible pixels onto the overlay.
	fxPos.SetFixedNow(start.Add(220 * time.Millisecond))
	trBase := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.RGB(8, 10, 16), 0)
		})
	}, 400, 300)
	defer trBase.Close()
	trBase.Frame()

	trFlip := ui.NewTester(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.RGB(8, 10, 16), 0)
			fxPos.PaintOverlayWithAnchors(p, r, nil, nil, nil, nil, nil)
		})
	}, 400, 300)
	defer trFlip.Close()
	trFlip.Frame()

	if diff := changedPixelCount(trBase.Image(), trFlip.Image(), trBase.Image().Bounds()); diff < 100 {
		t.Fatalf("expected VisualPosChange flip/rotation to render visible pixels, diff=%d", diff)
	}
}

func TestNoAnimationsModeSkipsFXTransitionsAndLPRoll(t *testing.T) {
	noAnim := true
	fx := NewDuelFX(nil)
	fx.SetNoAnimationsProvider(func() bool { return noAnim })

	start := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	fx.PushAt(duel.VisualEvent{
		Kind:    duel.VisualMove,
		Code:    89631139,
		FromCon: 0, FromLoc: duel.LocHand, FromSeq: 0,
		ToCon: 0, ToLoc: duel.LocMZone, ToSeq: 2, ToPos: duel.PosFaceUpAttack,
	}, start)
	if fx.ActiveCount(start.Add(100*time.Millisecond)) != 0 {
		t.Fatal("expected NoAnimations mode to skip queuing transient DuelFX events")
	}
	if fx.hasSlotTransition(0, duel.LocMZone, 2, 89631139) {
		t.Fatal("expected NoAnimations mode to disable slot fade transitions")
	}

	// LP display must snap immediately with rolling=false when NoAnimations is enabled.
	got1, roll1 := fx.DisplayLP([2]int{8000, 8000}, start)
	if roll1 || got1 != [2]int{8000, 8000} {
		t.Fatalf("initial LP = %v rolling=%v, want [8000 8000] false", got1, roll1)
	}
	got2, roll2 := fx.DisplayLP([2]int{8000, 5000}, start.Add(16*time.Millisecond))
	if roll2 || got2 != [2]int{8000, 5000} {
		t.Fatalf("NoAnimations LP must snap immediately, got %v rolling=%v", got2, roll2)
	}

	app := &App{SetNoAnimations: ui.NewSignal(true)}
	if sc := app.effectiveDuelPaceScale(duel.DuelPaceNormal); sc != 0 {
		t.Fatalf("effectiveDuelPaceScale with NoAnimations=true = %v, want 0", sc)
	}
	app.SetNoAnimations.Set(false)
	if sc := app.effectiveDuelPaceScale(duel.DuelPaceNormal); sc != duel.PaceScaleForMode(duel.DuelPaceNormal) {
		t.Fatalf("effectiveDuelPaceScale with NoAnimations=false = %v, want %v", sc, duel.PaceScaleForMode(duel.DuelPaceNormal))
	}
}
