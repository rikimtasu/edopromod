package duel

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReplayRenameProtectsOtherRecordings(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.yrpX"), filepath.Join(dir, "second.yrpX")
	for _, p := range []string{first, second, first + shuffleSuffix, second + shuffleSuffix} {
		if err := os.WriteFile(p, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := RenameReplay(first, "second"); err == nil {
		t.Fatal("rename accepted an existing recording")
	}
	for _, p := range []string{first, second, first + shuffleSuffix, second + shuffleSuffix} {
		if b, err := os.ReadFile(p); err != nil || string(b) != p {
			t.Fatalf("rename changed %s: %v", p, err)
		}
	}
	if _, err := RenameReplay(first, "First"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 4 || entries[0].Name() != "First.yrpX" || entries[1].Name() != "First.yrpX"+shuffleSuffix {
		t.Fatalf("case-only rename did not move both files: %v, %v", entries, err)
	}
}

func TestReplayPruningRemovesCompanionAndPreservesUnicode(t *testing.T) {
	root := t.TempDir()
	name := "Aプレイヤー名前"
	for range 2 {
		path, err := AutoSaveDuelReplayWithFormat(root, name, "Bot", nil, []byte("recording"), nil, "solo", 0, "", "yrpX")
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.ValidString(path) || !strings.Contains(path, name) {
			t.Errorf("autosave split a Unicode player name: %q", path)
		}
		if err := os.WriteFile(path+shuffleSuffix, []byte("companion"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if removed := PruneAutoSavedReplays(root, 1); removed != 1 {
		t.Fatalf("pruned %d, want 1", removed)
	}
	companions, err := filepath.Glob(filepath.Join(ReplayDir(root), "*"+shuffleSuffix))
	if err != nil || len(companions) != 1 {
		t.Fatalf("stale shuffle companion: %v, %v", companions, err)
	}
}

func TestReplayLoadVanillaAndRoundTrip(t *testing.T) {
	// 1. Test reading the real vanilla EDOPro _LastReplay.yrpX on disk if present!
	vanillaPath := filepath.Join("..", "..", "..", "build", "gframe", "replay", "_LastReplay.yrpX")
	if _, err := os.Stat(vanillaPath); err == nil {
		rf, err := LoadYRPX(vanillaPath)
		if err != nil {
			t.Fatalf("LoadYRPX(vanilla _LastReplay.yrpX) failed: %v", err)
		}
		t.Logf("Loaded vanilla .yrpX: players=%v turns=%d packets=%d embeddedDecks=%d", rf.Players, rf.TurnCount, len(rf.Packets), len(rf.Decks))
		if len(rf.Packets) == 0 {
			t.Fatalf("expected non-empty packet stream from vanilla replay")
		}
	}

	// 1b. Test reading legacy .yrp (YRP1) if present
	yrp1Path := filepath.Join("..", "..", "..", "build", "gframe", "replay", "_LastReplay.yrp")
	if _, err := os.Stat(yrp1Path); err == nil {
		rf1, err := LoadReplay(yrp1Path)
		if err != nil {
			t.Fatalf("LoadReplay(vanilla _LastReplay.yrp) failed: %v", err)
		}
		t.Logf("Loaded legacy .yrp (YRP1): players=%v decks=%d responses=%d", rf1.Players, len(rf1.Decks), len(rf1.Responses))
		if !rf1.IsYRP1 || len(rf1.Players) < 2 {
			t.Fatalf("unexpected YRP1 metadata: %+v", rf1)
		}
	}

	// 2. Test writing and re-reading our own .yrpX replay round-trip
	tmp := filepath.Join(t.TempDir(), "test_roundtrip.yrpX")
	pkts := []RawPacket{
		{Type: MsgStart, Data: []byte{0, 0, 0x40, 0x1F, 0, 0, 0x40, 0x1F, 0, 0, 40, 0, 15, 0, 40, 0, 15, 0}},
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: []byte{0x04, 0x00}},
	}
	if err := SaveYRPX(tmp, "Yugi", "Kaiba", pkts); err != nil {
		t.Fatalf("SaveYRPX failed: %v", err)
	}
	got, err := LoadYRPX(tmp)
	if err != nil {
		t.Fatalf("LoadYRPX(roundtrip) failed: %v", err)
	}
	if len(got.Players) < 2 || got.Players[0] != "Yugi" || got.Players[1] != "Kaiba" {
		t.Fatalf("unexpected players: %v", got.Players)
	}
	if got.TurnCount != 1 || len(got.Packets) != 3 {
		t.Fatalf("unexpected replay content: turns=%d packets=%d", got.TurnCount, len(got.Packets))
	}
}

func TestSaveReplayPrefersServerReplayPayload(t *testing.T) {
	root := t.TempDir()
	serverReplayPath := filepath.Join(root, "server.yrpX")
	packets := []RawPacket{{Type: MsgNewTurn, Data: []byte{0}}}
	if err := SaveYRPX(serverReplayPath, "Host", "Guest", packets); err != nil {
		t.Fatal(err)
	}
	serverReplay, err := os.ReadFile(serverReplayPath)
	if err != nil {
		t.Fatal(err)
	}

	session := &Session{
		Root:         root,
		State:        NewDuelState(nil, "Match", "Host", "Guest", 8000),
		Recorded:     []RawPacket{{Type: MsgStart, Data: []byte{1, 2, 3}}},
		ServerReplay: serverReplay,
	}
	dest, err := session.SaveReplay("server_match")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, serverReplay) {
		t.Fatal("saved online replay lost the server's native replay header or payload")
	}
	if _, err := LoadReplay(dest); err != nil {
		t.Fatalf("saved server replay is not readable: %v", err)
	}
}

func TestLoadAndListYRP3DReplay(t *testing.T) {
	root := t.TempDir()
	replayDir := ReplayDir(root)
	if err := os.MkdirAll(replayDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var raw bytes.Buffer
	writeRec := func(msg byte, payload []byte) {
		raw.WriteByte(msg)
		var lenBuf [4]byte
		lenBuf[0] = byte(len(payload))
		lenBuf[1] = byte(len(payload) >> 8)
		lenBuf[2] = byte(len(payload) >> 16)
		lenBuf[3] = byte(len(payload) >> 24)
		raw.Write(lenBuf[:])
		raw.Write(payload)
	}
	writeRec(MsgNewTurn, []byte{0})
	writeRec(MsgNewPhase, []byte{0x04, 0x00})
	writeRec(MsgNewTurn, []byte{1})

	p := filepath.Join(replayDir, "neos_match.yrp3d")
	if err := os.WriteFile(p, raw.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	entries := ListReplays(root)
	if len(entries) != 1 || entries[0].Format != "yrp3d" || entries[0].Name != "neos_match" {
		t.Fatalf("ListReplays = %+v, want single yrp3d entry", entries)
	}

	rf, err := LoadReplay(p)
	if err != nil {
		t.Fatalf("LoadReplay(.yrp3d) failed: %v", err)
	}
	if !rf.IsCompatStream || rf.TurnCount != 2 || len(rf.Packets) != 3 {
		t.Fatalf("unexpected yrp3d parsed state: compat=%v turns=%d packets=%d", rf.IsCompatStream, rf.TurnCount, len(rf.Packets))
	}
}

func TestSaveYRP3DRoundTripAndAutoSaveFormat(t *testing.T) {
	root := t.TempDir()
	packets := []RawPacket{
		{Type: MsgStart, Data: []byte{0, 0x40, 0x1F, 0, 0, 0x40, 0x1F, 0, 0, 40, 0, 15, 0, 40, 0, 15, 0}},
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: []byte{0x04, 0x00}},
		{Type: MsgNewTurn, Data: []byte{1}},
	}
	session := &Session{
		Root:             root,
		State:            NewDuelState(nil, "Neos Test", "Yugi", "Kaiba", 8000),
		Recorded:         packets,
		ReplaySaveFormat: "yrp3d",
	}
	dest, err := session.SaveReplay("neos_saved")
	if err != nil {
		t.Fatalf("SaveReplay(.yrp3d): %v", err)
	}
	if !strings.HasSuffix(dest, ".yrp3d") {
		t.Fatalf("expected .yrp3d suffix, got %q", dest)
	}
	rf, err := LoadReplay(dest)
	if err != nil {
		t.Fatalf("LoadReplay saved .yrp3d: %v", err)
	}
	if !rf.IsCompatStream || rf.TurnCount != 2 || len(rf.Packets) != len(packets) {
		t.Fatalf("unexpected round-trip: compat=%v turns=%d packets=%d", rf.IsCompatStream, rf.TurnCount, len(rf.Packets))
	}

	// Explicit override to .yrpX ignores session default.
	destX, err := session.SaveReplayWithFormat("edopro_override", "yrpX")
	if err != nil {
		t.Fatalf("SaveReplayWithFormat(.yrpX): %v", err)
	}
	if !strings.HasSuffix(destX, ".yrpX") {
		t.Fatalf("expected .yrpX suffix, got %q", destX)
	}

	// Auto-save honors .yrp3d format.
	autoPath, err := AutoSaveDuelReplayWithFormat(root, "P1", "Bot", packets, nil, nil, "solo", 5, "", "yrp3d")
	if err != nil {
		t.Fatalf("AutoSaveDuelReplayWithFormat: %v", err)
	}
	if !strings.HasSuffix(autoPath, ".yrp3d") {
		t.Fatalf("expected auto .yrp3d path, got %q", autoPath)
	}
}

func TestNeosReplayControlsStepPrevSwapViewAndSpeed(t *testing.T) {
	packets := []RawPacket{
		// MsgStart: playerType=0, lp0=8000, lp1=8000, decks=40/15/40/15
		{Type: MsgStart, Data: []byte{0, 0x40, 0x1F, 0, 0, 0x40, 0x1F, 0, 0, 40, 0, 15, 0, 40, 0, 15, 0}},
		{Type: MsgNewTurn, Data: []byte{0}},
		{Type: MsgNewPhase, Data: []byte{0x04, 0x00}},
		{Type: MsgNewTurn, Data: []byte{1}},
		{Type: MsgNewPhase, Data: []byte{0x04, 0x00}},
	}
	rf := &ReplayFile{
		Name:      "ctrl_test",
		Players:   []string{"Alice", "Bob"},
		StartLP:   8000,
		Packets:   packets,
		TurnCount: 2,
	}
	s := &Session{
		Mode:         "replay",
		State:        NewDuelState(nil, "Replay", "Alice", "Bob", 8000),
		ReplayFile:   rf,
		ReplaySpeed:  10,
		ReplayPaused: true,
	}
	// Step forward to Turn 2.
	s.ReplayJumpTo(4)
	if s.ReplayIdx != 4 {
		t.Fatalf("ReplayIdx after JumpTo(4) = %d, want 4", s.ReplayIdx)
	}
	if s.State.LocalPlayer != 0 {
		t.Fatalf("initial LocalPlayer = %d, want 0", s.State.LocalPlayer)
	}

	// Step backward 1 meaningful event (neos-ts StepBackward).
	s.ReplayStepPrev()
	if s.ReplayIdx >= 4 || s.ReplayIdx <= 0 {
		t.Fatalf("ReplayIdx after ReplayStepPrev = %d, want between 1 and 3", s.ReplayIdx)
	}
	prevIdx := s.ReplayIdx

	// Swap perspective (neos-ts SwapOutlined) preserves ReplayIdx and flips LocalPlayer.
	if swapped := s.ReplaySwapView(); !swapped {
		t.Fatal("expected ReplaySwapView to return true")
	}
	if s.ReplayIdx != prevIdx {
		t.Fatalf("ReplayIdx after SwapView = %d, want %d", s.ReplayIdx, prevIdx)
	}
	if s.State.LocalPlayer != 1 {
		t.Fatalf("LocalPlayer after SwapView = %d, want 1", s.State.LocalPlayer)
	}

	// 1.5x speed accepted cleanly.
	s.ReplaySetSpeed(15)
	if s.ReplaySpeed != 15 {
		t.Fatalf("ReplaySpeed = %d, want 15", s.ReplaySpeed)
	}

	// Jumping to the end sets ReplayEnded().
	s.ReplayJumpTo(len(packets))
	if !s.ReplayEnded() {
		t.Fatal("expected ReplayEnded() == true at end of packet stream")
	}
}
