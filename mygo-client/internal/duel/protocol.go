package duel

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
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
	STOCHSPlayerEnter     uint8 = 0x20
	STOCHSPlayerChange    uint8 = 0x21
	STOCHSWatchChange     uint8 = 0x22
	STOCTeammateSurrender uint8 = 0x23
	STOCCatchup           uint8 = 0xf0
	STOCRematch           uint8 = 0xf1
	STOCWaitingRematch    uint8 = 0xf2
	STOCChat2             uint8 = 0xf3
	STOCNewReplay         uint8 = 0x30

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
	BestOf         int    // Best-of-N match length (1=Single, 3=Bo3, etc.)
	DuelFlags      uint64 // EDOPro HostInfo duel flags (3-column, Rush, Speed, ExtraDeckRitual, etc.)
	CatchingUp     bool   // true while server is fast-forwarding an in-progress duel via STOC_CATCHUP
	MatchGame      int    // 1-based game number in Bo-3 match
	MatchScore     [2]int // [0]=local wins, [1]=opponent wins
	MatchEnded     bool
	PlayerCount    int
	Team1          int
	Team2          int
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

// TeamCounts returns the normalized (team1, team2) slot counts summing to the active lobby slot count.
func (ls LobbyState) TeamCounts() (int, int) {
	limit := ls.PlayerCount
	if limit <= 0 {
		limit = 2
	}
	if limit > len(ls.Players) {
		limit = len(ls.Players)
	}
	if ls.Team1 > 0 && ls.Team2 > 0 && ls.Team1+ls.Team2 == limit {
		return ls.Team1, ls.Team2
	}
	if ls.IsTag && limit >= 4 {
		return 2, limit - 2
	}
	t1 := limit / 2
	if t1 < 1 {
		t1 = 1
	}
	return t1, limit - t1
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
	joined         atomic.Bool
	isSpectator    atomic.Bool
	inDuel         atomic.Bool
	catchingUp     atomic.Bool
	startTime      time.Time
	rttMs          atomic.Int64
	jitterMs       atomic.Int64
	lastRecvMono   atomic.Int64
	pendingProbeAt atomic.Int64
	stalled        atomic.Bool
	stallTimeout   time.Duration // optional override for tests (defaults to 12s pending / 45s idle)

	OnStatus       func(status string)
	OnChat         func(sender, text string)
	OnSelectHand   func()
	OnHandResult   func(local, opponent uint8)
	OnSelectTP     func()
	OnGameMsg      func(msgType uint8, payload []byte, compat bool)
	OnError        func(err error)
	OnLobby        func(fn func(*LobbyState))
	OnTimeLimit    func(player uint8, leftSec int) (confirm bool)
	OnPlayerJoin        func()
	OnTeammateSurrender func()
	OnServerReplay      func(payload []byte)
	OnRTT          func(rttMs int, transport string)
	OnNetHealth    func(rttMs, jitterMs int, quality, transport string)
	OnStall        func(stalled bool, stallSec int)
}

// RTTMs returns the latest smoothed round-trip latency estimate in milliseconds (0 if unknown).
func (c *NetClient) RTTMs() int {
	if c == nil {
		return 0
	}
	return int(c.rttMs.Load())
}

// JitterMs returns the latest RFC 3550 smoothed jitter estimate in milliseconds.
func (c *NetClient) JitterMs() int {
	if c == nil {
		return 0
	}
	return int(c.jitterMs.Load())
}

// NetQuality classifies connection quality from RTT (ms) and stall state.
func NetQuality(rttMs int, stalled bool) string {
	if stalled {
		return "stalled"
	}
	if rttMs <= 0 {
		return ""
	}
	switch {
	case rttMs < 80:
		return "good"
	case rttMs < 170:
		return "fair"
	default:
		return "poor"
	}
}

