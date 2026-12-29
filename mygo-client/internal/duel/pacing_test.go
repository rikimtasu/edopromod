//go:build windows

package duel

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestPacketActionDelayClassification(t *testing.T) {
	st := NewDuelState(nil, "Pace Test", "Player", "Bot", 8000)
	st.LocalPlayer = 0
	st.Turn = 0
	st.TurnPlayer = 0
	st.Phase = PhaseMain1

	// Turn 0 opening setup must never sleep.
	if d := packetActionDelay(RawPacket{Type: MsgDraw}, nil, st); d != 0 {
		t.Fatalf("expected 0 delay on Turn 0 draw, got %v", d)
	}

	st.Turn = 2
	st.TurnPlayer = 1 // Opponent turn gets gentle extra readability

	for _, tc := range []struct {
		name     string
		pkt      RawPacket
		next     *RawPacket
		vis      VisualEventKind
		revealed []uint32
		minDelay time.Duration
	}{
		{"NewTurn", RawPacket{Type: MsgNewTurn}, nil, 0, nil, 800 * time.Millisecond},
		{"NewPhaseM1", RawPacket{Type: MsgNewPhase}, nil, 0, nil, 500 * time.Millisecond},
		{"Summoning", RawPacket{Type: MsgSummoning}, nil, VisualSummon, nil, 900 * time.Millisecond},
		{"SpSummoning", RawPacket{Type: MsgSpSummoning}, nil, VisualSpSummon, nil, 900 * time.Millisecond},
		{"Chaining", RawPacket{Type: MsgChaining}, nil, VisualChain, nil, 800 * time.Millisecond},
		{"ChainSolving", RawPacket{Type: MsgChainSolving}, nil, 0, nil, 700 * time.Millisecond},
		{"ChainNegated", RawPacket{Type: MsgChainNegated}, nil, 0, nil, 800 * time.Millisecond},
		{"Attack", RawPacket{Type: MsgAttack}, nil, VisualAttack, nil, 950 * time.Millisecond},
		{"Battle", RawPacket{Type: MsgBattle}, nil, VisualBattle, nil, 800 * time.Millisecond},
		{"Damage", RawPacket{Type: MsgDamage}, nil, VisualDamage, nil, 800 * time.Millisecond},
		{"Set", RawPacket{Type: MsgSet}, nil, 0, nil, 550 * time.Millisecond},
		{"Draw", RawPacket{Type: MsgDraw}, nil, VisualDraw, nil, 500 * time.Millisecond},
		{"MoveDestroy", RawPacket{Type: MsgMove}, nil, VisualDestroy, nil, 750 * time.Millisecond},
		{"MoveNormal", RawPacket{Type: MsgMove}, nil, VisualMove, nil, 500 * time.Millisecond},
		{"ConfirmVisible", RawPacket{Type: MsgConfirmCards}, nil, 0, []uint32{89631139}, 1000 * time.Millisecond},
	} {
		st.LastVisual = tc.vis
		st.RevealedCards = tc.revealed
		d := packetActionDelay(tc.pkt, tc.next, st)
		if d < tc.minDelay {
			t.Errorf("%s: expected delay >= %v, got %v", tc.name, tc.minDelay, d)
		}
	}

	// Pre-summon MsgMove immediately followed by MsgSummoning uses shorter seamless slide beat.
	st.LastVisual = VisualMove
	st.RevealedCards = nil
	dPre := packetActionDelay(RawPacket{Type: MsgMove}, &RawPacket{Type: MsgSummoning}, st)
	dNorm := packetActionDelay(RawPacket{Type: MsgMove}, nil, st)
	if dPre <= 0 || dPre >= dNorm {
		t.Errorf("expected pre-summon MsgMove (%v) to be positive and shorter than standalone MsgMove (%v)", dPre, dNorm)
	}

	// ConfirmCards with no visible revealed cards must not delay.
	st.RevealedCards = nil
	if d := packetActionDelay(RawPacket{Type: MsgConfirmCards}, nil, st); d != 0 {
		t.Errorf("expected 0 delay for non-visible MsgConfirmCards, got %v", d)
	}

	// PaceScaleForMode ordering: slow > normal > fast > turbo > 0.
	if !(PaceScaleForMode(DuelPaceSlow) > PaceScaleForMode(DuelPaceNormal) &&
		PaceScaleForMode(DuelPaceNormal) > PaceScaleForMode(DuelPaceFast) &&
		PaceScaleForMode(DuelPaceFast) > PaceScaleForMode(DuelPaceTurbo) &&
		PaceScaleForMode(DuelPaceTurbo) > 0) {
		t.Errorf("invalid PaceScaleForMode ordering: slow=%v normal=%v fast=%v turbo=%v",
			PaceScaleForMode(DuelPaceSlow), PaceScaleForMode(DuelPaceNormal), PaceScaleForMode(DuelPaceFast), PaceScaleForMode(DuelPaceTurbo))
	}
}

