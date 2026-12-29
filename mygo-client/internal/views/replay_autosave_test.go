package views

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestReplayAutoSaveSwitchesPersistAndUpdateActiveDuel(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root, nil)
	dc := AttachDuelController(a)
	a.ActiveTab.Set(TabReplays)
	tr := ui.NewTester(a.View, 1280, 800)
	defer tr.Close()
	tr.Frame()
	click := func(label string) {
		t.Helper()
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
		tr.Advance(250 * time.Millisecond)
	}
	label := a.T("settings.auto_save_replay")
	toggle := func(want bool) {
		t.Helper()
		click(label)
		if a.SetAutoSaveReplay.Get() != want || data.LoadSystemConfig(root).AutoSaveReplay != want {
			t.Fatalf("auto-save should persist immediately as %v", want)
		}
		if dc.Session != nil && dc.Session.AutoSaveReplay != want {
			t.Fatalf("active %s duel retained old auto-save setting", dc.Session.Mode)
		}
	}
	visibleControl(t, tr, label, 1280, 800)
	toggle(false)
	if NewApp(root, nil).SetAutoSaveReplay.Get() {
		t.Fatal("auto-save was re-enabled on restart")
	}
	tr.Resize(390, 720)
	tr.Frame()
	visibleControl(t, tr, label, 390, 720)
	visibleControl(t, tr, ".yrp3d", 390, 720)
	toggle(true)
	tr.Resize(1280, 800)
	a.ActiveTab.Set(TabSettings)
	tr.Frame()
	click(a.T("settings.jump_audio"))
	toggle(false)
	dc.Session = &duel.Session{Root: root, Mode: "solo", State: duel.NewDuelState(nil, "", "Player", "Opponent", 8000)}
	a.DuelActive.Set(true)
	a.ActiveTab.Set(TabDuel)
	tr.Frame()
	click(a.T("nav.settings"))
	toggle(true)
	dc.Session.Mode = "online"
	toggle(false)
}

func TestAutoSaveOffKeepsManualReplaySaving(t *testing.T) {
	root := t.TempDir()
	cfg := data.LoadSystemConfig(root)
	cfg.AutoSaveReplay = false
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	a := NewApp(root, nil)
	dc := AttachDuelController(a)
	s := &duel.Session{
		Root: root, Mode: "solo", AutoSaveReplay: true,
		State: duel.NewDuelState(nil, "Demo", "Player", "Opponent", 8000),
		Recorded: []duel.RawPacket{{Type: duel.MsgNewTurn, Data: []byte{0}}, {Type: duel.MsgWin, Data: []byte{0, 0}}},
	}
	dc.Session = s
	dc.wireSessionAudio(s)
	if s.AutoSaveReplay {
		t.Fatal("session did not pick up the disabled auto-save setting")
	}
	path, err := s.SaveReplay("Manual")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := os.Stat(path); err != nil || filepath.Base(path) != "Manual.yrpX" || len(duel.ListReplays(root)) != 1 {
		t.Fatalf("expected only the manual recording: %q, %v", path, err)
	}
}

func TestWatchWithAutoSaveOffPreservesLastReplay(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root, nil)
	a.SetAutoSaveReplay.Set(false)
	a.Dispatch = func(func()) {} // keep the playback timer out of the test
	dc := AttachDuelController(a)
	st := duel.NewDuelState(nil, "Demo", "Player", "Opponent", 8000)
	st.ApplyMessage(duel.MsgWin, []byte{0, 0}, false)
	dc.Session = &duel.Session{
		Root: root, Mode: "solo", State: st,
		Recorded: []duel.RawPacket{{Type: duel.MsgNewTurn, Data: []byte{0}}, {Type: duel.MsgWin, Data: []byte{0, 0}}},
	}
	last := filepath.Join(duel.ReplayDir(root), "_LastReplay.yrpX")
	if err := os.MkdirAll(filepath.Dir(last), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(last, []byte("previous duel"), 0o600); err != nil {
		t.Fatal(err)
	}
	tr := ui.NewTester(func() { dc.renderPromptOverlay(st) }, 1440, 900)
	defer tr.Close()
	tr.Frame()
	if err := tr.Click(a.T("duel.watch_replay")); err != nil {
		t.Fatal(err)
	}
	if dc.Session == nil || dc.Session.Mode != "replay" || dc.Session.ReplayFile.TurnCount != 1 {
		t.Fatal("Watch Replay should play the current recording without saving it")
	}
	dc.Session.Close()
	if raw, err := os.ReadFile(last); err != nil || string(raw) != "previous duel" || len(duel.ListReplays(root)) != 1 {
		t.Fatalf("Watch Replay replaced a previous recording with auto-save off: %v", err)
	}
}
