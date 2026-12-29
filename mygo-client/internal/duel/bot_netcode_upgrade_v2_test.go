package duel

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

// =============================================================================
// CPU BOT UPGRADE TESTS
// =============================================================================

func TestBotBattleClearThenLethalSequence(t *testing.T) {
	// Opponent has 4000 LP and a 1400 DEF monster blocking.
	// Bot has 1600 ATK (seq 0), 2200 ATK (seq 1), and 2000 ATK (seq 2).
	// Optimal lethal line: 1600 clears the 1400 DEF monster, then 2200 + 2000 = 4200 >= 4000 LP!
	st := NewDuelState(nil, "", "Bot", "Opp", 8000)
	st.LP[1] = 4000
	st.MZone[0][0] = &FieldCard{ATK: 1600, Pos: PosFaceUpAttack}
	st.MZone[0][1] = &FieldCard{ATK: 2200, Pos: PosFaceUpAttack}
	st.MZone[0][2] = &FieldCard{ATK: 2000, Pos: PosFaceUpAttack}
	st.MZone[1][0] = &FieldCard{ATK: 1000, DEF: 1400, Pos: PosFaceUpDefense}
	st.ActivePrompt = Prompt{
		Kind:   PromptBattleCmd,
		Player: 0,
		CanM2:  true,
		CanEP:  true,
		Actions: []ActionOption{
			{Category: 8, Index: 0, Con: 0, Loc: LocMZone, Seq: 0},
			{Category: 8, Index: 1, Con: 0, Loc: LocMZone, Seq: 1},
			{Category: 8, Index: 2, Con: 0, Loc: LocMZone, Seq: 2},
		},
	}

	plan := planBattleSequence(st, 0, 1, st.ActivePrompt.Actions)
	if !plan.Found || !plan.Lethal {
		t.Fatalf("expected clear-then-lethal plan, got %+v", plan)
	}
	if plan.FirstAttacker.Index != 0 || plan.FirstTarget != 0 {
		t.Fatalf("expected 1600 ATK (index 0) to clear DEF blocker (seq 0) first, got att=%d target=%d", plan.FirstAttacker.Index, plan.FirstTarget)
	}

	// Verify botAttack.review overrides a premature Pass to Main Phase 2.
	var b botAttack
	passM2 := binary.LittleEndian.AppendUint32(nil, 2)
	got := b.review(st, passM2, true)
	if binary.LittleEndian.Uint32(got) != (0<<16 | 1) {
		t.Fatalf("expected battle review to override M2 pass with clear-then-lethal attacker 0, got 0x%x", binary.LittleEndian.Uint32(got))
	}
}

func TestBotSmartChainSkipsNegatedAndDelaysNibiru(t *testing.T) {
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			CardAshBlossom:   {ID: CardAshBlossom, Name: "Ash Blossom", Type: data.TypeMonster},
			CardImpermanence: {ID: CardImpermanence, Name: "Infinite Impermanence", Type: data.TypeTrap},
			27204311:         {ID: 27204311, Name: "Nibiru", Type: data.TypeMonster},
		},
	}
	st := NewDuelState(db, "", "Human", "Bot", 8000)
	st.TurnPlayer = 0 // opponent's turn from bot's perspective (bot is player 1)
	st.Phase = PhaseMain1

	// 1. Do not double-negate an already-negated chain link.
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: 1001, Con: 0, Loc: LocMZone, Seq: 0, Negated: true}}
	pr := Prompt{
		Kind:   PromptSelectChain,
		Player: 1,
		Cards:  []CardChoice{{Index: 0, Code: CardAshBlossom, Con: 1, Loc: LocHand}},
	}
	if got := pickSmartChainIndex(st, pr); got != -1 {
		t.Fatalf("expected bot not to double-negate already-negated CL1, got index %d", got)
	}

	// 2. Do not waste Imperm on an already-Disabled field monster.
	st.MZone[0][0] = &FieldCard{Code: 1001, ATK: 1800, Pos: PosFaceUpAttack, Disabled: true}
	st.ChainStack = []ChainLink{{LinkNo: 1, Code: 1001, Con: 0, Loc: LocMZone, Seq: 0, Negated: false}}
	prImperm := Prompt{
		Kind:   PromptSelectChain,
		Player: 1,
		Cards:  []CardChoice{{Index: 0, Code: CardImpermanence, Con: 1, Loc: LocHand}},
	}
	if got := pickSmartChainIndex(st, prImperm); got != -1 {
		t.Fatalf("expected bot not to waste Imperm on disabled monster, got index %d", got)
	}

	// 3. Nibiru: hold on 1 weak 1000 ATK body in MP1; fire once opponent has 2 monsters.
	st.ChainStack = nil
	st.MZone[0][0] = &FieldCard{Code: 1001, ATK: 1000, Pos: PosFaceUpAttack}
	prNib := Prompt{
		Kind:   PromptSelectChain,
		Player: 1,
		Cards:  []CardChoice{{Index: 0, Code: 27204311, Con: 1, Loc: LocHand}},
	}
	if got := pickSmartChainIndex(st, prNib); got != -1 {
		t.Fatalf("expected Nibiru to wait against single 1000 ATK monster, got %d", got)
	}
	st.MZone[0][1] = &FieldCard{Code: 1002, ATK: 1500, Pos: PosFaceUpAttack}
	if got := pickSmartChainIndex(st, prNib); got != 0 {
		t.Fatalf("expected Nibiru to fire against 2 monsters, got %d", got)
	}
}