func TestStepByStepTurnPacingAndInstantClose(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skip("build/gframe/ocgcore64.dll not present in environment")
	}
	deckPath := filepath.Join(data.DeckDir(root), "[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk")
	deck, err := data.LoadDeck(deckPath)
	if err != nil || deck == nil || len(deck.Main) < 40 {
		t.Skip("starter deck not present")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatalf("LoadCardDB: %v", err)
	}
	WarmOCGCore(root)

	// 1. Even with PaceScale = 1.0, Turn 1 opening hand startup must stay instant (< 350ms).
	var updates atomic.Int32
	t0 := time.Now()
	sess, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:           "Paced Solo",
		PlayerName:      "Player",
		PlayerDeck:      deck,
		BotDeck:         deck,
		Format:          "ocg",
		StartLP:         8000,
		GoFirstMode:     "first",
		NoShuffle:       true,
		BotEngine:       "builtin",
		AsyncPump:       true,
		PaceScale:       1.0,
		DisableAutoSave: true,
	}, func() {
		updates.Add(1)
	})
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions: %v", err)
	}
	bootElapsed := time.Since(t0)
	if bootElapsed > 400*time.Millisecond {
		sess.Close()
		t.Fatalf("expected instant Turn-1 startup with PaceScale=1.0, took %v", bootElapsed)
	}
	if sess.State.Turn != 1 || sess.State.ActivePrompt.Kind != PromptIdleCmd {
		sess.Close()
		t.Fatalf("expected Turn 1 PromptIdleCmd, got Turn=%d Prompt=%v", sess.State.Turn, sess.State.ActivePrompt.Kind)
	}

	// 2. Switch to a brisk test scale (0.12) and pass Turn 1 -> Opponent takes Turn 2 step-by-step!
	sess.SetPaceScale(0.12)
	updates.Store(0)
	turnStart := time.Now()
	sess.SendInt(7) // End Phase -> Bot Turn 2 -> Player Turn 3

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !sess.IsPumping() && sess.State.Turn >= 3 && sess.State.ActivePrompt.Kind != PromptNone {
			break
		}
		if !sess.IsPumping() && sess.State.Winner >= 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	turnElapsed := time.Since(turnStart)
	gotUpdates := updates.Load()
	t.Logf("Paced Bot Turn 2 (scale=0.12): elapsed=%v, intermediate onChange callbacks=%d, final Turn=%d, prompt=%v, pumping=%v",
		turnElapsed, gotUpdates, sess.State.Turn, sess.State.ActivePrompt.Kind, sess.IsPumping())
	if len(sess.State.Log) > 0 {
		start := len(sess.State.Log) - 12
		if start < 0 {
			start = 0
		}
		for _, ln := range sess.State.Log[start:] {
			t.Logf("  LOG: %s", ln)
		}
	}

	if gotUpdates < 5 {
		sess.Close()
		t.Fatalf("expected >= 5 intermediate step-by-step UI updates during bot turn, got %d", gotUpdates)
	}
	if turnElapsed < 250*time.Millisecond {
		sess.Close()
		t.Fatalf("bot turn completed too quickly (%v) despite step-by-step pacing", turnElapsed)
	}
	if sess.State.Turn < 3 && sess.State.Winner < 0 {
		sess.Close()
		t.Fatalf("expected bot Turn 2 to finish cleanly and reach Turn 3 (or end duel), got Turn=%d Prompt=%v",
			sess.State.Turn, sess.State.ActivePrompt.Kind)
	}
	sess.Close()

	// 3. Verify Close() cancels an in-flight slow pacing sleep immediately (< 200ms).
	sess2, err := StartLocalSoloWithOptions(root, db, nil, SoloOptions{
		Title:           "Cancel Check",
		PlayerName:      "Player",
		PlayerDeck:      deck,
		BotDeck:         deck,
		Format:          "ocg",
		StartLP:         8000,
		GoFirstMode:     "first",
		NoShuffle:       true,
		BotEngine:       "builtin",
		AsyncPump:       true,
		PaceScale:       5.0, // multi-second delays per packet
		DisableAutoSave: true,
	}, nil)
	if err != nil {
		t.Fatalf("StartLocalSoloWithOptions(2): %v", err)
	}
	sess2.SendInt(7) // Start slow paced bot turn in background
	time.Sleep(80 * time.Millisecond)

	closeStart := time.Now()
	sess2.Close()
	// Wait briefly for pumpLocal goroutine to observe stopCh and clear pumping.
	for time.Now().Sub(closeStart) < 500*time.Millisecond && sess2.IsPumping() {
		time.Sleep(10 * time.Millisecond)
	}
	closeElapsed := time.Since(closeStart)
	if sess2.IsPumping() || closeElapsed > 250*time.Millisecond {
		t.Fatalf("expected Close() to cancel paced turn immediately (<250ms), took %v (stillPumping=%v)", closeElapsed, sess2.IsPumping())
	}
}
