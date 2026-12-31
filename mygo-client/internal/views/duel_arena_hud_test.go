package views

import (
	"fmt"
	"testing"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestPhaseCommandResponses(t *testing.T) {
	for _, tc := range []struct {
		kind duel.PromptKind
		cmd  phaseCommand
		want int32
	}{
		{duel.PromptIdleCmd, phaseBattle, 6},
		{duel.PromptIdleCmd, phaseEnd, 7},
		{duel.PromptIdleCmd, phaseShuffle, 8},
		{duel.PromptBattleCmd, phaseMain2, 2},
		{duel.PromptBattleCmd, phaseEnd, 3},
		{duel.PromptIdleCmd, phaseMain2, -1},
		{duel.PromptBattleCmd, phaseBattle, -1},
		{duel.PromptBattleCmd, phaseShuffle, -1},
		{duel.PromptSelectChain, phaseEnd, -1},
	} {
		pr := duel.Prompt{Kind: tc.kind, CanBP: true, CanEP: true, CanM2: true, CanShuffle: true}
		got, ok := tc.cmd.response(pr)
		if ok != (tc.want >= 0) || ok && got != tc.want {
			t.Errorf("%v with prompt %v: response = %d, allowed = %v, want %d (-1 means unavailable)", tc.cmd, tc.kind, got, ok, tc.want)
		}
		if _, ok := tc.cmd.response(duel.Prompt{Kind: tc.kind}); ok {
			t.Errorf("%v offered with no phase actions in prompt %v", tc.cmd, tc.kind)
		}
	}
}

func TestArenaPhaseMenu(t *testing.T) {
	for _, tc := range []struct {
		size  ui.Point
		right bool
	}{
		{ui.Point{X: 1440, Y: 900}, false},
		{ui.Point{X: 1024, Y: 640}, true},
		{ui.Point{X: 390, Y: 844}, false},
	} {
		t.Run(fmt.Sprintf("%gx%g/right=%v", tc.size.X, tc.size.Y, tc.right), func(t *testing.T) {
			app := NewApp(t.TempDir(), nil)
			app.Art.SetAllowNetwork(false)
			app.SetDuelLayout.Set(data.LayoutArena)
			app.SetAlignPhaseRight.Set(tc.right)
			dc := AttachDuelController(app)
			st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
			st.Turn, st.Phase = 2, duel.PhaseBattle
			st.ActivePrompt = duel.Prompt{Kind: duel.PromptBattleCmd, CanM2: true, CanEP: true}
			dc.Session = &duel.Session{Mode: "solo", State: st}
			tr := ui.NewTester(dc.Render, tc.size.X, tc.size.Y)
			defer tr.Close()
			tr.Frame()
			phase, main2, end := app.T("duel.phase_battle"), app.T("duel.main_2"), app.T("duel.end_turn")
			if tr.HasExactText(end) {
				t.Fatal("phase menu should start closed")
			}
			open := func() {
				t.Helper()
				if err := tr.Click(phase); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{main2, end} {
					r, ok := tr.Find(name)
					if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > tc.size.X || r.Y+r.H > tc.size.Y {
						t.Fatalf("phase action %q outside window: %v", name, r)
					}
				}
				if tr.HasExactText(app.T("duel.shuffle")) {
					t.Fatal("shuffle offered during the Battle Phase")
				}
			}
			open()
			tr.Key(0, ui.KeyEscape)
			tr.Frame()
			if app.EscMenuOpen.Get() || tr.HasExactText(end) || st.ActivePrompt.Kind != duel.PromptBattleCmd {
				t.Fatal("Escape should close the phase menu and preserve the prompt")
			}
			open()
			if err := tr.Click(main2); err != nil || st.ActivePrompt.Kind != duel.PromptNone || dc.PhaseBarOpen.Get() {
				t.Fatalf("Main 2 did not submit the prompt and close the menu: %v", err)
			}
		})
	}
}

func TestPhaseControlsReadOnlyModes(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	st.ActivePrompt = duel.Prompt{Kind: duel.PromptIdleCmd, CanEP: true}
	for _, tc := range []struct {
		mode  string
		lobby duel.LobbyState
	}{
		{mode: "replay"},
		{mode: "online", lobby: duel.LobbyState{SelfSlot: 7}},
		{mode: "online", lobby: duel.LobbyState{InLobby: true}},
		{mode: "online", lobby: duel.LobbyState{SideDecking: true}},
	} {
		dc.Session = &duel.Session{Mode: tc.mode, State: st, Lobby: tc.lobby}
		if dc.canAdvancePhase(st) {
			t.Fatalf("mode %q lobby %+v offered a phase action", tc.mode, tc.lobby)
		}
		dc.sendPhaseCommand(st, phaseEnd)
		if st.ActivePrompt.Kind != duel.PromptIdleCmd {
			t.Fatalf("mode %q lobby %+v submitted a phase action", tc.mode, tc.lobby)
		}
	}
}
