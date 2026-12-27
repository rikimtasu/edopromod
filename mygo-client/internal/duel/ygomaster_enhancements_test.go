package duel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestMillenniumEyeRevealsOpponentFieldAndHandOfflineOnly(t *testing.T) {
	st := NewDuelState(nil, "Solo Practice", "Alice", "Bot", 8000)
	st.IsOnline = false
	st.PeekOpponentHand = false

	// With Millennium Eye OFF, opponent hand and face-down field cards are hidden.
	if st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) {
		t.Fatal("expected opponent hand hidden when Millennium Eye is OFF")
	}
	if st.IsCardVisibleToLocal(1, LocMZone, 0, PosFaceDownDefense) {
		t.Fatal("expected opponent face-down monster hidden when Millennium Eye is OFF")
	}
	if st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("expected opponent face-down backrow hidden when Millennium Eye is OFF")
	}

	// With Millennium Eye ON in local Solo/Hand Test, opponent hand + face-down Set cards are visible,
	// while Main Deck remains hidden.
	st.PeekOpponentHand = true
	if !st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) {
		t.Fatal("expected opponent hand visible when Millennium Eye is ON")
	}
	if !st.IsCardVisibleToLocal(1, LocMZone, 0, PosFaceDownDefense) {
		t.Fatal("expected opponent face-down monster visible when Millennium Eye is ON")
	}
	if !st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("expected opponent face-down backrow visible when Millennium Eye is ON")
	}
	if !st.IsCardVisibleToLocal(1, LocRemoved, 0, PosFaceDown) {
		t.Fatal("expected opponent face-down banished card visible when Millennium Eye is ON")
	}
	if st.IsCardVisibleToLocal(1, LocDeck, 0, PosFaceDown) {
		t.Fatal("expected opponent Main Deck to remain hidden even with Millennium Eye ON")
	}

	// In Online PvP mode, Millennium Eye must NEVER reveal opponent hidden cards.
	st.IsOnline = true
	if st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) {
		t.Fatal("online mode must never reveal opponent hand via PeekOpponentHand")
	}
	if st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("online mode must never reveal opponent face-down S/T via PeekOpponentHand")
	}
}

func TestReplayVisibilityPOVFogOfWar(t *testing.T) {
	rf := &ReplayFile{
		Name: "POVTest",
		Packets: []RawPacket{
			{Type: MsgNewTurn, Data: []byte{0}},
			{Type: MsgNewPhase, Data: []byte{0x04, 0x00}},
		},
	}
	st := rf.newState(nil, "Replay POV", "P1", "P2")
	sess := &Session{
		Mode:       "replay",
		ReplayFile: rf,
		State:      st,
	}

	// Default ReplayVisAll reveals both players' hands and face-down cards.
	if sess.ReplayVisibility() != ReplayVisAll {
		t.Fatalf("expected default ReplayVisAll, got %d", sess.ReplayVisibility())
	}
	if !st.IsCardVisibleToLocal(0, LocHand, 0, PosFaceDownAttack) || !st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) {
		t.Fatal("ReplayVisAll must show both hands")
	}
	if !st.IsCardVisibleToLocal(0, LocSZone, 0, PosFaceDown) || !st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("ReplayVisAll must show both players' face-down cards")
	}

	// P1 POV: P1 hidden cards visible, P2 hidden cards masked, P2 public cards still visible.
	sess.SetReplayVisibility(ReplayVisP1)
	if !st.IsCardVisibleToLocal(0, LocHand, 0, PosFaceDownAttack) || !st.IsCardVisibleToLocal(0, LocSZone, 0, PosFaceDown) {
		t.Fatal("ReplayVisP1 must show P1 hand and Set cards")
	}
	if st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) || st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("ReplayVisP1 must hide P2 hand and Set cards")
	}
	if !st.IsCardVisibleToLocal(1, LocMZone, 0, PosFaceUpAttack) || !st.IsCardVisibleToLocal(1, LocGrave, 0, PosFaceUp) {
		t.Fatal("ReplayVisP1 must keep P2 face-up and GY cards visible")
	}

	// P2 POV: P2 hidden cards visible, P1 hidden cards masked, P1 public cards still visible.
	sess.SetReplayVisibility(ReplayVisP2)
	if !st.IsCardVisibleToLocal(1, LocHand, 0, PosFaceDownAttack) || !st.IsCardVisibleToLocal(1, LocSZone, 0, PosFaceDown) {
		t.Fatal("ReplayVisP2 must show P2 hand and Set cards")
	}
	if st.IsCardVisibleToLocal(0, LocHand, 0, PosFaceDownAttack) || st.IsCardVisibleToLocal(0, LocSZone, 0, PosFaceDown) {
		t.Fatal("ReplayVisP2 must hide P1 hand and Set cards")
	}
	if !st.IsCardVisibleToLocal(0, LocMZone, 0, PosFaceUpAttack) || !st.IsCardVisibleToLocal(0, LocGrave, 0, PosFaceUp) {
		t.Fatal("ReplayVisP2 must keep P1 face-up and GY cards visible")
	}

	// ReplayRestart and ReplayJumpTo must preserve the selected POV.
	sess.ReplayRestart()
	if sess.ReplayVisibility() != ReplayVisP2 {
		t.Fatalf("ReplayRestart reset ReplayVisibility to %d, want ReplayVisP2", sess.ReplayVisibility())
	}
	sess.ReplayJumpTo(0)
	if sess.ReplayVisibility() != ReplayVisP2 {
		t.Fatalf("ReplayJumpTo reset ReplayVisibility to %d, want ReplayVisP2", sess.ReplayVisibility())
	}
}

