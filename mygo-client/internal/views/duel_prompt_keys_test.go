package views

import (
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"

	"github.com/egoist/mygo/ui"
)

func TestKeybindStoreAllowsSpaceForLivePromptAndReplayPlay(t *testing.T) {
	store := &data.KeybindStore{Overrides: map[data.KeybindAction]data.KeyBinding{}}
	space := data.KeyBinding{Key: "Space"}

	if got := store.FindConflict(data.ActionDuelPromptAccept, space); got != "" {
		t.Fatalf("expected no conflict between ActionDuelPromptAccept and replay Space, got %q", got)
	}
	if got := store.FindConflict(data.ActionDuelReplayPlay, space); got != "" {
		t.Fatalf("expected no conflict between ActionDuelReplayPlay and live-duel Space, got %q", got)
	}
	// Live duel actions MUST still conflict with each other if assigned the same key.
	if got := store.FindConflict(data.ActionDuelPromptDecline, space); got != data.ActionDuelPromptAccept {
		t.Fatalf("expected conflict with ActionDuelPromptAccept, got %q", got)
	}
}

func TestDuelPromptShortcutsAcceptDeclineAndNumberPick(t *testing.T) {
	dc := &DuelController{
		SelectedCard:      ui.NewSignal[*duel.FieldCard](nil),
		HoverTargetChoice: ui.NewSignal(hoverTargetState{}),
		PromptPeekBoard:   ui.NewSignal(false),
		PhaseBarOpen:      ui.NewSignal(false),
		PileModalOpen:     ui.NewSignal(false),
		MenuCardKey:       ui.NewSignal(""),
		SettingsOpen:      ui.NewSignal(false),
		Session: &duel.Session{
			Mode: "solo",
			State: &duel.DuelState{
				Winner:       -1,
				SelectedIdxs: map[int]bool{},
			},
		},
	}

	// 1. PromptSelectEffectYN: Accept triggers & records ActivatingCode
	dc.Session.State.ActivePrompt = duel.Prompt{
		Kind:       duel.PromptSelectEffectYN,
		EffectCode: 14558127,
	}
	if !dc.handlePromptAccept() {
		t.Fatalf("expected handlePromptAccept to handle PromptSelectEffectYN")
	}
	if dc.ActivatingCode != 14558127 {
		t.Fatalf("ActivatingCode = %d, want 14558127", dc.ActivatingCode)
	}

	// 2. Debounce blocks immediate accidental double-tap within 90ms
	if dc.handlePromptAccept() {
		t.Fatalf("expected rapid second tap to be debounced")
	}

	// 3. PromptSelectChain: Number pick [2] selects second chain option
	dc.lastPromptKey = time.Now().Add(-time.Second)
	dc.Session.State.ActivePrompt = duel.Prompt{
		Kind:       duel.PromptSelectChain,
		Cancelable: true,
		Cards: []duel.CardChoice{
			{Index: 0, Code: 1001, Con: 0, Loc: duel.LocHand, Seq: 0},
			{Index: 1, Code: 2002, Con: 0, Loc: duel.LocMZone, Seq: 1},
		},
	}
	if !dc.handlePromptNumberPick(2) {
		t.Fatalf("expected handlePromptNumberPick(2) to activate second chain card")
	}
	if dc.ActivatingCode != 2002 {
		t.Fatalf("ActivatingCode = %d, want 2002", dc.ActivatingCode)
	}

	// 4. Blocking modal suppresses prompt shortcuts
	dc.lastPromptKey = time.Now().Add(-time.Second)
	dc.SettingsOpen.Set(true)
	if dc.handlePromptAccept() {
		t.Fatalf("expected SettingsOpen modal to block prompt shortcut")
	}
	dc.SettingsOpen.Set(false)

	// 5. Replay mode suppresses live prompt shortcuts
	dc.lastPromptKey = time.Now().Add(-time.Second)
	dc.Session.Mode = "replay"
	if dc.handlePromptAccept() {
		t.Fatalf("expected replay mode to block live prompt shortcut")
	}
	dc.Session.Mode = "solo"

	// 6. Peek Board suppresses prompt shortcuts
	dc.lastPromptKey = time.Now().Add(-time.Second)
	dc.PromptPeekBoard.Set(true)
	if dc.handlePromptAccept() {
		t.Fatalf("expected PromptPeekBoard to block prompt shortcut")
	}
	dc.PromptPeekBoard.Set(false)

	// 7. Decline handles cancelable chain prompt
	dc.lastPromptKey = time.Now().Add(-time.Second)
	dc.Session.State.ActivePrompt = duel.Prompt{
		Kind:       duel.PromptSelectChain,
		Cancelable: true,
		Cards:      []duel.CardChoice{{Index: 0, Code: 1001}},
	}
	if !dc.handlePromptDecline() {
		t.Fatalf("expected handlePromptDecline to cancel PromptSelectChain")
	}
}

func TestDefaultSpaceKeyWorksInLiveDuelAndReplay(t *testing.T) {
	store := &data.KeybindStore{Overrides: map[data.KeybindAction]data.KeyBinding{}}
	app := &App{
		Keybinds: ui.NewSignal(store),
	}
	dc := &DuelController{
		App:               app,
		Version:           ui.NewSignal(0),
		SelectedCard:      ui.NewSignal[*duel.FieldCard](nil),
		HoverTargetChoice: ui.NewSignal(hoverTargetState{}),
		PromptPeekBoard:   ui.NewSignal(false),
		PhaseBarOpen:      ui.NewSignal(false),
		PileModalOpen:     ui.NewSignal(false),
		MenuCardKey:       ui.NewSignal(""),
		SettingsOpen:      ui.NewSignal(false),
		Session: &duel.Session{
			Mode: "solo",
			State: &duel.DuelState{
				Winner:       -1,
				SelectedIdxs: map[int]bool{},
				ActivePrompt: duel.Prompt{
					Kind:       duel.PromptSelectEffectYN,
					EffectCode: 14558127,
				},
			},
		},
	}

	tr := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = dc.Version.Get()
			dc.bindDuelModeShortcuts()
		})
		ui.Box()
	}, 400, 300)
	defer tr.Close()
	tr.Frame()

	// With default keybinds (both ActionDuelPromptAccept and ActionDuelReplayPlay = Space),
	// Space MUST activate the live duel prompt rather than being shadowed by replay play/pause.
	tr.Key(0, ui.KeySpace)
	if dc.ActivatingCode != 14558127 {
		t.Fatalf("Space failed to accept live prompt with default keybinds: ActivatingCode=%d, want 14558127", dc.ActivatingCode)
	}

	// Switching to replay mode must rebind Space to ReplayTogglePause.
	dc.Session.Mode = "replay"
	dc.Session.ReplayPaused = false
	dc.Version.Set(dc.Version.Get() + 1)
	tr.Frame()

	tr.Key(0, ui.KeySpace)
	if !dc.Session.ReplayPaused {
		t.Fatalf("Space failed to toggle replay pause in replay mode")
	}
}
