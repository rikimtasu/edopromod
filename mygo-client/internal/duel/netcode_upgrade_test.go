package duel

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func TestScaleOnlinePaceForBacklog(t *testing.T) {
	base := 400 * time.Millisecond
	if got := scaleOnlinePaceForBacklog(base, 0); got != 400*time.Millisecond {
		t.Fatalf("backlog=0: got %v, want 400ms", got)
	}
	if got := scaleOnlinePaceForBacklog(base, 1); got != 200*time.Millisecond {
		t.Fatalf("backlog=1: got %v, want 200ms", got)
	}
	if got := scaleOnlinePaceForBacklog(base, 3); got != 100*time.Millisecond {
		t.Fatalf("backlog=3: got %v, want 100ms", got)
	}
	if got := scaleOnlinePaceForBacklog(base, 6); got != 0 {
		t.Fatalf("backlog=6: got %v, want 0 (instant catch-up)", got)
	}
	if !isCoalescibleOnlineMsg(MsgUpdateData) || !isCoalescibleOnlineMsg(MsgUpdateCard) || !isCoalescibleOnlineMsg(MsgShuffleDeck) {
		t.Fatal("expected bulk state sync opcodes to be coalescible")
	}
	if isCoalescibleOnlineMsg(MsgSelectIdleCmd) || isCoalescibleOnlineMsg(MsgMove) || isCoalescibleOnlineMsg(MsgWin) {
		t.Fatal("interactive/animated opcodes must not be coalesced")
	}
}

// TestNetClientDecoupledReaderNeverBlockedByPacing verifies that visual pacing
// sleeps on STOC_GAME_MSG never stall NetClient.readLoop from immediately
// answering STOC_TIME_LIMIT with CTOS_TIME_CONFIRM.
func TestNetClientDecoupledReaderNeverBlockedByPacing(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	s, err := StartOnlineWithDispatch(
		nil, "NetTest", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port,
		0, "", false, "Alice", &data.Deck{},
		func() {}, nil, nil, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	// Enable heavy visual pacing so a coupled reader would stall for ~600-900ms.
	s.SetPaceScale(1.0)
	s.mu.Lock()
	s.openingDone = true
	s.mu.Unlock()

	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(4 * time.Second))

	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d, want %d", proto, want)
		}
	}

	// Send an animated game message (MsgNewTurn triggers pacing delay) immediately
	// followed by STOC_TIME_LIMIT for player 0.
	start := time.Now()
	writeNetPacket(t, peer, STOCGameMsg, []byte{MsgNewTurn, 0})
	writeNetPacket(t, peer, STOCTimeLimit, []byte{0, 0, 120, 0})

	proto, _ := readNetPacket(t, peer)
	elapsed := time.Since(start)
	if proto != CTOSTimeConfirm {
		t.Fatalf("expected CTOSTimeConfirm (0x%02x), got 0x%02x", CTOSTimeConfirm, proto)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("CTOSTimeConfirm took %v; pacing sleep blocked readLoop", elapsed)
	}
	s.mu.Lock()
	rtt := s.State.NetRTTMs
	s.mu.Unlock()
	if rtt <= 0 {
		t.Fatalf("expected initial dial RTT > 0ms, got %d", rtt)
	}
}

// TestOnlineGameMsgSkipsRedundantLobbyUpdates ensures STOC_GAME_MSG only clears
// lobby state once rather than invoking OnLobby on every single game message.
func TestOnlineGameMsgSkipsRedundantLobbyUpdates(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var lobbyCalls atomic.Int32
	var gameCalls atomic.Int32
	done := make(chan struct{})

	cli := &NetClient{
		Host: "127.0.0.1",
		Port: ln.Addr().(*net.TCPAddr).Port,
		Name: "Alice",
		OnLobby: func(fn func(*LobbyState)) {
			lobbyCalls.Add(1)
		},
		OnGameMsg: func(msgType uint8, payload []byte, compat bool) {
			if gameCalls.Add(1) == 20 {
				close(done)
			}
		},
	}
	if err := cli.Connect(); err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(4 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}

	for i := 0; i < 20; i++ {
		writeNetPacket(t, peer, STOCGameMsg, []byte{MsgWaiting})
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for 20 game messages (got %d)", gameCalls.Load())
	}
	if got := lobbyCalls.Load(); got != 1 {
		t.Fatalf("expected OnLobby called exactly once across 20 STOCGameMsg packets, got %d", got)
	}
}

