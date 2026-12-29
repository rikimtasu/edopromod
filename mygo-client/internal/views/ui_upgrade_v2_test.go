package views

import (
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	"github.com/egoist/mygo/ui"
)

func TestCombatMathPreviewBadgeOutcomes(t *testing.T) {
	att := &duel.FieldCard{ATK: 3000, Pos: duel.PosFaceUpAttack}

	txt, col := formatBattlePreviewBadge(att, &duel.FieldCard{ATK: 1500, Pos: duel.PosFaceUpAttack}, 1500)
	if !strings.Contains(txt, "LETHAL") || col != theme.StatusEmerald {
		t.Fatalf("expected LETHAL emerald badge, got %q", txt)
	}

	txt, col = formatBattlePreviewBadge(att, &duel.FieldCard{ATK: 1800, Pos: duel.PosFaceUpAttack}, 8000)
	if !strings.Contains(txt, "WIN") || !strings.Contains(txt, "-1200") || col != theme.StatusEmerald {
		t.Fatalf("expected WIN -1200 badge, got %q", txt)
	}

	txt, col = formatBattlePreviewBadge(att, &duel.FieldCard{DEF: 2500, Pos: duel.PosFaceUpDefense}, 8000)
	if !strings.Contains(txt, "CLEAR") || col != theme.DuelCyan {
		t.Fatalf("expected CLEAR DEF cyan badge, got %q", txt)
	}

	txt, col = formatBattlePreviewBadge(att, &duel.FieldCard{ATK: 3000, Pos: duel.PosFaceUpAttack}, 8000)
	if !strings.Contains(txt, "CRASH") || col != theme.CatPeach {
		t.Fatalf("expected CRASH badge, got %q", txt)
	}

	txt, col = formatBattlePreviewBadge(att, &duel.FieldCard{ATK: 3500, Pos: duel.PosFaceUpAttack}, 8000)
	if !strings.Contains(txt, "LOSE") || !strings.Contains(txt, "-500") || col != theme.DuelCrimson {
		t.Fatalf("expected LOSE -500 crimson badge, got %q", txt)
	}

	txt, _ = formatBattlePreviewBadge(att, &duel.FieldCard{DEF: 5000, Pos: duel.PosFaceDownDefense}, 8000)
	if !strings.Contains(txt, "SET") || strings.Contains(txt, "5000") {
		t.Fatalf("expected face-down SET badge without leaking hidden DEF, got %q", txt)
	}
}

func TestChainStackHUDRendersLIFOAndClickInspects(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			1001: {ID: 1001, Name: "Starter Spell", Type: data.TypeSpell},
			1002: {ID: 1002, Name: "Ash Blossom", Type: data.TypeMonster | data.TypeEffect},
			1003: {ID: 1003, Name: "Called by the Grave", Type: data.TypeSpell | data.TypeQuickPlay},
		},
	}
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	app.DB = db
	dc := AttachDuelController(app)
	st := duel.NewDuelState(db, "ChainTest", "You", "Bot", 8000)
	st.ChainStack = []duel.ChainLink{
		{LinkNo: 1, Code: 1001, Con: 0, Loc: duel.LocSZone, Seq: 0},
		{LinkNo: 2, Code: 1002, Con: 1, Loc: duel.LocHand, Seq: 0, Negated: true},
		{LinkNo: 3, Code: 1003, Con: 0, Loc: duel.LocSZone, Seq: 1, Solving: true},
	}
	dc.Session = &duel.Session{Mode: "solo", State: st}

	tr := ui.NewTester(func() {
		ui.Box().Style().Children(func() {
			dc.renderChainStackHUD(st)
		})
	}, 1280, 720)
	defer tr.Close()
	tr.Frame()

	for _, want := range []string{"CHAIN STACK (3)", "CL3", "CL2", "CL1", "Called by the Grave", "SOLVING", "NEGATED"} {
		if !tr.HasExactText(want) {
			t.Fatalf("expected %q in Chain Stack HUD", want)
		}
	}

	// Click CL2 ("Ash Blossom") and verify it selects the card for inspection.
	if err := tr.Click("Ash Blossom"); err != nil {
		t.Fatalf("failed clicking Ash Blossom in Chain Stack HUD: %v", err)
	}
	if sel := dc.SelectedCard.Get(); sel == nil || sel.Code != 1002 {
		t.Fatalf("expected clicking CL2 to select card 1002, got %+v", sel)
	}
}

func TestArenaStatusStripAndOnlineNetStallHUD(t *testing.T) {
	app := NewApp(t.TempDir(), nil)
	app.Art.SetAllowNetwork(false)
	dc := AttachDuelController(app)
	dc.ChainHoldBadge.Set("HOLD: FORCE")

	st := duel.NewDuelState(nil, "StatusTest", "You", "Bot", 8000)
	st.IsOnline = true
	st.NetRTTMs = 45
	st.NetJitterMs = 6
	st.NetTransport = "WSS"
	st.BotThinking = true
	st.BotThinkLabel = "EDOPBot is thinking..."
	st.BotLastMs = 42
	st.ActiveTurnLocks = []duel.TurnLock{{Label: "DARK Lock"}}
	dc.Session = &duel.Session{Mode: "online", State: st}

	tr := ui.NewTester(func() {
		ui.Column().Children(func() {
			dc.renderArenaStatusStrip(st, false)
			dc.renderOnlineNetHUD(st, false)
		})
	}, 1280, 720)
	defer tr.Close()
	tr.Frame()

	for _, want := range []string{"EDOPBot is thinking... (42ms)", "HOLD: FORCE", "🔒 DARK Lock", "WSS 45ms ±6"} {
		if !tr.HasExactText(want) {
			t.Fatalf("expected %q in HUD", want)
		}
	}

	// Switch to stalled state and verify stalled badge appears.
	st.NetStalled = true
	st.NetStallSec = 14
	tr2 := ui.NewTester(func() {
		dc.renderOnlineNetHUD(st, false)
	}, 400, 100)
	defer tr2.Close()
	tr2.Frame()
	if !tr2.HasExactText("Stalled 14s · Rejoin") {
		t.Fatal("expected Stalled 14s · Rejoin badge when NetStalled is true")
	}
}

func TestRepeatedToastGetsFullDisplayTime(t *testing.T) {
	a := NewApp(t.TempDir(), nil)
	tr := ui.NewTester(a.renderToast, 480, 240)
	defer tr.Close()
	tr.Frame()
	a.ShowToast("Saved")
	tr.Frame()
	tr.Advance(2 * time.Second)
	a.ShowToast("Saved")
	tr.Frame()
	tr.Advance(2 * time.Second)
	if !tr.HasExactText("Saved") {
		t.Fatal("the first toast's timeout dismissed the second toast")
	}
	tr.Advance(1100 * time.Millisecond)
	if a.ToastMsg.Get() != "" || tr.HasExactText("Saved") {
		t.Fatal("toast did not expire after three seconds on the UI clock")
	}
}

func TestToastSemanticColors(t *testing.T) {
	if got := toastSemanticColor("Connection failed: timeout"); got != theme.DuelCrimson {
		t.Fatalf("expected crimson for error toast, got %v", got)
	}
	if got := toastSemanticColor("Replay saved!"); got != theme.StatusEmerald {
		t.Fatalf("expected emerald for saved toast, got %v", got)
	}
	if got := toastSemanticColor("Switched to Deck Studio"); got != theme.ColorAccent {
		t.Fatalf("expected gold for neutral toast, got %v", got)
	}
}
