package views

import (
	"fmt"
	"testing"
	"time"

	"edopromod/mygo-client/internal/duel"
	"github.com/egoist/mygo/ui"
)

func TestBattleLogCardLinkPreservesScroll(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	for i := 1; i <= 24; i++ {
		st.AddLogEvent(duel.LogChain, 0, uint32(i), fmt.Sprintf("Effect %d", i))
	}
	dc.Session = &duel.Session{Mode: "solo", State: st}
	dc.RailTab.Set("log")
	tr := ui.NewTester(dc.Render, 1280, 720)
	defer tr.Close()
	tr.Frame()
	tr.Scroll(ui.Point{X: 160, Y: 500}, 0, 550)
	tr.Advance(300 * time.Millisecond)
	before, ok := tr.Find("Effect 10")
	if !ok || before.Y < 255 || before.Y > 680 {
		t.Fatalf("could not scroll to older entry: %v", before)
	}
	if err := tr.Click("Effect 10"); err != nil {
		t.Fatal(err)
	}
	tr.Advance(300 * time.Millisecond)
	after, _ := tr.Find("Effect 10")
	if fc := dc.SelectedCard.Get(); fc == nil || fc.Code != 10 || after.Y != before.Y {
		t.Fatalf("card selection %+v moved the log: %v -> %v", fc, before, after)
	}
}

func TestBattleLogNavigation(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	st := duel.NewDuelState(nil, "", "Player", "Opponent", 8000)
	st.Turn, st.Phase = 1, duel.PhaseBattle
	st.AddLogEvent(duel.LogTurn, 0, 0, "Turn 1")
	st.LogEntries = append(st.LogEntries, duel.LogEntry{Turn: 1, Kind: duel.LogSummon, CardCode: 3, Text: "Link Summon", Materials: []duel.LogMaterial{{Name: "Material", Code: 4}}})
	st.LogEntries = append(st.LogEntries, duel.LogEntry{Turn: 1, Kind: duel.LogAttack, CardCode: 1, Target: &duel.LogAttackTarget{AttackerName: "Attacker", Player: 1, Code: 2, Name: "Defender"}})
	st.ApplyMessage(duel.MsgAttackDisabled, nil, true)
	dc.Session = &duel.Session{Mode: "solo", State: st}
	tr := ui.NewTester(dc.Render, 1280, 720)
	defer tr.Close()
	tr.Frame()
	click := func(label string) {
		t.Helper()
		if err := tr.Click(label); err != nil {
			t.Fatal(err)
		}
		tr.Advance(180 * time.Millisecond)
	}
	click("Battle log")
	click("Battle")
	if !tr.HasExactText("Attack was negated!") || tr.HasExactText("Material") {
		t.Fatal("battle filter missed negation or included summons")
	}
	for _, link := range []struct {
		label  string
		code   uint32
		player int
	}{{"Attacker", 1, 0}, {"Defender", 2, 1}} {
		click(link.label)
		if fc := dc.SelectedCard.Get(); fc == nil || fc.Code != link.code || fc.Con != link.player || dc.RailTab.Get() != "log" {
			t.Fatalf("wrong selection for %s: %+v", link.label, fc)
		}
	}
	click("Summon")
	click("Material")
	if tr.HasExactText("Attacker") || dc.SelectedCard.Get().Code != 4 {
		t.Fatal("summon material link failed")
	}
	click("Chain")
	if !tr.HasExactText(app.T("duel.log_empty")) {
		t.Fatal("turn markers or attack negations counted as chains")
	}
	click("All")
	dc.RailTab.Set("tracker")
	tr.Resize(390, 844)
	tr.Frame()
	for _, mode := range []string{"solo", "replay"} {
		dc.Session.Mode = mode
		dc.bump()
		tr.Frame()
		click("Log")
		if !app.DuelMobileSheet.Get() || dc.RailTab.Get() != "log" {
			t.Fatalf("%s link did not open the log", mode)
		}
		click("Defender")
		if dc.SelectedCard.Get().Code != 2 {
			t.Fatal("compact target link failed")
		}
		click("Deck")
		click("Close")
		if app.DuelMobileSheet.Get() {
			t.Fatal("sheet did not close")
		}
	}
}
