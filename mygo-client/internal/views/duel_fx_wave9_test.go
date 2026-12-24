package views

import (
	"image"
	"math"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/i18n"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestHandFanPoseSymmetryAndBounds(t *testing.T) {
	if y, deg := handFanPose(0, 1, false); y != 0 || deg != 0 {
		t.Fatalf("single card hand should be flat, got y=%v deg=%v", y, deg)
	}
	yL, degL := handFanPose(0, 5, false)
	yC, degC := handFanPose(2, 5, false)
	yR, degR := handFanPose(4, 5, false)

	if yC != 0 || degC != 0 {
		t.Fatalf("center card in 5-card hand should be flat, got y=%v deg=%v", yC, degC)
	}
	if math.Abs(float64(yL-yR)) > 0.01 || yL <= 0 {
		t.Fatalf("outer cards should arc symmetrically downward, got left=%v right=%v", yL, yR)
	}
	if math.Abs(float64(degL+degR)) > 0.01 || degL >= 0 || degR <= 0 {
		t.Fatalf("outer cards should fan symmetrically, got left=%v right=%v", degL, degR)
	}
}

func TestDragTiltAndLPBumpClamping(t *testing.T) {
	if got := dragTiltDegrees(0); got != 0 {
		t.Fatalf("zero drag delta should give 0 deg, got %v", got)
	}
	if got := dragTiltDegrees(1000); got != 14 {
		t.Fatalf("large positive drag should clamp to +14 deg, got %v", got)
	}
	if got := dragTiltDegrees(-1000); got != -14 {
		t.Fatalf("large negative drag should clamp to -14 deg, got %v", got)
	}

	if got := lpBumpScale(0); got != 1.0 {
		t.Fatalf("zero LP delta should give 1.0 scale, got %v", got)
	}
	if got := lpBumpScale(8000); math.Abs(float64(got-1.16)) > 0.001 {
		t.Fatalf("large LP delta should clamp to 1.16, got %v", got)
	}
	if got := lpBumpScale(-500); got <= 1.0 || got > 1.16 {
		t.Fatalf("negative LP delta should produce subtle bump in (1.0, 1.16], got %v", got)
	}
}

func TestHandtrapCutInAndPendulumSummonMeta(t *testing.T) {
	staples := []uint32{14558127, 23434538, 27204311, 10045474, 97268402, 94145021, 42141493, 90448279}
	for _, code := range staples {
		lbl, _, ok := handtrapCutInMeta(code)
		if !ok || lbl == "" {
			t.Fatalf("expected handtrap cut-in metadata for code %d", code)
		}
	}
	if _, _, ok := handtrapCutInMeta(89631139); ok {
		t.Fatalf("did not expect handtrap cut-in metadata for Blue-Eyes White Dragon")
	}

	_, tag, kind, _ := summonMeta(duel.VisualEvent{
		Kind:     duel.VisualSpSummon,
		CardType: data.TypeMonster | data.TypePendulum,
		ATK:      2500,
	}, i18n.LocaleEN)
	if kind != "pendulum" || tag != "PENDULUM SUMMON" {
		t.Fatalf("expected pendulum summon meta, got kind=%q tag=%q", kind, tag)
	}

	// Fusion Pendulum should still prioritize Fusion summon choreography.
	_, _, kindFP, _ := summonMeta(duel.VisualEvent{
		Kind:     duel.VisualSpSummon,
		CardType: data.TypeMonster | data.TypeFusion | data.TypePendulum,
		ATK:      3000,
	}, i18n.LocaleEN)
	if kindFP != "fusion" {
		t.Fatalf("expected fusion priority for Fusion Pendulum, got %q", kindFP)
	}
}

func TestWave9FXRendersPendulumHandtrapAndFinalBlow(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	renderFX := func(suppress bool, ev duel.VisualEvent, st *duel.DuelState, dt time.Duration) *image.RGBA {
		fx := NewDuelFX(nil)
		fx.SetSuppressHeavyProvider(func() bool { return suppress })
		fx.SetFixedNow(t0.Add(dt))
		fx.PushAt(ev, t0)
		view := func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, s.RGB(8, 10, 16), 0)
				fx.PaintOverlayWithAnchors(p, r, st, nil, nil, nil, nil)
			})
		}
		tr := ui.NewTester(view, 600, 440)
		defer tr.Close()
		tr.Frame()
		return tr.Image()
	}

	// 1. Handtrap micro-cut-in renders visibly when enabled, and is suppressed in Speed Mode.
	htEv := duel.VisualEvent{Kind: duel.VisualChain, Code: 14558127, ToCon: 1, ToLoc: duel.LocHand, LinkNo: 2}
	imgOn := renderFX(false, htEv, nil, 160*time.Millisecond)
	imgOff := renderFX(true, htEv, nil, 160*time.Millisecond)
	if diff := changedPixelCount(imgOn, imgOff, image.Rect(140, 110, 460, 190)); diff < 200 {
		t.Fatalf("expected Ash Blossom micro-cut-in to render when enabled and hide when suppressed, diff=%d", diff)
	}

	// 2. Final Blow Lethal Shockwave renders extra impact vs non-lethal damage.
	dmgEv := duel.VisualEvent{Kind: duel.VisualDamage, ToCon: 1, Amount: 3000}
	lethalSt := &duel.DuelState{LP: [2]int{8000, 0}}
	nonLethalSt := &duel.DuelState{LP: [2]int{8000, 5000}}
	imgLethal := renderFX(false, dmgEv, lethalSt, 180*time.Millisecond)
	imgNormal := renderFX(false, dmgEv, nonLethalSt, 180*time.Millisecond)
	if diff := changedPixelCount(imgLethal, imgNormal, image.Rect(100, 20, 500, 220)); diff < 250 {
		t.Fatalf("expected Final Blow lethal shockwave & badge to differ visibly from normal damage, diff=%d", diff)
	}
}

