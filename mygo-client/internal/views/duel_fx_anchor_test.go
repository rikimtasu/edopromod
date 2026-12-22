package views

import (
	"image"
	"math"
	"testing"

	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPaintOverlayUsesProjectedZoneCenter(t *testing.T) {
	base := renderAnchorPreview(t, false)
	projected := renderAnchorPreview(t, true)
	if changed := changedPixelCount(base, projected, image.Rect(45, 45, 115, 115)); changed < 100 {
		t.Fatalf("expected the target reticle around its projected zone center, changed pixels=%d", changed)
	}
	if changed := changedPixelCount(base, projected, image.Rect(215, 105, 285, 175)); changed != 0 {
		t.Fatalf("reticle still appeared at the approximate fallback center, changed pixels=%d", changed)
	}
}

func TestWindowZoneAnchorsIncludeTheTablePerspective(t *testing.T) {
	dc := &DuelController{}
	ref := duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 1}
	var slot ui.Element
	var layout ui.Rect
	var got, expected ui.Point
	view := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Stacked)).Children(func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(120), s.Top(100), s.Width(240), s.Height(180),
				s.Pose(s.Transform{Perspective: 620, RotateX: 34, OriginX: s.Frac(0.5), OriginY: s.Frac(0.55)}),
			).Children(func() {
				slot = ui.Box().Style(s.Position(s.Absolute), s.Left(72), s.Top(54), s.Width(80), s.Height(60))
				dc.zoneElements = make(map[duel.ZoneRef]ui.Element)
				dc.rememberZoneElement(ref.Con, ref.Loc, ref.Seq, slot)
			})
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
				layout = slot.LayoutBounds()
				x, y := slot.LocalToWindow(layout.W*0.5, layout.H*0.5)
				expected = ui.Point{X: x, Y: y}
				got = dc.windowZoneAnchors()[ref]
			})
		})
	}
	tr := ui.NewTester(view, 500, 400)
	defer tr.Close()
	tr.Frame()
	if math.Abs(float64(got.X-expected.X)) > 0.01 || math.Abs(float64(got.Y-expected.Y)) > 0.01 {
		t.Fatalf("projected anchor = (%0.2f, %0.2f), want (%0.2f, %0.2f)", got.X, got.Y, expected.X, expected.Y)
	}
	plainCenter := ui.Point{X: layout.X + layout.W*0.5, Y: layout.Y + layout.H*0.5}
	if math.Abs(float64(got.Y-plainCenter.Y)) < 1 {
		t.Fatalf("zone center was not moved through the parent perspective: projected=%v plain=%v", got, plainCenter)
	}
}

func TestPileVFXAnchorIgnoresChangingPileSequence(t *testing.T) {
	dc := &DuelController{}
	ref := duel.ZoneRef{Con: 0, Loc: duel.LocGrave, Seq: 17}
	var got, want ui.Point
	view := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Stacked)).Children(func() {
			slot := ui.Box().Style(s.Position(s.Absolute), s.Left(280), s.Top(190), s.Width(40), s.Height(40))
			dc.zoneElements = make(map[duel.ZoneRef]ui.Element)
			dc.rememberZoneElement(0, duel.LocGrave, 0, slot)
			ui.Box().IgnoreInput(true).Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(_ *ui.Painter, _ ui.Rect) {
				anchors := dc.windowZoneAnchors()
				got = anchors[zoneAnchorRef(ref.Con, ref.Loc, ref.Seq)]
				want = ui.Point{X: 300, Y: 210}
			})
		})
	}
	tr := ui.NewTester(view, 500, 400)
	defer tr.Close()
	tr.Frame()
	if got != want {
		t.Fatalf("pile sequence 17 anchor = %v, want shared pile anchor %v", got, want)
	}
}

func renderAnchorPreview(t *testing.T, withProjectedAnchor bool) *image.RGBA {
	t.Helper()
	fx := NewDuelFX(nil)
	view := func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, s.RGB(8, 10, 16), 0)
			anchors := map[duel.ZoneRef]ui.Point{}
			if withProjectedAnchor {
				anchors[duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 2}] = ui.Point{X: 80, Y: 80}
			}
			var previews []PreviewTargetArrow
			if withProjectedAnchor {
				previews = []PreviewTargetArrow{{
					To:      duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 2},
					Label:   "TARGET",
					Primary: true,
				}}
			}
			fx.PaintOverlayWithAnchors(p, r, nil, nil, nil, previews, anchors)
		})
	}
	tr := ui.NewTester(view, 500, 400)
	defer tr.Close()
	tr.Frame()
	return tr.Image()
}

func changedPixelCount(a, b *image.RGBA, region image.Rectangle) int {
	region = region.Intersect(a.Bounds()).Intersect(b.Bounds())
	changed := 0
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				changed++
			}
		}
	}
	return changed
}
