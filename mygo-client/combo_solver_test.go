package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/views"
	"github.com/egoist/mygo/ui"
)

func TestComboSolverDialog(t *testing.T) {
	root := data.ResolveRuntimeRoot()
	if duel.FindYGOProCoreDLL(root) == "" {
		t.Skip("requires local Hand Test assets")
	}
	app := newVisualApp(t, root)
	dc := views.AttachDuelController(app)
	tr := ui.NewTester(app.View, 1200, 800)
	defer tr.Close()
	deck := &data.Deck{Name: "Practice", Main: []uint32{55144522, 69247929, 43096270}}
	for len(deck.Main) < 40 {
		deck.Main = append(deck.Main, 89631139)
	}
	app.LaunchDuel(views.DuelLaunchConfig{Mode: "handtest", PlayerDeck: deck, NoShuffle: true, OpenComboSolver: true})
	if dc.Session == nil {
		t.Fatal("could not start Hand Test")
	}
	defer dc.Leave()
	tr.Frame()
	completed := make(chan func(), 8)
	app.Dispatch = func(fn func()) { completed <- fn }
	if err := tr.Click(app.T("solver.run")); err != nil {
		t.Fatal(err)
	}
	select {
	case finish := <-completed:
		finish()
	case <-time.After(12 * time.Second):
		t.Fatal("solver did not dispatch results")
	}
	app.Dispatch = nil
	dir := filepath.Join("..", "build", "mygo_shots")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	saveShot(t, tr, dir, "combo_solver.png")
	if err := tr.Click("▶ 02"); err != nil {
		t.Fatal(err)
	}
	if !dc.Session.CanUndoHandTest() {
		t.Fatal("practice did not restore the first decision")
	}
}