func TestBotSmartPlaceAvoidsImpermAndPreservesPendulumZones(t *testing.T) {
	st := NewDuelState(nil, "", "Human", "Bot", 8000)
	// Local column 2 (middle) is negated by Infinite Impermanence.
	st.ImpermColumns[2] = true
	// All 5 S/T zones available for local player 0: bits 8..12 (seq 0..4).
	mask := uint32(0x1F << 8)
	choices := pickSmartBotPlaces(st, mask, 1)
	if len(choices) != 1 {
		t.Fatalf("expected 1 placement choice, got %d", len(choices))
	}
	// Must avoid Imperm col 2 AND Pendulum outer columns 0 & 4 -> pick seq 1 or 3.
	if choices[0].Seq != 1 && choices[0].Seq != 3 {
		t.Fatalf("expected safe middle non-Imperm S/T zone (seq 1 or 3), got seq %d", choices[0].Seq)
	}
}

func TestBotSmartSelectCostPrefersGYFloatersAndSmartSum(t *testing.T) {
	const (
		bossCode    uint32 = 84815190
		floaterCode uint32 = 1000100
		normalCode  uint32 = 1000101
	)
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			bossCode:    {ID: bossCode, Name: "Baronne", Type: data.TypeMonster | data.TypeSynchro, ATK: 3000, DescEN: "Quick Effect: negate the activation."},
			floaterCode: {ID: floaterCode, Name: "GY Floater", Type: data.TypeMonster | data.TypeEffect, ATK: 1500, DescEN: "If this card is sent to the GY: Special Summon 1 monster."},
			normalCode:  {ID: normalCode, Name: "Vanilla", Type: data.TypeMonster, ATK: 1500, DescEN: "Normal monster."},
		},
	}
	st := NewDuelState(db, "", "P0", "P1", 8000)
	pr := Prompt{
		Kind:       PromptSelectCard,
		Player:     0,
		SelectHint: 501, // Discard cost
		Min:        1,
		Max:        1,
		Cards: []CardChoice{
			{Index: 0, Code: bossCode, Con: 0, Loc: LocHand},
			{Index: 1, Code: normalCode, Con: 0, Loc: LocHand},
			{Index: 2, Code: floaterCode, Con: 0, Loc: LocHand},
		},
	}
	idxs := selectBotCardIndices(st, pr, 1)
	if len(idxs) != 1 || idxs[0] != 2 {
		t.Fatalf("expected discard cost to pick GY floater (idx 2), got %v", idxs)
	}

	// Smart SelectSum: target sum = 4; options are Boss (lv 4, idx 0) vs Floater (lv 4, idx 1).
	sumPr := Prompt{
		Kind:      PromptSelectSum,
		Player:    0,
		TargetSum: 4,
		Min:       1,
		Max:       1,
		Cards: []CardChoice{
			{Index: 0, Code: bossCode, Con: 0, Loc: LocMZone, Value: 4},
			{Index: 1, Code: floaterCode, Con: 0, Loc: LocMZone, Value: 4},
		},
	}
	gotSum := solveBotSelectSumSmart(st, sumPr)
	if len(gotSum) != 1 || gotSum[0] != 1 {
		t.Fatalf("expected smart SelectSum to use GY floater (idx 1) instead of boss (idx 0), got %v", gotSum)
	}
}

