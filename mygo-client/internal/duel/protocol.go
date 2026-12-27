package duel

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"edopromod/mygo-client/internal/data"
)

// Wire packet IDs matching gframe/network.h & gframe/srvpro_shim.h.
const (
	CTOSResponse        uint8 = 0x01
	CTOSUpdateDeck      uint8 = 0x02
	CTOSHandResult      uint8 = 0x03
	CTOSTPResult        uint8 = 0x04
	CTOSPlayerInfo      uint8 = 0x10
	CTOSCreateGame      uint8 = 0x11
	CTOSJoinGame        uint8 = 0x12
	CTOSLeaveGame       uint8 = 0x13
	CTOSSurrender       uint8 = 0x14
	CTOSTimeConfirm     uint8 = 0x15
	CTOSChat            uint8 = 0x16
	CTOSHSToDuelist     uint8 = 0x20
	CTOSHSToObserver    uint8 = 0x21
	CTOSHSReady         uint8 = 0x22
	CTOSHSNotReady      uint8 = 0x23
	CTOSHSKick          uint8 = 0x24
	CTOSHSStart         uint8 = 0x25
	CTOSRematchResponse uint8 = 0xf0

	STOCGameMsg        uint8 = 0x01
	STOCErrorMsg       uint8 = 0x02
	STOCSelectHand     uint8 = 0x03
	STOCSelectTP       uint8 = 0x04
	STOCHandResult     uint8 = 0x05
	STOCTPResult       uint8 = 0x06
	STOCChangeSide     uint8 = 0x07
	STOCWaitingSide    uint8 = 0x08
	STOCCreateGame     uint8 = 0x11
	STOCJoinGame       uint8 = 0x12
	STOCTypeChange     uint8 = 0x13
	STOCDuelStart      uint8 = 0x15
	STOCDuelEnd        uint8 = 0x16
	STOCReplay         uint8 = 0x17
	STOCTimeLimit      uint8 = 0x18
	STOCChat           uint8 = 0x19
	STOCHSPlayerEnter  uint8 = 0x20
	STOCHSPlayerChange uint8 = 0x21
	STOCHSWatchChange  uint8 = 0x22
	STOCRematch        uint8 = 0xf1
	STOCWaitingRematch uint8 = 0xf2
	STOCChat2          uint8 = 0xf3
	STOCNewReplay      uint8 = 0x30

	PlayerChangeObserve  uint8 = 0x08
	PlayerChangeReady    uint8 = 0x09
	PlayerChangeNotReady uint8 = 0x0a
	PlayerChangeLeave    uint8 = 0x0b

	// EDOPro v41.0.2 core client version (client 41.0, core 11.0 -> 0x000b0029) & PRO_VERSION 0x1354
	EDOProProVersion    uint16 = 0x1354
	EDOProClientVersion uint32 = 41 | (0 << 8) | (11 << 16) | (0 << 24)
	SrvProWireV1361     uint16 = 0x1361
	SrvProClientVersion uint16 = 0x1362
)

// LobbyState mirrors vanilla EDOPro's Host/Join Waiting Room & Side Decking state.
type LobbyState struct {
	InLobby        bool
	IsHost         bool
	SelfSlot       int // 0..5 for duelist, 7 for spectator
	IsMatch        bool
	IsTag          bool
	MatchGame      int    // 1-based game number in Bo-3 match
	MatchScore     [2]int // [0]=local wins, [1]=opponent wins
	MatchEnded     bool
	PlayerCount    int
	RoomID         uint32
	Players        [6]string
	Ready          [6]bool
	Observers      int
	SideDecking    bool
	WaitingSide    bool
	RematchPending bool
	WaitingRematch bool
	StatusText     string
	DeckError      string
	DeckErrorCard  uint32
}

type queuedPacket struct {
	frame    []byte
	done     chan error
	probeRTT bool
}

// NetClient implements the YGOPro / EDOPro / SrvPro TCP duel protocol in pure Go.
type NetClient struct {
	Root          string
	Host          string
	Port          int
	WSURL         string // Optional ws:// or wss:// URL (auto-detected if Host starts with ws:// or wss://)
	GameID        uint32 // EDOPro roomid when joining an existing room on an EDOPro server
	Pass          string
	IsSrvPro      bool
	SrvProVersion uint16
	Name          string
	Deck          *data.Deck
	DB            *data.CardDB
	CreateRoom    *data.RoomPreset
	compatMode    bool

	conn           net.Conn
	transport      string // "TCP", "WS", or "WSS"
	sendMu         sync.Mutex
	writeMu        sync.Mutex
	sendCh         chan queuedPacket
	writeStop      chan struct{}
	closed         bool
	errOnce        sync.Once
	lobbyDirty     atomic.Bool
	rttMs          atomic.Int64
	lastRecvAt     atomic.Int64
	pendingProbeAt atomic.Int64

	OnStatus       func(status string)
	OnChat         func(sender, text string)
	OnSelectHand   func()
	OnHandResult   func(local, opponent uint8)
	OnSelectTP     func()
	OnGameMsg      func(msgType uint8, payload []byte, compat bool)
	OnError        func(err error)
	OnLobby        func(fn func(*LobbyState))
	OnTimeLimit    func(player uint8, leftSec int) (confirm bool)
	OnPlayerJoin   func()
	OnServerReplay func(payload []byte)
	OnRTT          func(rttMs int, transport string)
}

