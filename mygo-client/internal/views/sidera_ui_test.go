package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestRightClickPromptGuardWindow(t *testing.T) {
	now := time.Now()
	if shouldGuardRightClickPrompt(now, time.Time{}) {
		t.Fatal("zero promptAppearedAt should not guard right-click")
	}
	if !shouldGuardRightClickPrompt(now, now.Add(-40*time.Millisecond)) {
		t.Fatal("right-click 40ms after prompt appeared should be guarded")
	}
	if !shouldGuardRightClickPrompt(now, now.Add(-119*time.Millisecond)) {
		t.Fatal("right-click 119ms after prompt appeared should be guarded")
	}
	if shouldGuardRightClickPrompt(now, now.Add(-120*time.Millisecond)) {
		t.Fatal("right-click at 120ms after prompt appeared should be allowed")
	}
}

func TestBuildPreviewTargetsForHoveredChainLink(t *testing.T) {
	dc := &DuelController{
		HoverChainLink:    ui.NewSignal(0),
		HoverTargetChoice: ui.NewSignal(hoverTargetState{}),
	}
	st := duel.NewDuelState(nil, "Test", "P1", "P2", 8000)
	st.ChainStack = []duel.ChainLink{
		{
			LinkNo: 1,
			Code:   10045474,
			Con:    0,
			Loc:    duel.LocSZone,
			Seq:    2,
			Targets: []duel.ZoneRef{
				{Con: 1, Loc: duel.LocMZone, Seq: 1},
			},
		},
	}

	if arrows := dc.buildPreviewTargets(st); len(arrows) != 0 {
		t.Fatalf("expected 0 arrows when nothing hovered, got %d", len(arrows))
	}

	dc.HoverChainLink.Set(1)
	arrows := dc.buildPreviewTargets(st)
	if len(arrows) != 1 {
		t.Fatalf("expected 1 arrow when hovering CL1 with 1 target, got %d", len(arrows))
	}
	if arrows[0].From == nil || arrows[0].From.Con != 0 || arrows[0].From.Loc != duel.LocSZone || arrows[0].From.Seq != 2 {
		t.Fatalf("unexpected arrow From: %+v", arrows[0].From)
	}
	if arrows[0].To.Con != 1 || arrows[0].To.Loc != duel.LocMZone || arrows[0].To.Seq != 1 {
		t.Fatalf("unexpected arrow To: %+v", arrows[0].To)
	}
}
