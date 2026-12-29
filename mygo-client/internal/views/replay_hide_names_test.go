package views

import (
	"testing"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestHideNamesInReplaysDisplayAndConfigPersistence(t *testing.T) {
	root := t.TempDir()
	cfg := data.LoadSystemConfig(root)
	cfg.HideNamesInReplays = true
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	reloaded := data.LoadSystemConfig(root)
	if !reloaded.HideNamesInReplays {
		t.Fatal("expected HideNamesInReplays to persist across Save/Load")
	}

	app := &App{
		SetStreamingMode:      ui.NewSignal(false),
		SetHideNamesInReplays: ui.NewSignal(true),
		activeReplayMode:      true,
	}

	if got := app.DisplayPlayerName("Playmaker", false); got != data.ReplayPlayer1Alias {
		t.Fatalf("replay local display name = %q, want %q", got, data.ReplayPlayer1Alias)
	}
	if got := app.DisplayPlayerName("北洛", true); got != data.ReplayPlayer2Alias {
		t.Fatalf("replay opponent display name = %q, want %q", got, data.ReplayPlayer2Alias)
	}
	if got := app.replayDisplayName("auto_20261229_221050_online_Playmaker_vs_北洛"); got != "Player 1 vs Player 2 (12-29 22:10)" {
		t.Fatalf("masked replay list name = %q", got)
	}
	if got := app.replayDisplayName("Kaiba vs Yugi"); got != "Player 1 vs Player 2" {
		t.Fatalf("masked custom replay name = %q", got)
	}

	dc := &DuelController{App: app}
	st := &duel.DuelState{IsReplay: true, PlayerNames: [2]string{"Playmaker", "北洛"}}
	if got := dc.redactLogPlayerNames("CL1: 北洛 activated Ash Blossom", st); got != "CL1: Player 2 activated Ash Blossom" {
		t.Fatalf("redacted log text = %q", got)
	}

	// Non-replay live duel should keep real names when only HideNamesInReplays is enabled.
	app.SetActiveReplayMode(false)
	if got := app.DisplayPlayerName("北洛", true); got != "北洛" {
		t.Fatalf("live duel opponent name should stay unmasked, got %q", got)
	}

	// Disabling HideNamesInReplays restores real replay display names.
	app.SetHideNamesInReplays.Set(false)
	app.SetActiveReplayMode(true)
	if got := app.DisplayPlayerName("北洛", true); got != "北洛" {
		t.Fatalf("unhidden replay opponent name = %q, want 北洛", got)
	}
	if got := app.replayDisplayName("auto_20261229_221050_online_Playmaker_vs_北洛"); got != "Playmaker vs 北洛" {
		t.Fatalf("unhidden replay list name = %q, want Playmaker vs 北洛", got)
	}
}