// RTTMs returns the latest smoothed round-trip latency estimate in milliseconds (0 if unknown).
func (c *NetClient) RTTMs() int {
	if c == nil {
		return 0
	}
	return int(c.rttMs.Load())
}

// Transport returns "TCP", "WS", or "WSS".
func (c *NetClient) Transport() string {
	if c == nil || c.transport == "" {
		return "TCP"
	}
	return c.transport
}

func (c *NetClient) recordRTT(d time.Duration) {
	if c == nil || d <= 0 || d > 30*time.Second {
		return
	}
	sample := d.Milliseconds()
	if sample < 1 {
		sample = 1
	}
	prev := c.rttMs.Load()
	next := sample
	if prev > 0 {
		// Smooth jitter with a 75/25 EWMA while reacting quickly to spikes.
		next = (prev*3 + sample + 2) / 4
	}
	c.rttMs.Store(next)
	if c.OnRTT != nil && (prev == 0 || absInt64(next-prev) >= 2) {
		c.OnRTT(int(next), c.Transport())
	}
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (c *NetClient) reportConnError(err error) {
	if c == nil || err == nil || c.isClosed() {
		return
	}
	c.errOnce.Do(func() {
		if c.OnError != nil {
			c.OnError(err)
		}
	})
}

func (c *NetClient) Connect() error {
	var (
		conn net.Conn
		err  error
	)
	dialStart := time.Now()
	if wsTarget := resolveWebSocketTarget(c.WSURL, c.Host, c.Port); wsTarget != "" {
		if strings.HasPrefix(strings.ToLower(wsTarget), "wss://") {
			c.transport = "WSS"
		} else {
			c.transport = "WS"
		}
		conn, err = dialWebSocket(wsTarget, 8*time.Second)
	} else {
		c.transport = "TCP"
		addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
		dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 15 * time.Second}
		conn, err = dialer.Dial("tcp", addr)
		if err == nil {
			configureTCPConn(conn)
		}
	}
	if err != nil {
		return err
	}
	dialRTT := time.Since(dialStart)
	if dialRTT <= 0 {
		dialRTT = time.Millisecond
	}
	if ws, ok := conn.(*wsConn); ok {
		ws.SetOnRTT(c.recordRTT)
	}
	c.lobbyDirty.Store(true)
	c.lastRecvAt.Store(time.Now().UnixNano())
	c.sendMu.Lock()
	c.conn = conn
	c.sendMu.Unlock()
	c.recordRTT(dialRTT)

	// 1. Send CTOS_PLAYER_INFO (40 bytes UTF-16LE nickname)
	nameBuf := encodeUTF16Fixed(c.Name, 20)
	if err := c.sendPacket(CTOSPlayerInfo, nameBuf); err != nil {
		_ = conn.Close()
		return err
	}

	if c.CreateRoom != nil && !c.IsSrvPro {
		payload := encodeCreateGamePayload(c.Name, c.Pass, *c.CreateRoom)
		if err := c.sendPacket(CTOSCreateGame, payload); err != nil {
			_ = conn.Close()
			return err
		}
		c.startLoops()
		return nil
	}

	// 2. Send CTOS_JOIN_GAME (48 bytes for SrvPro, 52 bytes with gameid + ClientVersion for EDOPro).
	// On SrvPro servers, room creation is encoded into the CTOS_JOIN_GAME password string (e.g. M,OO#pass).
	joinPass := c.Pass
	if c.CreateRoom != nil && c.IsSrvPro {
		joinPass = encodeSrvProCreateRoomPass(c.Pass, *c.CreateRoom)
	}
	passBuf := encodeUTF16Fixed(joinPass, 20)
	var join []byte
	if c.IsSrvPro {
		if c.SrvProVersion == 0 {
			c.SrvProVersion = SrvProClientVersion
		}
		join = make([]byte, 48)
		binary.LittleEndian.PutUint16(join[0:2], c.SrvProVersion)
		binary.LittleEndian.PutUint32(join[4:8], c.GameID)
		copy(join[8:48], passBuf)
	} else {
		join = make([]byte, 52)
		binary.LittleEndian.PutUint16(join[0:2], EDOProProVersion)
		binary.LittleEndian.PutUint32(join[4:8], c.GameID)
		copy(join[8:48], passBuf)
		binary.LittleEndian.PutUint32(join[48:52], EDOProClientVersion)
	}
	if err := c.sendPacket(CTOSJoinGame, join); err != nil {
		_ = conn.Close()
		return err
	}

	c.startLoops()
	return nil
}

func (c *NetClient) startLoops() {
	c.sendMu.Lock()
	if c.closed {
		c.sendMu.Unlock()
		return
	}
	if c.sendCh == nil {
		c.sendCh = make(chan queuedPacket, 128)
		c.writeStop = make(chan struct{})
		go c.writeLoop(c.sendCh, c.writeStop)
	}
	c.sendMu.Unlock()
	go c.readLoop()
}

func encodeSrvProCreateRoomPass(fallbackPass string, preset data.RoomPreset) string {
	if strings.TrimSpace(preset.Password) == "" {
		preset.Password = fallbackPass
	}
	return data.BuildRoomCode(preset)
}