func TestAutoSaveDuelReplayRollingAndStarProtectedPruning(t *testing.T) {
	root := t.TempDir()
	rdir := ReplayDir(root)
	if err := os.MkdirAll(rdir, 0o755); err != nil {
		t.Fatalf("mkdir replay dir: %v", err)
	}

	// Create a user-renamed replay that must NEVER be pruned.
	customPath := filepath.Join(rdir, "MyFavoriteMatch.yrpX")
	pkts := []RawPacket{{Type: MsgNewTurn, Data: []byte{0}}, {Type: MsgWin, Data: []byte{0, 1}}}
	if err := SaveYRPX(customPath, "Alice", "Bob", pkts); err != nil {
		t.Fatalf("SaveYRPX custom: %v", err)
	}

	// Save 4 rolling auto-saved replays with distinct mtimes; star the oldest one.
	var saved []string
	baseTime := time.Now().Add(-10 * time.Minute)
	for i := 0; i < 4; i++ {
		p, err := AutoSaveDuelReplay(root, "Alice", "Bot", pkts, nil, nil, "online", 0, "")
		if err != nil {
			t.Fatalf("AutoSaveDuelReplay[%d]: %v", i, err)
		}
		if !strings.HasPrefix(filepath.Base(p), AutoSaveReplayPrefix) {
			t.Fatalf("expected auto_ prefix, got %s", filepath.Base(p))
		}
		mt := baseTime.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, mt, mt)
		saved = append(saved, p)
	}

	// Star the oldest rolling replay so it is protected from pruning.
	meta := data.LoadReplayMeta(root)
	meta.ToggleStar(saved[0])
	if err := data.SaveReplayMeta(root, meta); err != nil {
		t.Fatalf("SaveReplayMeta: %v", err)
	}

	// Save a 5th rolling replay with maxAutoKeep=2; saved[1] and saved[2] should be pruned,
	// while saved[0] (starred), saved[3], saved[4], _LastReplay.yrpX, and MyFavoriteMatch.yrpX stay.
	p5, err := AutoSaveDuelReplay(root, "Alice", "Bot", pkts, nil, nil, "online", 2, "")
	if err != nil {
		t.Fatalf("AutoSaveDuelReplay[4]: %v", err)
	}

	mustExist := []string{
		filepath.Join(rdir, "_LastReplay.yrpX"),
		customPath,
		saved[0], // starred protection
		saved[3], // newest unstarred #2
		p5,       // newest unstarred #1
	}
	for _, p := range mustExist {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected replay to be preserved: %s (%v)", filepath.Base(p), err)
		}
	}
	for _, pruned := range []string{saved[1], saved[2]} {
		if _, err := os.Stat(pruned); !os.IsNotExist(err) {
			t.Errorf("expected old unstarred auto replay to be pruned: %s", filepath.Base(pruned))
		}
	}

	// Updating an existing auto path in place (e.g. when STOCNewReplay arrives right after MsgWin)
	// must overwrite that exact file without creating an extra rolling file.
	srvPayload := []byte("official-server-replay-payload")
	updated, err := AutoSaveDuelReplay(root, "Alice", "Bot", pkts, srvPayload, nil, "online", 2, p5)
	if err != nil {
		t.Fatalf("AutoSaveDuelReplay update-in-place: %v", err)
	}
	if updated != p5 {
		t.Fatalf("expected in-place update to return %s, got %s", p5, updated)
	}
	gotBytes, err := os.ReadFile(p5)
	if err != nil || string(gotBytes) != string(srvPayload) {
		t.Fatalf("expected updated rolling replay to contain server payload, got %q (err=%v)", string(gotBytes), err)
	}
}