// ClassifyNetError categorizes a network error into a machine reason, clean human message,
// and whether automatic bounded reconnect is appropriate.
func ClassifyNetError(err error) (reason, human string, canAutoReconnect bool) {
	if err == nil {
		return "", "", false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "server_closed", "Server closed the connection", true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout", "Connection timed out", true
	}
	low := strings.ToLower(err.Error())
	switch {
	case strings.Contains(low, "password") || strings.Contains(low, "version") || strings.Contains(low, "rejected") || strings.Contains(low, "upgrade rejected"):
		return "auth", err.Error(), false
	case strings.Contains(low, "outbound network queue full"):
		return "queue_overflow", "Outbound network queue saturated", true
	case strings.Contains(low, "protocol desync") || strings.Contains(low, "text frame"):
		return "protocol", err.Error(), false
	case strings.Contains(low, "reset") || strings.Contains(low, "broken pipe") || strings.Contains(low, "aborted") || strings.Contains(low, "forcibly closed"):
		return "network_reset", "Connection reset by network", true
	case strings.Contains(low, "timeout") || strings.Contains(low, "deadline"):
		return "timeout", "Connection timed out", true
	case strings.Contains(low, "closed"):
		return "server_closed", "Connection closed", true
	default:
		return "network", err.Error(), true
	}
}

// Transport returns "TCP", "WS", or "WSS".
func (c *NetClient) Transport() string {
	if c == nil || c.transport == "" {
		return "TCP"
	}
	return c.transport
}

