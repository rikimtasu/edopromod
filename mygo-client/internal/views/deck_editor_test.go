package views

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"github.com/egoist/mygo/ui"
)

func editorFixture(t *testing.T, names ...string) *App {
	t.Helper()
	root := t.TempDir()
	for i, name := range names {
		d := &data.Deck{Path: filepath.Join(data.DeckDir(root), name+".ydk"), Main: []uint32{uint32(i + 1), 10, 11}}
		if err := data.SaveDeck(d); err != nil {
			t.Fatal(err)
		}
	}
	a := NewApp(root, nil)
	a.Art.SetAllowNetwork(false)
	a.ActiveTab.Set(TabDeck)
	return a
}

func TestDeckImportIntoEditorRetainsTargetAndUndo(t *testing.T) {
	a := editorFixture(t, "Original")
	tr := ui.NewTester(a.renderDeckEditor, 1024, 700)
	defer tr.Close()
	tr.Frame()
	before := a.CurrentDeck.Get().Clone()
	source := &data.Deck{Path: filepath.Join(t.TempDir(), "External.ydk"), Main: []uint32{123}, Side: []uint32{456}}
	if err := data.SaveDeck(source); err != nil {
		t.Fatal(err)
	}
	a.YDKEInput.Set(source.Path)
	a.YDKESaveName.Set("For Import and Save only")
	a.applyYDKEImport(false)
	tr.Frame()
	d := a.CurrentDeck.Get()
	if d.Path != before.Path || d.Name != before.Name || !slices.Equal(d.Main, source.Main) || !slices.Equal(d.Side, source.Side) || !a.DeckDirty.Get() {
		t.Fatalf("import should change the open deck's cards only: %+v, dirty=%v", d, a.DeckDirty.Get())
	}
	a.undoDeck()
	if !slices.Equal(a.CurrentDeck.Get().Main, before.Main) || len(a.CurrentDeck.Get().Side) != 0 {
		t.Fatal("undo did not restore the deck before import")
	}
}

func TestDeckCopyDoesNotOverwriteAnExistingDeck(t *testing.T) {
	a := editorFixture(t, "Original")
	original := a.CurrentDeck.Get().Clone()
	a.YDKEInput.Set(data.ExportYDKE(&data.Deck{Main: []uint32{500}}))
	a.YDKESaveName.Set("Original")
	a.applyYDKEImport(true)
	loaded, err := data.LoadDeck(original.Path)
	if err != nil || !slices.Equal(loaded.Main, original.Main) {
		t.Fatalf("existing deck overwritten: %+v, %v", loaded, err)
	}
	if len(data.ListDecks(a.Root)) != 2 || a.CurrentDeck.Get().Name == original.Name || a.CurrentDeck.Get().Main[0] != 500 {
		t.Fatal("expected import to select a separately saved copy")
	}
}

func TestDeckSwitchProtectsUnsavedEdits(t *testing.T) {
	a := editorFixture(t, "First", "Second")
	tr := ui.NewTester(a.View, 1280, 800)
	defer tr.Close()
	tr.Frame()
	a.addCardToDeck(99, false)
	for _, action := range []string{"common.cancel", "common.discard"} {
		a.SelectedDeck.Set("Second")
		tr.Advance(250 * time.Millisecond)
		if a.CurrentDeck.Get().Name != "First" || !a.DeckDirty.Get() || !a.DeckCanUndo.Get() {
			t.Fatal("switched decks before confirmation")
		}
		if err := tr.Click(a.T(action)); err != nil {
			t.Fatal(err)
		}
		tr.Advance(250 * time.Millisecond)
	}
	if a.CurrentDeck.Get().Name != "Second" || a.DeckDirty.Get() || a.DeckCanUndo.Get() {
		t.Fatal("discard should switch decks and clear the old history")
	}
}

func TestRenamingAndDeletingLastDeck(t *testing.T) {
	a := editorFixture(t, "First")
	a.addCardToDeck(99, false)
	a.RenameName.Set("Renamed")
	tr := ui.NewTester(func() {
		a.renderRenameDeckModal()
		a.renderDeleteDeckModal()
	}, 800, 600)
	defer tr.Close()
	tr.Frame()
	a.RenameOpen.Set(true)
	tr.Advance(250 * time.Millisecond)
	if err := tr.Click(a.T("common.rename")); err != nil {
		t.Fatal(err)
	}
	tr.Advance(250 * time.Millisecond)
	d := a.CurrentDeck.Get()
	if d.Name != "Renamed" || !slices.Contains(d.Main, 99) || !a.DeckDirty.Get() || !a.DeckCanUndo.Get() || a.SoloBotDeck.Get() != d.Name {
		t.Errorf("rename lost edits, history or bot deck: %+v, dirty=%v, bot=%q", d, a.DeckDirty.Get(), a.SoloBotDeck.Get())
	}
	a.DeleteDeckOpen.Set(true)
	tr.Advance(250 * time.Millisecond)
	if err := tr.Click(a.T("common.delete")); err != nil {
		t.Fatal(err)
	}
	tr.Frame()
	if len(a.DeckNames.Get()) != 0 || a.SelectedDeck.Get() != "" || a.SoloPlayerDeck.Get() != "" || a.SoloBotDeck.Get() != "" || a.Config.LastDeck != "" || a.DeckDirty.Get() || a.DeckCanUndo.Get() {
		t.Errorf("deleting the last deck left stale selections: editor=%q solo=%q bot=%q last=%q", a.SelectedDeck.Get(), a.SoloPlayerDeck.Get(), a.SoloBotDeck.Get(), a.Config.LastDeck)
	}
}

func TestDeckMiddleClickMovesOneCopy(t *testing.T) {
	a := editorFixture(t, "Starter")
	d := a.CurrentDeck.Get()
	tr := ui.NewTester(func() { a.renderDeckSection("Main", len(d.Main), "", "main", d.Main, 3, nil, nil) }, 320, 260)
	defer tr.Close()
	tr.Frame()
	p := ui.Point{X: 52, Y: 88}
	tr.PressButton(p, 2, 1)
	tr.ReleaseButton(p, 2)
	if !slices.Equal(d.Main, []uint32{10, 11}) || !slices.Equal(d.Side, []uint32{1}) {
		t.Fatalf("middle click should move one card to Side: main=%v side=%v", d.Main, d.Side)
	}
	a.undoDeck()
	if !slices.Equal(d.Main, []uint32{1, 10, 11}) || len(d.Side) != 0 {
		t.Fatalf("side move must be one undo step: %+v", d)
	}
}

func TestDeckSideMoveRespectsExtraDeckTypeAndFullSections(t *testing.T) {
	a := editorFixture(t, "Starter")
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{20: {ID: 20, Type: data.TypeMonster | data.TypeFusion}}}
	d := a.CurrentDeck.Get()
	d.Side = []uint32{20}
	a.moveDeckCard("side", 0)
	if !slices.Equal(d.Extra, []uint32{20}) || len(d.Side) != 0 || len(d.Main) != 3 {
		t.Fatalf("fusion went to wrong section: %+v", d)
	}
	d.Side = make([]uint32, 15)
	d.Side[13], d.Side[14] = 8, 20
	a.moveDeckCard("main", 0)
	if d.Main[0] != 8 || d.Side[13] != 1 || d.Side[14] != 20 || len(d.Side) != 15 {
		t.Fatalf("full side swap mixed up main and extra cards: %+v", d)
	}
}
