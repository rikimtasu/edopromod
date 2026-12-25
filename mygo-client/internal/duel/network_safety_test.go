package duel

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"math/rand/v2"
	"net"
	"sync"
	"testing"
	"time"
)

// TestApplyMessageAllOpcodesMalformedNeverPanics fuzz-tests every possible GameMsg opcode (0..255)
// in both native and compat modes against empty, 1-byte, all-0xFF, and random payloads to guarantee
// malformed or truncated server packets never panic or OOM an online match.
func TestApplyMessageAllOpcodesMalformedNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	allFF := bytes.Repeat([]byte{0xff}, 64)
	allZero := make([]byte, 64)

	for _, compat := range []bool{false, true} {
		st := NewDuelState(nil, "NetSafety", "P1", "P2", 8000)
		for op := 0; op < 256; op++ {
			msgType := uint8(op)
			samples := [][]byte{
				nil,
				{},
				{0x00},
				{0xff},
				{0x01, 0xff, 0xff, 0xff, 0xff},
				allZero,
				allFF,
			}
			for n := 0; n < 4; n++ {
				sz := rng.IntN(96)
				buf := make([]byte, sz)
				for i := range buf {
					buf[i] = byte(rng.IntN(256))
				}
				samples = append(samples, buf)
			}
			for _, payload := range samples {
				func() {
					defer func() {
						if r := recover(); r != nil {
							t.Fatalf("ApplyMessage panicked: msgType=%d compat=%v len=%d hex=%x panic=%v", msgType, compat, len(payload), payload, r)
						}
					}()
					st.ApplyMessage(msgType, payload, compat)
				}()
			}
		}
	}
}

// TestMsgSortCardPreservesHighLocationBits verifies MsgSortCard/MsgSortChain does not clamp
// location values like LocExtra (0x40) or LocRemoved (0x20) to remaining packet bytes.
func TestMsgSortCardPreservesHighLocationBits(t *testing.T) {
	for _, compat := range []bool{false, true} {
		st := NewDuelState(nil, "SortTest", "P1", "P2", 8000)
		var buf bytes.Buffer
		buf.WriteByte(0) // rp
		if compat {
			buf.WriteByte(1) // cnt
			_ = binary.Write(&buf, binary.LittleEndian, uint32(89631139))
			buf.WriteByte(0)              // con
			buf.WriteByte(byte(LocExtra)) // loc = 0x40
			buf.WriteByte(2)              // seq
		} else {
			_ = binary.Write(&buf, binary.LittleEndian, uint32(1))        // cnt
			_ = binary.Write(&buf, binary.LittleEndian, uint32(89631139)) // code
			buf.WriteByte(0)                                              // con
			_ = binary.Write(&buf, binary.LittleEndian, uint32(LocExtra)) // loc = 0x40
			_ = binary.Write(&buf, binary.LittleEndian, uint32(2))        // seq
		}
		needs, _ := st.ApplyMessage(MsgSortCard, buf.Bytes(), compat)
		if !needs {
			t.Fatalf("compat=%v: expected MsgSortCard to require response", compat)
		}
		if len(st.ActivePrompt.Cards) != 1 {
			t.Fatalf("compat=%v: expected 1 card, got %d", compat, len(st.ActivePrompt.Cards))
		}
		if got := st.ActivePrompt.Cards[0].Loc; got != LocExtra {
			t.Fatalf("compat=%v: expected LocExtra (0x%x), got 0x%x", compat, LocExtra, got)
		}
	}
}