func encodeCreateGamePayload(playerName, fallbackPass string, preset data.RoomPreset) []byte {
	const hostInfoSize = 68
	const nameOffset = hostInfoSize
	const passOffset = nameOffset + 40
	const notesOffset = passOffset + 40
	buf := make([]byte, notesOffset+200)

	// CTOS_CreateGame begins with the 68-byte EDOPro HostInfo structure (gframe/network.h).
	binary.LittleEndian.PutUint32(buf[0:4], preset.BanlistHash)
	buf[4] = data.AllowedCardsToRule(preset.AllowedCards)

	mode := uint8(1) // match
	defaultTeam := 1
	defaultBestOf := 3
	switch preset.Mode {
	case "Single (Bo1)":
		mode = 0
		defaultBestOf = 1
	case "Tag (2v2)":
		mode = 2
		defaultTeam = 2
		defaultBestOf = 1
	case "Relay":
		mode = 3
		defaultTeam = 2
		defaultBestOf = 1
	}
	if preset.Relay {
		mode = 3
	}
	buf[5] = mode

	if preset.NoCheck {
		buf[7] = 1
	}
	if preset.NoShuffle {
		buf[8] = 1
	}

	startLP := parseRoomInt(preset.LP, 8000, 2_147_483_647)
	startHand := parseRoomInt(preset.Hand, 5, 255)
	drawCount := parseRoomInt(preset.Draw, 1, 255)
	timeLimit := parseRoomInt(preset.Time, 180, 65_535)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(startLP))
	buf[16] = byte(startHand)
	buf[17] = byte(drawCount)
	binary.LittleEndian.PutUint16(buf[18:20], uint16(timeLimit))

	var flags uint64
	var forbiddenTypes uint32
	if preset.UseCustomFlags || strings.EqualFold(strings.TrimSpace(preset.Rule), "Custom") {
		flags = preset.CustomFlags
		forbiddenTypes = preset.ForbiddenTypes
	} else {
		flags, forbiddenTypes = data.HostMasterRuleFlags(preset.Rule)
		forbiddenTypes |= preset.ForbiddenTypes
	}
	if preset.TCGSegoc {
		flags |= data.DuelFlagTCGSegoc()
	}
	if preset.Relay {
		flags |= data.DuelFlagRelay()
	}
	if preset.NoShuffle {
		flags |= DUEL_PSEUDO_SHUFFLE
	}
	binary.LittleEndian.PutUint32(buf[20:24], uint32(flags>>32))
	binary.LittleEndian.PutUint32(buf[24:28], 4043399681) // SERVER_HANDSHAKE
	copy(buf[28:32], []byte{41, 0, 11, 0})                // client 41.0, core 11.0

	team1 := parseRoomIntRange(preset.Team1, defaultTeam, 1, 6)
	team2 := parseRoomIntRange(preset.Team2, defaultTeam, 1, 6)
	bestOf := parseRoomIntRange(preset.BestOf, defaultBestOf, 1, 99)
	binary.LittleEndian.PutUint32(buf[32:36], uint32(team1))
	binary.LittleEndian.PutUint32(buf[36:40], uint32(team2))
	binary.LittleEndian.PutUint32(buf[40:44], uint32(bestOf))
	binary.LittleEndian.PutUint32(buf[44:48], uint32(flags&0xffffffff))
	binary.LittleEndian.PutUint32(buf[48:52], forbiddenTypes)
	binary.LittleEndian.PutUint16(buf[52:54], preset.ExtraRules)

	if preset.NoCheckSize {
		binary.LittleEndian.PutUint16(buf[54:56], 0)
		binary.LittleEndian.PutUint16(buf[56:58], 999)
		binary.LittleEndian.PutUint16(buf[58:60], 0)
		binary.LittleEndian.PutUint16(buf[60:62], 999)
		binary.LittleEndian.PutUint16(buf[62:64], 0)
		binary.LittleEndian.PutUint16(buf[64:66], 999)
	} else {
		mainMin := parseRoomInt(preset.MainMin, 40, 999)
		mainMax := parseRoomInt(preset.MainMax, 60, 999)
		extraMin := parseRoomInt(preset.ExtraMin, 0, 999)
		extraMax := parseRoomInt(preset.ExtraMax, 15, 999)
		sideMin := parseRoomInt(preset.SideMin, 0, 999)
		sideMax := parseRoomInt(preset.SideMax, 15, 999)
		binary.LittleEndian.PutUint16(buf[54:56], uint16(mainMin))
		binary.LittleEndian.PutUint16(buf[56:58], uint16(mainMax))
		binary.LittleEndian.PutUint16(buf[58:60], uint16(extraMin))
		binary.LittleEndian.PutUint16(buf[60:62], uint16(extraMax))
		binary.LittleEndian.PutUint16(buf[62:64], uint16(sideMin))
		binary.LittleEndian.PutUint16(buf[64:66], uint16(sideMax))
	}

	roomName := preset.Name
	if roomName == "" {
		roomName = playerName
	}
	copy(buf[nameOffset:passOffset], encodeUTF16Fixed(roomName, 20))
	pass := preset.Password
	if pass == "" {
		pass = fallbackPass
	}
	copy(buf[passOffset:notesOffset], encodeUTF16Fixed(pass, 20))
	if notes := strings.TrimSpace(preset.Notes); notes != "" {
		rawNotes := []byte(notes)
		if len(rawNotes) > 199 {
			rawNotes = rawNotes[:199]
		}
		copy(buf[notesOffset:notesOffset+200], rawNotes)
	}
	return buf
}

