package views

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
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

func TestDeckAutoBuildPreviewFillsOpenExtraSlots(t *testing.T) {
	a := editorFixture(t, "Original")
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{}}
	ids := []uint32{29301450, 65741786, 86066372, 2857636, 38342335}
	for _, id := range ids {
		a.DB.Cards[id] = &data.Card{ID: id, Type: data.TypeMonster | data.TypeLink}
	}
	for _, tc := range []struct {
		mode data.ConstraintMode
		pure bool
		want int
	}{
		{data.ConstraintNone, false, 15},
		{data.ConstraintHighlander, false, 5},
		{data.ConstraintNoExtra, false, 0},
		{data.ConstraintNone, true, 8},
	} {
		a.DeckAIConstraint.Set(string(tc.mode))
		out := &data.Deck{Extra: slices.Concat(ids, ids[:3])}
		a.stageAutoBuildResult(out, "", "", tc.pure)
		if got := len(a.DeckAIPending.Get().Extra); got != tc.want {
			t.Errorf("%s pure=%t: preview has %d Extra Deck cards, want %d", tc.mode, tc.pure, got, tc.want)
		}
	}
}

func TestDeckPreviewAllowsImmediateApplyAndOptionalValidation(t *testing.T) {
	a := editorFixture(t, "Original")
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{}}
	a.stageGeneratedDeck(&data.Deck{Main: []uint32{21, 22, 23, 24, 25}}, "Ready", "", false)
	d := a.DeckAIPending.Get()
	if !a.canAcceptDeck(d) || a.isDeckValidated(d) {
		t.Fatal("generated preview should be immediately applicable and not yet live-validated")
	}
	// Applying is blocked only while live validation is actively running.
	a.deckCheck.Set(deckCheckState{available: true, progress: "1/8 · testing"})
	if a.canAcceptDeck(d) {
		t.Fatal("running validation should temporarily block Apply")
	}
	a.deckCheck.Set(deckCheckState{available: true, db: a.DB, validated: d.Fingerprint()})
	if !a.canAcceptDeck(d) || !a.isDeckValidated(d) {
		t.Fatal("validated build should report validated and remain acceptable")
	}
	d.Extra = append(d.Extra, 42)
	if a.isDeckValidated(d) {
		t.Fatal("changed deck reused an earlier validation result")
	}
	a.applyPendingDeckAI(false)
	if a.DeckAIPending.Get() != nil || !slices.Equal(a.CurrentDeck.Get().Main, d.Main) {
		t.Fatal("applyPendingDeckAI did not apply preview deck immediately")
	}
}