func TestBotBridgeZoneUpdateDiffCacheAndWaitStop(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	var frames atomic.Int32
	go func() {
		for {
			if _, _, err := readFrame(clientConn); err != nil {
				return
			}
			frames.Add(1)
		}
	}()

	b := &BotBridge{
		conn:      serverConn,
		doneCh:    make(chan struct{}),
		respCh:    make(chan []byte, 4),
		zoneCache: make(map[uint16][]byte),
		BotTeam:   1,
	}

	payloadA := []byte{1, 2, 3, 4}
	payloadB := []byte{1, 2, 3, 5}
	if err := b.SendUpdateData(0, uint8(LocMZone), payloadA); err != nil {
		t.Fatal(err)
	}
	// Identical payload must be deduplicated (0 extra writes).
	if err := b.SendUpdateData(0, uint8(LocMZone), payloadA); err != nil {
		t.Fatal(err)
	}
	// Mutated payload must be sent.
	if err := b.SendUpdateData(0, uint8(LocMZone), payloadB); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if got := frames.Load(); got != 2 {
		t.Fatalf("expected 2 frames written (1 deduped), got %d", got)
	}

	// WaitResponseWithStop must unblock immediately when stopCh closes.
	stopCh := make(chan struct{})
	start := time.Now()
	go func() {
		time.Sleep(25 * time.Millisecond)
		close(stopCh)
	}()
	if _, err := b.WaitResponseWithStop(5*time.Second, stopCh); err == nil {
		t.Fatal("expected error when stopCh closed")
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("WaitResponseWithStop did not abort promptly: %v", time.Since(start))
	}
}

// =============================================================================
// NETCODE UPGRADE TESTS
// =============================================================================

func TestNetClientWriteErrorNeverDeadlocksSendPacket(t *testing.T) {
	c1, c2 := net.Pipe()
	cli := &NetClient{
		Host:      "127.0.0.1",
		Port:      7911,
		transport: "TCP",
		conn:      c1,
		sendCh:    make(chan queuedPacket, 16),
		writeStop: make(chan struct{}),
	}
	go cli.writeLoop(cli.sendCh, cli.writeStop)

	// Close peer immediately so the first write fails.
	_ = c2.Close()

	done := make(chan error, 3)
	for i := 0; i < 3; i++ {
		go func() {
			done <- cli.SendChat("hello")
		}()
	}
	for i := 0; i < 3; i++ {
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("expected write error after peer close")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("SendChat deadlocked after writeLoop exit")
		}
	}
}

func TestNetClientCloseSendsLeaveGameAndZeroFrameDoSProtection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	cli := &NetClient{
		Host: "127.0.0.1",
		Port: ln.Addr().(*net.TCPAddr).Port,
		Name: "Alice",
		OnError: func(err error) {
			select {
			case errCh <- err:
			default:
			}
		},
	}
	if err := cli.Connect(); err != nil {
		t.Fatal(err)
	}

	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(3 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d, want %d", proto, want)
		}
	}

	// Stream 20 zero-length frames -> readLoop must abort with protocol desync instead of spinning.
	_, _ = peer.Write(make([]byte, 40))
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "protocol desync") {
			t.Fatalf("expected protocol desync error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("zero-frame flood did not trigger protocol desync")
	}
	cli.Close()

	// Separate clean connect + STOCJoinGame + Close() -> peer must receive CTOSLeaveGame.
	joinedCh := make(chan struct{}, 1)
	cli2 := &NetClient{
		Host: "127.0.0.1",
		Port: ln.Addr().(*net.TCPAddr).Port,
		Name: "Bob",
		OnLobby: func(fn func(*LobbyState)) {
			var ls LobbyState
			fn(&ls)
			if ls.InLobby {
				select {
				case joinedCh <- struct{}{}:
				default:
				}
			}
		},
	}
	if err := cli2.Connect(); err != nil {
		t.Fatal(err)
	}
	peer2, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer2.Close()
	_ = peer2.SetDeadline(time.Now().Add(3 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer2); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}
	writeNetPacket(t, peer2, STOCJoinGame, make([]byte, 28))
	select {
	case <-joinedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cli2 STOCJoinGame")
	}
	cli2.Close()
	if proto, _ := readNetPacket(t, peer2); proto != CTOSLeaveGame {
		t.Fatalf("expected CTOSLeaveGame (0x%02x) on clean Close() after join, got 0x%02x", CTOSLeaveGame, proto)
	}

	// Closing before STOCJoinGame (e.g., after join rejection) must NOT send CTOSLeaveGame.
	cli3 := &NetClient{
		Host: "127.0.0.1",
		Port: ln.Addr().(*net.TCPAddr).Port,
		Name: "Eve",
	}
	if err := cli3.Connect(); err != nil {
		t.Fatal(err)
	}
	peer3, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer3.Close()
	_ = peer3.SetDeadline(time.Now().Add(3 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer3); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}
	cli3.Close()
	var probe [1]byte
	if n, err := peer3.Read(probe[:]); n != 0 || err == nil {
		t.Fatalf("expected clean EOF without CTOSLeaveGame before join, got n=%d err=%v", n, err)
	}
}

