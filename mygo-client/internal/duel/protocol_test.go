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
	if got := binary.LittleEndian.Uint16(payload[0:2]); got != 0x1362 {
		t.Fatalf("SrvPro protocol version = %#x, want %#x", got, 0x1362)
	}
	if got := binary.LittleEndian.Uint32(payload[4:8]); got != gameID {
		t.Fatalf("SrvPro game ID = %#x, want %#x", got, gameID)
	}
	if got := decodeUTF16Z(payload[8:48]); got != "room-pass" {
		t.Fatalf("SrvPro password = %q, want room-pass", got)
	}
}

func TestConnectCreatesSrvProRoomViaJoinGame(t *testing.T) {
	client := &NetClient{
		Name:     "Alice",
		IsSrvPro: true,
		CreateRoom: &data.RoomPreset{
			Mode:         "Tag (2v2)",
			AllowedCards: "OCG",
			Rule:         "MR4",
			LP:           "16000",
			NoCheck:      true,
			NoShuffle:    true,
			Password:     "sec",
		},
	}
	conn := acceptNetClient(t, client)

	if proto, _ := readNetPacket(t, conn); proto != CTOSPlayerInfo {
		t.Fatalf("first packet = %#x, want CTOS_PLAYER_INFO", proto)
	}
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSJoinGame {
		t.Fatalf("second packet = %#x, want CTOS_JOIN_GAME for SrvPro room creation", proto)
	}
	if len(payload) != 48 {
		t.Fatalf("SrvPro create-room payload length = %d, want 48", len(payload))
	}
	if got := binary.LittleEndian.Uint16(payload[0:2]); got != SrvProClientVersion {
		t.Fatalf("SrvPro protocol version = %#x, want %#x", got, SrvProClientVersion)
	}
	wantPass := "T,OO,MR4,LP16000,NC,NS#sec"
	// UTF-16 fixed buffer holds up to 19 code units + NUL, so verify prefix matches encoded room code.
	wantEncoded := decodeUTF16Z(encodeUTF16Fixed(wantPass, 20))
	if got := decodeUTF16Z(payload[8:48]); got != wantEncoded {
		t.Fatalf("SrvPro room code = %q, want %q", got, wantEncoded)
	}
}