func parseRoomIntRange(value string, fallback, min, max int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < min || parsed > max {
		return fallback
	}
	return parsed
}

func parseRoomInt(value string, fallback, max int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 || parsed > max {
		return fallback
	}
	return parsed
}

func (c *NetClient) SendDeck(d *data.Deck) error {
	if d == nil {
		return nil
	}
	if c.IsSrvPro && c.DB != nil {
		const cardTypeSkill uint32 = 0x8000000
		for _, id := range d.Main {
			if card := c.DB.Cards[id]; card != nil && card.Type&cardTypeSkill != 0 {
				msg := fmt.Sprintf("Skill card %q is not supported on SrvPro servers — remove it before readying up.", card.Name)
				if c.OnStatus != nil {
					c.OnStatus(msg)
				}
				return fmt.Errorf("%s", msg)
			}
		}
	}
	c.sendMu.Lock()
	c.Deck = d
	c.sendMu.Unlock()
	mainAndExtra := make([]uint32, 0, len(d.Main)+len(d.Extra))
	mainAndExtra = append(mainAndExtra, d.Main...)
	mainAndExtra = append(mainAndExtra, d.Extra...)

	buf := make([]byte, 8+4*(len(mainAndExtra)+len(d.Side)))
	binary.LittleEndian.PutUint32(buf[0:4], uint32(len(mainAndExtra)))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(d.Side)))
	off := 8
	for _, id := range mainAndExtra {
		binary.LittleEndian.PutUint32(buf[off:off+4], id)
		off += 4
	}
	for _, id := range d.Side {
		binary.LittleEndian.PutUint32(buf[off:off+4], id)
		off += 4
	}
	return c.sendPacket(CTOSUpdateDeck, buf)
}

func (c *NetClient) SendReady() error            { return c.sendPacket(CTOSHSReady, nil) }
func (c *NetClient) SendNotReady() error         { return c.sendPacket(CTOSHSNotReady, nil) }
func (c *NetClient) SendStart() error            { return c.sendPacket(CTOSHSStart, nil) }
func (c *NetClient) SendToDuelist() error        { return c.sendPacket(CTOSHSToDuelist, nil) }
func (c *NetClient) SendToObserver() error       { return c.sendPacket(CTOSHSToObserver, nil) }
func (c *NetClient) SendKick(slot uint8) error   { return c.sendPacket(CTOSHSKick, []byte{slot}) }
func (c *NetClient) SendTimeConfirm() error      { return c.sendPacket(CTOSTimeConfirm, nil) }
func (c *NetClient) SendSurrender() error        { return c.sendPacket(CTOSSurrender, nil) }
func (c *NetClient) SendTimeConfirmAsync() error { return c.enqueuePacket(CTOSTimeConfirm, nil, false) }
func (c *NetClient) SendSurrenderAsync() error   { return c.enqueuePacket(CTOSSurrender, nil, false) }
func (c *NetClient) SendHandResultAsync(hand uint8) error {
	return c.enqueuePacket(CTOSHandResult, []byte{hand}, true)
}
func (c *NetClient) SendTPResultAsync(goFirst bool) error {
	v := uint8(0)
	if goFirst {
		v = 1
	}
	return c.enqueuePacket(CTOSTPResult, []byte{v}, true)
}
func (c *NetClient) SendResponseAsync(resp []byte) error {
	return c.enqueuePacket(CTOSResponse, resp, true)
}

func (c *NetClient) SendRematchResponse(accept bool) error {
	result := byte(0)
	if accept {
		result = 1
	}
	if err := c.sendPacket(CTOSRematchResponse, []byte{result}); err != nil {
		return err
	}
	c.updateLobby(func(ls *LobbyState) {
		ls.RematchPending = false
		ls.WaitingRematch = accept
		if accept {
			ls.StatusText = "Waiting for opponent to decide on the rematch..."
		} else {
			ls.StatusText = "Rematch declined"
		}
	})
	return nil
}

func (c *NetClient) SendHandResult(hand uint8) error {
	return c.sendPacket(CTOSHandResult, []byte{hand})
}

func (c *NetClient) SendTPResult(goFirst bool) error {
	v := uint8(0)
	if goFirst {
		v = 1
	}
	return c.sendPacket(CTOSTPResult, []byte{v})
}

func validateChat(msg string) error {
	if strings.IndexByte(msg, 0) >= 0 || len(utf16.Encode([]rune(msg))) > 255 {
		return fmt.Errorf("Chat messages must fit in 255 UTF-16 units and cannot contain a null character.")
	}
	return nil
}

func (c *NetClient) SendChat(msg string) error {
	if msg == "" {
		return nil
	}
	if err := validateChat(msg); err != nil {
		return err
	}
	u16 := utf16.Encode([]rune(msg))
	buf := make([]byte, (len(u16)+1)*2)
	for i, ch := range u16 {
		binary.LittleEndian.PutUint16(buf[i*2:], ch)
	}
	return c.sendPacket(CTOSChat, buf)
}

func (c *NetClient) SendResponse(resp []byte) error {
	return c.sendPacket(CTOSResponse, resp)
}