func TestSoloDealtDealAndConfigRetentionRoundTrip(t *testing.T) {
	pDeck := &data.Deck{Name: "P1", Main: []uint32{1, 2, 3, 4, 5, 6}}
	bDeck := &data.Deck{Name: "Bot", Main: []uint32{10, 20, 30, 40, 50, 60}}
	sess := &Session{
		Mode:            "solo",
		dealtPlayer:     pDeck,
		dealtBot:        bDeck,
		dealtPlayerTeam: 1,
		dealtStartHand:  6,
	}
	gotP, gotB, goFirst, sh, ok := sess.SoloDealtDeal()
	if !ok {
		t.Fatal("expected SoloDealtDeal ok=true for solo session")
	}
	if goFirst != "second" || sh != 6 {
		t.Fatalf("got goFirst=%q startHand=%d, want second / 6", goFirst, sh)
	}
	// Verify returned decks are defensive clones.
	gotP.Main[0] = 999
	if sess.dealtPlayer.Main[0] != 1 {
		t.Fatal("SoloDealtDeal did not clone player deck")
	}
	if len(gotB.Main) != len(bDeck.Main) {
		t.Fatalf("unexpected bot deck len %d", len(gotB.Main))
	}

	// Non-solo session should report ok=false.
	onlineSess := &Session{Mode: "online", dealtPlayer: pDeck, dealtBot: bDeck}
	if _, _, _, _, ok := onlineSess.SoloDealtDeal(); ok {
		t.Fatal("expected SoloDealtDeal ok=false for online mode")
	}

	// Verify SystemConfig.AutoSaveReplayLimit defaults and round-trips cleanly.
	cfgDir := t.TempDir()
	cfg := data.LoadSystemConfig(cfgDir)
	if cfg.AutoSaveReplayLimit != 50 {
		t.Fatalf("default AutoSaveReplayLimit = %d, want 50", cfg.AutoSaveReplayLimit)
	}
	cfg.AutoSaveReplayLimit = 100
	if err := cfg.Save(); err != nil {
		t.Fatalf("cfg.Save: %v", err)
	}
	reloaded := data.LoadSystemConfig(cfgDir)
	if reloaded.AutoSaveReplayLimit != 100 {
		t.Fatalf("reloaded AutoSaveReplayLimit = %d, want 100", reloaded.AutoSaveReplayLimit)
	}
	cfg.AutoSaveReplayLimit = 0 // Unlimited
	if err := cfg.Save(); err != nil {
		t.Fatalf("cfg.Save unlimited: %v", err)
	}
	reloaded = data.LoadSystemConfig(cfgDir)
	if reloaded.AutoSaveReplayLimit != 0 {
		t.Fatalf("reloaded unlimited AutoSaveReplayLimit = %d, want 0", reloaded.AutoSaveReplayLimit)
	}
}