func TestNetClientStallWatchdogJitterAndClassification(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	stalledCh := make(chan bool, 8)
	cli := &NetClient{
		Host:         "127.0.0.1",
		Port:         ln.Addr().(*net.TCPAddr).Port,
		Name:         "Alice",
		stallTimeout: 80 * time.Millisecond,
		OnStall: func(stalled bool, _ int) {
			select {
			case stalledCh <- stalled:
			default:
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
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}

	// Send CTOSResponse and let server stay silent -> stall watchdog must trigger.
	if err := cli.SendResponseAsync([]byte{0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	select {
	case st := <-stalledCh:
		if !st {
			t.Fatal("expected OnStall(true) first")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stall detection")
	}

	// Server resumes sending -> stall must clear immediately.
	writeNetPacket(t, peer, STOCGameMsg, []byte{MsgWaiting})
	select {
	case st := <-stalledCh:
		if st {
			t.Fatal("expected OnStall(false) after server resumed")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for stall recovery")
	}

	// Verify jitter tracking & classification.
	cli.recordRTT(40 * time.Millisecond)
	cli.recordRTT(120 * time.Millisecond)
	if cli.JitterMs() <= 0 {
		t.Fatalf("expected positive JitterMs after RTT variance, got %d", cli.JitterMs())
	}
	if reason, _, auto := ClassifyNetError(io.EOF); reason != "server_closed" || !auto {
		t.Fatalf("unexpected EOF classification: %s auto=%v", reason, auto)
	}
	if reason, _, auto := ClassifyNetError(errors.New("websocket upgrade rejected: HTTP 403")); reason != "auth" || auto {
		t.Fatalf("unexpected auth classification: %s auto=%v", reason, auto)
	}
}

func TestWSConnRejectsUnexpectedTextFrame(t *testing.T) {
	c1, s1 := net.Pipe()
	defer c1.Close()
	defer s1.Close()

	ws := newWSConn(c1, bufio.NewReader(c1))
	go func() {
		// Unmasked Text frame (opcode 0x1): "ERR"
		_, _ = s1.Write([]byte{0x81, 0x03, 'E', 'R', 'R'})
	}()
	buf := make([]byte, 16)
	_, err := ws.Read(buf)
	if err == nil || !strings.Contains(err.Error(), "unexpected text frame") {
		t.Fatalf("expected unexpected text frame error, got %v", err)
	}
}

func TestSessionDoubleSubmitGuardAndOrderedLobbyPackets(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	deck := &data.Deck{Main: []uint32{89631139, 89631139}}
	sess, err := StartOnlineWithDispatch(
		nil, "OrderTest", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port,
		0, "", false, "Alice", deck,
		func() {}, nil, nil, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	peer, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(3 * time.Second))
	for _, want := range []uint8{CTOSPlayerInfo, CTOSJoinGame} {
		if proto, _ := readNetPacket(t, peer); proto != want {
			t.Fatalf("unexpected handshake proto %d", proto)
		}
	}

	// Rapid Ready -> NotReady -> Ready must arrive in exact FIFO wire order:
	// UpdateDeck -> Ready -> NotReady -> UpdateDeck -> Ready.
	sess.LobbySetReady(true)
	sess.LobbySetReady(false)
	sess.LobbySetReady(true)

	wantSeq := []uint8{CTOSUpdateDeck, CTOSHSReady, CTOSHSNotReady, CTOSUpdateDeck, CTOSHSReady}
	for i, want := range wantSeq {
		proto, _ := readNetPacket(t, peer)
		if proto != want {
			t.Fatalf("packet %d: got proto 0x%02x, want 0x%02x", i, proto, want)
		}
	}

	// Double-click SendTP must only transmit once.
	sess.mu.Lock()
	sess.State.ActivePrompt = Prompt{Kind: PromptSelectTP}
	sess.mu.Unlock()
	sess.SendTP(true)
	sess.SendTP(false)

	if proto, payload := readNetPacket(t, peer); proto != CTOSTPResult || len(payload) != 1 || payload[0] != 1 {
		t.Fatalf("expected single CTOSTPResult(1), got proto=0x%02x payload=%v", proto, payload)
	}
	_ = peer.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	var b [1]byte
	if n, rerr := peer.Read(b[:]); n > 0 || rerr == nil {
		t.Fatalf("expected no duplicate TP packet, got %d bytes", n)
	}
}
