package duel

import (
	"encoding/binary"
	"testing"
)

func TestComputeBotResponseSelectCardCompatModes(t *testing.T) {
	basePrompt := Prompt{
		Kind: PromptSelectCard,
		Min:  2,
		Max:  2,
		Cards: []CardChoice{
			{Index: 0, Code: 1001},
			{Index: 1, Code: 1002},
			{Index: 2, Code: 1003},
		},
	}

	// EDOPro 32-bit response format: [type=0:u32][count=2:u32][idx0:u32][idx1:u32] = 16 bytes
	stEDO := &DuelState{CompatMode: false, ActivePrompt: basePrompt}
	respEDO := computeBotResponse(stEDO, 0)
	if len(respEDO) != 16 {
		t.Fatalf("expected 16-byte EDOPro select card response, got %d bytes", len(respEDO))
	}
	if got := binary.LittleEndian.Uint32(respEDO[4:8]); got != 2 {
		t.Fatalf("expected count=2 in EDOPro response, got %d", got)
	}

	// SrvPro / YGOPro 8-bit compat response format: [count=2:u8][idx0:u8][idx1:u8] = 3 bytes
	stSrv := &DuelState{CompatMode: true, ActivePrompt: basePrompt}
	respSrv := computeBotResponse(stSrv, 0)
	if len(respSrv) != 3 {
		t.Fatalf("expected 3-byte SrvPro compat select card response, got %d bytes", len(respSrv))
	}
	if respSrv[0] != 2 || respSrv[1] != 0 || respSrv[2] != 1 {
		t.Fatalf("unexpected SrvPro compat response bytes: %v", respSrv)
	}
}

func TestSessionAutoPilotToggle(t *testing.T) {
	// Online session supports AutoPilot toggling
	online := &Session{
		Mode:  "online",
		State: NewDuelState(nil, "Online Test", "Player", "Opponent", 8000),
	}
	if online.IsAutoPilot() {
		t.Fatal("expected AutoPilot off by default")
	}
	if !online.SetAutoPilot(true) || !online.IsAutoPilot() || !online.State.AutoPilot {
		t.Fatal("expected SetAutoPilot(true) to enable AutoPilot in online mode")
	}
	if online.SetAutoPilot(false) || online.IsAutoPilot() || online.State.AutoPilot {
		t.Fatal("expected SetAutoPilot(false) to disable AutoPilot in online mode")
	}

	// Replay session does not allow AutoPilot
	replay := &Session{
		Mode:  "replay",
		State: NewDuelState(nil, "Replay", "P1", "P2", 8000),
	}
	if replay.SetAutoPilot(true) || replay.IsAutoPilot() {
		t.Fatal("expected replay mode to reject AutoPilot")
	}
}
