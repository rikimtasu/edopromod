package views

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func visibleControl(t *testing.T, tr *ui.Tester, label string, w, h float32) ui.Rect {
	t.Helper()
	r, ok := tr.Find(label)
	if !ok || r.W <= 0 || r.H <= 0 || r.X < -0.5 || r.Y < -0.5 || r.X+r.W > w+0.5 || r.Y+r.H > h+0.5 {
		t.Fatalf("%q is outside %gx%g: %v", label, w, h, r)
	}
	return r
}

func TestSettingsNavigationScrollsToGroups(t *testing.T) {
	for _, w := range []float32{390, 1280} {
		t.Run(fmt.Sprintf("%g", w), func(t *testing.T) {
			app := NewApp(t.TempDir(), nil)
			tr := ui.NewTester(app.renderSettings, w, 720)
			defer tr.Close()
			tr.Frame()
			save := visibleControl(t, tr, app.T("common.save"), w, 720)
			for _, pair := range [][2]string{
				{"settings.jump_updates", "settings.client_update"},
				{"settings.jump_audio", "settings.audio_rules"},
				{"settings.jump_duel", "settings.duel_options"},
				{"settings.jump_profile", "settings.profile_display"},
			} {
				if err := tr.Click(app.T(pair[0])); err != nil {
					t.Fatal(err)
				}
				tr.Frame()
				target := visibleControl(t, tr, app.T(pair[1]), w, 720)
				if target.Y < save.Y+save.H {
					t.Fatalf("%s scrolled behind the toolbar: %v", pair[1], target)
				}
				if got := visibleControl(t, tr, app.T("common.save"), w, 720); got != save {
					t.Fatalf("save button moved with scrolling: %v, want %v", got, save)
				}
			}
		})
	}
}

