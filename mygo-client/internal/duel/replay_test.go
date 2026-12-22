package duel

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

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
