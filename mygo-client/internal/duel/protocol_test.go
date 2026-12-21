package duel

import (
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

func acceptNetClient(t *testing.T, client *NetClient) net.Conn {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()

	addr := listener.Addr().(*net.TCPAddr)
	client.Host = "127.0.0.1"
	client.Port = addr.Port
	if err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	select {
	case conn := <-accepted:
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	case err := <-acceptErr:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the client connection")
	}
	return nil
}

func readNetPacket(t *testing.T, conn net.Conn) (uint8, []byte) {
	t.Helper()
	var header [2]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		t.Fatal(err)
	}
	body := make([]byte, binary.LittleEndian.Uint16(header[:]))
	if _, err := io.ReadFull(conn, body); err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Fatal("received empty packet")
	}
	return body[0], body[1:]
}

func writeNetPacket(t *testing.T, conn net.Conn, proto uint8, payload []byte) {
	t.Helper()
	body := append([]byte{proto}, payload...)
	frame := make([]byte, 2+len(body))
	binary.LittleEndian.PutUint16(frame[:2], uint16(len(body)))
	copy(frame[2:], body)
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
}

func TestConnectCreatesVanillaEDOProRoom(t *testing.T) {
	client := &NetClient{
		Name: "Alice",
		CreateRoom: &data.RoomPreset{
			Name:      "Tag room",
			Mode:      "Tag (2v2)",
			Rule:      "MR4",
			LP:        "16000",
			Hand:      "5",
			Draw:      "1",
			Time:      "180",
			NoShuffle: true,
			Password:  "secret",
		},
	}
	conn := acceptNetClient(t, client)

	if proto, _ := readNetPacket(t, conn); proto != CTOSPlayerInfo {
		t.Fatalf("first packet = %#x, want CTOS_PLAYER_INFO", proto)
	}
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSCreateGame {
		t.Fatalf("second packet = %#x, want CTOS_CREATE_GAME", proto)
	}
	if len(payload) != 348 {
		t.Fatalf("create-game payload length = %d, want 348", len(payload))
	}
	if got := decodeUTF16Z(payload[68:108]); got != "Tag room" {
		t.Fatalf("room name = %q, want the selected room preset name", got)
	}
	if payload[5] != 2 {
		t.Fatalf("host mode = %d, want Tag mode 2", payload[5])
	}
	if got := binary.LittleEndian.Uint32(payload[12:16]); got != 16000 {
		t.Fatalf("starting LP = %d, want 16000", got)
	}
	if got := binary.LittleEndian.Uint32(payload[32:36]); got != 2 {
		t.Fatalf("team 1 size = %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint32(payload[36:40]); got != 2 {
		t.Fatalf("team 2 size = %d, want 2", got)
	}
	if got := binary.LittleEndian.Uint32(payload[44:48]); got != uint32(0x26800|DUEL_PSEUDO_SHUFFLE) {
		t.Fatalf("duel flags = %#x, want MR4 with pseudo-shuffle", got)
	}
	if got := decodeUTF16Z(payload[108:148]); got != "secret" {
		t.Fatalf("room password = %q, want secret", got)
	}
}

func TestNetClientKeepsCreatedRoomID(t *testing.T) {
	var lobby LobbyState
	updates := make(chan LobbyState, 2)
	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			update(&lobby)
			updates <- lobby
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	const roomID = uint32(0x12345678)
	var payload [4]byte
	binary.LittleEndian.PutUint32(payload[:], roomID)
	writeNetPacket(t, conn, STOCCreateGame, payload[:])
	select {
	case got := <-updates:
		if got.RoomID != roomID {
			t.Fatalf("created room ID = %#x, want %#x", got.RoomID, roomID)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for created room ID")
	}
}

func TestConnectEncodesSrvProProtocolVersionAndGameID(t *testing.T) {
	const gameID = uint32(0x12345678)
	client := &NetClient{
		Name:     "Alice",
		Pass:     "room-pass",
		GameID:   gameID,
		IsSrvPro: true,
	}
	conn := acceptNetClient(t, client)
	if proto, _ := readNetPacket(t, conn); proto != CTOSPlayerInfo {
		t.Fatalf("first packet = %#x, want CTOS_PLAYER_INFO", proto)
	}
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSJoinGame {
		t.Fatalf("second packet = %#x, want CTOS_JOIN_GAME", proto)
	}
	if len(payload) != 48 {
		t.Fatalf("SrvPro join payload length = %d, want 48", len(payload))
	}
	if got := binary.LittleEndian.Uint16(payload[0:2]); got != 0x1361 {
		t.Fatalf("SrvPro protocol version = %#x, want %#x", got, 0x1361)
	}
	if got := binary.LittleEndian.Uint32(payload[4:8]); got != gameID {
		t.Fatalf("SrvPro game ID = %#x, want %#x", got, gameID)
	}
	if got := decodeUTF16Z(payload[8:48]); got != "room-pass" {
		t.Fatalf("SrvPro password = %q, want room-pass", got)
	}
}

func TestEncodeUTF16FixedDoesNotSplitSurrogatePair(t *testing.T) {
	input := "123456789012345678😀"
	got := decodeUTF16Z(encodeUTF16Fixed(input, 20))
	if want := "123456789012345678"; got != want {
		t.Fatalf("truncated UTF-16 string = %q, want %q without a split surrogate", got, want)
	}
}

func TestCreateGamePayloadUsesDefaultsForOutOfRangeValues(t *testing.T) {
	payload := encodeCreateGamePayload("Alice", "", data.RoomPreset{
		LP:   "4294967295",
		Hand: "256",
		Draw: "256",
		Time: "65536",
	})
	if got := binary.LittleEndian.Uint32(payload[12:16]); got != 8000 {
		t.Fatalf("starting LP = %d, want fallback 8000", got)
	}
	if payload[16] != 5 || payload[17] != 1 {
		t.Fatalf("start hand/draw = %d/%d, want fallback 5/1", payload[16], payload[17])
	}
	if got := binary.LittleEndian.Uint16(payload[18:20]); got != 180 {
		t.Fatalf("time limit = %d, want fallback 180", got)
	}
}

func TestFormatErrorMsgMatchesEDOProAndSrvProLayouts(t *testing.T) {
	db := &data.CardDB{Cards: map[uint32]*data.Card{
		89631139: {ID: 89631139, Name: "Blue-Eyes White Dragon"},
	}}
	client := &NetClient{DB: db}

	joinError := make([]byte, 8)
	joinError[0] = 1
	binary.LittleEndian.PutUint32(joinError[4:8], 1)
	if got := client.formatErrorMsg(joinError); got != "Join failed: incorrect password" {
		t.Fatalf("join error = %q", got)
	}

	deckError := make([]byte, 24)
	deckError[0] = 2
	binary.LittleEndian.PutUint32(deckError[4:8], 1) // DERR_LFLIST
	binary.LittleEndian.PutUint32(deckError[20:24], 89631139)
	if got := client.formatErrorMsg(deckError); got != "Deck rejected: Blue-Eyes White Dragon violates the room banlist" {
		t.Fatalf("EDOPro deck error = %q", got)
	}

	client.compatMode = true
	binary.LittleEndian.PutUint32(deckError[4:8], 5) // legacy struct's enum field is ignored
	binary.LittleEndian.PutUint32(deckError[20:24], 0x10000000|89631139)
	if got := client.formatErrorMsg(deckError); got != "Deck rejected: Blue-Eyes White Dragon violates the room banlist" {
		t.Fatalf("legacy packed deck error = %q", got)
	}
}

func TestSendPacketRejectsPayloadTooLargeForWireLength(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()
	client := &NetClient{conn: clientConn}
	if err := client.sendPacket(CTOSResponse, make([]byte, int(^uint16(0)))); err == nil {
		t.Fatal("expected oversized packet to be rejected")
	}
}

func TestNetClientHandlesRematchHandshake(t *testing.T) {
	lobbyUpdates := make(chan LobbyState, 8)
	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			var lobby LobbyState
			update(&lobby)
			lobbyUpdates <- lobby
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	writeNetPacket(t, conn, STOCRematch, nil)
	var pending LobbyState
	select {
	case pending = <-lobbyUpdates:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for rematch prompt")
	}
	if !pending.RematchPending {
		t.Fatal("rematch prompt did not set RematchPending")
	}

	if err := client.SendRematchResponse(true); err != nil {
		t.Fatal(err)
	}
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSRematchResponse || len(payload) != 1 || payload[0] != 1 {
		t.Fatalf("rematch response packet = (%#x, %v), want CTOS_REMATCH_RESPONSE accept", proto, payload)
	}

	writeNetPacket(t, conn, STOCWaitingRematch, nil)
	select {
	case waiting := <-lobbyUpdates:
		if !waiting.WaitingRematch || waiting.RematchPending {
			t.Fatalf("waiting state = %+v, want WaitingRematch only", waiting)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the rematch waiting state")
	}
}

func TestNetClientClosesRematchWaitingStateWhenMatchEnds(t *testing.T) {
	var lobbyState LobbyState
	lobbyUpdates := make(chan LobbyState, 8)
	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			update(&lobbyState)
			lobbyUpdates <- lobbyState
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	writeNetPacket(t, conn, STOCWaitingRematch, nil)
	select {
	case <-lobbyUpdates:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for rematch waiting state")
	}
	if !lobbyState.WaitingRematch {
		t.Fatal("expected to be waiting for the opponent's rematch response")
	}

	writeNetPacket(t, conn, STOCDuelEnd, nil)
	select {
	case ended := <-lobbyUpdates:
		if ended.WaitingRematch || ended.RematchPending {
			t.Fatalf("match end left a rematch overlay active: %+v", ended)
		}
	case <-time.After(time.Second):
		t.Fatal("match end did not publish cleared rematch state")
	}
}

func TestNetClientPreservesServerReplayPayload(t *testing.T) {
	want := []byte("server replay bytes including its native replay header")
	gotReplay := make(chan []byte, 1)
	client := &NetClient{
		Name: "Alice",
		OnServerReplay: func(replay []byte) {
			gotReplay <- append([]byte(nil), replay...)
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	writeNetPacket(t, conn, STOCNewReplay, want)
	select {
	case got := <-gotReplay:
		if string(got) != string(want) {
			t.Fatalf("server replay payload = %q, want %q", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for server replay")
	}
}

func TestNetClientDecodesChat2SenderAndMessage(t *testing.T) {
	chats := make(chan ChatMessage, 1)
	client := &NetClient{
		Name: "Alice",
		OnChat: func(sender, text string) {
			chats <- ChatMessage{Sender: sender, Text: text}
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	payload := make([]byte, 2+40+512)
	payload[0] = 0 // PTYPE_DUELIST
	payload[1] = 1 // is_team
	copy(payload[2:42], encodeUTF16Fixed("Alice", 20))
	copy(payload[42:], encodeUTF16Fixed("Good game", 256))
	writeNetPacket(t, conn, STOCChat2, payload)

	select {
	case got := <-chats:
		if got.Sender != "Alice" || got.Text != "Good game" {
			t.Fatalf("chat = %+v, want Alice: Good game", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Chat2")
	}

	payload[0] = 2 // PTYPE_SYSTEM
	copy(payload[2:42], encodeUTF16Fixed("EDOPro", 20))
	copy(payload[42:], encodeUTF16Fixed("Duel will start soon", 256))
	writeNetPacket(t, conn, STOCChat2, payload)
	select {
	case got := <-chats:
		if got.Sender != "EDOPro" || got.Text != "Duel will start soon" {
			t.Fatalf("system Chat2 = %+v, want EDOPro: Duel will start soon", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for system Chat2")
	}
}

func TestNetClientReadsTagModeFromHostInfoModeByte(t *testing.T) {
	lobbyUpdates := make(chan LobbyState, 8)
	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			var lobby LobbyState
			update(&lobby)
			lobbyUpdates <- lobby
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	tagHostInfo := make([]byte, 68)
	tagHostInfo[5] = 2 // MODE_TAG
	tagHostInfo[6] = 5 // MR5
	writeNetPacket(t, conn, STOCJoinGame, tagHostInfo)
	select {
	case lobby := <-lobbyUpdates:
		if !lobby.IsTag {
			t.Fatal("Tag room was not detected from HostInfo.mode")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Tag room state")
	}

	ordinaryHostInfo := make([]byte, 68)
	ordinaryHostInfo[5] = 0 // MODE_SINGLE
	ordinaryHostInfo[6] = 2 // MR2 must not imply Tag
	writeNetPacket(t, conn, STOCJoinGame, ordinaryHostInfo)
	select {
	case lobby := <-lobbyUpdates:
		if lobby.IsTag {
			t.Fatal("MR2 single room was incorrectly detected as Tag")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for single room state")
	}
}

func TestNetClientDecodesTimeLimitPaddingAndConfirmsOnlyLocalTimer(t *testing.T) {
	type timeUpdate struct {
		player  uint8
		seconds int
	}
	updates := make(chan timeUpdate, 2)
	client := &NetClient{
		Name: "Alice",
		OnTimeLimit: func(player uint8, seconds int) bool {
			updates <- timeUpdate{player: player, seconds: seconds}
			return player == 0
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	// STOC_TimeLimit is { uint8 player; uint8 padding; uint16 left_time; }.
	writeNetPacket(t, conn, STOCTimeLimit, []byte{1, 0, 2, 1}) // 258 seconds
	select {
	case got := <-updates:
		if got != (timeUpdate{player: 1, seconds: 258}) {
			t.Fatalf("time update = %+v, want player 1 with 258 seconds", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for opponent timer update")
	}

	_ = conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	var header [2]byte
	if _, err := io.ReadFull(conn, header[:]); err == nil {
		t.Fatal("received CTOS_TIME_CONFIRM for opponent's timer")
	}
	_ = conn.SetReadDeadline(time.Time{})

	writeNetPacket(t, conn, STOCTimeLimit, []byte{0, 0, 3, 0})
	select {
	case got := <-updates:
		if got != (timeUpdate{player: 0, seconds: 3}) {
			t.Fatalf("time update = %+v, want local player with 3 seconds", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for local timer update")
	}
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSTimeConfirm || len(payload) != 0 {
		t.Fatalf("time confirmation packet = (%#x, %v), want CTOS_TIME_CONFIRM", proto, payload)
	}
}

func TestNetClientKeepsSixPlayerRelayLobbySlots(t *testing.T) {
	var current LobbyState
	var currentMu sync.Mutex
	lobbyUpdates := make(chan LobbyState, 8)
	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			currentMu.Lock()
			update(&current)
			snapshot := current
			currentMu.Unlock()
			lobbyUpdates <- snapshot
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	relayHostInfo := make([]byte, 68)
	relayHostInfo[5] = 3 // relay mode
	binary.LittleEndian.PutUint32(relayHostInfo[32:36], 3)
	binary.LittleEndian.PutUint32(relayHostInfo[36:40], 3)
	writeNetPacket(t, conn, STOCJoinGame, relayHostInfo)
	select {
	case lobby := <-lobbyUpdates:
		if lobby.PlayerCount != 6 {
			t.Fatalf("relay player count = %d, want 6", lobby.PlayerCount)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for relay room state")
	}

	playerEnter := append(encodeUTF16Fixed("Duelist Six", 20), byte(5))
	writeNetPacket(t, conn, STOCHSPlayerEnter, playerEnter)
	select {
	case lobby := <-lobbyUpdates:
		if lobby.Players[5] != "Duelist Six" {
			t.Fatalf("sixth player slot = %q, want Duelist Six", lobby.Players[5])
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for sixth player")
	}
}