func TestConnectCreatesSrvProRoomUsesFallbackPasswordAndVersionOverride(t *testing.T) {
	client := &NetClient{
		Name:          "Alice",
		Pass:          "fallback",
		IsSrvPro:      true,
		SrvProVersion: 0x1361,
		CreateRoom: &data.RoomPreset{
			Mode:         "Match (Bo3)",
			AllowedCards: "OCG",
			Rule:         "MR5",
			LP:           "8000",
			Hand:         "5",
			Draw:         "1",
			Time:         "180",
		},
	}
	conn := acceptNetClient(t, client)

	_, _ = readNetPacket(t, conn) // CTOS_PLAYER_INFO
	proto, payload := readNetPacket(t, conn)
	if proto != CTOSJoinGame {
		t.Fatalf("second packet = %#x, want CTOS_JOIN_GAME", proto)
	}
	if got := binary.LittleEndian.Uint16(payload[0:2]); got != 0x1361 {
		t.Fatalf("SrvPro protocol version = %#x, want override %#x", got, 0x1361)
	}
	if got := decodeUTF16Z(payload[8:48]); got != "M,OO#fallback" {
		t.Fatalf("SrvPro room code = %q, want %q", got, "M,OO#fallback")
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

func TestCreateGamePayloadEncodesFullEDOProOptions(t *testing.T) {
	payload := encodeCreateGamePayload("Alice", "secret", data.RoomPreset{
		BanlistHash:  0xDEADBEEF,
		AllowedCards: "TCG",
		Mode:         "Relay",
		Rule:         "TCG MR5",
		LP:           "12000",
		Hand:         "6",
		Draw:         "2",
		Time:         "300",
		Team1:        "3",
		Team2:        "2",
		BestOf:       "5",
		Relay:        true,
		NoCheck:      true,
		NoShuffle:    true,
		MainMin:      "30",
		MainMax:      "50",
		ExtraMin:     "2",
		ExtraMax:     "10",
		SideMin:      "0",
		SideMax:      "12",
		Notes:        "Casual TCG Relay — have fun!",
	})
	if len(payload) != 348 {
		t.Fatalf("payload len = %d, want 348", len(payload))
	}
	if got := binary.LittleEndian.Uint32(payload[0:4]); got != 0xDEADBEEF {
		t.Fatalf("lflist = %#x, want 0xdeadbeef", got)
	}
	if payload[4] != 1 { // TCG
		t.Fatalf("rule (allowed cards) = %d, want 1 (TCG)", payload[4])
	}
	if payload[5] != 3 { // Relay mode
		t.Fatalf("mode = %d, want 3 (Relay)", payload[5])
	}
	if payload[7] != 1 || payload[8] != 1 {
		t.Fatalf("no_check/no_shuffle = %d/%d, want 1/1", payload[7], payload[8])
	}
	if got := binary.LittleEndian.Uint32(payload[12:16]); got != 12000 {
		t.Fatalf("start_lp = %d, want 12000", got)
	}
	if payload[16] != 6 || payload[17] != 2 {
		t.Fatalf("start_hand/draw_count = %d/%d, want 6/2", payload[16], payload[17])
	}
	if got := binary.LittleEndian.Uint16(payload[18:20]); got != 300 {
		t.Fatalf("time_limit = %d, want 300", got)
	}
	if got := binary.LittleEndian.Uint32(payload[20:24]); got != 1 { // duelTCGSegocNonPublic high bit
		t.Fatalf("duel_flag_high = %#x, want 0x1", got)
	}
	if got := int32(binary.LittleEndian.Uint32(payload[32:36])); got != 3 {
		t.Fatalf("team1 = %d, want 3", got)
	}
	if got := int32(binary.LittleEndian.Uint32(payload[36:40])); got != 2 {
		t.Fatalf("team2 = %d, want 2", got)
	}
	if got := int32(binary.LittleEndian.Uint32(payload[40:44])); got != 5 {
		t.Fatalf("best_of = %d, want 5", got)
	}
	wantLow := uint32(0x2E800) | uint32(data.DuelFlagRelay()) | 0x10 // MR5 | DUEL_RELAY | DUEL_PSEUDO_SHUFFLE
	if got := binary.LittleEndian.Uint32(payload[44:48]); got != wantLow {
		t.Fatalf("duel_flag_low = %#x, want %#x", got, wantLow)
	}
	// Custom DeckSizes (offset 54..65)
	if minM, maxM := binary.LittleEndian.Uint16(payload[54:56]), binary.LittleEndian.Uint16(payload[56:58]); minM != 30 || maxM != 50 {
		t.Fatalf("main deck sizes = %d..%d, want 30..50", minM, maxM)
	}
	if minE, maxE := binary.LittleEndian.Uint16(payload[58:60]), binary.LittleEndian.Uint16(payload[60:62]); minE != 2 || maxE != 10 {
		t.Fatalf("extra deck sizes = %d..%d, want 2..10", minE, maxE)
	}
	if minS, maxS := binary.LittleEndian.Uint16(payload[62:64]), binary.LittleEndian.Uint16(payload[64:66]); minS != 0 || maxS != 12 {
		t.Fatalf("side deck sizes = %d..%d, want 0..12", minS, maxS)
	}
	// UTF-8 Notes (offset 148..348)
	notesBytes := payload[148:348]
	nul := 0
	for nul < len(notesBytes) && notesBytes[nul] != 0 {
		nul++
	}
	if got := string(notesBytes[:nul]); got != "Casual TCG Relay — have fun!" {
		t.Fatalf("notes = %q, want %q", got, "Casual TCG Relay — have fun!")
	}

	// Verify NoCheckSize forces {0, 999} across Main/Extra/Side and GOAT sets forbiddentypes
	goatPayload := encodeCreateGamePayload("Alice", "", data.RoomPreset{
		Rule:        "GOAT",
		NoCheckSize: true,
	})
	if got := binary.LittleEndian.Uint32(goatPayload[48:52]); got == 0 {
		t.Fatalf("expected non-zero forbiddentypes for GOAT Format")
	}
	for off := 54; off < 66; off += 4 {
		lo := binary.LittleEndian.Uint16(goatPayload[off : off+2])
		hi := binary.LittleEndian.Uint16(goatPayload[off+2 : off+4])
		if lo != 0 || hi != 999 {
			t.Fatalf("NoCheckSize deck range at %d = %d..%d, want 0..999", off, lo, hi)
		}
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

	// Place local player in P4 (slot 3), then move P4 -> P5 via STOC_HS_PLAYER_CHANGE.
	writeNetPacket(t, conn, STOCTypeChange, []byte{3})
	<-lobbyUpdates
	writeNetPacket(t, conn, STOCHSPlayerEnter, append(encodeUTF16Fixed("Alice", 20), byte(3)))
	<-lobbyUpdates
	writeNetPacket(t, conn, STOCHSPlayerChange, []byte{(3 << 4) | 4})
	select {
	case lobby := <-lobbyUpdates:
		if lobby.Players[3] != "" || lobby.Players[4] != "Alice" || lobby.SelfSlot != 4 {
			t.Fatalf("after slot move P4->P5: players=%v self=%d", lobby.Players, lobby.SelfSlot)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for slot move update")
	}

	// Self-move (pos == dst) must never clear the player's name.
	writeNetPacket(t, conn, STOCHSPlayerChange, []byte{(4 << 4) | 4})
	select {
	case lobby := <-lobbyUpdates:
		if lobby.Players[4] != "Alice" {
			t.Fatalf("self-move cleared player name: players=%v", lobby.Players)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for self-move noop")
	}
}

func TestLobbyMoveStepsAndWirePackets(t *testing.T) {
	// 3vs3 scenario: P1..P3 filled, P4=(You), P5=open, P6=filled.
	lb3v3 := LobbyState{
		InLobby:     true,
		PlayerCount: 6,
		Team1:       3,
		Team2:       3,
		SelfSlot:    3,
		Players:     [6]string{"P1", "P2", "P3", "You", "", "P6"},
		Ready:       [6]bool{true, true, true, false, false, true},
	}
	if got := LobbyMoveSteps(lb3v3, 4); got != 1 {
		t.Fatalf("3v3 P4->P5 steps = %d, want 1", got)
	}
	if got := LobbyMoveSteps(lb3v3, 0); got != 0 {
		t.Fatalf("occupied target steps = %d, want 0", got)
	}
	if got := LobbyMoveSteps(lb3v3, 3); got != 0 {
		t.Fatalf("current slot steps = %d, want 0", got)
	}

	// Ready duelist cannot move until unready.
	lbReady := lb3v3
	lbReady.Ready[3] = true
	if got := LobbyMoveSteps(lbReady, 4); got != 0 {
		t.Fatalf("ready duelist steps = %d, want 0", got)
	}

	// Multi-empty wrap-around: P1=open, P2..P3=full, P4=(You), P5=open, P6=full.
	lbWrap := LobbyState{
		InLobby:     true,
		PlayerCount: 6,
		Team1:       3,
		Team2:       3,
		SelfSlot:    3,
		Players:     [6]string{"", "P2", "P3", "You", "", "P6"},
	}
	if got := LobbyMoveSteps(lbWrap, 4); got != 1 {
		t.Fatalf("wrap P4->P5 steps = %d, want 1", got)
	}
	if got := LobbyMoveSteps(lbWrap, 0); got != 2 {
		t.Fatalf("wrap P4->P1 steps = %d, want 2", got)
	}

	// Observer joining specific open slot in 3v3: P1=open, P2..P3=full, P4=open, P5=open.
	lbObs := LobbyState{
		InLobby:     true,
		PlayerCount: 6,
		Team1:       3,
		Team2:       3,
		SelfSlot:    7,
		Players:     [6]string{"", "P2", "P3", "", "", "P6"},
	}
	if got := LobbyMoveSteps(lbObs, 0); got != 1 {
		t.Fatalf("observer -> first open P1 steps = %d, want 1", got)
	}
	if got := LobbyMoveSteps(lbObs, 3); got != 2 {
		t.Fatalf("observer -> second open P4 steps = %d, want 2", got)
	}
	if got := LobbyMoveSteps(lbObs, 4); got != 3 {
		t.Fatalf("observer -> third open P5 steps = %d, want 3", got)
	}

	// 1vs1 duelist cannot cycle slots via CTOS_HS_TODUELIST; observer still can join.
	lb1v1 := LobbyState{InLobby: true, PlayerCount: 2, SelfSlot: 0, Players: [6]string{"You", ""}}
	if got := LobbyMoveSteps(lb1v1, 1); got != 0 {
		t.Fatalf("1v1 duelist steps = %d, want 0", got)
	}
	lb1v1Obs := LobbyState{InLobby: true, PlayerCount: 2, SelfSlot: 7, Players: [6]string{"P1", ""}}
	if got := LobbyMoveSteps(lb1v1Obs, 1); got != 1 {
		t.Fatalf("1v1 observer steps = %d, want 1", got)
	}

	// Verify Session.LobbyMoveToSlot sends the exact number of CTOS_HS_TODUELIST packets.
	client := &NetClient{Name: "You"}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game
	sess := &Session{netCli: client, Lobby: lbWrap}
	sess.LobbyMoveToSlot(0) // P4 -> P5 -> P1 (2 packets)
	for i := 0; i < 2; i++ {
		proto, payload := readNetPacket(t, conn)
		if proto != CTOSHSToDuelist || len(payload) != 0 {
			t.Fatalf("packet %d = (%#x, %v), want CTOS_HS_TODUELIST", i, proto, payload)
		}
	}

	// Verify syncOnlinePlayerNames handles 3vs3 teams cleanly.
	st := NewDuelState(nil, "3v3", "Player", "Opponent", 8000)
	syncOnlinePlayerNames(st, &lb3v3, "You")
	if st.PlayerNames[0] != "You & P6" || st.PlayerNames[1] != "P1 & P2 & P3" {
		t.Fatalf("3v3 PlayerNames = %q, want [\"You & P6\" \"P1 & P2 & P3\"]", st.PlayerNames)
	}
}

func TestBo3BestOfDuelFlagsCatchupAndTeammateSurrender(t *testing.T) {
	var current LobbyState
	var mu sync.Mutex
	lobbyUpdates := make(chan LobbyState, 8)
	surrenders := make(chan struct{}, 2)

	client := &NetClient{
		Name: "Alice",
		OnLobby: func(update func(*LobbyState)) {
			mu.Lock()
			update(&current)
			snap := current
			mu.Unlock()
			lobbyUpdates <- snap
		},
		OnTeammateSurrender: func() {
			surrenders <- struct{}{}
		},
	}
	conn := acceptNetClient(t, client)
	_, _ = readNetPacket(t, conn) // player info
	_, _ = readNetPacket(t, conn) // join game

	rushFlags, _ := data.HostMasterRuleFlags("Rush")
	hostInfo := make([]byte, 68)
	hostInfo[5] = 2 // Tag mode, yet BestOf=3 -> must still set IsMatch=true
	binary.LittleEndian.PutUint32(hostInfo[20:24], uint32(rushFlags>>32))
	binary.LittleEndian.PutUint32(hostInfo[24:28], 4043399681) // EDOPro handshake
	binary.LittleEndian.PutUint32(hostInfo[32:36], 2)
	binary.LittleEndian.PutUint32(hostInfo[36:40], 2)
	binary.LittleEndian.PutUint32(hostInfo[40:44], 3) // Best-of-3
	binary.LittleEndian.PutUint32(hostInfo[44:48], uint32(rushFlags&0xffffffff))
	writeNetPacket(t, conn, STOCJoinGame, hostInfo)

	select {
	case lb := <-lobbyUpdates:
		if !lb.IsMatch || lb.BestOf != 3 {
			t.Fatalf("expected BestOf=3 IsMatch=true, got IsMatch=%v BestOf=%d", lb.IsMatch, lb.BestOf)
		}
		if lb.DuelFlags != rushFlags {
			t.Fatalf("DuelFlags = %#x, want %#x", lb.DuelFlags, rushFlags)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for STOCJoinGame")
	}

	writeNetPacket(t, conn, STOCCatchup, []byte{1})
	select {
	case lb := <-lobbyUpdates:
		if !lb.CatchingUp {
			t.Fatal("expected CatchingUp=true after STOCCatchup(1)")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for STOCCatchup(1)")
	}

	writeNetPacket(t, conn, STOCCatchup, []byte{0})
	select {
	case lb := <-lobbyUpdates:
		if lb.CatchingUp {
			t.Fatal("expected CatchingUp=false after STOCCatchup(0)")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for STOCCatchup(0)")
	}

	writeNetPacket(t, conn, STOCTeammateSurrender, nil)
	select {
	case <-surrenders:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for OnTeammateSurrender")
	}
}

func TestMsgTagSwapUpdatesHandDeckAndExtra(t *testing.T) {
	st := NewDuelState(nil, "Tag", "P1", "P2", 8000)
	st.LocalPlayer = 0
	st.SetKnownZoneCard(0, LocHand, 0, 12345)

	// Non-compat (EDOPro 32-bit counts): player=0, deck=28, extra=2 (1 face-up), hand=2.
	var payload []byte
	appendU32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		payload = append(payload, b[:]...)
	}
	payload = append(payload, 0) // player 0
	appendU32(28)                // mcount
	appendU32(2)                 // ecount
	appendU32(1)                 // pcount (top 1 extra card face-up)
	appendU32(2)                 // hcount
	appendU32(89631139)          // topcode
	// Hand (code, pos) x2
	appendU32(160001017)
	appendU32(PosFaceUpAttack)
	appendU32(160001025)
	appendU32(PosFaceUpAttack)
	// Extra (code, pos) x2
	appendU32(100001)
	appendU32(PosFaceDownAttack)
	appendU32(100002)
	appendU32(PosFaceUpAttack)

	st.ApplyMessage(MsgTagSwap, payload, false)
	if st.DeckCount[0] != 28 || st.ExtraCount[0] != 2 || len(st.Hand[0]) != 2 || len(st.Extra[0]) != 2 {
		t.Fatalf("non-compat TagSwap counts: deck=%d extra=%d hand=%d exLen=%d", st.DeckCount[0], st.ExtraCount[0], len(st.Hand[0]), len(st.Extra[0]))
	}
	if st.Hand[0][0].Code != 160001017 || st.Hand[0][1].Code != 160001025 {
		t.Fatalf("non-compat TagSwap hand codes = [%d %d]", st.Hand[0][0].Code, st.Hand[0][1].Code)
	}
	if st.Extra[0][1].Code != 100002 || st.Extra[0][1].Pos&PosFaceUp == 0 {
		t.Fatalf("non-compat TagSwap extra[1] = %+v", st.Extra[0][1])
	}
	if len(st.KnownZoneCards) != 0 {
		t.Fatalf("expected stale KnownZoneCards cleared on TagSwap, got %v", st.KnownZoneCards)
	}

	// Compat (8-bit counts): player=1, deck=15, extra=1 (0 face-up), hand=1.
	compatPayload := []byte{1, 15, 1, 0, 1}
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], 0) // topcode
	compatPayload = append(compatPayload, b[:]...)
	binary.LittleEndian.PutUint32(b[:], 46986414|0x80000000) // face-up hand card
	compatPayload = append(compatPayload, b[:]...)
	binary.LittleEndian.PutUint32(b[:], 23995346) // face-down extra card
	compatPayload = append(compatPayload, b[:]...)

	st.ApplyMessage(MsgTagSwap, compatPayload, true)
	if st.DeckCount[1] != 15 || st.ExtraCount[1] != 1 || len(st.Hand[1]) != 1 || st.Hand[1][0].Code != 46986414 {
		t.Fatalf("compat TagSwap failed: deck=%d extra=%d hand=%+v", st.DeckCount[1], st.ExtraCount[1], st.Hand[1])
	}
}

func TestRushDuelSoloRulesAndBotAI(t *testing.T) {
	flags, _, rule := SoloFormatDuelRules("rush")
	if rule != 6 {
		t.Fatalf("rush duelRule = %d, want 6", rule)
	}
	db := &data.CardDB{
		Cards: map[uint32]*data.Card{
			160001017: {ID: 160001017, Name: "Sevens Road Magician", Type: data.TypeMonster | data.TypeEffect, LevelRaw: 7, ATK: 2100, DEF: 1500, OT: data.ScopeRush},
			160001001: {ID: 160001001, Name: "Rush Spell", Type: data.TypeSpell, OT: data.ScopeRush},
		},
	}
	st := NewDuelState(db, "Rush", "Player", "CPU", 8000)
	st.DuelFlags = flags
	if !st.IsThreeColumnField() || !st.IsRushDuel() || st.HasEMZone() || !st.HasExtraDeckRitual() {
		t.Fatalf("Rush DuelState flags mismatch: 3col=%v rush=%v emz=%v exRit=%v",
			st.IsThreeColumnField(), st.IsRushDuel(), st.HasEMZone(), st.HasExtraDeckRitual())
	}

	// In Rush Duel, bot should set a Normal Spell so it cycles its hand for draw-until-5 next turn.
	st.Hand[0] = []*FieldCard{{Con: 0, Loc: LocHand, Seq: 0, Code: 160001001}}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 4, Index: 0, Code: 160001001, Loc: LocHand}, // Set Normal Spell
		},
	}
	resp := computeBotResponse(st, 0)
	got := binary.LittleEndian.Uint32(resp)
	if got != 4 { // (index 0 << 16) | category 4
		t.Fatalf("Rush bot response for setting Normal Spell = %#x, want 0x4 (Set S/T)", got)
	}

	// Maximum Summon AI: when [L], Center, and [R] are all in hand, always prioritize Maximum SpSummon
	// over Normal Summoning individual pieces!
	db.Cards[160202010] = &data.Card{ID: 160202010, Name: "Yggdrago the Sky Emperor [L]", Type: data.TypeMonster | data.TypeEffect | data.TypeMaximum, LevelRaw: 4, ATK: 900, OT: data.ScopeRush}
	db.Cards[160202011] = &data.Card{ID: 160202011, Name: "Yggdrago the Sky Emperor", Type: data.TypeMonster | data.TypeEffect | data.TypeMaximum, LevelRaw: 10, ATK: 2000, OT: data.ScopeRush}
	db.Cards[160202012] = &data.Card{ID: 160202012, Name: "Yggdrago the Sky Emperor [R]", Type: data.TypeMonster | data.TypeEffect | data.TypeMaximum, LevelRaw: 3, ATK: 600, OT: data.ScopeRush}
	db.Cards[160301005] = &data.Card{ID: 160301005, Name: "Dark Sorcerer", Type: data.TypeMonster | data.TypeNormal, LevelRaw: 4, ATK: 1500, OT: data.ScopeRush}

	st.Hand[0] = []*FieldCard{
		{Con: 0, Loc: LocHand, Seq: 0, Code: 160202010},
		{Con: 0, Loc: LocHand, Seq: 1, Code: 160202011},
		{Con: 0, Loc: LocHand, Seq: 2, Code: 160202012},
		{Con: 0, Loc: LocHand, Seq: 3, Code: 160301005},
	}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 0, Index: 0, Code: 160202010, Loc: LocHand}, // Normal Summon [L]
			{Category: 0, Index: 1, Code: 160301005, Loc: LocHand}, // Normal Summon Dark Sorcerer
			{Category: 1, Index: 0, Code: 160202011, Loc: LocHand}, // Maximum Summon Yggdrago
		},
	}
	maxResp := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if maxResp != 1 { // (index 0 << 16) | category 1 (SpSummon)
		t.Fatalf("Rush bot failed to prioritize Maximum Summon, got %#x want 0x1", maxResp)
	}

	// Partial 2-of-3 Maximum pieces with board presence: prefer summoning Dark Sorcerer over breaking up [L]+[C].
	st.MZone[0][2] = &FieldCard{Con: 0, Loc: LocMZone, Seq: 2, Code: 160301005, ATK: 1500, Pos: PosFaceUpAttack}
	st.Hand[0] = []*FieldCard{
		{Con: 0, Loc: LocHand, Seq: 0, Code: 160202010},
		{Con: 0, Loc: LocHand, Seq: 1, Code: 160202011},
		{Con: 0, Loc: LocHand, Seq: 2, Code: 160301005},
	}
	st.ActivePrompt = Prompt{
		Kind:   PromptIdleCmd,
		Player: 0,
		Actions: []ActionOption{
			{Category: 0, Index: 0, Code: 160202010, Loc: LocHand}, // Normal Summon [L]
			{Category: 0, Index: 1, Code: 160301005, Loc: LocHand}, // Normal Summon Dark Sorcerer
		},
	}
	holdResp := binary.LittleEndian.Uint32(computeBotResponse(st, 0))
	if holdResp != (1<<16)|0 { // index 1 (Dark Sorcerer), category 0
		t.Fatalf("Rush bot broke up 2-of-3 Maximum pieces instead of summoning Dark Sorcerer: got %#x", holdResp)
	}
}