func (c *NetClient) Close() {
	c.sendMu.Lock()
	if c.closed {
		c.sendMu.Unlock()
		return
	}
	c.closed = true
	conn := c.conn
	stop := c.writeStop
	c.writeStop = nil
	c.sendMu.Unlock()
	if stop != nil {
		close(stop)
	}
	if conn != nil {
		_ = conn.Close()
	}
}

func (c *NetClient) isClosed() bool {
	c.sendMu.Lock()
	closed := c.closed
	c.sendMu.Unlock()
	return closed
}

func buildPacketFrame(proto uint8, payload []byte) ([]byte, error) {
	if len(payload) > int(^uint16(0))-1 {
		return nil, fmt.Errorf("packet payload too large: %d bytes", len(payload))
	}
	pktLen := uint16(1 + len(payload))
	frame := make([]byte, 2+int(pktLen))
	binary.LittleEndian.PutUint16(frame[0:2], pktLen)
	frame[2] = proto
	copy(frame[3:], payload)
	return frame, nil
}

func (c *NetClient) writeRawFrame(conn net.Conn, frame []byte, probeRTT bool) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if probeRTT && c.transport == "TCP" {
		c.pendingProbeAt.Store(time.Now().UnixNano())
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Write(frame)
	_ = conn.SetWriteDeadline(time.Time{})
	return err
}

func (c *NetClient) writeLoop(ch <-chan queuedPacket, stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case pkt := <-ch:
			c.sendMu.Lock()
			closed := c.closed
			conn := c.conn
			c.sendMu.Unlock()
			var err error
			if closed || conn == nil {
				err = fmt.Errorf("connection closed")
			} else {
				err = c.writeRawFrame(conn, pkt.frame, pkt.probeRTT)
			}
			if pkt.done != nil {
				pkt.done <- err
			}
			if err != nil && !c.isClosed() {
				c.reportConnError(fmt.Errorf("send failed: %w", err))
				if conn != nil {
					_ = conn.Close()
				}
				return
			}
		}
	}
}

func shouldProbeRTT(proto uint8) bool {
	switch proto {
	case CTOSResponse, CTOSUpdateDeck, CTOSHSReady, CTOSHandResult, CTOSTPResult:
		return true
	default:
		return false
	}
}

// enqueuePacket queues an outbound CTOS frame for ordered off-thread writing so
// UI clicks and reader callbacks never block on socket congestion.
func (c *NetClient) enqueuePacket(proto uint8, payload []byte, probeRTT bool) error {
	frame, err := buildPacketFrame(proto, payload)
	if err != nil {
		return err
	}
	c.sendMu.Lock()
	if c.closed || c.conn == nil {
		c.sendMu.Unlock()
		return fmt.Errorf("connection closed")
	}
	conn := c.conn
	ch := c.sendCh
	c.sendMu.Unlock()
	if ch == nil {
		return c.writeRawFrame(conn, frame, probeRTT)
	}
	select {
	case ch <- queuedPacket{frame: frame, probeRTT: probeRTT}:
		return nil
	default:
		err := fmt.Errorf("outbound network queue full")
		c.reportConnError(err)
		return err
	}
}

func (c *NetClient) sendPacket(proto uint8, payload []byte) error {
	frame, err := buildPacketFrame(proto, payload)
	if err != nil {
		return err
	}
	c.sendMu.Lock()
	if c.closed || c.conn == nil {
		c.sendMu.Unlock()
		return fmt.Errorf("connection closed")
	}
	conn := c.conn
	ch := c.sendCh
	stop := c.writeStop
	c.sendMu.Unlock()
	if ch == nil {
		return c.writeRawFrame(conn, frame, shouldProbeRTT(proto))
	}
	done := make(chan error, 1)
	pkt := queuedPacket{frame: frame, done: done, probeRTT: shouldProbeRTT(proto)}
	select {
	case ch <- pkt:
	case <-stop:
		return fmt.Errorf("connection closed")
	}
	select {
	case err := <-done:
		return err
	case <-stop:
		return fmt.Errorf("connection closed")
	}
}

func (c *NetClient) updateLobby(fn func(*LobbyState)) {
	if c.OnLobby != nil {
		c.OnLobby(fn)
	}
}

