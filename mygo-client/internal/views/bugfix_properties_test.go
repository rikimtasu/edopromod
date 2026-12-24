package views

import (
	"math"
	"math/bits"
	"testing"
	"testing/quick"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const allValidLinkMask uint32 = data.LinkTL | data.LinkT | data.LinkTR | data.LinkL | data.LinkR | data.LinkBL | data.LinkB | data.LinkBR

// Property 6 (Wave 9 EDOPro 5x7 Layout & Link Arrow EMZ Alignment Bug):
// Across every realistic desktop/mobile viewport size, Left EMZ (Player M5 / Opp M6) aligns
// with Player M1 & Opp M3, Right EMZ (Player M6 / Opp M5) aligns with Player M3 & Opp M1,
// and Opponent Deck/GY/Extra/Field obey 180-degree rotational symmetry.
func TestPropertyEDOProFieldLayoutAndEMZAlignment(t *testing.T) {
	prop := func(wRaw, hRaw uint16) bool {
		w := float32(400 + int(wRaw)%3440) // [400..3840]
		h := float32(320 + int(hRaw)%1840) // [320..2160]
		r := ui.Rect{X: 0, Y: 0, W: w, H: h}
		cx := r.X + r.W*0.5

		// 1. Shared EMZ identities
		lX, lY := zoneAnchor(r, 0, duel.LocMZone, 5)
		o6X, o6Y := zoneAnchor(r, 1, duel.LocMZone, 6)
		rX, rY := zoneAnchor(r, 0, duel.LocMZone, 6)
		o5X, o5Y := zoneAnchor(r, 1, duel.LocMZone, 5)
		if lX != o6X || lY != o6Y || rX != o5X || rY != o5Y {
			return false
		}

		// 2. EMZs strictly align with Col 2 (M1 / Opp M3) and Col 4 (M3 / Opp M1), never outer M0/M4
		pM0X, _ := zoneAnchor(r, 0, duel.LocMZone, 0)
		pM1X, pM1Y := zoneAnchor(r, 0, duel.LocMZone, 1)
		pM2X, _ := zoneAnchor(r, 0, duel.LocMZone, 2)
		pM3X, _ := zoneAnchor(r, 0, duel.LocMZone, 3)
		pM4X, _ := zoneAnchor(r, 0, duel.LocMZone, 4)
		oM3X, oM3Y := zoneAnchor(r, 1, duel.LocMZone, 3)
		oM1X, _ := zoneAnchor(r, 1, duel.LocMZone, 1)

		if !(oM3Y < lY && lY < pM1Y) {
			return false
		}
		if math.Abs(float64(lX-pM1X)) >= math.Abs(float64(lX-pM0X)) || math.Abs(float64(lX-pM1X)) >= math.Abs(float64(lX-pM2X)) {
			return false
		}
		if math.Abs(float64(lX-oM3X)) >= math.Abs(float64(lX-pM0X)) {
			return false
		}
		if math.Abs(float64(rX-pM3X)) >= math.Abs(float64(rX-pM4X)) || math.Abs(float64(rX-pM3X)) >= math.Abs(float64(rX-pM2X)) {
			return false
		}
		if math.Abs(float64(rX-oM1X)) >= math.Abs(float64(rX-pM4X)) {
			return false
		}

		// 3. Opponent 180-degree pile symmetry: Deck top-left, GY below Deck, Extra top-right, Field below Extra
		oDeckX, oDeckY := zoneAnchor(r, 1, duel.LocDeck, 0)
		oGYX, oGYY := zoneAnchor(r, 1, duel.LocGrave, 0)
		oBanX, oBanY := zoneAnchor(r, 1, duel.LocRemoved, 0)
		oExX, oExY := zoneAnchor(r, 1, duel.LocExtra, 0)
		oFldX, oFldY := zoneAnchor(r, 1, duel.LocSZone, 5)
		if !(oDeckX < cx && oGYX < cx && oBanX < cx && oDeckY < oGYY && oGYY < oBanY) {
			return false
		}
		if !(oExX > cx && oFldX > cx && oExY < oFldY) {
			return false
		}

		// 4. Player pile symmetry: Extra bottom-left, Field above Extra, Deck bottom-right, GY above Deck, Ban above GY
		pExX, pExY := zoneAnchor(r, 0, duel.LocExtra, 0)
		pFldX, pFldY := zoneAnchor(r, 0, duel.LocSZone, 5)
		pDeckX, pDeckY := zoneAnchor(r, 0, duel.LocDeck, 0)
		pGYX, pGYY := zoneAnchor(r, 0, duel.LocGrave, 0)
		pBanX, pBanY := zoneAnchor(r, 0, duel.LocRemoved, 0)
		return pExX < cx && pFldX < cx && pFldY < pExY &&
			pDeckX > cx && pGYX > cx && pBanX > cx && pBanY < pGYY && pGYY < pDeckY
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("EDOPro layout property failed: %v", err)
	}
}

// Property 7 (Wave 10 On-Board Link Arrows & Linked-Zone Projection):
// Opponent 180-degree marker rotation is an exact involution preserving bit count,
// and Link Arrows from either EMZ project strictly onto the legal Master Rule zones.
func TestPropertyLinkArrowRotationAndProjection(t *testing.T) {
	prop := func(rawMask uint16) bool {
		m := uint32(rawMask) & allValidLinkMask
		if screenLinkMarkers(m, 0) != m {
			return false
		}
		rot1 := screenLinkMarkers(m, 1)
		rot2 := screenLinkMarkers(rot1, 1)
		if rot2 != m {
			return false
		}
		if bits.OnesCount32(rot1) != bits.OnesCount32(m) {
			return false
		}

		// Verify EMZ -> MMZ projection for Player Left EMZ (M5)
		db := &data.CardDB{
			Cards: map[uint32]*data.Card{
				1: {ID: 1, Type: data.TypeMonster | data.TypeLink, LevelRaw: 4, DEF: int32(m)},
			},
		}
		st := &duel.DuelState{DB: db}
		st.MZone[0][5] = &duel.FieldCard{Code: 1, Con: 0, Loc: duel.LocMZone, Seq: 5, Pos: duel.PosFaceUpAttack}
		linked := computeLinkedMonsterZones(st)

		if linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 0}] != (m&data.LinkBL != 0) {
			return false
		}
		if linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 1}] != (m&data.LinkB != 0) {
			return false
		}
		if linked[duel.ZoneRef{Con: 0, Loc: duel.LocMZone, Seq: 2}] != (m&data.LinkBR != 0) {
			return false
		}
		if linked[duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 4}] != (m&data.LinkTL != 0) {
			return false
		}
		if linked[duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 3}] != (m&data.LinkT != 0) {
			return false
		}
		if linked[duel.ZoneRef{Con: 1, Loc: duel.LocMZone, Seq: 2}] != (m&data.LinkTR != 0) {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("Link Arrow rotation/projection property failed: %v", err)
	}
}