func TestEDOProLayoutEMZAndOpponentAnchors(t *testing.T) {
	r := ui.Rect{X: 0, Y: 0, W: 1200, H: 800}

	// Left EMZ (Player M5 / Opp M6) must align vertically between Opp M3 and Player M1 (not M0/M4!)
	lEMZx, lEMZy := zoneAnchor(r, 0, duel.LocMZone, 5)
	oppM6x, oppM6y := zoneAnchor(r, 1, duel.LocMZone, 6)
	pM1x, pM1y := zoneAnchor(r, 0, duel.LocMZone, 1)
	oM3x, oM3y := zoneAnchor(r, 1, duel.LocMZone, 3)
	pM0x, _ := zoneAnchor(r, 0, duel.LocMZone, 0)
	if lEMZx != oppM6x || lEMZy != oppM6y {
		t.Fatalf("Player M5 and Opp M6 must share Left EMZ anchor: (%v,%v) vs (%v,%v)", lEMZx, lEMZy, oppM6x, oppM6y)
	}
	if !(oM3y < lEMZy && lEMZy < pM1y) {
		t.Fatalf("Left EMZ Y=%v must sit between Opp M3 Y=%v and Player M1 Y=%v", lEMZy, oM3y, pM1y)
	}
	if math.Abs(float64(lEMZx-pM1x)) >= math.Abs(float64(lEMZx-pM0x)) {
		t.Fatalf("Left EMZ X=%v must be closer to Player M1 X=%v than Player M0 X=%v", lEMZx, pM1x, pM0x)
	}
	if math.Abs(float64(lEMZx-oM3x)) >= math.Abs(float64(lEMZx-pM0x)) {
		t.Fatalf("Left EMZ X=%v must align with Opp M3 X=%v", lEMZx, oM3x)
	}

	// Right EMZ (Player M6 / Opp M5) must align vertically between Opp M1 and Player M3
	rEMZx, rEMZy := zoneAnchor(r, 0, duel.LocMZone, 6)
	oppM5x, oppM5y := zoneAnchor(r, 1, duel.LocMZone, 5)
	pM3x, _ := zoneAnchor(r, 0, duel.LocMZone, 3)
	pM4x, _ := zoneAnchor(r, 0, duel.LocMZone, 4)
	if rEMZx != oppM5x || rEMZy != oppM5y {
		t.Fatalf("Player M6 and Opp M5 must share Right EMZ anchor: (%v,%v) vs (%v,%v)", rEMZx, rEMZy, oppM5x, oppM5y)
	}
	if math.Abs(float64(rEMZx-pM3x)) >= math.Abs(float64(rEMZx-pM4x)) {
		t.Fatalf("Right EMZ X=%v must be closer to Player M3 X=%v than Player M4 X=%v", rEMZx, pM3x, pM4x)
	}

	// Opponent side 180-degree rotational symmetry (EDOPro standard):
	// Deck top-left, GY below Deck (left), Extra top-right, Field below Extra (right).
	oDeckX, oDeckY := zoneAnchor(r, 1, duel.LocDeck, 0)
	oGYX, oGYY := zoneAnchor(r, 1, duel.LocGrave, 0)
	oExX, oExY := zoneAnchor(r, 1, duel.LocExtra, 0)
	oFldX, oFldY := zoneAnchor(r, 1, duel.LocSZone, 5)
	if !(oDeckX < r.W*0.5 && oGYX < r.W*0.5 && oGYY > oDeckY) {
		t.Fatalf("Opp Deck (%v,%v) and Opp GY (%v,%v) must be on the left with GY below Deck", oDeckX, oDeckY, oGYX, oGYY)
	}
	if !(oExX > r.W*0.5 && oFldX > r.W*0.5 && oFldY > oExY) {
		t.Fatalf("Opp Extra (%v,%v) and Opp Field (%v,%v) must be on the right with Field below Extra", oExX, oExY, oFldX, oFldY)
	}
}