func (c *NetClient) readLoop() {
	defer func() {
		if r := recover(); r != nil {
			LogCrash(c.Root, fmt.Sprintf("NetClient.readLoop host=%s:%d srvpro=%v", c.Host, c.Port, c.IsSrvPro), r)
			if !c.isClosed() && c.OnError != nil {
				c.OnError(fmt.Errorf("network loop recovered from panic: %v", r))
			}
		}
	}()
	c.sendMu.Lock()
	conn := c.conn
	c.sendMu.Unlock()
	if conn == nil {
		return
	}
	// Wrap raw TCP/TLS connections in a 16 KiB buffered reader to avoid 2 tiny
	// kernel recv syscalls per YGOPro frame during combo bursts.
	var reader io.Reader = conn
	if _, isWS := conn.(*wsConn); !isWS {
		reader = bufio.NewReaderSize(conn, 16*1024)
	}
	var hdr [2]byte
	for {
		if _, err := io.ReadFull(reader, hdr[:]); err != nil {
			c.reportConnError(err)
			return
		}
		sz := int(binary.LittleEndian.Uint16(hdr[:]))
		if sz <= 0 || sz > 65535 {
			continue
		}
		body := make([]byte, sz)
		if _, err := io.ReadFull(reader, body); err != nil {
			c.reportConnError(err)
			return
		}
		nowNs := time.Now().UnixNano()
		c.lastRecvAt.Store(nowNs)
		if probeNs := c.pendingProbeAt.Swap(0); probeNs > 0 {
			if rtt := time.Duration(nowNs - probeNs); rtt > 0 && rtt < 2*time.Second {
				c.recordRTT(rtt)
			}
		}
		proto := body[0]
		payload := body[1:]
		TraceOnline(c.Root, "STOC proto=0x%02x len=%d compat=%v", proto, len(payload), c.IsSrvPro || c.compatMode)

		switch proto {
		case STOCCreateGame:
			if len(payload) >= 4 {
				roomID := binary.LittleEndian.Uint32(payload[:4])
				c.updateLobby(func(ls *LobbyState) {
					ls.RoomID = roomID
				})
			}

		case STOCJoinGame:
			c.lobbyDirty.Store(true)
			if len(payload) >= 28 {
				c.compatMode = c.IsSrvPro || binary.LittleEndian.Uint32(payload[24:28]) != 4043399681
			}
			isMatch := len(payload) >= 6 && payload[5] == 1
			isTag := len(payload) >= 6 && payload[5] == 2
			playerCount := 2
			if len(payload) >= 6 {
				switch payload[5] {
				case 2:
					playerCount = 4
				case 3:
					playerCount = 6
				}
			}
			if len(payload) >= 40 {
				team1 := binary.LittleEndian.Uint32(payload[32:36])
				team2 := binary.LittleEndian.Uint32(payload[36:40])
				if team1 > 6 {
					team1 = 6
				}
				if team2 > 6 {
					team2 = 6
				}
				if total := int(team1 + team2); total > 0 {
					playerCount = total
				}
			}
			if playerCount > 6 {
				playerCount = 6
			}
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = true
				ls.IsMatch = isMatch
				ls.IsTag = isTag
				ls.MatchGame = 1
				ls.MatchScore = [2]int{}
				ls.MatchEnded = false
				ls.PlayerCount = playerCount
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.StatusText = "In Waiting Room — Ready up when prepared"
			})
			if c.OnStatus != nil {
				c.OnStatus("Joined room — waiting in lobby")
			}
			c.sendMu.Lock()
			deck := c.Deck
			c.sendMu.Unlock()
			_ = c.SendDeck(deck)

		case STOCTypeChange:
			if len(payload) >= 1 {
				t := payload[0]
				slot := int(t & 0x0f)
				isHost := (t>>4)&0x0f != 0
				c.updateLobby(func(ls *LobbyState) {
					ls.SelfSlot = slot
					ls.IsHost = isHost
				})
			}

		case STOCHSPlayerEnter:
			if len(payload) >= 41 {
				name := decodeUTF16Z(payload[0:40])
				pos := int(payload[40])
				if pos < len(LobbyState{}.Players) {
					c.updateLobby(func(ls *LobbyState) {
						ls.Players[pos] = name
						ls.Ready[pos] = false
					})
				}
				if c.OnPlayerJoin != nil {
					c.OnPlayerJoin()
				}
			}

		case STOCHSPlayerChange:
			if len(payload) >= 1 {
				st := payload[0]
				pos := int((st >> 4) & 0x0f)
				state := st & 0x0f
				if pos < len(LobbyState{}.Players) {
					c.updateLobby(func(ls *LobbyState) {
						switch state {
						case PlayerChangeReady:
							ls.Ready[pos] = true
						case PlayerChangeNotReady:
							ls.Ready[pos] = false
						case PlayerChangeLeave:
							ls.Players[pos] = ""
							ls.Ready[pos] = false
						case PlayerChangeObserve:
							ls.Players[pos] = ""
							ls.Ready[pos] = false
							ls.Observers++
						default:
							if int(state) < len(ls.Players) {
								dst := int(state)
								ls.Players[dst] = ls.Players[pos]
								ls.Ready[dst] = false
								ls.Players[pos] = ""
								ls.Ready[pos] = false
							}
						}
					})
				}
			}

		case STOCHSWatchChange:
			if len(payload) >= 2 {
				cnt := int(binary.LittleEndian.Uint16(payload[0:2]))
				c.updateLobby(func(ls *LobbyState) {
					ls.Observers = cnt
				})
			}

		case STOCChangeSide:
			c.lobbyDirty.Store(true)
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.IsMatch = true
				ls.MatchEnded = false
				if ls.MatchGame < 1 {
					ls.MatchGame = 2
				} else {
					ls.MatchGame++
				}
				ls.SideDecking = true
				ls.WaitingSide = false
				ls.RematchPending = false
				ls.WaitingRematch = false
				ls.DeckError = ""
				ls.DeckErrorCard = 0
				ls.StatusText = fmt.Sprintf("Side Decking for Game %d", ls.MatchGame)
			})
			if c.OnStatus != nil {
				c.OnStatus("Side Decking for next match game...")
			}

		case STOCWaitingSide:
			c.lobbyDirty.Store(true)
			c.updateLobby(func(ls *LobbyState) {
				ls.SideDecking = false
				ls.WaitingSide = true
				ls.StatusText = "Waiting for opponent to finish Side Decking..."
			})
			if c.OnStatus != nil {
				c.OnStatus("Waiting for opponent to finish Side Decking...")
			}

		case STOCRematch:
			c.lobbyDirty.Store(true)
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.RematchPending = true
				ls.WaitingRematch = false
				ls.StatusText = "Your opponent is asking for a rematch."
			})

		case STOCWaitingRematch:
			c.lobbyDirty.Store(true)
			c.updateLobby(func(ls *LobbyState) {
				ls.RematchPending = false
				ls.WaitingRematch = true
				ls.StatusText = "Waiting for opponent to decide on the rematch..."
			})

		case STOCSelectHand:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.RematchPending = false
				ls.WaitingRematch = false
			})
			if c.OnSelectHand != nil {
				c.OnSelectHand()
			} else {
				_ = c.SendHandResult(RandomRPS())
			}
			if c.OnStatus != nil {
				c.OnStatus("Rock-Paper-Scissors...")
			}

		case STOCHandResult:
			// The server sends the recipient's team first, before turn order is set.
			if len(payload) >= 2 && c.OnHandResult != nil && validRPS(payload[0]) && validRPS(payload[1]) {
				c.OnHandResult(payload[0], payload[1])
			}

		case STOCSelectTP:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
			})
			if c.OnSelectTP != nil {
				c.OnSelectTP()
			} else {
				_ = c.SendTPResult(true)
			}
			if c.OnStatus != nil {
				c.OnStatus("Choose turn order...")
			}

		case STOCTimeLimit:
			// STOC_TimeLimit has one alignment byte between player and left_time.
			if len(payload) >= 4 {
				player := payload[0]
				left := int(binary.LittleEndian.Uint16(payload[2:4]))
				if c.OnTimeLimit != nil && c.OnTimeLimit(player, left) {
					_ = c.SendTimeConfirmAsync()
				}
			}

		case STOCChat:
			if len(payload) >= 4 {
				player := binary.LittleEndian.Uint16(payload[0:2])
				txt := decodeUTF16Z(payload[2:])
				if txt != "" {
					sender := fmt.Sprintf("P%d", player)
					if player >= 0x10 {
						sender = "System"
					}
					c.emitChat(sender, txt)
				}
			}

		case STOCChat2:
			if len(payload) >= 42 {
				sender := decodeUTF16Z(payload[2:42])
				txt := decodeUTF16Z(payload[42:])
				if sender == "" {
					sender = "System"
				}
				c.emitChat(sender, txt)
			}

		case STOCDuelStart:
			c.lobbyDirty.Store(false)
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.RematchPending = false
				ls.WaitingRematch = false
				ls.DeckError = ""
				ls.DeckErrorCard = 0
				ls.MatchEnded = false
				if ls.MatchGame < 1 {
					ls.MatchGame = 1
				}
				ls.StatusText = "Duel Started!"
			})
			if c.OnStatus != nil {
				c.OnStatus("Duel Started!")
			}

		case STOCGameMsg:
			if c.lobbyDirty.Swap(false) {
				c.updateLobby(func(ls *LobbyState) {
					ls.InLobby = false
					ls.SideDecking = false
					ls.WaitingSide = false
				})
			}
			if len(payload) > 0 && c.OnGameMsg != nil {
				c.OnGameMsg(payload[0], payload[1:], c.IsSrvPro || c.compatMode)
			}

		case STOCErrorMsg:
			msg, cardID, isDeckErr := c.parseErrorMsg(payload)
			if isDeckErr {
				c.updateLobby(func(ls *LobbyState) {
					ls.DeckError = msg
					ls.DeckErrorCard = cardID
					ls.StatusText = msg
					// If side-decking submission was rejected, return to the Side Deck editor instead of staying stuck on WaitingSide.
					if ls.WaitingSide {
						ls.WaitingSide = false
						ls.SideDecking = true
					}
					if ls.SelfSlot >= 0 && ls.SelfSlot < len(ls.Ready) {
						ls.Ready[ls.SelfSlot] = false
					}
				})
			}
			if c.OnStatus != nil {
				c.OnStatus(msg)
			}

		case STOCDuelEnd:
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = false
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.RematchPending = false
				ls.WaitingRematch = false
				ls.MatchEnded = true
				ls.StatusText = "Match finished."
			})
			if c.OnStatus != nil {
				c.OnStatus("Match finished.")
			}

		case STOCNewReplay:
			if c.OnServerReplay != nil {
				c.OnServerReplay(append([]byte(nil), payload...))
			}
		}
	}
}