// Property 8 (Wave 9 Balatro Hand Fan, Drag Tilt, LP Bump & Rolling LP Convergence):
// Hand fan pose is strictly symmetric & bounded; drag tilt is odd & clamped to [-14, 14];
// LP bump is even & clamped to [1.0, 1.16]; critically-damped DisplayLP always converges cleanly.
func TestPropertyWave9AnimationBoundsAndLPConvergence(t *testing.T) {
	fanProp := func(nRaw uint8, compact bool) bool {
		n := 1 + int(nRaw%12)
		for i := 0; i < n; i++ {
			yL, dL := handFanPose(i, n, compact)
			yR, dR := handFanPose(n-1-i, n, compact)
			if yL < 0 || yL > 9.01 || math.Abs(float64(dL)) > 9.01 {
				return false
			}
			if math.Abs(float64(yL-yR)) > 0.001 || math.Abs(float64(dL+dR)) > 0.001 {
				return false
			}
		}
		return true
	}
	if err := quick.Check(fanProp, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("handFanPose property failed: %v", err)
	}

	tiltBumpProp := func(dxRaw int16, deltaRaw int16) bool {
		dx := float32(dxRaw)
		tPos := dragTiltDegrees(dx)
		tNeg := dragTiltDegrees(-dx)
		if tPos < -14 || tPos > 14 || math.Abs(float64(tPos+tNeg)) > 0.001 {
			return false
		}
		d := int(deltaRaw)
		bPos := lpBumpScale(d)
		bNeg := lpBumpScale(-d)
		return bPos >= 1.0 && bPos <= 1.1601 && math.Abs(float64(bPos-bNeg)) < 0.0001
	}
	if err := quick.Check(tiltBumpProp, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("dragTilt / lpBumpScale property failed: %v", err)
	}

	lpProp := func(start0, start1, end0, end1 uint16) bool {
		s0, s1 := int(start0%16000), int(start1%16000)
		e0, e1 := int(end0%16000), int(end1%16000)
		fx := NewDuelFX(nil)
		t0 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
		initOut, initRolling := fx.DisplayLP([2]int{s0, s1}, t0)
		if initOut != [2]int{s0, s1} || initRolling {
			return false
		}
		var out [2]int
		var rolling bool
		for step := 1; step <= 140; step++ {
			out, rolling = fx.DisplayLP([2]int{e0, e1}, t0.Add(time.Duration(step)*16*time.Millisecond))
		}
		return out == [2]int{e0, e1} && !rolling
	}
	if err := quick.Check(lpProp, &quick.Config{MaxCount: 120}); err != nil {
		t.Fatalf("DisplayLP convergence property failed: %v", err)
	}
}

