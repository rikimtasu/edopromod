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
	if fx.ActiveCount(start) != 1 {
		t.Fatal("incoming move still drawn during the reveal")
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
	if op := readOpacity(0, duel.LocMZone, 2, 89631139, 520); op <= 0 || op >= 1 {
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