func (c *NetClient) emitChat(sender, text string) {
	if text == "" {
		return
	}
	if c.OnChat != nil {
		c.OnChat(sender, text)
	} else if c.OnStatus != nil {
		c.OnStatus("[chat] " + text)
	}
}

func decodeUTF16Z(raw []byte) string {
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	n := 0
	for n < len(u16) && u16[n] != 0 {
		n++
	}
	return string(utf16.Decode(u16[:n]))
}

func encodeUTF16Fixed(s string, codeUnits int) []byte {
	if codeUnits <= 0 {
		return nil
	}
	enc := utf16.Encode([]rune(s))
	if len(enc) >= codeUnits {
		enc = enc[:codeUnits-1]
		if len(enc) > 0 && enc[len(enc)-1] >= 0xd800 && enc[len(enc)-1] <= 0xdbff {
			enc = enc[:len(enc)-1]
		}
	}
	out := make([]byte, codeUnits*2)
	for i, u := range enc {
		binary.LittleEndian.PutUint16(out[i*2:], u)
	}
	return out
}

// formatErrorMsg decodes YGOPro/EDOPro STOC_ERROR_MSG payloads (deck errors, card IDs, version mismatches).
func (c *NetClient) formatErrorMsg(payload []byte) string {
	msg, _, _ := c.parseErrorMsg(payload)
	return msg
}