// Property 9 (Wave 10 Stat Delta Coloring):
// statDeltaColor strictly classifies buffed (emerald), debuffed (crimson), and unchanged (baseCol).
func TestPropertyStatDeltaColoring(t *testing.T) {
	base := s.Hex("#F8FAFC")
	emerald := s.Hex("#4ADE80")
	crimson := s.Hex("#F87171")
	prop := func(curRaw, origRaw uint16) bool {
		cur := int32(curRaw % 12000)
		orig := int32(origRaw % 12000)
		got := statDeltaColor(cur, orig, base)
		switch {
		case cur > orig:
			return got == emerald
		case cur < orig:
			return got == crimson
		default:
			return got == base
		}
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("statDeltaColor property failed: %v", err)
	}
}

// Property 19 (Invariant Audit Fixes #4 & #8 — S6/S7 Pendulum Anchors & handFanPose Index Clamping):
// zoneAnchor maps Left Pendulum (S6) to S0 and Right Pendulum (S7) to S4 for both players,
// and handFanPose stays bounded even when called with arbitrary out-of-range indices.
func TestPropertyZoneAnchorPendulumAndHandFanClamping(t *testing.T) {
	prop := func(wRaw, hRaw uint16, conRaw uint8, idxRaw int8, countRaw uint8, compact bool) bool {
		w := float32(400 + int(wRaw)%3440)
		h := float32(320 + int(hRaw)%1840)
		r := ui.Rect{X: 0, Y: 0, W: w, H: h}
		con := int(conRaw & 1)

		s6x, s6y := zoneAnchor(r, con, duel.LocSZone, 6)
		s0x, s0y := zoneAnchor(r, con, duel.LocSZone, 0)
		s7x, s7y := zoneAnchor(r, con, duel.LocSZone, 7)
		s4x, s4y := zoneAnchor(r, con, duel.LocSZone, 4)
		if s6x != s0x || s6y != s0y || s7x != s4x || s7y != s4y {
			return false
		}

		count := int(countRaw % 15)
		arcY, rot := handFanPose(int(idxRaw), count, compact)
		if math.IsNaN(float64(arcY)) || math.IsNaN(float64(rot)) {
			return false
		}
		maxDrop := float32(9.0)
		if compact {
			maxDrop = 5.0
		}
		return arcY >= 0 && arcY <= maxDrop+0.01 && rot >= -9.01 && rot <= 9.01
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("Pendulum anchor / handFanPose clamping property failed: %v", err)
	}
}