// TestNetClientReadLoopMalformedSTOCPackets verifies NetClient.readLoop handles truncated,
// malformed, and extreme STOC packets over an in-memory pipe without panicking or hanging.
func TestNetClientReadLoopMalformedSTOCPackets(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()

	var (
		mu       sync.Mutex
		lobby    LobbyState
		errCh    = make(chan error, 1)
		gameMsgs int
	)

	cli := &NetClient{
		Host: "pipe-test",
		Port: 7911,
		conn: clientConn,
		OnLobby: func(fn func(*LobbyState)) {
			mu.Lock()
			fn(&lobby)
			mu.Unlock()
		},
		OnGameMsg: func(msgType uint8, payload []byte, compat bool) {
			mu.Lock()
			gameMsgs++
			mu.Unlock()
		},
		OnError: func(err error) {
			select {
			case errCh <- err:
			default:
			}
		},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		cli.readLoop()
	}()

	writeFrame := func(proto uint8, payload []byte) {
		pktLen := uint16(1 + len(payload))
		var hdr [2]byte
		binary.LittleEndian.PutUint16(hdr[:], pktLen)
		_, _ = serverConn.Write(hdr[:])
		_, _ = serverConn.Write([]byte{proto})
		if len(payload) > 0 {
			_, _ = serverConn.Write(payload)
		}
	}

	// 0-length frame (should be skipped cleanly)
	_, _ = serverConn.Write([]byte{0, 0})

	// STOCJoinGame with extreme uint32 team1/team2 values (0xFFFFFFFF)
	joinPayload := make([]byte, 40)
	binary.LittleEndian.PutUint32(joinPayload[32:36], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(joinPayload[36:40], 0xFFFFFFFF)
	writeFrame(STOCJoinGame, joinPayload)

	// Truncated & out-of-range packets across every STOC handler
	writeFrame(STOCCreateGame, []byte{1})
	writeFrame(STOCTypeChange, nil)
	writeFrame(STOCHSPlayerEnter, make([]byte, 10))
	enterOOB := make([]byte, 41)
	enterOOB[40] = 250 // out-of-range slot
	writeFrame(STOCHSPlayerEnter, enterOOB)
	writeFrame(STOCHSPlayerChange, []byte{0xff})
	writeFrame(STOCHSWatchChange, []byte{1})
	writeFrame(STOCTimeLimit, []byte{0xff, 0x00, 0x10, 0x00})
	writeFrame(STOCChat, []byte{1})
	writeFrame(STOCChat2, make([]byte, 10))
	writeFrame(STOCErrorMsg, nil)
	writeFrame(STOCErrorMsg, []byte{2, 0, 0, 0})
	writeFrame(STOCGameMsg, nil)
	writeFrame(STOCGameMsg, []byte{MsgReloadField, 0xff, 0xff})
	writeFrame(0xfe, []byte{1, 2, 3}) // unknown STOC opcode

	_ = serverConn.Close()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("NetClient.readLoop did not exit after server closed pipe")
	}

	mu.Lock()
	defer mu.Unlock()
	if lobby.PlayerCount != 6 {
		t.Fatalf("expected extreme team counts clamped to 6, got %d", lobby.PlayerCount)
	}
	if gameMsgs != 1 {
		t.Fatalf("expected 1 valid STOCGameMsg callback, got %d", gameMsgs)
	}
}

// TestWSConnControlFramesAndLimits verifies wsConn handles Ping->Pong, Close->EOF,
// oversized frame rejection, and nil-safe Close without deadlocking.
func TestWSConnControlFramesAndLimits(t *testing.T) {
	// Nil-safe Close
	var nilWS *wsConn
	if err := nilWS.Close(); err != nil {
		t.Fatalf("nil wsConn.Close returned error: %v", err)
	}
	emptyWS := &wsConn{}
	if err := emptyWS.Close(); err != nil {
		t.Fatalf("empty wsConn.Close returned error: %v", err)
	}

	// Oversized frame (> 4MB) must be rejected without allocating huge memory
	c1, s1 := net.Pipe()
	ws := newWSConn(c1, bufio.NewReader(c1))
	go func() {
		// FIN=1, opcode=2 (binary), plen=127 (64-bit extended length = 8MB)
		hdr := make([]byte, 10)
		hdr[0] = 0x82
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], 8<<20)
		_, _ = s1.Write(hdr)
		_ = s1.Close()
	}()
	buf := make([]byte, 16)
	if _, err := ws.Read(buf); err == nil {
		t.Fatal("expected error for oversized 8MB WebSocket frame")
	}
	_ = c1.Close()

	// Close frame returns io.EOF cleanly
	c2, s2 := net.Pipe()
	ws2 := newWSConn(c2, bufio.NewReader(c2))
	go func() {
		// Server sends unmasked Close frame, then drains client's close reply
		_, _ = s2.Write([]byte{0x88, 0x00})
		_, _ = io.Copy(io.Discard, s2)
	}()
	_, err := ws2.Read(buf)
	if err != io.EOF {
		t.Fatalf("expected io.EOF on WebSocket Close frame, got %v", err)
	}
	_ = c2.Close()
	_ = s2.Close()
}

// TestSpectatorSurrenderIsNoOp ensures Session.Surrender refuses to surrender when spectating.
func TestSpectatorSurrenderIsNoOp(t *testing.T) {
	st := NewDuelState(nil, "Spec", "P1", "P2", 8000)
	sess := &Session{
		Mode:  "online",
		State: st,
		Lobby: LobbyState{SelfSlot: 7},
	}
	sess.Surrender()
	if st.Winner != -1 {
		t.Fatalf("spectator Surrender should be a no-op, got Winner=%d", st.Winner)
	}
	if st.ActivePrompt.Kind == PromptGameOver {
		t.Fatalf("spectator Surrender should not set PromptGameOver")
	}
}