func TestCancelValidationKeepsPreviewAndRetryPolicy(t *testing.T) {
	a := editorFixture(t, "Original")
	a.DB = &data.CardDB{Cards: map[uint32]*data.Card{}}
	a.DeckAIConstraint.Set(string(data.ConstraintNoExtra))
	d := &data.Deck{Main: []uint32{1, 2, 3}}
	a.stageGeneratedDeck(d, "Keep", "Original build", true)
	preview := a.DeckAIReport.Get()
	finish := make(chan func(), 1)
	a.Dispatch = func(fn func()) { finish <- fn }
	// An incomplete list finishes preflight without starting a local duel.
	// Cancel before its queued result reaches the UI.
	for i := range 3 {
		a.validatePendingDeck()
		if i == 0 {
			a.cancelPendingValidation()
		}
		select {
		case fn := <-finish:
			fn()
		case <-time.After(3 * time.Second):
			t.Fatal("validation did not finish")
		}
		check := a.deckCheck.Get()
		if a.DeckAIRunning.Get() || a.DeckAIPending.Get() != d || !a.canAcceptDeck(d) || a.isDeckValidated(d) || check.progress != "" || !check.policy.Pure || check.policy.Mode != data.ConstraintNoExtra {
			t.Fatalf("lost pending state: %+v", check)
		}
		report := a.DeckAIReport.Get()
		if i == 0 && report != preview || i > 0 && strings.Count(report, "Validation failed:") != 1 {
			t.Fatalf("unexpected report after attempt %d: %s", i+1, report)
		}
	}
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

func TestDeckRemoveOneControls(t *testing.T) {
	for _, action := range []string{"minus", "right-click", "double-click"} {
		t.Run(action, func(t *testing.T) {
			a := editorFixture(t, "Starter")
			d := a.CurrentDeck.Get()
			d.Main, d.Side = []uint32{42, 7, 42}, []uint32{42}
			tr := ui.NewTester(func() {
				a.renderDeckSection("Main", len(d.Main), "", "main", d.Main, 3, nil, nil)
			}, 320, 260)
			defer tr.Close()
			tr.Frame()
			p := ui.Point{X: 52, Y: 88}
			switch action {
			case "minus":
				if err := tr.Click(a.T("deck.remove_one")); err != nil {
					t.Fatal(err)
				}
			case "right-click":
				tr.RightClickAt(p)
			case "double-click":
				tr.ClickAt(p)
				tr.PressButton(p, 0, 2)
				tr.ReleaseButton(p, 0)
			}
			if !slices.Equal(d.Main, []uint32{7, 42}) || !slices.Equal(d.Side, []uint32{42}) || !a.DeckDirty.Get() {
				t.Fatalf("expected only the first Main copy to be removed: %+v", d)
			}
			a.undoDeck()
			if !slices.Equal(d.Main, []uint32{42, 7, 42}) || a.DeckCanUndo.Get() {
				t.Fatalf("one undo should restore all three copies: %+v", d)
			}
			a.removeOneCopyFromDeck(999)
			a.redoDeck()
			if d.CountCopies(nil, 42) != 2 {
				t.Fatal("missing card should leave redo history intact")
			}
		})
	}
}

func TestDeckShiftMoveAndCtrlCopy(t *testing.T) {
	a := editorFixture(t, "Starter")
	d := a.CurrentDeck.Get()
	d.Side = []uint32{42, 42}
	tr := ui.NewTester(func() { a.renderDeckSection("Side", len(d.Side), "", "side", d.Side, 3, nil, nil) }, 320, 260)
	defer tr.Close()
	tr.Frame()
	p := ui.Point{X: 52, Y: 88}
	tr.HoldModifiers(ui.Ctrl)
	tr.ClickAt(p)
	tr.ClickAt(p)
	if !slices.Equal(d.Side, []uint32{42, 42, 42}) || len(a.deckUndoStack) != 1 {
		t.Fatalf("copy in Side must respect the three-copy limit: %+v", d)
	}
	tr.HoldModifiers(ui.Shift)
	tr.ClickAt(p)
	if !slices.Equal(d.Side, []uint32{42, 42}) || !slices.Equal(d.Main, []uint32{1, 10, 11, 42}) {
		t.Fatalf("Shift-click should move just one copy back to Main: %+v", d)
	}
}

func TestDeckInspectorRemoveOneUpdatesCount(t *testing.T) {
	a := editorFixture(t, "Starter")
	d := a.CurrentDeck.Get()
	d.Main = []uint32{42, 42, 42}
	a.InspectedCard.Set(&data.Card{ID: 42, Name: "Sample card", Type: data.TypeMonster})
	tr := ui.NewTester(func() { a.renderCardInspector(false) }, 320, 900)
	defer tr.Close()
	tr.Frame()
	for i, label := range []string{"×3", "×2", "×1"} {
		if _, ok := tr.Find(label); !ok {
			t.Fatalf("missing inspector count %s", label)
		}
		if err := tr.Click(a.T("deck.remove_one")); err != nil {
			t.Fatal(err)
		}
		if len(d.Main) != 2-i {
			t.Fatalf("removed the wrong number of cards at %s: %v", label, d.Main)
		}
	}
	if _, ok := tr.Find(a.T("deck.remove_one")); ok {
		t.Fatal("remove button still present at zero copies")
	}
}

func TestDeckPoolRemoveAndSideShortcuts(t *testing.T) {
	a := editorFixture(t, "Starter")
	d := a.CurrentDeck.Get()
	d.Main = []uint32{42, 42, 42}
	card := &data.Card{ID: 42, Name: "Sample card"}
	a.SearchGridRows.Set([][]*data.Card{{card}})
	tr := ui.NewTester(func() { a.renderCardPool(false) }, 360, 780)
	defer tr.Close()
	tr.Frame()
	if err := tr.Click(a.T("deck.remove_one")); err != nil {
		t.Fatal(err)
	}
	if _, ok := tr.Find("×2  −"); !ok || len(d.Main) != 2 || len(a.deckUndoStack) != 1 {
		t.Fatalf("pool count should drop from 3 to 2: %+v", d)
	}
	if err := tr.RightClick(card.Name); err != nil {
		t.Fatal(err)
	}
	if len(d.Main) != 2 || !slices.Equal(d.Side, []uint32{42}) {
		t.Fatalf("right-clicking the pool should add one to Side: %+v", d)
	}
}

func TestDeckLobbyQuickEditRemovesOneFromDraft(t *testing.T) {
	a := editorFixture(t, "Starter")
	dc := AttachDuelController(a)
	d := &data.Deck{Main: []uint32{42, 42}, Side: []uint32{42}}
	dc.Session = &duel.Session{Mode: "online", ActiveDeck: d}
	tr := ui.NewTester(func() {
		dc.renderQuickDeckEditOverlay(duel.LobbyState{DeckError: "Too many copies", DeckErrorCard: 42})
	}, 1280, 800)
	defer tr.Close()
	tr.Frame()
	if err := tr.Click(a.T("deck.remove_one")); err != nil {
		t.Fatal(err)
	}
	if dc.QuickDeckDraft.CountCopies(nil, 42) != 2 || d.CountCopies(nil, 42) != 3 {
		t.Fatalf("expected one removal in the draft only: draft=%+v active=%+v", dc.QuickDeckDraft, d)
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
