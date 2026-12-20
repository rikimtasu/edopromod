package duel

import (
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
		t.Logf("Loaded vanilla .yrpX: players=%v turns=%d packets=%d", rf.Players, rf.TurnCount, len(rf.Packets))
		if len(rf.Packets) == 0 {
			t.Fatalf("expected non-empty packet stream from vanilla replay")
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