func TestCompactQuickMatchOptions(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.QuickMatchFormat.Set("OCG")
	tr := ui.NewTester(func() { app.renderQuickMatchBar(true) }, 390, 380)
	defer tr.Close()
	tr.Frame()
	if _, ok := tr.Find(app.T("qm.format")); ok {
		t.Fatal("compact match selectors should start collapsed")
	}
	visibleControl(t, tr, app.T("qm.find_match"), 390, 380)
	if err := tr.Click(app.T("qm.options")); err != nil {
		t.Fatal(err)
	}
	visibleControl(t, tr, app.T("qm.format"), 390, 380)
	visibleControl(t, tr, app.T("qm.max_ping"), 390, 380)
	if err := tr.Click(app.T("qm.format")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click("TCG"); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click(app.T("qm.options")); err != nil {
		t.Fatal(err)
	}
	if app.QuickMatchFormat.Get() != "TCG" {
		t.Fatal("collapsing options lost the selected format")
	}
}

func TestSoloStartStaysVisibleOnCompactWindows(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	tr := ui.NewTester(app.renderSolo, 390, 620)
	defer tr.Close()
	tr.Frame()
	start := visibleControl(t, tr, app.T("solo.start_duel"), 390, 620)
	tr.Scroll(ui.Point{X: 188, Y: 400}, 0, 480)
	tr.Advance(250 * time.Millisecond)
	if got := visibleControl(t, tr, app.T("solo.start_duel"), 390, 620); got != start {
		t.Fatalf("Start Duel moved with form scrolling: %v, want %v", got, start)
	}
}

func TestReplayCompactActionsAndTags(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	name := "auto_20261227_120000_solo_Player_vs_EDOPBot"
	path := filepath.Join(app.Root, "replay", name+".yrpX")
	app.Replays.Set([]duel.ReplayEntry{{Path: path, Name: name, Format: "yrpX"}})
	app.SelectedReplay.Set(path)
	app.ReplayMeta.Set(data.LoadReplayMeta(app.Root))
	tag := "#" + data.DefaultReplayTags[0]
	tr := ui.NewTester(app.renderReplays, 390, 720)
	defer tr.Close()
	tr.Frame()
	visibleControl(t, tr, "Player vs EDOPBot", 390, 720)
	if tr.HasExactText(tag) || tr.HasExactText(app.T("common.rename")) {
		t.Fatal("compact replay tools should be tucked away initially")
	}
	if err := tr.Click(app.T("replays.actions")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click(app.T("common.rename")); err != nil {
		t.Fatal(err)
	}
	if !app.ReplayRenameOpen.Get() || app.ReplayRenameName.Get() != name {
		t.Fatal("rename from the compact menu did not preserve the filename")
	}
	if err := tr.Click(app.T("replays.edit_tags")); err != nil {
		t.Fatal(err)
	}
	if err := tr.Click(tag); err != nil {
		t.Fatal(err)
	}
	if tags := data.LoadReplayMeta(app.Root).Get(path).Tags; len(tags) != 1 || "#"+tags[0] != tag {
		t.Fatalf("tag editor did not save the tag: %v", tags)
	}
}

func TestReplayFiltersCannotDeleteHiddenSelection(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	dir := duel.ReplayDir(a.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "match.yrpX")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.RefreshReplays()
	tr := ui.NewTester(a.renderReplays, 1440, 900)
	defer tr.Close()
	tr.Frame()
	a.ReplayQuery.Set("no matches")
	tr.Frame()
	if err := tr.Click(a.T("common.delete")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("deleted a replay hidden by the filter: %v", err)
	}
	if a.SelectedReplay.Get() != "" {
		t.Fatal("a hidden selection can still be acted on")
	}
}

func TestReplayRenameKeepsMatchHistoryLink(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	old := filepath.Join(duel.ReplayDir(a.Root), "first.yrpX")
	if err := os.MkdirAll(filepath.Dir(old), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte("recording"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.RecordMatch(data.MatchRecord{ReplayPath: old})
	a.ReplayRenameName.Set("Renamed")
	a.ReplayRenameOpen.Set(true)
	tr := ui.NewTester(a.renderReplayRenameModal, 640, 480)
	defer tr.Close()
	tr.Frame()
	if err := tr.Click(a.T("common.rename")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(duel.ReplayDir(a.Root), "Renamed.yrpX")
	if records := data.LoadMatchHistory(a.Root); len(records) != 1 || records[0].ReplayPath != want || a.MatchHistory.Get()[0].ReplayPath != want {
		t.Fatalf("history link was not updated: %v", records)
	}
}

func TestRefreshUpdatesSelectionsWithoutResettingUserChoices(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	a.SelectedBanlist.Set("B")
	a.applyLoadedDB(&data.CardDB{BanlistNames: []string{"A", "B"}})
	if a.SelectedBanlist.Get() != "B" {
		t.Error("database refresh reset the selected banlist")
	}
	a.SelectedReplay.Set("removed.yrpX")
	a.RefreshReplays()
	if a.SelectedReplay.Get() != "" {
		t.Error("removed replay remained selected")
	}
	a.applyPuzzles([]data.PuzzleEntry{{Path: "old.lua"}})
	a.applyPuzzles([]data.PuzzleEntry{{Path: "new.lua"}})
	if p := a.SelectedPuzzle.Get(); p == nil || p.Path != "new.lua" {
		t.Error("removed puzzle remained selected")
	}
	a.applyPuzzles(nil)
	if a.SelectedPuzzle.Get() != nil {
		t.Error("empty puzzle list retained a selection")
	}
}

func TestReplayDisplayNameKeepsCustomNames(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	for _, name := range []string{"Regional Final", "auto_my_favorite_solo_Player_vs_Rival", "_LastReplayNotes"} {
		if got := app.replayDisplayName(name); got != name {
			t.Errorf("custom replay %q changed to %q", name, got)
		}
	}
}

func TestDeckStudioUsesTabbedLayoutOnMidSizeWindows(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	tr := ui.NewTester(app.renderDeckEditor, 1024, 700)
	defer tr.Close()
	tr.Frame()
	visibleControl(t, tr, app.T("common.save"), 1024, 700)
	if err := tr.Click(app.T("deck.tab_inspect")); err != nil {
		t.Fatal(err)
	}
	visibleControl(t, tr, app.T("deck.inspect_empty"), 1024, 700)
	if err := tr.Click(app.T("deck.tab_pool")); err != nil {
		t.Fatal(err)
	}
	if app.DeckMobilePane.Get() != "search" {
		t.Fatal("card pool did not open")
	}
}

func TestHeaderUtilitiesFitAcrossWindowSizes(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Exit = func() {}
	app.ClockText.Set("12:34")
	tr := ui.NewTester(app.renderTopBar, 1280, 100)
	defer tr.Close()
	for _, lang := range []string{"en", "ja", "zh"} {
		app.SetUILang.Set(lang)
		for _, w := range []float32{390, 720, 1024, 1200, 1280, 1440} {
			tr.Resize(w, 100)
			tr.Frame()
			for _, key := range []string{"nav.home", "nav.servers", "nav.solo", "nav.decks", "nav.replays", "nav.settings", "home.exit"} {
				visibleControl(t, tr, app.T(key), w, 100)
			}
		}
	}
}