func (c *NetClient) monoNow() int64 {
	if c.startTime.IsZero() {
		return time.Now().UnixNano()
	}
	d := time.Since(c.startTime).Nanoseconds()
	if d <= 0 {
		return 1
	}
	return d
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
	prevJitter := c.jitterMs.Load()
	nextJitter := prevJitter
	if prev > 0 {
		// Smooth RTT with 75/25 EWMA and RFC 3550 jitter: J += (|D| - J) / 16.
		delta := absInt64(sample - prev)
		next = (prev*3 + sample + 2) / 4
		nextJitter = prevJitter + (delta-prevJitter)/4
		if nextJitter < 0 {
			nextJitter = 0
		}
	}
	c.rttMs.Store(next)
	c.jitterMs.Store(nextJitter)
	changed := prev == 0 || absInt64(next-prev) >= 2 || absInt64(nextJitter-prevJitter) >= 2
	if changed {
		if c.OnRTT != nil {
			c.OnRTT(int(next), c.Transport())
		}
		if c.OnNetHealth != nil {
			c.OnNetHealth(int(next), int(nextJitter), NetQuality(int(next), c.stalled.Load()), c.Transport())
		}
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
	c.reportConnErrorForced(err)
}

func (c *NetClient) reportConnErrorForced(err error) {
	if c == nil || err == nil {
		return
	}
	c.errOnce.Do(func() {
		if c.OnError != nil {
			c.OnError(err)
		}
	})
}

func (c *NetClient) Connect() error {
	return c.ConnectContext(context.Background())
}

func (c *NetClient) ConnectContext(ctx context.Context) error {
	var (
		conn net.Conn
		err  error
	)
	if ctx == nil {
		ctx = context.Background()
	}
	dialStart := time.Now()
	if wsTarget := resolveWebSocketTarget(c.WSURL, c.Host, c.Port); wsTarget != "" {
		if strings.HasPrefix(strings.ToLower(wsTarget), "wss://") {
			c.transport = "WSS"
		} else {
			c.transport = "WS"
		}
		conn, err = dialWebSocketContext(ctx, wsTarget, 8*time.Second)
	} else {
		c.transport = "TCP"
		addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
		dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 15 * time.Second}
		conn, err = dialer.DialContext(ctx, "tcp", addr)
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
	c.startTime = time.Now()
	c.lobbyDirty.Store(true)
	c.lastRecvMono.Store(c.monoNow())
	c.sendMu.Lock()
	if c.closed {
		c.sendMu.Unlock()
		_ = conn.Close()
		return fmt.Errorf("connection closed")
	}
	c.conn = conn
	c.sendMu.Unlock()
	c.recordRTT(dialRTT)

	failHandshake := func(herr error) error {
		c.sendMu.Lock()
		c.conn = nil
		c.closed = true
		c.sendMu.Unlock()
		_ = conn.Close()
		return herr
	}

	// Build PlayerInfo + CreateGame/JoinGame frames and coalesce them into a single write on TCP
	// so the initial handshake completes in 1 TCP segment instead of 2.
	nameBuf := encodeUTF16Fixed(c.Name, 20)
	infoFrame, err := buildPacketFrame(CTOSPlayerInfo, nameBuf)
	if err != nil {
		return failHandshake(err)
	}

	var secondFrame []byte
	if c.CreateRoom != nil && !c.IsSrvPro {
		payload := encodeCreateGamePayload(c.Name, c.Pass, *c.CreateRoom)
		secondFrame, err = buildPacketFrame(CTOSCreateGame, payload)
	} else {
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
		secondFrame, err = buildPacketFrame(CTOSJoinGame, join)
	}
	if err != nil {
		return failHandshake(err)
	}

	if c.transport == "TCP" {
		combined := make([]byte, 0, len(infoFrame)+len(secondFrame))
		combined = append(combined, infoFrame...)
		combined = append(combined, secondFrame...)
		if err := c.writeRawFrame(conn, combined, false); err != nil {
			return failHandshake(err)
		}
	} else {
		if err := c.writeRawFrame(conn, infoFrame, false); err != nil {
			return failHandshake(err)
		}
		if err := c.writeRawFrame(conn, secondFrame, false); err != nil {
			return failHandshake(err)
		}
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
		go c.healthLoop(c.writeStop)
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

func (c *NetClient) buildDeckPayload(d *data.Deck) ([]byte, error) {
	if d == nil {
		return nil, nil
	}
	if c.IsSrvPro && c.DB != nil {
		const cardTypeSkill uint32 = 0x8000000
		for _, id := range d.Main {
			if card := c.DB.Cards[id]; card != nil && card.Type&cardTypeSkill != 0 {
				msg := fmt.Sprintf("Skill card %q is not supported on SrvPro servers — remove it before readying up.", card.Name)
				if c.OnStatus != nil {
					c.OnStatus(msg)
				}
				return nil, fmt.Errorf("%s", msg)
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
	return buf, nil
}

func (c *NetClient) SendDeck(d *data.Deck) error {
	buf, err := c.buildDeckPayload(d)
	if err != nil || buf == nil {
		return err
	}
	return c.sendPacket(CTOSUpdateDeck, buf)
}

func (c *NetClient) SendDeckAsync(d *data.Deck) error {
	buf, err := c.buildDeckPayload(d)
	if err != nil || buf == nil {
		return err
	}
	return c.enqueuePacket(CTOSUpdateDeck, buf, true)
}

func (c *NetClient) SendReady() error            { return c.sendPacket(CTOSHSReady, nil) }
func (c *NetClient) SendReadyAsync() error       { return c.enqueuePacket(CTOSHSReady, nil, false) }
func (c *NetClient) SendNotReady() error         { return c.sendPacket(CTOSHSNotReady, nil) }
func (c *NetClient) SendNotReadyAsync() error    { return c.enqueuePacket(CTOSHSNotReady, nil, false) }
func (c *NetClient) SendStart() error            { return c.sendPacket(CTOSHSStart, nil) }
func (c *NetClient) SendStartAsync() error       { return c.enqueuePacket(CTOSHSStart, nil, false) }
func (c *NetClient) SendToDuelist() error        { return c.sendPacket(CTOSHSToDuelist, nil) }
func (c *NetClient) SendToDuelistAsync() error   { return c.enqueuePacket(CTOSHSToDuelist, nil, false) }
func (c *NetClient) SendToObserver() error       { return c.sendPacket(CTOSHSToObserver, nil) }
func (c *NetClient) SendToObserverAsync() error  { return c.enqueuePacket(CTOSHSToObserver, nil, false) }
func (c *NetClient) SendKick(slot uint8) error   { return c.sendPacket(CTOSHSKick, []byte{slot}) }
func (c *NetClient) SendKickAsync(slot uint8) error {
	return c.enqueuePacket(CTOSHSKick, []byte{slot}, false)
}
func (c *NetClient) SendTimeConfirm() error      { return c.sendPacket(CTOSTimeConfirm, nil) }
func (c *NetClient) SendSurrender() error        { return c.sendPacket(CTOSSurrender, nil) }
func (c *NetClient) SendTimeConfirmAsync() error { return c.enqueuePacket(CTOSTimeConfirm, nil, false) }
func (c *NetClient) SendSurrenderAsync() error   { return c.enqueuePacket(CTOSSurrender, nil, false) }
func (c *NetClient) SendHandResultAsync(hand uint8) error {
	return c.enqueuePacket(CTOSHandResult, []byte{hand}, false)
}
func (c *NetClient) SendTPResultAsync(goFirst bool) error {
	v := uint8(0)
	if goFirst {
		v = 1
	}
	return c.enqueuePacket(CTOSTPResult, []byte{v}, false)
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
	c.closeInternal(true)
}

// Abort tears down the underlying transport without sending CTOS_LEAVE_GAME,
// allowing a mid-duel reconnect candidate to reclaim the live server seat safely.
func (c *NetClient) Abort() {
	c.closeInternal(false)
}

func (c *NetClient) closeInternal(sendLeave bool) {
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
		// Best-effort CTOS_LEAVE_GAME only after joining a room (and if no writer is currently stalled).
		// Upstream YGOPro/SrvPro servers index players[dp->type] in CTOS_LEAVE_GAME without checking dp->game,
		// so sending CTOS_LEAVE_GAME before STOC_JOIN_GAME (dp->type == 0xff) triggers an OOB write on the server.
		if sendLeave && c.joined.Load() && c.writeMu.TryLock() {
			if leaveFrame, err := buildPacketFrame(CTOSLeaveGame, nil); err == nil {
				_ = conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
				_, _ = conn.Write(leaveFrame)
				_ = conn.SetWriteDeadline(time.Time{})
			}
			c.writeMu.Unlock()
		}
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
		c.pendingProbeAt.Store(c.monoNow())
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := conn.Write(frame)
	_ = conn.SetWriteDeadline(time.Time{})
	return err
}

func (c *NetClient) failWriterAndDrain(ch <-chan queuedPacket, err error, conn net.Conn) {
	c.sendMu.Lock()
	wasClosed := c.closed
	c.closed = true
	stop := c.writeStop
	c.writeStop = nil
	c.sendMu.Unlock()
	if stop != nil {
		close(stop)
	}
	// Drain any packets already queued in sendCh so synchronous sendPacket callers never deadlock.
	for {
		select {
		case rem := <-ch:
			if rem.done != nil {
				rem.done <- err
			}
		default:
			if !wasClosed {
				c.reportConnErrorForced(fmt.Errorf("send failed: %w", err))
			}
			if conn != nil {
				_ = conn.Close()
			}
			return
		}
	}
}

func (c *NetClient) writeLoop(ch <-chan queuedPacket, stop <-chan struct{}) {
	const maxBatch = 16
	batch := make([]queuedPacket, 0, maxBatch)
	var coalesceBuf []byte
	for {
		select {
		case <-stop:
			return
		case first := <-ch:
			batch = append(batch[:0], first)
			// Coalesce any immediately ready queued frames into a single write syscall on TCP
			// (e.g., SendDeck + SendReady go out in one TCP segment instead of two).
			if c.transport == "TCP" {
				for len(batch) < maxBatch {
					select {
					case next := <-ch:
						batch = append(batch, next)
					default:
						goto flushBatch
					}
				}
			}
		flushBatch:
			c.sendMu.Lock()
			closed := c.closed
			conn := c.conn
			c.sendMu.Unlock()

			var err error
			if closed || conn == nil {
				err = fmt.Errorf("connection closed")
			} else if len(batch) == 1 {
				err = c.writeRawFrame(conn, batch[0].frame, batch[0].probeRTT)
			} else {
				totalLen := 0
				probeAny := false
				for _, p := range batch {
					totalLen += len(p.frame)
					if p.probeRTT {
						probeAny = true
					}
				}
				if cap(coalesceBuf) < totalLen {
					coalesceBuf = make([]byte, 0, totalLen)
				}
				coalesceBuf = coalesceBuf[:0]
				for _, p := range batch {
					coalesceBuf = append(coalesceBuf, p.frame...)
				}
				err = c.writeRawFrame(conn, coalesceBuf, probeAny)
			}
			for _, p := range batch {
				if p.done != nil {
					p.done <- err
				}
			}
			if err != nil {
				c.failWriterAndDrain(ch, err, conn)
				return
			}
		}
	}
}

// healthLoop monitors monotonic receive activity and detects stalled responses (>12s pending ack)
// or dead silent active-duel links (>45s silence) so the UI can warn the user promptly.
func (c *NetClient) healthLoop(stop <-chan struct{}) {
	pendingLimit := 12 * time.Second
	idleDuelLimit := 45 * time.Second
	tickPeriod := time.Second
	if c.stallTimeout > 0 {
		pendingLimit = c.stallTimeout
		idleDuelLimit = c.stallTimeout
		if c.stallTimeout < tickPeriod {
			tickPeriod = c.stallTimeout / 3
			if tickPeriod < 20*time.Millisecond {
				tickPeriod = 20 * time.Millisecond
			}
		}
	}
	ticker := time.NewTicker(tickPeriod)
	defer ticker.Stop()
	lastReportedSec := -1
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if c.isClosed() {
				return
			}
			nowMono := c.monoNow()
			lastRecv := c.lastRecvMono.Load()
			sinceRecv := time.Duration(nowMono - lastRecv)
			probeAt := c.pendingProbeAt.Load()

			isStalled := false
			stallDur := time.Duration(0)
			if probeAt > 0 && time.Duration(nowMono-probeAt) >= pendingLimit && sinceRecv >= pendingLimit {
				isStalled = true
				stallDur = time.Duration(nowMono - probeAt)
			} else if c.inDuel.Load() && sinceRecv >= idleDuelLimit {
				isStalled = true
				stallDur = sinceRecv
			}
			if isStalled {
				sec := int(stallDur.Seconds())
				if sec < 1 {
					sec = 1
				}
				wasStalled := c.stalled.Swap(true)
				if !wasStalled || sec != lastReportedSec {
					lastReportedSec = sec
					if c.OnStall != nil {
						c.OnStall(true, sec)
					}
					if c.OnNetHealth != nil {
						c.OnNetHealth(c.RTTMs(), c.JitterMs(), "stalled", c.Transport())
					}
				}
			} else if c.stalled.Swap(false) {
				lastReportedSec = -1
				if c.OnStall != nil {
					c.OnStall(false, 0)
				}
				if c.OnNetHealth != nil {
					c.OnNetHealth(c.RTTMs(), c.JitterMs(), NetQuality(c.RTTMs(), false), c.Transport())
				}
			}
		}
	}
}

func shouldProbeRTT(proto uint8) bool {
	switch proto {
	case CTOSResponse, CTOSUpdateDeck:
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
	zeroFrames := 0
	for {
		if _, err := io.ReadFull(reader, hdr[:]); err != nil {
			c.reportConnError(err)
			return
		}
		sz := int(binary.LittleEndian.Uint16(hdr[:]))
		if sz <= 0 || sz > 65535 {
			zeroFrames++
			if zeroFrames > 16 {
				c.reportConnError(fmt.Errorf("protocol desync: received %d consecutive empty frames", zeroFrames))
				return
			}
			continue
		}
		zeroFrames = 0
		body := make([]byte, sz)
		if _, err := io.ReadFull(reader, body); err != nil {
			c.reportConnError(err)
			return
		}
		nowMono := c.monoNow()
		c.lastRecvMono.Store(nowMono)
		if c.stalled.Swap(false) {
			if c.OnStall != nil {
				c.OnStall(false, 0)
			}
			if c.OnNetHealth != nil {
				c.OnNetHealth(c.RTTMs(), c.JitterMs(), NetQuality(c.RTTMs(), false), c.Transport())
			}
		}
		if probeMono := c.pendingProbeAt.Swap(0); probeMono > 0 {
			if rtt := time.Duration(nowMono - probeMono); rtt > 0 && rtt < 1500*time.Millisecond {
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
			c.joined.Store(true)
			c.lobbyDirty.Store(true)
			if len(payload) >= 28 {
				c.compatMode = c.IsSrvPro || binary.LittleEndian.Uint32(payload[24:28]) != 4043399681
			}
			isMatch := len(payload) >= 6 && payload[5] == 1
			isTag := len(payload) >= 6 && payload[5] == 2
			bestOf := 1
			if isMatch {
				bestOf = 3
			}
			var duelFlags uint64
			playerCount := 2
			team1Count, team2Count := 1, 1
			if len(payload) >= 6 {
				switch payload[5] {
				case 2:
					playerCount = 4
					team1Count, team2Count = 2, 2
				case 3:
					playerCount = 6
					team1Count, team2Count = 3, 3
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
					if total > 6 {
						total = 6
						if team1 > 3 && team2 > 3 {
							team1, team2 = 3, 3
						} else if team1 > 6 {
							team1, team2 = 6, 0
						} else {
							team2 = uint32(6 - int(team1))
						}
					}
					playerCount = total
					team1Count = int(team1)
					team2Count = int(team2)
				}
			}
			if !c.IsSrvPro && len(payload) >= 44 {
				if bo := int(binary.LittleEndian.Uint32(payload[40:44])); bo > 0 {
					bestOf = bo
					if bo > 1 {
						isMatch = true
					}
				}
			}
			if !c.IsSrvPro && len(payload) >= 48 {
				high := uint64(binary.LittleEndian.Uint32(payload[20:24]))
				low := uint64(binary.LittleEndian.Uint32(payload[44:48]))
				duelFlags = (high << 32) | low
			}
			if playerCount > 6 {
				playerCount = 6
			}
			c.updateLobby(func(ls *LobbyState) {
				ls.InLobby = true
				ls.IsMatch = isMatch
				ls.IsTag = isTag
				ls.BestOf = bestOf
				ls.DuelFlags = duelFlags
				ls.CatchingUp = false
				ls.MatchGame = 1
				ls.MatchScore = [2]int{}
				ls.MatchEnded = false
				ls.PlayerCount = playerCount
				ls.Team1 = team1Count
				ls.Team2 = team2Count
				ls.SideDecking = false
				ls.WaitingSide = false
				ls.StatusText = "In Waiting Room — Ready up when prepared"
			})
			if c.OnStatus != nil {
				c.OnStatus("Joined room — waiting in lobby")
			}
			if !c.isSpectator.Load() {
				c.sendMu.Lock()
				deck := c.Deck
				c.sendMu.Unlock()
				if deck != nil {
					_ = c.SendDeckAsync(deck)
				}
			}

		case STOCTypeChange:
			if len(payload) >= 1 {
				t := payload[0]
				slot := int(t & 0x0f)
				isHost := (t>>4)&0x0f != 0
				c.isSpectator.Store(slot == 7)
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
								if dst != pos {
									ls.Players[dst] = ls.Players[pos]
									ls.Ready[dst] = false
									ls.Players[pos] = ""
									ls.Ready[pos] = false
									if ls.SelfSlot == pos {
										ls.SelfSlot = dst
									}
								}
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

		case STOCTeammateSurrender:
			c.emitChat("System", "Your teammate has requested to surrender.")
			if c.OnTeammateSurrender != nil {
				c.OnTeammateSurrender()
			} else if c.OnStatus != nil {
				c.OnStatus("Teammate requested surrender")
			}

		case STOCCatchup:
			catching := len(payload) >= 1 && payload[0] != 0
			c.catchingUp.Store(catching)
			c.updateLobby(func(ls *LobbyState) {
				ls.CatchingUp = catching
			})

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
				_ = c.SendHandResultAsync(RandomRPS())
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
				_ = c.SendTPResultAsync(true)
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
					var sender string
					switch {
					case player == 7:
						sender = "Observer"
					case player >= 8:
						sender = "System"
					default:
						sender = fmt.Sprintf("P%d", player)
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
			c.inDuel.Store(true)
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
			c.inDuel.Store(false)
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

		case STOCReplay, STOCNewReplay:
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