// TestAsyncWriteQueuePreservesOrder verifies non-blocking SendResponseAsync calls
// arrive in strict FIFO order on the wire.
func TestAsyncWriteQueuePreservesOrder(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	cli := &NetClient{
		Host: "127.0.0.1",
		Port: ln.Addr().(*net.TCPAddr).Port,
		Name: "Alice",
	}
	if err := cli.Connect(); err != nil {
		t.Fatal(err)
	}
	defer cli.Close()

	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(4 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}

	const count = 12
	for i := 0; i < count; i++ {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(i))
		if err := cli.SendResponseAsync(b[:]); err != nil {
			t.Fatalf("SendResponseAsync(%d) failed: %v", i, err)
		}
	}
	for i := 0; i < count; i++ {
		proto, payload := readNetPacket(t, peer)
		if proto != CTOSResponse || len(payload) != 4 {
			t.Fatalf("packet %d: proto=%d len=%d", i, proto, len(payload))
		}
		if got := int(binary.LittleEndian.Uint32(payload)); got != i {
			t.Fatalf("out-of-order response: got %d, want %d", got, i)
		}
	}
}

// TestWSConnHeartbeatRTTAndTimeout verifies RFC 6455 client Ping/Pong RTT
// measurement and prompt disconnect when a silent peer stops replying to Pings.
func TestWSConnHeartbeatRTTAndTimeout(t *testing.T) {
	// 1. Responding peer: echoes client Ping payload as unmasked Pong -> updates RTT.
	c1, s1 := net.Pipe()
	ws1 := newWSConn(c1, bufio.NewReader(c1))
	rttCh := make(chan time.Duration, 4)
	ws1.SetOnRTT(func(d time.Duration) {
		select {
		case rttCh <- d:
		default:
		}
	})
	ws1.startHeartbeat(25*time.Millisecond, 250*time.Millisecond)

	// Reader goroutine drives ws1.readNextDataFrame so Pong frames are processed.
	go func() {
		buf := make([]byte, 16)
		for {
			if _, err := ws1.Read(buf); err != nil {
				return
			}
		}
	}()
	// Mock server reads one masked Ping and replies with unmasked Pong carrying identical payload.
	go func() {
		br := bufio.NewReader(s1)
		var hdr [2]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return
		}
		plen := int(hdr[1] & 0x7F)
		var mask [4]byte
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return
		}
		payload := make([]byte, plen)
		if _, err := io.ReadFull(br, payload); err != nil {
			return
		}
		for i := range payload {
			payload[i] ^= mask[i&3]
		}
		time.Sleep(5 * time.Millisecond)
		pong := append([]byte{0x8A, byte(len(payload))}, payload...)
		_, _ = s1.Write(pong)
	}()

	select {
	case rtt := <-rttCh:
		if rtt <= 0 {
			t.Fatalf("expected positive WS RTT, got %v", rtt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for WS Ping/Pong RTT callback")
	}
	_ = ws1.Close()
	_ = s1.Close()

	// 2. Silent peer: drains client Pings without sending Pong -> Read must fail after timeout.
	c2, s2 := net.Pipe()
	ws2 := newWSConn(c2, bufio.NewReader(c2))
	go func() { _, _ = io.Copy(io.Discard, s2) }()
	ws2.startHeartbeat(20*time.Millisecond, 60*time.Millisecond)

	readErrCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 16)
		_, err := ws2.Read(buf)
		readErrCh <- err
	}()
	select {
	case err := <-readErrCh:
		if err == nil {
			t.Fatal("expected read error on heartbeat timeout")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("silent WebSocket connection did not time out after pongTimeout")
	}
	_ = ws2.Close()
	_ = s2.Close()
}