func (c *NetClient) parseErrorMsg(payload []byte) (string, uint32, bool) {
	if len(payload) == 0 {
		return "Server rejected request", 0, false
	}
	errType := payload[0]
	var param uint32
	if len(payload) >= 8 {
		param = binary.LittleEndian.Uint32(payload[4:8])
	} else if len(payload) >= 5 {
		param = binary.LittleEndian.Uint32(payload[1:5])
	}
	switch errType {
	case 1: // ERRMSG_JOINERROR
		switch param {
		case 0:
			return "Join failed: room unavailable", 0, false
		case 1:
			return "Join failed: incorrect password", 0, false
		case 2:
			return "Join failed: server refused the connection", 0, false
		default:
			return fmt.Sprintf("Join failed (code %d)", param), 0, false
		}
	case 2: // ERRMSG_DECKERROR
		if len(payload) >= 24 {
			if c.IsSrvPro || c.compatMode {
				param = binary.LittleEndian.Uint32(payload[20:24])
			} else {
				reason := binary.LittleEndian.Uint32(payload[4:8])
				count := binary.LittleEndian.Uint32(payload[8:12])
				minimum := binary.LittleEndian.Uint32(payload[12:16])
				maximum := binary.LittleEndian.Uint32(payload[16:20])
				code := binary.LittleEndian.Uint32(payload[20:24])
				if reason == 6 || reason == 7 || reason == 8 {
					zone := map[uint32]string{6: "Main", 7: "Extra", 8: "Side"}[reason]
					return fmt.Sprintf("Deck rejected: %s Deck has %d cards, expected %d–%d", zone, count, minimum, maximum), 0, true
				}
				switch reason {
				case 1:
					return fmt.Sprintf("Deck rejected: %s violates the room banlist", c.cardLabel(code)), code, true
				case 2:
					return fmt.Sprintf("Deck rejected: %s is OCG-only", c.cardLabel(code)), code, true
				case 3:
					return fmt.Sprintf("Deck rejected: %s is TCG-only", c.cardLabel(code)), code, true
				case 4:
					return fmt.Sprintf("Deck rejected: unknown card %s", c.cardLabel(code)), code, true
				case 5:
					return fmt.Sprintf("Deck rejected: too many copies of %s", c.cardLabel(code)), code, true
				case 9:
					return fmt.Sprintf("Deck rejected: %s is a forbidden card type", c.cardLabel(code)), code, true
				case 10:
					return fmt.Sprintf("Deck rejected: %s is unofficial", c.cardLabel(code)), code, true
				case 11:
					return "Deck rejected: invalid deck size", 0, true
				case 12:
					return "Deck rejected: too many Legend cards", 0, true
				case 13:
					return "Deck rejected: too many Skill cards", 0, true
				default:
					return fmt.Sprintf("Deck rejected (reason %d)", reason), code, true
				}
			}
		}
		reason := param >> 28
		cardID := param & 0x0fffffff
		cardLabel := c.cardLabel(cardID)
		switch reason {
		case 1:
			return fmt.Sprintf("Deck rejected: %s violates the room banlist", cardLabel), cardID, true
		case 2:
			return fmt.Sprintf("Deck rejected: %s is OCG-only", cardLabel), cardID, true
		case 3:
			return fmt.Sprintf("Deck rejected: %s is TCG-only", cardLabel), cardID, true
		case 4:
			return fmt.Sprintf("Deck rejected: unknown card %s", cardLabel), cardID, true
		case 5:
			return fmt.Sprintf("Deck rejected: too many copies of %s", cardLabel), cardID, true
		case 6:
			return "Deck rejected: invalid Main Deck card count", 0, true
		case 7:
			return "Deck rejected: invalid Extra Deck card count", 0, true
		case 8:
			return "Deck rejected: invalid Side Deck card count", 0, true
		case 9:
			return fmt.Sprintf("Deck rejected: %s is a forbidden card type", cardLabel), cardID, true
		default:
			if cardID != 0 {
				return fmt.Sprintf("Deck rejected: invalid card %s (reason %d)", cardLabel, reason), cardID, true
			}
			return fmt.Sprintf("Deck rejected (code 0x%x)", param), 0, true
		}
	case 3: // ERRMSG_SIDEERROR
		return "Side Deck rejected: Main/Extra/Side counts must match the original deck", 0, true
	case 4, 5: // ERRMSG_VERERROR / ERRMSG_VERERROR2
		return fmt.Sprintf("Client version mismatch (server expects 0x%x)", param), 0, false
	default:
		return fmt.Sprintf("Server rejected request (error %d, code 0x%x)", errType, param), 0, false
	}
}

func (c *NetClient) cardLabel(cardID uint32) string {
	if cardID != 0 && c.DB != nil {
		if card := c.DB.Cards[cardID]; card != nil && card.Name != "" {
			return card.Name
		}
	}
	return fmt.Sprintf("Card #%d", cardID)
}
