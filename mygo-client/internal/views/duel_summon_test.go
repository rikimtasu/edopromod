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
