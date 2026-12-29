package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestBattleUsesProjectedEndpoints(t *testing.T) {
	for con := range 2 {
		source := ui.Point{X: 316, Y: 415}
		target := ui.Point{X: 545, Y: 255}
		back := ui.Point{X: 431, Y: 160}
		if con == 1 {
			source, target = target, source
			back.Y = 530
		}
		points := map[duel.ZoneRef]ui.Point{
			{Con: con, Loc: duel.LocMZone, Seq: 1}:     source,
			{Con: 1 - con, Loc: duel.LocMZone, Seq: 4}: target,
			{Con: 1 - con, Loc: duel.LocSZone, Seq: 2}: back,
		}
		anchor := func(c int, loc uint32, seq int) (float32, float32) {
			pt, ok := points[duel.ZoneRef{Con: c, Loc: loc, Seq: seq}]
			if !ok {
				t.Fatalf("unmapped anchor: %d %d %d", c, loc, seq)
			}
			return pt.X, pt.Y
		}
		ev := duel.VisualEvent{Kind: duel.VisualBattle, FromCon: con, FromLoc: duel.LocMZone, FromSeq: 1, ToCon: 1 - con, ToLoc: duel.LocMZone, ToSeq: 4}
		for _, dest := range []ui.Point{target, back} {
			b := battleTrajectory(ui.Rect{X: 100, W: 680, H: 720}, ev, anchor)
			if b.point(0) != source || b.point(1) != dest {
				t.Fatalf("player %d: path %v does not connect %v to %v", con, b, source, dest)
			}
			ev.ToLoc = 0
		}
	}
}

func TestBattleNegationAndPace(t *testing.T) {
	fx := NewDuelFX(nil)
	now := time.Unix(100, 0)
	fx.PushAt(duel.VisualEvent{Kind: duel.VisualAttack}, now)
	fx.PushAt(duel.VisualEvent{Kind: duel.VisualAttackDisabled}, now.Add(200*time.Millisecond))
	if fx.ActiveCount(now.Add(201*time.Millisecond)) != 1 {
		t.Fatal("attack still visible after negation")
	}
	fx.Clear()
	fx.Push(duel.VisualEvent{Kind: duel.VisualBattle})
	fx.Push(duel.VisualEvent{Kind: duel.VisualDestroy})
	fx.Push(duel.VisualEvent{Kind: duel.VisualDamage, Amount: 2500})
	if fx.events[0].duration < 1050*time.Millisecond {
		t.Fatalf("battle duration too fast: %v", fx.events[0].duration)
	}
	if fx.events[1].duration < 900*time.Millisecond {
		t.Fatalf("destroy duration too fast: %v", fx.events[1].duration)
	}
	if fx.events[2].duration < 1250*time.Millisecond {
		t.Fatalf("damage duration too fast: %v", fx.events[2].duration)
	}
	contact := time.Duration(float64(fx.events[0].duration) * battleContact)
	if contact < 300*time.Millisecond {
		t.Fatalf("battle contact arrived too quickly: %v", contact)
	}
	if fx.events[1].start.Sub(fx.events[0].start) < contact || fx.events[2].start.Sub(fx.events[0].start) < contact {
		t.Fatal("destroy/damage preceded battle contact at normal pace")
	}

	fx.Clear()
	fx.SetPaceProvider(func() float64 { return duel.PaceScaleForMode(duel.DuelPaceSlow) })
	fx.Push(duel.VisualEvent{Kind: duel.VisualBattle})
	fx.Push(duel.VisualEvent{Kind: duel.VisualDamage, Amount: 2500})
	battle, damage := fx.events[0], fx.events[1]
	if damage.start.Sub(battle.start) < time.Duration(float64(battle.duration)*battleContact) {
		t.Fatal("damage preceded contact at slow pace")
	}
}
